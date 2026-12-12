package store

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// openTestStore はテスト用の保存先を開きます。
//
// # 引数
//
//   - t（*testing.T） テストの実行管理
//   - path（string） ファイル名またはメモリ指定
//
// # 返り値
//
//   - *Store 初期化済みの保存先
func openTestStore(t *testing.T, path string) *Store {
	t.Helper()
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// testIssue はプロジェクトに所属するチケットを１件作成します。
//
// # 引数
//
//   - t（*testing.T） テストの実行管理
//   - s（*Store） 使用する保存先
//
// # 返り値
//
//   - Issue 作成したチケット
func testIssue(t *testing.T, s *Store) Issue {
	t.Helper()
	p, err := s.SaveProject(t.Context(), Project{Name: "開発"})
	if err != nil {
		t.Fatal(err)
	}
	i, err := s.SaveIssue(t.Context(), Issue{
		ProjectID: p.ID, Title: "動作確認", Kind: "task", Status: "todo", Priority: "normal",
	}, "青木")
	if err != nil {
		t.Fatal(err)
	}
	return i
}

// ----------------------------------------

// TestProjects はメモリ上の保存先、名前の重複、版の競合、一覧の順序を検証します。
//
// # 引数
//
//   - t（*testing.T） テストの実行管理
//
// # 返り値
//
//   - なし
func TestProjects(t *testing.T) {
	s := openTestStore(t, ":memory:")
	defer s.Close()
	ctx := t.Context()
	var filename string
	if err := s.db.QueryRow("SELECT file FROM pragma_database_list WHERE name = 'main'").Scan(&filename); err != nil || filename != "" {
		t.Fatalf("ファイルに保存されました %q %v", filename, err)
	}
	if list, err := s.Projects(ctx); err != nil || list == nil || len(list) != 0 {
		t.Fatalf("初期一覧 %v %v", list, err)
	}
	if _, err := s.SaveProject(ctx, Project{Name: "　 "}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("空の名前 %v", err)
	}
	a, err := s.SaveProject(ctx, Project{Name: "  Web  "})
	if err != nil || a.Version != 1 || a.Name != "Web" {
		t.Fatalf("初期登録 %+v %v", a, err)
	}
	b, err := s.SaveProject(ctx, Project{Name: "試験"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveProject(ctx, Project{Name: "web"}); !errors.Is(err, ErrConflict) {
		t.Fatalf("重複名 %v", err)
	}
	if list, err := s.Issues(ctx, b.ID); err != nil || list == nil || len(list) != 0 {
		t.Fatalf("初期チケット %v %v", list, err)
	}

	// ----------------------------------------

	a.Description = "概要"
	updated, err := s.SaveProject(ctx, a)
	if err != nil || updated.Version != 2 {
		t.Fatalf("更新 %+v %v", updated, err)
	}
	if _, err := s.SaveProject(ctx, a); !errors.Is(err, ErrConflict) {
		t.Fatalf("古い版の更新 %v", err)
	}
	if list, err := s.Projects(ctx); err != nil || !reflect.DeepEqual(list, []Project{updated, b}) {
		t.Fatalf("更新後の一覧 %v %v", list, err)
	}
}

// ----------------------------------------

// TestIssueHistory は再起動、版による競合の検出、履歴、作業時間の集計を検証します。
//
// # 引数
//
//   - t（*testing.T） テストの実行管理
//
// # 返り値
//
//   - なし
func TestIssueHistory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "記録 #1", "作業 100% & +.sqlite")
	s := openTestStore(t, path)
	ctx := t.Context()
	first := testIssue(t, s)
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("指定した保存先にデータベースがありません %v", err)
	}
	s = openTestStore(t, path)
	defer s.Close()
	if list, err := s.Issues(ctx, first.ProjectID); err != nil || !reflect.DeepEqual(list, []Issue{first}) {
		t.Fatalf("再起動後 %v %v", list, err)
	}
	if first.Checks == nil || first.Version != 1 || first.UpdatedAt.IsZero() {
		t.Fatalf("新規登録 %+v", first)
	}

	// ----------------------------------------

	comment, err := s.AddEvent(ctx, first.ID, "大野", "確認中", 15)
	if err != nil {
		t.Fatal(err)
	}
	work, err := s.AddEvent(ctx, first.ID, "大野", "", 60)
	if err != nil {
		t.Fatal(err)
	}
	next := first
	next.Status = "doing"
	next.Assignee = "大野"
	next.Checks = []Check{{Text: "着手", Done: true}, {Text: "対応"}}
	next.Minutes = 999
	updated, err := s.SaveIssue(ctx, next, "大野")
	if err != nil || updated.Minutes != 75 || updated.Version != 2 {
		t.Fatalf("時間記録後の更新 %+v %v", updated, err)
	}
	if _, err := s.SaveIssue(ctx, first, "青木"); !errors.Is(err, ErrConflict) {
		t.Fatalf("古い版での更新 %v", err)
	}
	if same, err := s.SaveIssue(ctx, updated, "青木"); err != nil || !reflect.DeepEqual(same, updated) {
		t.Fatalf("変更なしの保存 %+v %v", same, err)
	}
	events, err := s.Events(ctx, first.ID)
	if err != nil || len(events) != 4 || events[0].Kind != "update" || events[1] != work ||
		events[2] != comment || events[3].Kind != "create" || !strings.Contains(events[0].Body, "進行中") {
		t.Fatalf("変更履歴 %+v %v", events, err)
	}

	// ----------------------------------------

	other := first
	other.ID = 0
	other.Title = "次の作業"
	other, err = s.SaveIssue(ctx, other, "青木")
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.SaveProject(ctx, Project{Name: "試験"})
	if err != nil {
		t.Fatal(err)
	}
	other.ProjectID = p.ID
	if _, err := s.SaveIssue(ctx, other, "青木"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("別プロジェクトへの移動 %v", err)
	}
	other.ProjectID = first.ProjectID
	if list, err := s.Issues(ctx, first.ProjectID); err != nil || !reflect.DeepEqual(list, []Issue{other, updated}) {
		t.Fatalf("一覧 %+v %v", list, err)
	}
	if list, err := s.Issues(ctx, p.ID); err != nil || len(list) != 0 {
		t.Fatalf("他プロジェクトの一覧 %v %v", list, err)
	}
}

// ----------------------------------------

// TestConcurrentEdits は別の接続から同じ版を編集しても一方だけが保存されることを検証します。
//
// # 引数
//
//   - t（*testing.T） テストの実行管理
//
// # 返り値
//
//   - なし
func TestConcurrentEdits(t *testing.T) {
	path := filepath.Join(t.TempDir(), "開発.sqlite")
	a := openTestStore(t, path)
	defer a.Close()
	b := openTestStore(t, path)
	defer b.Close()
	ctx := t.Context()
	original := testIssue(t, a)
	results := make(chan error, 2)

	// ----------------------------------------

	// edit は保存先ごとに担当者を変更し、結果を通知します。
	//
	// # 引数
	//
	//   - s（*Store） 更新に使う保存先
	//   - name（string） 担当者
	//
	// # 返り値
	//
	//   - なし
	edit := func(s *Store, name string) {
		i := original
		i.Assignee = name
		_, err := s.SaveIssue(ctx, i, name)
		results <- err
	}
	go edit(a, "青木")
	go edit(b, "大野")
	first, second := <-results, <-results
	if first != nil {
		first, second = second, first
	}
	if first != nil || !errors.Is(second, ErrConflict) {
		t.Fatalf("競合を検出できませんでした %v %v", first, second)
	}
	events, err := b.Events(ctx, original.ID)
	if err != nil || len(events) != 2 || events[0].Kind != "update" {
		t.Fatalf("競合後の履歴 %+v %v", events, err)
	}
}

// ----------------------------------------

// TestInvalidInput は入力境界と存在しない対象への操作を検証します。
//
// # 引数
//
//   - t（*testing.T） テストの実行管理
//
// # 返り値
//
//   - なし
func TestInvalidInput(t *testing.T) {
	s := openTestStore(t, ":memory:")
	defer s.Close()
	ctx := t.Context()
	i := testIssue(t, s)
	i.Start, i.Due = "2028-02-29", "2028-02-29"
	i.Title = strings.Repeat("題", 200)
	i, err := s.SaveIssue(ctx, i, "青木")
	if err != nil {
		t.Fatal(err)
	}
	bad := []Issue{i, i, i, i, i, i, i, i, i, i}
	bad[0].Start = "2026-02-29"
	bad[1].Due = "2028-02-28"
	bad[2].Title += "字"
	bad[3].Title = "　"
	bad[4].Checks = []Check{{Text: " "}}
	bad[5].Checks = make([]Check, 101)
	bad[6].Status = ""
	bad[7].Kind = "不明"
	bad[8].Priority = "不明"
	bad[9].Description = strings.Repeat("文", 10001)
	for n, candidate := range bad {
		if _, err := s.SaveIssue(ctx, candidate, "青木"); !errors.Is(err, ErrInvalid) {
			t.Fatalf("不正なチケット %d %v", n, err)
		}
	}
	for _, minutes := range []int{-1, 0, 1441} {
		if _, err := s.AddEvent(ctx, i.ID, "青木", " ", minutes); !errors.Is(err, ErrInvalid) {
			t.Fatalf("不正な作業記録 %d %v", minutes, err)
		}
	}

	// ----------------------------------------

	if _, err := s.Issues(ctx, 99); !errors.Is(err, ErrNotFound) {
		t.Fatalf("存在しないプロジェクト %v", err)
	}
	if _, err := s.Events(ctx, 99); !errors.Is(err, ErrNotFound) {
		t.Fatalf("存在しないチケット %v", err)
	}
	if _, err := s.AddEvent(ctx, 99, "青木", "追記", 0); !errors.Is(err, ErrNotFound) {
		t.Fatalf("存在しないチケットへの追記 %v", err)
	}
	i.ID, i.ProjectID = 0, 99
	if _, err := s.SaveIssue(ctx, i, "青木"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("存在しないプロジェクトへの追加 %v", err)
	}
}

// ----------------------------------------

// TestRollback は履歴追加の失敗時にチケット本体の更新も取り消されることを検証します。
//
// # 引数
//
//   - t（*testing.T） テストの実行管理
//
// # 返り値
//
//   - なし
func TestRollback(t *testing.T) {
	s := openTestStore(t, ":memory:")
	defer s.Close()
	ctx := t.Context()
	i := testIssue(t, s)
	if _, err := s.db.Exec("INSERT INTO events VALUES (2, 999, '記録者', 'comment', '本文', 0, 0)"); err == nil {
		t.Fatal("外部キーが無効です")
	}
	if _, err := s.db.Exec("CREATE TRIGGER fail BEFORE INSERT ON events BEGIN SELECT RAISE(ABORT, '記録失敗'); END"); err != nil {
		t.Fatal(err)
	}
	edit := i
	edit.Title = "破棄される変更"
	if _, err := s.SaveIssue(ctx, edit, "青木"); err == nil {
		t.Fatal("履歴追加が失敗しても成功しました")
	}
	if list, err := s.Issues(ctx, i.ProjectID); err != nil || !reflect.DeepEqual(list, []Issue{i}) {
		t.Fatalf("更新が取り消されていません %+v %v", list, err)
	}
}
