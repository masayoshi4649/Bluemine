package store

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

// accountHash は利用者の登録とパスワード変更に使うテスト用ハッシュを作ります。
//
// # 引数
//   - t（*testing.T） テストの実行と結果の記録
//
// # 返り値
//   - string テスト専用の bcrypt ハッシュ
func accountHash(t *testing.T) string {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte("検証用パスワード"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	return string(hash)
}

// accountStore は初回設定を済ませ、管理者が一般ユーザーを追加した状態を用意します。
//
// # 引数
//   - t（*testing.T） テストの実行と結果の記録
//
// # 返り値
//   - *Store テスト終了時に閉じるメモリ上の保存先
//   - context.Context 管理者として操作するためのコンテキスト
//   - Account 一般ユーザーの登録結果
func accountStore(t *testing.T) (*Store, context.Context, Account) {
	t.Helper()
	s := openTestStore(t, ":memory:")
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	admin := Account{Login: "admin", Name: "管理者", Admin: true, Active: true, PasswordHash: accountHash(t)}
	if err := s.Bootstrap(t.Context(), []Account{admin}); err != nil {
		t.Fatal(err)
	}
	admin, err := s.AccountByLogin(t.Context(), "ADMIN")
	if err != nil {
		t.Fatal(err)
	}
	ctx := WithAccount(t.Context(), admin)
	member, err := s.SaveAccount(ctx, Account{Login: "user", Name: "青木", Active: true, PasswordHash: accountHash(t)})
	if err != nil || member.PasswordHash != "" || member.Version != 1 {
		t.Fatalf("ユーザーの登録結果に誤りがあります。%v", err)
	}
	return s, ctx, member
}

// ----------------------------------------

// TestAccountBootstrap は初回設定の一括処理と、同じ保存先への同時登録の競合を確認します。
//
// # 引数
//   - t（*testing.T） テストの実行と結果の記録
//
// # 返り値
//   - なし
func TestAccountBootstrap(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "初回設定.db")
	first := openTestStore(t, path)
	defer first.Close()
	other := openTestStore(t, path)
	defer other.Close()
	admin := Account{Login: "admin", Name: "管理者", Admin: true, Active: true, PasswordHash: accountHash(t)}
	inactive := admin
	inactive.Active = false
	duplicate := admin
	duplicate.Login, duplicate.Name = "ADMIN", "別の管理者"
	for _, users := range [][]Account{nil, {inactive}, {admin, duplicate}} {
		if err := first.Bootstrap(ctx, users); !errors.Is(err, ErrInvalid) {
			t.Fatalf("不正な初期設定を拒否できません。%v", err)
		}
		if ready, err := other.HasAccounts(ctx); err != nil || ready {
			t.Fatalf("失敗した初期設定が保存されました。%v", err)
		}
	}

	// ----------------------------------------

	start, results := make(chan struct{}), make(chan error, 2)
	for _, s := range []*Store{first, other} {
		go func() {
			<-start
			results <- s.Bootstrap(ctx, []Account{admin})
		}()
	}
	close(start)
	a, b := <-results, <-results
	if !((a == nil && errors.Is(b, ErrConflict)) || (b == nil && errors.Is(a, ErrConflict))) {
		t.Fatalf("同時の初回設定は一方だけ成功する必要があります。%v、%v", a, b)
	}
	if ready, err := first.HasAccounts(ctx); err != nil || !ready {
		t.Fatalf("初回設定が完了していません。%v", err)
	}
}

// TestAccountAdministration は管理者の自己停止の拒否と、一般ユーザーに公開する項目を確認します。
//
// # 引数
//   - t（*testing.T） テストの実行と結果の記録
//
// # 返り値
//   - なし
func TestAccountAdministration(t *testing.T) {
	s, admin, member := accountStore(t)
	actor, ok := Current(admin)
	if !ok || !actor.Admin || actor.PasswordHash != "" {
		t.Fatal("管理者のコンテキストが不正です")
	}
	actor.Active = false
	if _, err := s.SaveAccount(admin, actor); !errors.Is(err, ErrInvalid) {
		t.Fatalf("自分自身の停止を拒否できません。%v", err)
	}
	actor.Active, actor.Admin = true, false
	if _, err := s.SaveAccount(admin, actor); !errors.Is(err, ErrInvalid) {
		t.Fatalf("自分自身の管理者解除を拒否できません。%v", err)
	}

	// ----------------------------------------

	ctx := WithAccount(t.Context(), member)
	if _, err := s.SaveAccount(ctx, member); !errors.Is(err, ErrForbidden) {
		t.Fatalf("一般ユーザーによる登録内容の変更を拒否できません。%v", err)
	}
	if _, err := s.Accounts(ctx, false); !errors.Is(err, ErrForbidden) {
		t.Fatalf("一般ユーザーへの管理情報の開示を拒否できません。%v", err)
	}
	directory, err := s.Accounts(ctx, true)
	if err != nil || len(directory) != 2 || directory[0] != (Account{ID: actor.ID, Name: actor.Name, Active: true}) {
		t.Fatalf("参加者選択用の項目が正しくありません。%v", err)
	}
	users, err := s.Accounts(admin, false)
	if err != nil || len(users) != 2 || !users[0].Admin || users[0].PasswordHash != "" || users[1] != member {
		t.Fatalf("管理者向けのユーザー情報が正しくありません。%v", err)
	}
	member.Login = "renamed"
	if _, err := s.SaveAccount(admin, member); !errors.Is(err, ErrInvalid) {
		t.Fatalf("ログイン名の変更を拒否できません。%v", err)
	}
}

// TestAccountSuspension はユーザーの停止と再有効化後に古い認証情報が使えないことを確認します。
//
// # 引数
//   - t（*testing.T） テストの実行と結果の記録
//
// # 返り値
//   - なし
func TestAccountSuspension(t *testing.T) {
	s, admin, member := accountStore(t)
	token, err := s.SetToken(WithAccount(t.Context(), member), true)
	if err != nil {
		t.Fatal(err)
	}
	member.Active = false
	stopped, err := s.SaveAccount(admin, member)
	if err != nil || stopped.Active {
		t.Fatalf("ユーザーを停止できません。%v", err)
	}
	for _, version := range []int64{member.Version, stopped.Version} {
		if _, err := s.SessionAccount(t.Context(), member.ID, version); !errors.Is(err, ErrNotFound) {
			t.Fatalf("停止したユーザーのセッションを拒否できません。%v", err)
		}
	}
	if _, err := s.SetToken(WithAccount(t.Context(), stopped), true); !errors.Is(err, ErrForbidden) {
		t.Fatalf("停止中のトークン発行を拒否できません。%v", err)
	}
	stopped.Active = true
	active, err := s.SaveAccount(admin, stopped)
	if err != nil || !active.Active {
		t.Fatalf("ユーザーを再有効化できません。%v", err)
	}
	if _, err := s.TokenAccount(t.Context(), token); !errors.Is(err, ErrForbidden) {
		t.Fatalf("停止前のトークンが再び有効になりました。%v", err)
	}
}

// ----------------------------------------

// TestAccountRename は表示名を変更すると該当するチケットだけ担当者名と版が更新されることを確認します。
//
// # 引数
//   - t（*testing.T） テストの実行と結果の記録
//
// # 返り値
//   - なし
func TestAccountRename(t *testing.T) {
	s, admin, member := accountStore(t)
	p, err := s.SaveProject(admin, Project{Name: "表示名の確認"})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetMembership(admin, p.ID, member.ID, []int64{2}, []int64{}); err != nil {
		t.Fatal(err)
	}
	draft := Issue{ProjectID: p.ID, Title: "検証", Kind: "task", Status: "todo", Priority: "normal"}
	unassigned, err := s.SaveIssue(admin, draft, "")
	if err != nil {
		t.Fatal(err)
	}
	draft.Assignee = member.Name
	assigned, err := s.SaveIssue(admin, draft, "")
	if err != nil {
		t.Fatal(err)
	}

	// ----------------------------------------

	member.Name = "新しい表示名"
	if _, err := s.SaveAccount(admin, member); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveAccount(admin, member); !errors.Is(err, ErrConflict) {
		t.Fatalf("ユーザーの旧版による更新を拒否できません。%v", err)
	}
	after, err := s.Issue(admin, assigned.ID)
	if err != nil || after.Assignee != member.Name || after.Version != assigned.Version+1 {
		t.Fatalf("表示名の変更が担当チケットに反映されません。%v", err)
	}
	other, err := s.Issue(admin, unassigned.ID)
	if err != nil || other.Assignee != "" || other.Version != unassigned.Version {
		t.Fatalf("未割り当てのチケットも変更されました。%v", err)
	}
	if _, err := s.SaveIssue(admin, assigned, ""); !errors.Is(err, ErrConflict) {
		t.Fatalf("旧版による担当者名の上書きを拒否できません。%v", err)
	}
}

// TestAccountPassword は本人のパスワード変更、旧版の失効、連携トークンの再発行と破棄を確認します。
//
// # 引数
//   - t（*testing.T） テストの実行と結果の記録
//
// # 返り値
//   - なし
func TestAccountPassword(t *testing.T) {
	s, _, member := accountStore(t)
	ctx := WithAccount(t.Context(), member)
	token, err := s.SetToken(ctx, true)
	if err != nil || token == "" {
		t.Fatalf("トークンを発行できません。%v", err)
	}
	if account, err := s.TokenAccount(t.Context(), token); err != nil || account != member {
		t.Fatalf("有効なトークンの利用者情報が不正です。%v", err)
	}
	if _, err := s.ChangePassword(ctx, "平文"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("不正なハッシュを拒否できません。%v", err)
	}
	hash := accountHash(t)
	updated, err := s.ChangePassword(ctx, hash)
	if err != nil || updated.Version != member.Version+1 || updated.PasswordHash != "" {
		t.Fatalf("パスワードの変更結果が不正です。%v", err)
	}
	if _, err := s.SessionAccount(t.Context(), member.ID, member.Version); !errors.Is(err, ErrNotFound) {
		t.Fatalf("変更前のセッションが残っています。%v", err)
	}
	if _, err := s.ChangePassword(ctx, hash); !errors.Is(err, ErrConflict) {
		t.Fatalf("旧版でのパスワードの再変更を拒否できません。%v", err)
	}
	if _, err := s.TokenAccount(t.Context(), token); !errors.Is(err, ErrForbidden) {
		t.Fatalf("変更前のトークンが残っています。%v", err)
	}
	account, err := s.SessionAccount(t.Context(), member.ID, updated.Version)
	if err != nil || account.PasswordHash != hash {
		t.Fatalf("新しい版にハッシュが反映されません。%v", err)
	}

	// ----------------------------------------

	ctx = WithAccount(t.Context(), updated)
	token, err = s.SetToken(ctx, true)
	if err != nil {
		t.Fatal(err)
	}
	next, err := s.SetToken(ctx, true)
	if err != nil || next == "" || next == token {
		t.Fatalf("トークンを再発行できません。%v", err)
	}
	if _, err := s.TokenAccount(t.Context(), token); !errors.Is(err, ErrForbidden) {
		t.Fatalf("再発行前のトークンが残っています。%v", err)
	}
	if revoked, err := s.SetToken(ctx, false); err != nil || revoked != "" {
		t.Fatalf("トークンの破棄に失敗しました。%v", err)
	}
	if _, err := s.TokenAccount(t.Context(), next); !errors.Is(err, ErrForbidden) {
		t.Fatalf("破棄したトークンが残っています。%v", err)
	}
}

// ----------------------------------------

// TestAccountGroups はグループ名の重複、所属者の更新、入力不備による変更の取り消しを確認します。
//
// # 引数
//   - t（*testing.T） テストの実行と結果の記録
//
// # 返り値
//   - なし
func TestAccountGroups(t *testing.T) {
	s, admin, member := accountStore(t)
	initial := Group{Name: "Team", Assignable: true, UserIDs: []int64{member.ID}}
	if _, err := s.SaveGroup(WithAccount(t.Context(), member), initial); !errors.Is(err, ErrForbidden) {
		t.Fatalf("一般ユーザーによるグループ作成を拒否できません。%v", err)
	}
	group, err := s.SaveGroup(admin, initial)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveGroup(admin, Group{Name: " team "}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("グループ名の重複を拒否できません。%v", err)
	}
	actor, _ := Current(admin)
	for _, ids := range [][]int64{{actor.ID, actor.ID}, {actor.ID, 999}} {
		bad := group
		bad.Name, bad.UserIDs = "誤った更新", ids
		if _, err := s.SaveGroup(admin, bad); !errors.Is(err, ErrInvalid) {
			t.Fatalf("所属者の重複または不明な番号を拒否できません。%v", err)
		}
	}
	groups, err := s.Groups(admin)
	if err != nil || len(groups) != 1 || groups[0].Name != group.Name || !groups[0].Assignable ||
		groups[0].Version != group.Version || !slices.Equal(groups[0].UserIDs, initial.UserIDs) {
		t.Fatalf("失敗した変更がグループに残っています。%v", err)
	}

	// ----------------------------------------

	group.UserIDs = []int64{}
	group.Assignable = false
	saved, err := s.SaveGroup(admin, group)
	if err != nil || saved.Version != group.Version+1 {
		t.Fatalf("所属者の解除に失敗しました。%v", err)
	}
	if _, err := s.SaveGroup(admin, group); !errors.Is(err, ErrConflict) {
		t.Fatalf("グループの旧版による更新を拒否できません。%v", err)
	}
	groups, err = s.Groups(admin)
	if err != nil || len(groups) != 1 || groups[0].Assignable || groups[0].UserIDs == nil || len(groups[0].UserIDs) != 0 {
		t.Fatalf("担当不可で所属者のいないグループを取得できません。%v", err)
	}
}
