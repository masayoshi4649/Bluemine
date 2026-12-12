package mcpserver

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/masayoshi4649/Bluemine/internal/config"
	"github.com/masayoshi4649/Bluemine/internal/store"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"golang.org/x/crypto/bcrypt"
)

type connection struct {
	db      *store.Store
	server  *mcp.ServerSession
	client  *mcp.ClientSession
	project int64
	admin   store.Account
	member  store.Account
}

// close は試験用の接続とメモリー上のデータベースを解放します。
//
// # 引数
//
//   - なし
//
// # 返り値
//
//   - なし
func (c *connection) close() {
	if c.client != nil {
		c.client.Close()
	}
	if c.server != nil {
		c.server.Close()
	}
	c.db.Close()
}

// connect はメモリー上で SDK のサーバーとクライアントを接続します。
//
// # 引数
//
//   - t（*testing.T） 試験の制御
//   - write（bool） 書き込みを許可する場合は真
//
// # 返り値
//
//   - *connection 初期プロジェクトを登録済みの接続
func connect(t *testing.T, write bool) *connection {
	t.Helper()
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	c := &connection{db: db}
	t.Cleanup(c.close)
	hash, err := bcrypt.GenerateFromPassword([]byte("試験用パスワード"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	err = db.Bootstrap(t.Context(), []store.Account{
		{Login: "admin", Name: "担当者", Admin: true, Active: true, PasswordHash: string(hash)},
		{Login: "member", Name: "試験担当", Active: true, PasswordHash: string(hash)},
	})
	if err != nil {
		t.Fatal(err)
	}
	c.admin, err = db.AccountByLogin(t.Context(), "admin")
	if err != nil {
		t.Fatal(err)
	}
	c.member, err = db.AccountByLogin(t.Context(), "member")
	if err != nil {
		t.Fatal(err)
	}
	admin := store.WithAccount(t.Context(), c.admin)
	project, err := db.SaveProject(admin, store.Project{Name: "検証"})
	if err != nil {
		t.Fatal(err)
	}
	c.project = project.ID
	if err := db.SetMembership(admin, project.ID, c.member.ID, []int64{2}, []int64{}); err != nil {
		t.Fatal(err)
	}

	// ----------------------------------------

	token, err := db.SetToken(store.WithAccount(t.Context(), c.member), true)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(tokenEnv, token)
	server, err := New(db, config.MCP{Enabled: true, AllowWrite: write})
	if err != nil {
		t.Fatal(err)
	}
	st, ct := mcp.NewInMemoryTransports()
	c.server, err = server.Connect(t.Context(), st, nil)
	if err != nil {
		t.Fatal(err)
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	c.client, err = client.Connect(t.Context(), ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// call は MCP クライアントからツールを実行し、構造化された返り値を復元します。
//
// # 引数
//
//   - t（*testing.T） 試験の制御
//   - c（*connection） 試験用の接続
//   - name（string） ツール名
//   - args（map[string]any） ツールへの入力
//
// # 返り値
//
//   - T 指定した型に変換したツールの出力
func call[T any](t *testing.T, c *connection, name string, args map[string]any) T {
	t.Helper()
	result, err := c.client.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s の呼び出しに失敗しました。%v", name, err)
	}
	if result.IsError || result.StructuredContent == nil {
		content, _ := json.Marshal(result.Content)
		t.Fatalf("%s の実行に失敗しました。%s", name, content)
	}
	data, err := json.Marshal(result.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	var out T
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// reject は不正な入力や未登録のツールが拒否されることを確認します。
//
// # 引数
//
//   - t（*testing.T） 試験の制御
//   - c（*connection） 試験用の接続
//   - name（string） ツール名
//   - args（map[string]any） ツールへの入力
//   - message（string） 期待するツールエラーの一部。空文字列では通信規約上のエラーも許可
//
// # 返り値
//
//   - なし
func reject(t *testing.T, c *connection, name string, args map[string]any, message string) {
	t.Helper()
	result, err := c.client.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil && message == "" {
		return
	}
	if err != nil || !result.IsError || len(result.Content) == 0 {
		t.Fatalf("%s の入力が期待どおりに拒否されませんでした。%v %v", name, result, err)
	}
	text, ok := result.Content[0].(*mcp.TextContent)
	if !ok || !strings.Contains(text.Text, message) {
		t.Fatalf("%s のエラー内容が異なります。%v", name, text)
	}
}

// ----------------------------------------

// TestGroupAssignment は担当候補、グループの検索、担当の切り替えと無効化後の扱いを検証します。
//
// # 引数
//
//   - t（*testing.T） 試験の制御
//
// # 返り値
//
//   - なし
func TestGroupAssignment(t *testing.T) {
	c := connect(t, true)
	admin := store.WithAccount(t.Context(), c.admin)
	g, err := c.db.SaveGroup(admin, store.Group{Name: "検証班", Assignable: true, UserIDs: []int64{c.member.ID}})
	if err != nil {
		t.Fatal(err)
	}
	if err := c.db.SetGroupMembership(admin, c.project, g.ID, []int64{2}, []int64{}); err != nil {
		t.Fatal(err)
	}
	p := call[projectList](t, c, "list_projects", nil).Projects[0]
	if p.GroupAssignment != nil || p.GroupAssignmentEnabled || len(p.AssignableGroups) != 0 || !reflect.DeepEqual(p.MyGroupIDs, []int64{g.ID}) {
		t.Fatalf("既定の設定または所属グループが異なります。%+v", p)
	}
	input := map[string]any{"projectId": c.project, "title": "検証依頼", "assigneeGroupId": g.ID}
	reject(t, c, "create_issue", input, "グループ")
	enabled := true
	p.GroupAssignment = &enabled
	if _, err := c.db.SaveProject(admin, p); err != nil {
		t.Fatal(err)
	}
	p = call[projectList](t, c, "list_projects", nil).Projects[0]
	if p.GroupAssignment == nil || !*p.GroupAssignment || !p.GroupAssignmentEnabled || !reflect.DeepEqual(p.AssignableGroups, []store.GroupOption{{ID: g.ID, Name: g.Name}}) {
		t.Fatalf("有効化したプロジェクトの担当候補が異なります。%+v", p)
	}

	// ----------------------------------------

	parent := call[store.Issue](t, c, "create_issue", map[string]any{"projectId": c.project, "title": "受入試験"})
	input["parentId"] = parent.ID
	i := call[store.Issue](t, c, "create_issue", input)
	if i.Assignee != "" || i.AssigneeGroupID != g.ID || i.AssigneeGroupName != g.Name {
		t.Fatalf("起票時の担当グループが異なります。%+v", i)
	}
	list := call[issueList](t, c, "list_issues", map[string]any{"projectId": c.project, "assigneeGroupId": g.ID})
	children := call[detail](t, c, "get_issue", map[string]any{"issueId": parent.ID}).Children
	if list.Total != 1 || len(list.Issues) != 1 || list.Issues[0] != summarize(i) || !reflect.DeepEqual(list.Issues, children) {
		t.Fatalf("担当グループの検索結果または子チケットの担当情報が異なります。%+v %+v", list, children)
	}
	others := call[issueList](t, c, "list_issues", map[string]any{"projectId": c.project, "assigneeGroupId": 0})
	if others.Total != 1 || len(others.Issues) != 1 || others.Issues[0].ID != parent.ID {
		t.Fatalf("グループ担当を除いた結果が異なります。%+v", others)
	}
	reject(t, c, "list_issues", map[string]any{"projectId": c.project, "assigneeGroupId": -1}, "0 以上")
	reject(t, c, "update_issue", map[string]any{"issueId": i.ID, "version": i.Version, "assignee": c.member.Name, "assigneeGroupId": g.ID}, "同時")
	reject(t, c, "update_issue", map[string]any{"issueId": i.ID, "version": i.Version, "assigneeGroupName": "別の班"}, "")
	reject(t, c, "update_issue", map[string]any{"issueId": i.ID, "version": i.Version, "assignee": c.member.Name, "assigneeUserId": c.member.ID + 1}, "担当者")
	i = call[store.Issue](t, c, "update_issue", map[string]any{"issueId": i.ID, "version": i.Version, "assignee": c.member.Name, "assigneeUserId": p.MemberIDs[c.member.Name]})
	if i.AssigneeUserID != c.member.ID || i.Assignee != c.member.Name || i.AssigneeGroupID != 0 || i.AssigneeGroupName != "" {
		t.Fatalf("個人への変更に失敗しました。%+v", i)
	}
	i = call[store.Issue](t, c, "update_issue", map[string]any{"issueId": i.ID, "version": i.Version, "assigneeGroupId": g.ID})
	if i.Assignee != "" || i.AssigneeGroupID != g.ID || i.AssigneeGroupName != g.Name {
		t.Fatalf("グループへの変更に失敗しました。%+v", i)
	}

	// ----------------------------------------

	enabled = false
	p.GroupAssignment = &enabled
	if _, err := c.db.SaveProject(admin, p); err != nil {
		t.Fatal(err)
	}
	reject(t, c, "create_issue", input, "グループ")
	i = call[store.Issue](t, c, "update_issue", map[string]any{"issueId": i.ID, "version": i.Version, "status": "doing"})
	if i.AssigneeGroupID != g.ID || i.AssigneeGroupName != g.Name || i.Status != "doing" {
		t.Fatalf("無効化後に既存の担当が維持されませんでした。%+v", i)
	}
	i = call[store.Issue](t, c, "update_issue", map[string]any{"issueId": i.ID, "version": i.Version, "assigneeGroupId": 0})
	if i.Assignee != "" || i.AssigneeGroupID != 0 || i.AssigneeGroupName != "" {
		t.Fatalf("担当の解除に失敗しました。%+v", i)
	}
}

// ----------------------------------------

// TestPermissions は無効時の起動拒否と登録されるツールの違いを検証します。
//
// # 引数
//
//   - t（*testing.T） 試験の制御
//
// # 返り値
//
//   - なし
func TestPermissions(t *testing.T) {
	if err := Run(t.Context(), nil, config.MCP{AllowWrite: true}); err == nil {
		t.Fatal("無効時に起動できてしまいました")
	}
	for _, write := range []bool{false, true} {
		c := connect(t, write)
		list, err := c.client.ListTools(t.Context(), nil)
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]bool{}
		for _, tool := range list.Tools {
			got[tool.Name] = tool.Annotations.ReadOnlyHint
		}
		want := map[string]bool{"list_projects": true, "list_issues": true, "get_issue": true}
		if write {
			want["create_issue"], want["update_issue"], want["add_comment"] = false, false, false
		} else {
			reject(t, c, "create_issue", map[string]any{"projectId": c.project, "title": "不可"}, "")
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("ツール一覧が異なります。%v", got)
		}
		projects := call[projectList](t, c, "list_projects", map[string]any{})
		if len(projects.Projects) != 1 || projects.Projects[0].ID != c.project {
			t.Fatalf("プロジェクトの一覧が異なります。%v", projects)
		}
	}
}

// TestToken は起動時の認証と、接続中にトークンを失効させた場合の拒否を確認します。
//
// # 引数
//
//   - t（*testing.T） 試験の制御
//
// # 返り値
//
//   - なし
func TestToken(t *testing.T) {
	c := connect(t, true)
	for _, token := range []string{"", "無効なトークン"} {
		t.Setenv(tokenEnv, token)
		_, err := New(c.db, config.MCP{Enabled: true})
		if err == nil || token != "" && strings.Contains(err.Error(), token) {
			t.Fatal("起動時にトークンを拒否できないか、秘密値が応答に含まれました")
		}
	}
	// プロセスの環境変数が後から変わっても、接続には起動時のトークンを使います。
	i := call[store.Issue](t, c, "create_issue", map[string]any{"projectId": c.project, "title": "変更前"})
	if _, err := c.db.SetToken(store.WithAccount(t.Context(), c.member), false); err != nil {
		t.Fatal(err)
	}
	for name, args := range map[string]map[string]any{
		"list_projects": {},
		"list_issues":   {"projectId": c.project},
		"get_issue":     {"issueId": i.ID},
		"create_issue":  {"projectId": c.project, "title": "失効後"},
		"update_issue":  {"issueId": i.ID, "version": i.Version, "title": "失効後"},
		"add_comment":   {"issueId": i.ID, "body": "失効後"},
	} {
		reject(t, c, name, args, store.ErrForbidden.Error())
	}
}

// TestProjectPermissions は権限変更と参加していない案件の制限を接続中に確認します。
//
// # 引数
//
//   - t（*testing.T） 試験の制御
//
// # 返り値
//
//   - なし
func TestProjectPermissions(t *testing.T) {
	c := connect(t, true)
	admin := store.WithAccount(t.Context(), c.admin)
	other, err := c.db.SaveProject(admin, store.Project{Name: "非参加"})
	if err != nil {
		t.Fatal(err)
	}
	projects := call[projectList](t, c, "list_projects", map[string]any{})
	if len(projects.Projects) != 1 || projects.Projects[0].ID != c.project {
		t.Fatalf("参加していない案件が含まれています。%v", projects)
	}
	forbidden := store.ErrForbidden.Error()
	reject(t, c, "list_issues", map[string]any{"projectId": other.ID}, forbidden)
	reject(t, c, "create_issue", map[string]any{"projectId": other.ID, "title": "非参加"}, forbidden)

	// ----------------------------------------

	i := call[store.Issue](t, c, "create_issue", map[string]any{"projectId": c.project, "title": "確認"})
	if err := c.db.SetMembership(admin, c.project, c.member.ID, []int64{4}, []int64{2}); err != nil {
		t.Fatal(err)
	}
	call[detail](t, c, "get_issue", map[string]any{"issueId": i.ID})
	reject(t, c, "create_issue", map[string]any{"projectId": c.project, "title": "不可"}, forbidden)
	reject(t, c, "update_issue", map[string]any{"issueId": i.ID, "version": i.Version, "status": "done"}, forbidden)
	reject(t, c, "add_comment", map[string]any{"issueId": i.ID, "body": "不可"}, forbidden)
	if err := c.db.SetMembership(admin, c.project, c.member.ID, []int64{3}, []int64{4}); err != nil {
		t.Fatal(err)
	}
	call[store.Event](t, c, "add_comment", map[string]any{"issueId": i.ID, "body": "報告"})
	reject(t, c, "add_comment", map[string]any{"issueId": i.ID, "body": "報告", "minutes": 15}, forbidden)
	if err := c.db.SetMembership(admin, c.project, c.member.ID, nil, []int64{3}); err != nil {
		t.Fatal(err)
	}
	reject(t, c, "get_issue", map[string]any{"issueId": i.ID}, forbidden)
}

// TestIssueOperations は親子関係、部分更新、版の競合、履歴の記録を検証します。
//
// # 引数
//
//   - t（*testing.T） 試験の制御
//
// # 返り値
//
//   - なし
func TestIssueOperations(t *testing.T) {
	c := connect(t, true)
	parent := call[store.Issue](t, c, "create_issue", map[string]any{"projectId": c.project, "title": "改修"})
	if parent.Kind != "task" || parent.Priority != "normal" || parent.Status != "todo" || parent.ID == 0 {
		t.Fatalf("初期値が異なります。%v", parent)
	}
	child := call[store.Issue](t, c, "create_issue", map[string]any{
		"projectId": c.project, "parentId": parent.ID, "title": "修正", "kind": "bug",
		"priority": "urgent", "assignee": "担当者", "description": "詳細", "due": "2028-02-29",
		"checks": []store.Check{{Text: "再現", Done: true}},
	})
	p := call[detail](t, c, "get_issue", map[string]any{"issueId": parent.ID})
	if len(p.Children) != 1 || p.Children[0].ID != child.ID || p.Children[0].ParentID != parent.ID {
		t.Fatalf("子チケットが異なります。%v", p.Children)
	}

	// ----------------------------------------

	reject(t, c, "update_issue", map[string]any{"issueId": child.ID, "title": "版なし"}, "")
	changed := call[store.Issue](t, c, "update_issue", map[string]any{
		"issueId": child.ID, "version": child.Version, "status": "doing",
	})
	if changed.Status != "doing" || changed.Version != child.Version+1 || changed.ParentID != parent.ID ||
		changed.Title != "修正" || changed.Description != "詳細" || changed.Kind != "bug" ||
		changed.Priority != "urgent" || changed.Assignee != "担当者" || changed.Due != "2028-02-29" ||
		len(changed.Checks) != 1 || !changed.Checks[0].Done {
		t.Fatalf("部分更新で内容が失われました。%v", changed)
	}
	reject(t, c, "update_issue", map[string]any{
		"issueId": child.ID, "version": child.Version, "status": "done",
	}, store.ErrConflict.Error())
	reject(t, c, "update_issue", map[string]any{
		"issueId": parent.ID, "version": parent.Version, "parentId": child.ID,
	}, "循環")
	cleared := call[store.Issue](t, c, "update_issue", map[string]any{
		"issueId": child.ID, "version": changed.Version, "parentId": 0, "assignee": "", "checks": []store.Check{},
	})
	if cleared.ParentID != 0 || cleared.Assignee != "" || len(cleared.Checks) != 0 || cleared.Status != "doing" {
		t.Fatalf("項目を解除できませんでした。%v", cleared)
	}

	// ----------------------------------------

	reject(t, c, "add_comment", map[string]any{"issueId": child.ID}, "コメント")
	call[store.Event](t, c, "add_comment", map[string]any{"issueId": child.ID, "body": "確認", "minutes": 30})
	call[store.Event](t, c, "add_comment", map[string]any{"issueId": child.ID, "minutes": 5})
	result := call[detail](t, c, "get_issue", map[string]any{"issueId": child.ID})
	if result.Issue.Minutes != 35 || len(result.Events) != 5 || result.Events[1].Body != "確認" {
		t.Fatalf("履歴の件数、本文または作業時間が不正です。%v", result)
	}
	for _, e := range result.Events {
		if e.Actor != "試験担当" {
			t.Fatalf("記録者名が異なります。%v", e)
		}
	}
}

// TestSearch は検索とページ分割の順、親なしの指定、入力範囲を検証します。
//
// # 引数
//
//   - t（*testing.T） 試験の制御
//
// # 返り値
//
//   - なし
func TestSearch(t *testing.T) {
	c := connect(t, true)
	parent := call[store.Issue](t, c, "create_issue", map[string]any{"projectId": c.project, "title": "親"})
	for _, title := range []string{"一", "二", "三"} {
		call[store.Issue](t, c, "create_issue", map[string]any{
			"projectId": c.project, "title": title, "parentId": parent.ID, "description": "ABC", "status": "doing",
		})
	}
	call[store.Issue](t, c, "create_issue", map[string]any{
		"projectId": c.project, "title": "ABC", "parentId": parent.ID, "status": "done",
	})
	page := call[issueList](t, c, "list_issues", map[string]any{
		"projectId": c.project, "status": "doing", "keyword": "abc", "parentId": parent.ID, "offset": 1, "limit": 1,
	})
	if page.Total != 3 || page.Offset != 1 || len(page.Issues) != 1 || page.Issues[0].Title != "二" {
		t.Fatalf("検索結果が不正です。%v", page)
	}
	roots := call[issueList](t, c, "list_issues", map[string]any{"projectId": c.project, "parentId": 0})
	if roots.Total != 1 || roots.Issues[0].ID != parent.ID {
		t.Fatalf("親なしの条件が不正です。%v", roots)
	}
	reject(t, c, "list_issues", map[string]any{"projectId": c.project, "limit": 101}, "limit")
	reject(t, c, "list_issues", map[string]any{"projectId": c.project, "offset": -1}, "offset")
	reject(t, c, "list_issues", map[string]any{"projectId": c.project, "status": "不正"}, "状態")
}
