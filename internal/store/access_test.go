package store

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

// accessUsers は権限の異なる利用者を登録し、各利用者の認証済みコンテキストを用意します。
//
// # 引数
//
//   - t（*testing.T） テストの実行管理
//   - s（*Store） テスト用の保存先
//
// # 返り値
//
//   - map[string]context.Context 表示名ごとの操作用コンテキスト
func accessUsers(t *testing.T, s *Store) map[string]context.Context {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte("試験用の秘密"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	users := []Account{
		{Login: "admin", Name: "管理者", Admin: true, Active: true},
		{Login: "owner", Name: "作成者", CanCreate: true, Active: true},
		{Login: "member", Name: "担当者", Active: true},
		{Login: "other", Name: "部外者", Active: true},
	}
	for n := range users {
		users[n].PasswordHash = string(hash)
	}
	if err := s.Bootstrap(t.Context(), users); err != nil {
		t.Fatal(err)
	}
	contexts := make(map[string]context.Context)
	for _, user := range users {
		account, err := s.AccountByLogin(t.Context(), user.Login)
		if err != nil {
			t.Fatal(err)
		}
		contexts[user.Name] = WithAccount(t.Context(), account)
	}
	return contexts
}

// ----------------------------------------

// TestPrivateProjects は作成権限、作成時の自動参加、別の案件へのアクセス拒否を検証します。
//
// # 引数
//
//   - t（*testing.T） テストの実行管理
//
// # 返り値
//
//   - なし
func TestPrivateProjects(t *testing.T) {
	s := openTestStore(t, ":memory:")
	defer s.Close()
	users := accessUsers(t, s)
	admin, owner, outsider := users["管理者"], users["作成者"], users["部外者"]
	creator, _ := Current(owner)
	if _, err := s.SaveProject(outsider, Project{Name: "作成禁止"}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("作成権限 %v", err)
	}
	p, err := s.SaveProject(owner, Project{Name: "非公開", Members: []string{"部外者"}})
	if err != nil || !reflect.DeepEqual(p.Members, []string{creator.Name}) || !slices.Equal(p.Permissions, allPermissions) {
		t.Fatalf("作成者の権限 %+v %v", p, err)
	}
	if list, err := s.Memberships(owner, p.ID); err != nil || !reflect.DeepEqual(list, []Membership{{creator.ID, []int64{1}}}) {
		t.Fatalf("自動参加 %+v %v", list, err)
	}
	if list, err := s.Projects(outsider); err != nil || len(list) != 0 {
		t.Fatalf("未参加の一覧 %+v %v", list, err)
	}
	if _, err := s.SaveProject(outsider, p); !errors.Is(err, ErrForbidden) {
		t.Fatalf("プロジェクトの更新 %v", err)
	}
	if list, err := s.Projects(admin); err != nil || len(list) != 1 {
		t.Fatalf("管理者の一覧 %+v %v", list, err)
	}
	i, err := s.SaveIssue(owner, Issue{ProjectID: p.ID, Title: "開発", Kind: "task", Status: "todo", Priority: "normal"}, "別の記録者")
	if err != nil {
		t.Fatal(err)
	}
	image, err := s.AddImage(owner, i.ID, "別の記録者", "進捗", "image/png", 30, []byte{1})
	if err != nil || image.Actor != creator.Name {
		t.Fatalf("履歴の記録者 %+v %v", image, err)
	}

	// ----------------------------------------

	if _, err := s.Issues(outsider, p.ID); !errors.Is(err, ErrForbidden) {
		t.Fatalf("一覧 %v", err)
	}
	if _, err := s.Issue(outsider, i.ID); !errors.Is(err, ErrForbidden) {
		t.Fatalf("１件の参照 %v", err)
	}
	if _, err := s.Events(outsider, i.ID); !errors.Is(err, ErrForbidden) {
		t.Fatalf("履歴参照 %v", err)
	}
	if _, _, err := s.Image(outsider, i.ID, image.ID); !errors.Is(err, ErrForbidden) {
		t.Fatalf("画像の参照 %v", err)
	}
	if _, err := s.AddEvent(outsider, i.ID, "作成者", "追記", 0); !errors.Is(err, ErrForbidden) {
		t.Fatalf("履歴追記 %v", err)
	}
	if _, err := s.AddImage(outsider, i.ID, "作成者", "", "image/jpeg", 0, []byte{1}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("画像の追加 %v", err)
	}
	other, err := s.SaveProject(admin, Project{Name: "別件"})
	if err != nil {
		t.Fatal(err)
	}
	account, _ := Current(outsider)
	if err := s.SetMembership(admin, other.ID, account.ID, []int64{1}, []int64{}); err != nil {
		t.Fatal(err)
	}
	i.ProjectID = other.ID
	if _, err := s.SaveIssue(outsider, i, "作成者"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("所属番号を変えての更新 %v", err)
	}
	if rows, err := s.Events(admin, i.ID); err != nil || len(rows) != 2 || rows[1].Actor != creator.Name {
		t.Fatalf("拒否後の履歴 %+v %v", rows, err)
	}
}

// ----------------------------------------

// TestRoleChanges はロールの検証、版の競合、複数ロールの合算と変更の即時反映を検証します。
//
// # 引数
//
//   - t（*testing.T） テストの実行管理
//
// # 返り値
//
//   - なし
func TestRoleChanges(t *testing.T) {
	s := openTestStore(t, ":memory:")
	defer s.Close()
	users := accessUsers(t, s)
	admin, owner, staff := users["管理者"], users["作成者"], users["担当者"]
	member, _ := Current(staff)
	roles, err := s.Roles(staff)
	if err != nil || len(roles) != 4 {
		t.Fatalf("初期ロール %+v %v", roles, err)
	}
	if _, err := s.SaveRole(admin, roles[0]); !errors.Is(err, ErrForbidden) {
		t.Fatalf("固定ロールの変更 %v", err)
	}
	if _, err := s.SaveRole(owner, roles[1]); !errors.Is(err, ErrForbidden) {
		t.Fatalf("一般利用者による変更 %v", err)
	}
	for _, set := range [][]string{{"time"}, {"view", "view"}, {"view", "admin"}} {
		if _, err := s.SaveRole(admin, Role{Name: "権限試験", Permissions: set}); !errors.Is(err, ErrInvalid) {
			t.Fatalf("不正な権限 %v %v", set, err)
		}
	}
	custom, err := s.SaveRole(admin, Role{Name: "時間記録", Permissions: []string{"view", "time"}})
	if err != nil || custom.Version != 1 {
		t.Fatalf("ロールの追加 %+v %v", custom, err)
	}

	// ----------------------------------------

	p, err := s.SaveProject(owner, Project{Name: "計画"})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetMembership(owner, p.ID, member.ID, []int64{custom.ID}, []int64{}); err != nil {
		t.Fatal(err)
	}
	i, err := s.SaveIssue(owner, Issue{ProjectID: p.ID, Title: "確認", Kind: "task", Priority: "low", Status: "todo"}, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddEvent(staff, i.ID, "", "", 10); err != nil {
		t.Fatalf("時間のみの記録 %v", err)
	}
	if _, err := s.AddEvent(staff, i.ID, "", "本文", 10); !errors.Is(err, ErrForbidden) {
		t.Fatalf("本文付きの記録 %v", err)
	}
	if _, err := s.AddImage(staff, i.ID, "", "", "image/jpeg", 10, []byte{1}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("添付付きの記録 %v", err)
	}
	if _, err := s.Memberships(staff, p.ID); !errors.Is(err, ErrForbidden) {
		t.Fatalf("参加者管理権限 %v", err)
	}
	if err := s.SetMembership(owner, p.ID, member.ID, []int64{3, custom.ID}, []int64{custom.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddImage(staff, i.ID, "", "合算確認", "image/jpeg", 15, []byte{1}); err != nil {
		t.Fatalf("複数権限の合算 %v", err)
	}
	if _, err := s.SaveIssue(staff, i, ""); !errors.Is(err, ErrForbidden) {
		t.Fatalf("編集権限 %v", err)
	}
	custom.Permissions = []string{"view", "edit"}
	if saved, err := s.SaveRole(admin, custom); err != nil || saved.Version != 2 {
		t.Fatalf("ロールの変更 %+v %v", saved, err)
	}
	if _, err := s.SaveRole(admin, custom); !errors.Is(err, ErrConflict) {
		t.Fatalf("古い版での上書き %v", err)
	}
	if _, err := s.AddEvent(staff, i.ID, "", "", 10); !errors.Is(err, ErrForbidden) {
		t.Fatalf("変更後の権限 %v", err)
	}
	i.Status = "done"
	if saved, err := s.SaveIssue(staff, i, ""); err != nil || saved.Minutes != 25 {
		t.Fatalf("変更後の編集 %+v %v", saved, err)
	}
}

// ----------------------------------------

// TestGroupAccess はグループと個人の参加、担当者候補、利用者停止が反映されることを検証します。
//
// # 引数
//
//   - t（*testing.T） テストの実行管理
//
// # 返り値
//
//   - なし
func TestGroupAccess(t *testing.T) {
	s := openTestStore(t, ":memory:")
	defer s.Close()
	users := accessUsers(t, s)
	admin, owner, staff := users["管理者"], users["作成者"], users["担当者"]
	member, _ := Current(staff)
	group, err := s.SaveGroup(admin, Group{Name: "開発", UserIDs: []int64{member.ID}})
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.SaveProject(owner, Project{Name: "案件"})
	if err != nil {
		t.Fatal(err)
	}
	if options, err := s.MemberOptions(owner, p.ID); err != nil || !options.ManageGroups {
		t.Fatalf("作成者のグループ管理権限 %v %v", options, err)
	}
	if err := s.SetGroupMembership(owner, p.ID, group.ID, []int64{2, 4}, []int64{}); err != nil {
		t.Fatal(err)
	}
	if list, err := s.GroupMemberships(owner, p.ID); err != nil || !reflect.DeepEqual(list, []Membership{{group.ID, []int64{2, 4}}}) {
		t.Fatalf("グループの役割 %+v %v", list, err)
	}
	if list, err := s.Memberships(owner, p.ID); err != nil || len(list) != 1 {
		t.Fatalf("個人への直接付与 %+v %v", list, err)
	}
	list, err := s.Projects(staff)
	if err != nil || len(list) != 1 || !slices.Contains(list[0].Permissions, "edit") || !slices.Contains(list[0].Members, member.Name) {
		t.Fatalf("グループ参加 %+v %v", list, err)
	}
	i, err := s.SaveIssue(staff, Issue{ProjectID: p.ID, Title: "確認", Kind: "task", Priority: "low", Status: "todo", Assignee: member.Name}, "")
	if err != nil {
		t.Fatal(err)
	}
	i.Assignee = "部外者"
	if _, err := s.SaveIssue(staff, i, ""); !errors.Is(err, ErrInvalid) {
		t.Fatalf("未参加者への割当 %v", err)
	}

	// ----------------------------------------

	if err := s.SetMembership(owner, p.ID, member.ID, []int64{4}, []int64{}); err != nil {
		t.Fatal(err)
	}
	if list, err := s.Projects(staff); err != nil || len(list) != 1 || len(list[0].Members) != 2 || len(list[0].Permissions) != 6 {
		t.Fatalf("重複の除外 %+v %v", list, err)
	}
	group.UserIDs = nil
	if _, err := s.SaveGroup(admin, group); err != nil {
		t.Fatal(err)
	}
	if list, err := s.Projects(staff); err != nil || len(list) != 1 || !slices.Equal(list[0].Permissions, []string{"view"}) {
		t.Fatalf("グループ退会後の直接権限 %+v %v", list, err)
	}
	member.Active = false
	if _, err := s.SaveAccount(admin, member); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Issue(staff, i.ID); !errors.Is(err, ErrForbidden) {
		t.Fatalf("利用停止後の参照 %v", err)
	}
	if list, err := s.Projects(owner); err != nil || len(list) != 1 || slices.Contains(list[0].Members, member.Name) {
		t.Fatalf("利用停止後の候補 %+v %v", list, err)
	}
	i.Assignee, i.Status = member.Name, "review"
	if _, err := s.SaveIssue(owner, i, ""); err != nil {
		t.Fatalf("旧担当者を保持した更新 %v", err)
	}
	i.ID = 0
	if _, err := s.SaveIssue(owner, i, ""); !errors.Is(err, ErrInvalid) {
		t.Fatalf("無効な利用者への新規割当 %v", err)
	}
}

// ----------------------------------------

// TestMembershipLimits は参加者管理を利用した自己昇格と上位権限の操作を拒否します。
//
// # 引数
//
//   - t（*testing.T） テストの実行管理
//
// # 返り値
//
//   - なし
func TestMembershipLimits(t *testing.T) {
	s := openTestStore(t, ":memory:")
	defer s.Close()
	users := accessUsers(t, s)
	admin, owner, staff := users["管理者"], users["作成者"], users["担当者"]
	creator, _ := Current(owner)
	member, _ := Current(staff)
	target, _ := Current(users["部外者"])
	p, err := s.SaveProject(owner, Project{Name: "参加者管理"})
	if err != nil {
		t.Fatal(err)
	}
	role, err := s.SaveRole(admin, Role{Name: "閲覧者の招待", Permissions: []string{"view", "members"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetMembership(owner, p.ID, member.ID, []int64{role.ID}, []int64{}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetMembership(staff, p.ID, member.ID, []int64{1}, []int64{role.ID}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("自己昇格 %v", err)
	}
	if err := s.SetMembership(staff, p.ID, creator.ID, nil, []int64{1}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("管理者の除外 %v", err)
	}
	if err := s.SetMembership(staff, p.ID, target.ID, []int64{2}, []int64{}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("保有しない権限の付与 %v", err)
	}
	if err := s.SetGroupMembership(staff, p.ID, 1, []int64{1}, []int64{}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("グループを利用した昇格 %v", err)
	}
	if err := s.SetMembership(staff, p.ID, target.ID, []int64{4}, []int64{}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetMembership(owner, p.ID, target.ID, []int64{3, 999}, []int64{4}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("不正な役割 %v", err)
	}
	if list, err := s.Projects(users["部外者"]); err != nil || len(list) != 1 || !slices.Equal(list[0].Permissions, []string{"view"}) {
		t.Fatalf("変更失敗後の権限 %+v %v", list, err)
	}
	if err := s.SetMembership(staff, p.ID, target.ID, nil, []int64{4}); err != nil {
		t.Fatal(err)
	}
	if list, err := s.Projects(users["部外者"]); err != nil || len(list) != 0 {
		t.Fatalf("除外後の権限 %+v %v", list, err)
	}
}

// ----------------------------------------

// TestAccessMigration は第３版の既存案件を管理者のみ閲覧できる状態へ移行することを検証します。
//
// # 引数
//
//   - t（*testing.T） テストの実行管理
//
// # 返り値
//
//   - なし
func TestAccessMigration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "第３版.db")
	old, i := legacyStore(t, path, schemaV1+schemaV2+schemaV3)
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}
	s := openTestStore(t, path)
	defer s.Close()
	users := accessUsers(t, s)
	if _, err := s.Projects(t.Context()); !errors.Is(err, ErrForbidden) {
		t.Fatalf("利用者登録後の無認証の参照 %v", err)
	}
	if _, err := s.AddEvent(t.Context(), i.ID, "管理者", "無認証の操作", 0); !errors.Is(err, ErrForbidden) {
		t.Fatalf("利用者登録後の無認証の追記 %v", err)
	}
	if _, err := s.SaveProject(t.Context(), Project{Name: "無認証の新規登録"}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("利用者登録後の無認証の作成 %v", err)
	}
	if _, err := s.Issue(users["作成者"], i.ID); !errors.Is(err, ErrForbidden) {
		t.Fatalf("未参加の利用者に移行済み案件を開示しました %v", err)
	}
	if got, err := s.Issue(users["管理者"], i.ID); err != nil || got.Title != "動作確認" {
		t.Fatalf("管理者の移行後の参照 %+v %v", got, err)
	}
}

// ----------------------------------------

// TestGroupAssignment は設定の優先順位、参加中の候補、担当変更と既存の担当の維持を検証します。
//
// # 引数
//
//   - t（*testing.T） テストの実行管理
//
// # 返り値
//
//   - なし
func TestGroupAssignment(t *testing.T) {
	s := openTestStore(t, ":memory:")
	defer s.Close()
	users := accessUsers(t, s)
	admin, owner, staff := users["管理者"], users["作成者"], users["担当者"]
	member, _ := Current(staff)
	group, err := s.SaveGroup(admin, Group{Name: "開発", UserIDs: []int64{member.ID}, Assignable: true})
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.SaveProject(owner, Project{Name: "日程"})
	if err != nil || p.GroupAssignment != nil || p.GroupAssignmentEnabled {
		t.Fatalf("初期設定 %+v %v", p, err)
	}
	if err := s.SetGroupMembership(owner, p.ID, group.ID, []int64{2, 3}, []int64{}); err != nil {
		t.Fatal(err)
	}
	list, err := s.Projects(staff)
	if err != nil || len(list) != 1 || len(list[0].AssignableGroups) != 0 || !slices.Equal(list[0].MyGroupIDs, []int64{group.ID}) {
		t.Fatalf("無効時のグループ候補と所属 %+v %v", list, err)
	}
	draft := Issue{ProjectID: p.ID, Title: "日程確認", Kind: "task", Priority: "low", Status: "todo", AssigneeGroupID: group.ID, AssigneeGroupName: "偽名"}
	if _, err := s.SaveIssue(owner, draft, ""); !errors.Is(err, ErrInvalid) {
		t.Fatalf("無効時のグループ指定 %v", err)
	}
	s.SetGroupAssignmentDefault(true)
	list, err = s.Projects(staff)
	options := []GroupOption{{ID: group.ID, Name: group.Name}}
	if err != nil || len(list) != 1 || !list[0].GroupAssignmentEnabled || !slices.Equal(list[0].AssignableGroups, options) {
		t.Fatalf("既定値による候補の重複除外 %+v %v", list, err)
	}
	issue, err := s.SaveIssue(staff, draft, "")
	if err != nil || issue.Assignee != "" || issue.AssigneeGroupName != group.Name || issue.AssigneeGroupID != group.ID {
		t.Fatalf("作成時の担当 %+v %v", issue, err)
	}
	conflicting := issue
	conflicting.Assignee = member.Name
	if _, err := s.SaveIssue(staff, conflicting, ""); !errors.Is(err, ErrInvalid) {
		t.Fatalf("二重指定 %v", err)
	}

	// ----------------------------------------

	group.Name = "新開発"
	group, err = s.SaveGroup(admin, group)
	if err != nil {
		t.Fatal(err)
	}
	if result, err := s.Issue(owner, issue.ID); err != nil || result.AssigneeGroupName != group.Name {
		t.Fatalf("グループの改名 %+v %v", result, err)
	}
	off := false
	p.GroupAssignment = &off
	p, err = s.SaveProject(owner, p)
	if err != nil || p.GroupAssignment == nil || p.GroupAssignmentEnabled || len(p.AssignableGroups) != 0 {
		t.Fatalf("個別設定で無効 %+v %v", p, err)
	}
	if _, err := s.SaveIssue(owner, draft, ""); !errors.Is(err, ErrInvalid) {
		t.Fatalf("個別設定の無効時に新規割当 %v", err)
	}
	if err := s.SetGroupMembership(owner, p.ID, group.ID, nil, []int64{2, 3}); err != nil {
		t.Fatal(err)
	}
	issue.Status = "doing"
	issue, err = s.SaveIssue(owner, issue, "")
	if err != nil || issue.AssigneeGroupName != group.Name || issue.AssigneeGroupID != group.ID {
		t.Fatalf("無効化・脱退後の編集 %+v %v", issue, err)
	}
	issue.AssigneeGroupID, issue.Assignee = 0, "作成者"
	issue, err = s.SaveIssue(owner, issue, "")
	if err != nil || issue.AssigneeGroupName != "" || issue.Assignee != "作成者" {
		t.Fatalf("個人への変更 %+v %v", issue, err)
	}
	history, err := s.Events(owner, issue.ID)
	if err != nil || len(history) != 3 || !strings.Contains(history[0].Body, "新開発") || !strings.Contains(history[0].Body, "作成者") {
		t.Fatalf("担当変更の履歴 %+v %v", history, err)
	}

	// ----------------------------------------

	s.SetGroupAssignmentDefault(false)
	on := true
	p.GroupAssignment = &on
	p, err = s.SaveProject(owner, p)
	if err != nil || !p.GroupAssignmentEnabled || len(p.AssignableGroups) != 0 {
		t.Fatalf("個別設定で有効、参加なし %+v %v", p, err)
	}
	if _, err := s.SaveIssue(owner, draft, ""); !errors.Is(err, ErrInvalid) {
		t.Fatalf("未参加のグループへの割当 %v", err)
	}
	if err := s.SetGroupMembership(owner, p.ID, group.ID, []int64{4}, []int64{}); err != nil {
		t.Fatal(err)
	}
	list, err = s.Projects(staff)
	if err != nil || len(list) != 1 || len(list[0].AssignableGroups) != 0 || slices.Contains(list[0].Members, member.Name) {
		t.Fatalf("閲覧者の候補除外 %+v %v", list, err)
	}
	if _, err := s.SaveIssue(owner, draft, ""); !errors.Is(err, ErrInvalid) {
		t.Fatalf("閲覧者ロールだけのグループへの割当 %v", err)
	}
	individual := draft
	individual.AssigneeGroupID, individual.Assignee = 0, member.Name
	if _, err := s.SaveIssue(owner, individual, ""); !errors.Is(err, ErrInvalid) {
		t.Fatalf("閲覧者ロールだけの個人への割当 %v", err)
	}

	// ----------------------------------------

	roles, err := s.Roles(admin)
	if err != nil || len(roles) < 4 || roles[3].Assignable {
		t.Fatalf("閲覧者の初期設定 %+v %v", roles, err)
	}
	roles[3].Assignable = true
	if _, err := s.SaveRole(admin, roles[3]); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveIssue(owner, draft, ""); err != nil {
		t.Fatalf("ロールを割当可能に変更後の指定 %v", err)
	}
	group.Assignable = false
	if _, err := s.SaveGroup(admin, group); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveIssue(owner, draft, ""); !errors.Is(err, ErrInvalid) {
		t.Fatalf("割当不可のグループへの指定 %v", err)
	}
	if _, err := s.SaveIssue(owner, individual, ""); err != nil {
		t.Fatalf("グループ指定の無効化後も個人は割当可 %v", err)
	}
	p.GroupAssignment = nil
	p, err = s.SaveProject(owner, p)
	if err != nil || p.GroupAssignment != nil || p.GroupAssignmentEnabled {
		t.Fatalf("既定値の復帰 %+v %v", p, err)
	}
}

// ----------------------------------------

// TestAssignmentMigration は第５版の利用者、グループ、参加情報、個人担当を維持して移行できることを検証します。
//
// # 引数
//
//   - t（*testing.T） テストの実行管理
//
// # 返り値
//
//   - なし
func TestAssignmentMigration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "第５版.db")
	old, initial := legacyStore(t, path, schemaV1+schemaV2+schemaV3+schemaV4+schemaV5)
	defer old.Close()
	users := accessUsers(t, old)
	account, _ := Current(users["担当者"])
	if _, err := old.db.Exec(`
		INSERT INTO user_groups(id, name) VALUES (1, '開発部');
		INSERT INTO group_users(group_id, user_id) VALUES (1, ?);
		INSERT INTO group_memberships(project_id, group_id, role_id) VALUES (1, 1, 2);
		UPDATE issues SET assignee = '担当者' WHERE id = 1;`, account.ID); err != nil {
		t.Fatal(err)
	}
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}

	// ----------------------------------------

	s := openTestStore(t, path)
	defer s.Close()
	s.SetGroupAssignmentDefault(true)
	list, err := s.Projects(users["担当者"])
	if err != nil || len(list) != 1 || list[0].GroupAssignment != nil || !list[0].GroupAssignmentEnabled ||
		!slices.Equal(list[0].AssignableGroups, []GroupOption{{ID: 1, Name: "開発部"}}) {
		t.Fatalf("移行後のグループ %+v %v", list, err)
	}
	i, err := s.Issue(users["担当者"], initial.ID)
	if err != nil || i.Assignee != account.Name || i.AssigneeUserID != account.ID || i.AssigneeGroupID != 0 {
		t.Fatalf("移行後の個人担当 %+v %v", i, err)
	}
	i.Assignee, i.AssigneeGroupID = "", 1
	i, err = s.SaveIssue(users["担当者"], i, "")
	if err != nil || i.AssigneeGroupName != "開発部" {
		t.Fatalf("移行後のグループへの変更 %+v %v", i, err)
	}
}

// TestCreatorRollback は作成者の参加が失敗したときにプロジェクトも残らないことを検証します。
//
// # 引数
//
//   - t（*testing.T） テストの実行管理
//
// # 返り値
//
//   - なし
func TestCreatorRollback(t *testing.T) {
	s := openTestStore(t, ":memory:")
	defer s.Close()
	users := accessUsers(t, s)
	if _, err := s.db.Exec("CREATE TRIGGER fail BEFORE INSERT ON memberships BEGIN SELECT RAISE(ABORT, '参加失敗'); END"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveProject(users["作成者"], Project{Name: "作成試験"}); err == nil {
		t.Fatal("作成者の参加に失敗しても登録されました")
	}
	if list, err := s.Projects(users["管理者"]); err != nil || len(list) != 0 {
		t.Fatalf("参加失敗後のプロジェクト %+v %v", list, err)
	}
}

// ----------------------------------------

// TestLegacyAssignee は自由記入した旧担当名を保ち、同名の参加者を明示的に選んだときだけ結び付けます。
//
// # 引数
//   - t（*testing.T）テストの実行と結果の記録
//
// # 返り値
//   - なし
func TestLegacyAssignee(t *testing.T) {
	path := filepath.Join(t.TempDir(), "自由入力.db")
	old, issue := legacyStore(t, path, schemaV1+schemaV2+schemaV3)
	if _, err := old.db.Exec("UPDATE issues SET assignee='担当者'"); err != nil {
		t.Fatal(err)
	}
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}

	// ----------------------------------------

	s := openTestStore(t, path)
	defer s.Close()
	users := accessUsers(t, s)
	admin := users["管理者"]
	account, _ := Current(users["担当者"])
	if err := s.SetMembership(admin, issue.ProjectID, account.ID, []int64{2}, []int64{}); err != nil {
		t.Fatal(err)
	}
	item, err := s.Issue(admin, issue.ID)
	if err != nil || item.AssigneeUserID != 0 || item.Assignee != account.Name {
		t.Fatalf("旧担当の保持に失敗しました。%+v %v", item, err)
	}
	item.Status = "doing"
	item, err = s.SaveIssue(admin, item, "")
	if err != nil || item.AssigneeUserID != 0 {
		t.Fatalf("担当変更を伴わない更新で利用者が指定されました。%+v %v", item, err)
	}
	item.AssigneeUserID = account.ID + 1
	if _, err := s.SaveIssue(admin, item, ""); !errors.Is(err, ErrInvalid) {
		t.Fatalf("表示名と番号の不一致を検出できません。%v", err)
	}
	item.AssigneeUserID = account.ID
	after, err := s.SaveIssue(admin, item, "")
	if err != nil || after.AssigneeUserID != account.ID || after.Version != item.Version+1 {
		t.Fatalf("本人への引き継ぎに失敗しました。%+v %v", after, err)
	}
}
