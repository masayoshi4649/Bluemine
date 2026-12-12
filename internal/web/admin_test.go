package web

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/masayoshi4649/Bluemine/internal/config"
	"github.com/masayoshi4649/Bluemine/internal/store"
)

// registerMember は管理者が登録した一般ユーザーとして別のセッションを開始します。
//
// # 引数
//   - admin（*testClient） 初期設定済みの管理者クライアント
//
// # 返り値
//   - *testClient 一般ユーザーとして認証済みのクライアント
//   - store.Account 登録した一般ユーザー
func registerMember(admin *testClient) (*testClient, store.Account) {
	admin.t.Helper()
	var user store.Account
	result := admin.api("POST", "/api/users",
		`{"login":"member","name":"青木","password":"member-initial","active":true}`, 200, &user)
	if user.ID == 0 || user.Admin || user.CanCreate || !user.Active || strings.Contains(result.Body.String(), "password") {
		admin.t.Fatal("一般ユーザーの登録結果が不正です")
	}
	member := &testClient{t: admin.t, handler: admin.handler}
	login := member.api("POST", "/api/login", `{"login":"member","password":"member-initial"}`, 204, nil)
	member.cookie = login.Result().Cookies()[0]
	return member, user
}

// visibleProjects はログイン中のユーザーが画面で選べるプロジェクトを取得します。
//
// # 引数
//   - c（*testClient） 認証済みのクライアント
//
// # 返り値
//   - []store.Project 参加可能なプロジェクト。対象がなければ空の一覧
func visibleProjects(c *testClient) []store.Project {
	c.t.Helper()
	var workspace struct{ Projects []store.Project }
	c.api("GET", "/api/workspace", "", 200, &workspace)
	return workspace.Projects
}

// ----------------------------------------

// TestProjectMembershipAPI は別の案件の管理者でも未参加のチケット、履歴、画像を扱えないことを確認します。
//
// # 引数
//   - t（*testing.T） テストの実行と結果の記録
//
// # 返り値
//   - なし
func TestProjectMembershipAPI(t *testing.T) {
	admin := newTestClient(t, config.Config{})
	member, user := registerMember(admin)
	var shared, private store.Project
	admin.api("POST", "/api/projects", `{"name":"共同作業"}`, 200, &shared)
	admin.api("POST", "/api/projects", `{"name":"参加者限定"}`, 200, &private)
	if len(visibleProjects(member)) != 0 {
		t.Fatal("未参加の案件が一覧に表示されました")
	}
	member.api("POST", "/api/projects", `{"name":"追加申請"}`, 403, nil)
	project := fmt.Sprintf("/api/projects/%d", shared.ID)
	direct := fmt.Sprintf("%s/members/%d", project, user.ID)
	admin.api("PUT", direct, `{"roleIds":[1]}`, 400, nil)
	admin.api("PUT", direct, `{"roleIds":[1],"previousRoleIds":null}`, 400, nil)
	admin.api("PUT", direct, `{"roleIds":[1],"previousRoleIds":[]}`, 204, nil)
	if list := visibleProjects(member); len(list) != 1 || list[0].ID != shared.ID {
		t.Fatal("参加した案件だけが表示される必要があります")
	}
	member.api("GET", project+"/members", "", 200, nil)
	member.api("PUT", direct, `{"roleIds":[],"previousRoleIds":[1]}`, 403, nil)
	for _, path := range []string{"/api/users", "/api/groups", "/api/roles"} {
		member.api("GET", path, "", 403, nil)
		member.api("POST", path, "{}", 403, nil)
	}

	// ----------------------------------------

	restricted := fmt.Sprintf("/api/projects/%d", private.ID)
	const draft = `{"title":"確認依頼","kind":"task","status":"todo","priority":"normal"}`
	var issue store.Issue
	admin.api("POST", restricted+"/issues", draft, 200, &issue)
	item := fmt.Sprintf("/api/issues/%d", issue.ID)
	var pixels bytes.Buffer
	if err := png.Encode(&pixels, image.NewGray(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	upload := admin.send(imageRequest(t, item+"/images", pixels.Bytes(), map[string]string{"body": "限定資料"}), 200)
	var event store.Event
	if err := json.Unmarshal(upload.Body.Bytes(), &event); err != nil {
		t.Fatal(err)
	}
	file := fmt.Sprintf("%s/images/%d", item, event.ID)
	for _, path := range []string{restricted + "/members", restricted + "/issues", item + "/events", file} {
		member.api("GET", path, "", 403, nil)
	}
	member.api("POST", restricted+"/issues", draft, 403, nil)
	member.api("PUT", item, fmt.Sprintf(`{"projectId":%d,"version":%d,"title":"変更","kind":"task",
		"status":"doing","priority":"normal"}`, shared.ID, issue.Version), 403, nil)

	// ----------------------------------------

	access := fmt.Sprintf("%s/members/%d", restricted, user.ID)
	admin.api("PUT", access, `{"roleIds":[4],"previousRoleIds":[]}`, 204, nil)
	admin.api("PUT", access, `{"roleIds":null,"previousRoleIds":[4]}`, 400, nil)
	admin.api("PUT", access, `{"roleIds":[1],"previousRoleIds":[]}`, 409, nil)
	admin.api("PUT", access, `{"roleIds":[],"previousRoleIds":[3]}`, 409, nil)
	var events []store.Event
	member.api("GET", item+"/events", "", 200, &events)
	if len(events) != 2 || events[0].Body != "限定資料" {
		t.Fatal("閲覧権限の付与後に履歴を確認できません")
	}
	req := httptest.NewRequest("GET", "https://localhost"+file, nil)
	req.Header.Set("X-Bluemine", "1")
	if got := member.send(req, 200); !bytes.Equal(got.Body.Bytes(), pixels.Bytes()) {
		t.Fatal("閲覧権限の付与後に添付画像を取得できません")
	}
	member.api("GET", restricted+"/members", "", 403, nil)
	member.api("POST", item+"/events", `{"body":"確認済み"}`, 403, nil)
	member.api("POST", item+"/events", `{"minutes":15}`, 403, nil)
	member.send(imageRequest(t, item+"/images", pixels.Bytes(), nil), 403)
	admin.api("PUT", access, `{"roleIds":[],"previousRoleIds":[4]}`, 204, nil)
	// 参加解除より前の画面から保存しても閲覧権限が復活しないことを確認します。
	admin.api("PUT", access, `{"roleIds":[2],"previousRoleIds":[4]}`, 409, nil)
	member.api("GET", item+"/events", "", 403, nil)
	member.api("GET", file, "", 403, nil)
}

// ----------------------------------------

// TestGroupAssignmentAPI はグループ経由の権限と、案件・ロール・グループごとの担当可否を検証します。
//
// # 引数
//   - t（*testing.T） テストの実行と結果の記録
//
// # 返り値
//   - なし
func TestGroupAssignmentAPI(t *testing.T) {
	admin := newTestClient(t, config.Config{})
	member, user := registerMember(admin)
	var p store.Project
	var group store.Group
	var role store.Role
	admin.api("POST", "/api/projects", `{"name":"開発","groupAssignment":false}`, 200, &p)
	admin.api("POST", "/api/groups", fmt.Sprintf(`{"name":"制作班","assignable":true,"userIds":[%d]}`, user.ID), 200, &group)
	admin.api("POST", "/api/roles", `{"name":"起票係","permissions":["view","create"],"assignable":true}`, 200, &role)
	path := fmt.Sprintf("/api/projects/%d", p.ID)
	groupPath := fmt.Sprintf("%s/groups/%d", path, group.ID)
	admin.api("PUT", groupPath, fmt.Sprintf(`{"roleIds":[%d],"previousRoleIds":[]}`, role.ID), 204, nil)
	member.api("GET", path+"/issues", "", 200, nil)
	issues := path + "/issues"
	draft := fmt.Sprintf(`{"title":"共同作業","kind":"task","status":"todo","priority":"normal","assigneeGroupId":%d}`, group.ID)
	member.api("POST", issues, draft, 400, nil)
	admin.api("PUT", path, fmt.Sprintf(`{"name":"開発","version":%d,"groupAssignment":true}`, p.Version), 200, &p)
	list := visibleProjects(member)
	if len(list) != 1 || !list[0].GroupAssignmentEnabled || len(list[0].AssignableGroups) != 1 ||
		list[0].AssignableGroups[0].ID != group.ID || !slices.Contains(list[0].MyGroupIDs, group.ID) ||
		!slices.Contains(list[0].Members, user.Name) {
		t.Fatalf("グループによる担当者候補が反映されません。%+v", list)
	}
	var issue store.Issue
	member.api("POST", issues, draft, 200, &issue)
	if issue.AssigneeGroupName != group.Name || issue.AssigneeGroupID != group.ID || issue.Assignee != "" {
		t.Fatalf("グループ担当が正しく登録されません。%+v", issue)
	}

	// ----------------------------------------

	events := fmt.Sprintf("/api/issues/%d/events", issue.ID)
	member.api("POST", events, `{"body":"作業開始"}`, 403, nil)
	direct := fmt.Sprintf("%s/members/%d", path, user.ID)
	var reviewer store.Role
	admin.api("POST", "/api/roles", `{"name":"確認係","permissions":["view","comment"]}`, 200, &reviewer)
	admin.api("PUT", direct, fmt.Sprintf(`{"roleIds":[%d,4],"previousRoleIds":[]}`, reviewer.ID), 204, nil)
	// グループに由来する起票と、個人に直接許可されたコメントを同時に利用できます。
	member.api("POST", issues, draft, 200, nil)
	member.api("POST", events, `{"body":"作業開始"}`, 200, nil)
	member.api("POST", events, `{"body":"作業完了","minutes":30}`, 403, nil)
	// 番号が昇順でなくても、直接付与した二つのロールだけを照合します。
	admin.api("PUT", direct, fmt.Sprintf(`{"roleIds":[],"previousRoleIds":[%d,4]}`, reviewer.ID), 204, nil)
	member.api("POST", events, `{"body":"作業完了"}`, 403, nil)

	// ----------------------------------------

	rolePath := fmt.Sprintf("/api/roles/%d", role.ID)
	admin.api("PUT", rolePath, fmt.Sprintf(`{"name":"起票係","version":%d,"permissions":["view","create"],"assignable":false}`, role.Version), 200, &role)
	member.api("POST", issues, draft, 400, nil)
	list = visibleProjects(member)
	if len(list) != 1 || len(list[0].AssignableGroups) != 0 || slices.Contains(list[0].Members, user.Name) {
		t.Fatal("担当不可のロールだけを持つグループや個人が候補に残っています")
	}
	admin.api("PUT", rolePath, fmt.Sprintf(`{"name":"起票係","version":%d,"permissions":["view","create"],"assignable":true}`, role.Version), 200, &role)
	admin.api("PUT", fmt.Sprintf("/api/groups/%d", group.ID), fmt.Sprintf(
		`{"name":"制作班","version":%d,"userIds":[%d],"assignable":false}`, group.Version, user.ID), 200, &group)
	member.api("POST", issues, draft, 400, nil)
	list = visibleProjects(member)
	if len(list) != 1 || len(list[0].AssignableGroups) != 0 || !slices.Contains(list[0].Members, user.Name) {
		t.Fatal("グループの担当可否が個人の担当可否に影響しました")
	}
	member.api("GET", events, "", 200, nil)
	admin.api("PUT", groupPath, fmt.Sprintf(`{"roleIds":[],"previousRoleIds":[%d]}`, role.ID), 204, nil)
	admin.api("PUT", groupPath, fmt.Sprintf(`{"roleIds":[2],"previousRoleIds":[%d]}`, role.ID), 409, nil)
	member.api("GET", events, "", 403, nil)
}

// ----------------------------------------

// TestAccountChangesAPI はパスワード変更と停止を既存セッションと再ログインの両方で確認します。
//
// # 引数
//   - t（*testing.T） テストの実行と結果の記録
//
// # 返り値
//   - なし
func TestAccountChangesAPI(t *testing.T) {
	admin := newTestClient(t, config.Config{})
	member, user := registerMember(admin)
	const initial = `{"login":"member","password":"member-initial"}`
	const changed = `{"login":"member","password":"member-changed"}`
	other := &testClient{t: t, handler: admin.handler}
	other.cookie = other.api("POST", "/api/login", initial, 204, nil).Result().Cookies()[0]
	member.api("POST", "/api/me/password", `{"password":"誤り","newPassword":"member-changed"}`, 400, nil)
	result := member.api("POST", "/api/me/password", `{"password":"member-initial","newPassword":"member-changed"}`, 204, nil)
	other.api("GET", "/api/workspace", "", 401, nil)
	member.api("GET", "/api/workspace", "", 401, nil)
	member.cookie = result.Result().Cookies()[0]
	var workspace struct{ User store.Account }
	member.api("GET", "/api/workspace", "", 200, &workspace)
	other.api("POST", "/api/login", initial, 401, nil)
	other.cookie = other.api("POST", "/api/login", changed, 204, nil).Result().Cookies()[0]

	// ----------------------------------------

	path := fmt.Sprintf("/api/users/%d", user.ID)
	admin.api("PUT", path, fmt.Sprintf(`{"login":"member","name":"青木","active":false,"version":%d}`, workspace.User.Version), 200, &user)
	member.api("GET", "/api/workspace", "", 401, nil)
	other.api("GET", "/api/workspace", "", 401, nil)
	other.api("POST", "/api/login", changed, 401, nil)
	admin.api("PUT", path, fmt.Sprintf(`{"login":"member","name":"青木","active":true,"version":%d,"password":"member-reset"}`, user.Version), 200, &user)
	other.api("POST", "/api/login", changed, 401, nil)
	other.api("POST", "/api/login", `{"login":"member","password":"member-reset"}`, 204, nil)
}
