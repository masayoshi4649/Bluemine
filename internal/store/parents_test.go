package store

import (
	"bytes"
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

// TestParentMigration は第２版のチケットと添付画像を保ったまま親を指定できることを検証します。
//
// # 引数
//
//   - t（*testing.T） テストの実行管理
//
// # 返り値
//
//   - なし
func TestParentMigration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "第２版.db")
	ctx := t.Context()
	old, initial := legacyStore(t, path, schemaV1+schemaV2)
	defer old.Close()
	data := []byte{1, 0, 2}
	if _, err := old.db.Exec("INSERT INTO events VALUES (2, 1, '青木', 'comment', '移行前', 45, 2)"); err != nil {
		t.Fatal(err)
	}
	if _, err := old.db.Exec("INSERT INTO event_images VALUES (2, 'image/png', ?)", data); err != nil {
		t.Fatal(err)
	}
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}

	// ----------------------------------------

	s := openTestStore(t, path)
	defer s.Close()
	issue, err := s.Issue(ctx, initial.ID)
	if err != nil || issue.ParentID != 0 || issue.Minutes != 45 || issue.Title != "動作確認" {
		t.Fatalf("移行後のチケット %+v %v", issue, err)
	}
	if _, got, err := s.Image(ctx, issue.ID, 2); err != nil || !bytes.Equal(got, data) {
		t.Fatalf("移行後の添付画像 %v %v", got, err)
	}
	parent := issue
	parent.ID = 0
	parent.Title = "新しい親"
	parent, err = s.SaveIssue(ctx, parent, "青木")
	if err != nil {
		t.Fatal(err)
	}
	issue.ParentID = parent.ID
	if _, err := s.SaveIssue(ctx, issue, "青木"); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	reopened := openTestStore(t, path)
	defer reopened.Close()
	list, err := reopened.Issues(ctx, initial.ProjectID)
	if err != nil || len(list) != 2 || list[1].ParentID != parent.ID || list[1].Minutes != 45 {
		t.Fatalf("再起動後の親子関係 %+v %v", list, err)
	}
}

// ----------------------------------------

// TestParentChanges は起票時の親指定、付け替え、解除、履歴および不正な参照の拒否を検証します。
//
// # 引数
//
//   - t（*testing.T） テストの実行管理
//
// # 返り値
//
//   - なし
func TestParentChanges(t *testing.T) {
	ctx := t.Context()
	s := openTestStore(t, ":memory:")
	defer s.Close()
	first := testIssue(t, s)
	draft := first
	draft.ID = 0
	second, err := s.SaveIssue(ctx, draft, "青木")
	if err != nil {
		t.Fatal(err)
	}
	draft.ParentID = first.ID
	child, err := s.SaveIssue(ctx, draft, "青木")
	if err != nil || child.ParentID != first.ID {
		t.Fatalf("親ありでの作成 %+v %v", child, err)
	}
	child.ParentID = second.ID
	moved, err := s.SaveIssue(ctx, child, "青木")
	if err != nil || moved.Version != 2 || moved.ParentID != second.ID {
		t.Fatalf("付け替え %+v %v", moved, err)
	}
	child.ParentID = 0
	if _, err := s.SaveIssue(ctx, child, "青木"); !errors.Is(err, ErrConflict) {
		t.Fatalf("古い版での付け替え %v", err)
	}
	moved.ParentID = 0
	child, err = s.SaveIssue(ctx, moved, "青木")
	if err != nil || child.Version != 3 || child.ParentID != 0 {
		t.Fatalf("親の解除 %+v %v", child, err)
	}

	// ----------------------------------------

	project, err := s.SaveProject(ctx, Project{Name: "試験"})
	if err != nil {
		t.Fatal(err)
	}
	draft.ProjectID = project.ID
	if _, err := s.SaveIssue(ctx, draft, "青木"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("他プロジェクトの親を指定した起票 %v", err)
	}
	draft.ParentID = 0
	other, err := s.SaveIssue(ctx, draft, "青木")
	if err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []int64{other.ID, child.ID, -1, 999} {
		child.ParentID = invalid
		if _, err := s.SaveIssue(ctx, child, "青木"); !errors.Is(err, ErrInvalid) {
			t.Fatalf("無効な親番号 %d %v", invalid, err)
		}
	}
	if _, err := s.Issue(ctx, 999); !errors.Is(err, ErrNotFound) {
		t.Fatalf("存在しないチケット %v", err)
	}
	if got, err := s.Issue(ctx, child.ID); err != nil || got.ParentID != 0 || got.Version != 3 {
		t.Fatalf("不正な更新後のチケット %+v %v", got, err)
	}
	events, err := s.Events(ctx, child.ID)
	if err != nil || len(events) != 3 || !strings.Contains(events[2].Body, "#1") ||
		!strings.Contains(events[1].Body, "親チケット「#1」→「#2」") ||
		!strings.Contains(events[0].Body, "親チケット「#2」→「未設定」") {
		t.Fatalf("親の変更履歴 %+v %v", events, err)
	}
}

// ----------------------------------------

// TestDeepHierarchy は深い階層での正常な付け替えと循環の防止を検証します。
//
// # 引数
//
//   - t（*testing.T） テストの実行管理
//
// # 返り値
//
//   - なし
func TestDeepHierarchy(t *testing.T) {
	ctx := t.Context()
	s := openTestStore(t, ":memory:")
	defer s.Close()
	root := testIssue(t, s)
	leaf := root
	for n := 0; n < 1200; n++ {
		leaf.ParentID = leaf.ID
		leaf.ID = 0
		var err error
		leaf, err = s.SaveIssue(ctx, leaf, "青木")
		if err != nil {
			t.Fatalf("%d 階層目の登録 %v", n+2, err)
		}
	}
	root.ParentID = leaf.ID
	if _, err := s.SaveIssue(ctx, root, "青木"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("最下層を最上位の親にしたときの循環 %v", err)
	}
	draft := root
	draft.ID, draft.ParentID = 0, 0
	other, err := s.SaveIssue(ctx, draft, "青木")
	if err != nil {
		t.Fatal(err)
	}
	other.ParentID = leaf.ID
	if _, err := s.SaveIssue(ctx, other, "青木"); err != nil {
		t.Fatalf("最下層への付け替え %v", err)
	}
}

// ----------------------------------------

// TestConcurrentParents は別接続から互いを親に指定しても片方だけが成功することを検証します。
//
// # 引数
//
//   - t（*testing.T） テストの実行管理
//
// # 返り値
//
//   - なし
func TestConcurrentParents(t *testing.T) {
	path := filepath.Join(t.TempDir(), "競合.db")
	a := openTestStore(t, path)
	defer a.Close()
	b := openTestStore(t, path)
	defer b.Close()
	ctx := t.Context()
	x := testIssue(t, a)
	y := x
	y.ID = 0
	y, err := b.SaveIssue(ctx, y, "大野")
	if err != nil {
		t.Fatal(err)
	}
	x.ParentID, y.ParentID = y.ID, x.ID
	results := make(chan error, 2)

	// ----------------------------------------

	// move は親を変更した結果を通知します。
	//
	// # 引数
	//
	//   - s（*Store） 保存先
	//   - i（Issue） 変更するチケット
	//
	// # 返り値
	//
	//   - なし
	move := func(s *Store, i Issue) {
		_, err := s.SaveIssue(ctx, i, "青木")
		results <- err
	}
	go move(a, x)
	go move(b, y)
	first, second := <-results, <-results
	if first != nil {
		first, second = second, first
	}
	if first != nil || !errors.Is(second, ErrInvalid) {
		t.Fatalf("親子関係の競合 %v %v", first, second)
	}
	list, err := a.Issues(ctx, x.ProjectID)
	if err != nil || len(list) != 2 || (list[0].ParentID == 0) == (list[1].ParentID == 0) {
		t.Fatalf("競合後の親子関係 %+v %v", list, err)
	}
}
