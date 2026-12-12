package store

import (
	"bytes"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

// legacyStore は移行前のスキーマでプロジェクトとチケットを１件ずつ作成します。
//
// # 引数
//
//   - t（*testing.T） テストの実行管理
//   - path（string） データベースのファイル名
//   - schema（string） 移行前のテーブルを作成する SQL
//
// # 返り値
//
//   - *Store 移行前の保存先
//   - Issue 登録したチケットの番号、所属、版
func legacyStore(t *testing.T, path, schema string) (*Store, Issue) {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(schema + `
		INSERT INTO projects(id, name, description) VALUES (1, '開発', '');
		INSERT INTO issues(id, project_id, title, description, kind, status, priority, assignee, start_date, due_date, checks, updated_ms)
		VALUES (1, 1, '動作確認', '', 'task', 'todo', 'normal', '', '', '', '[]', 1);
		INSERT INTO events(issue_id, actor, kind, body, minutes, created_ms)
		VALUES (1, '青木', 'create', 'チケットを作成しました', 0, 1);`); err != nil {
		db.Close()
		t.Fatal(err)
	}
	return &Store{db: db}, Issue{ID: 1, ProjectID: 1, Version: 1}
}

// TestImageMigration は初版のデータを残して画像に対応し、再起動後も読み出せることを検証します。
//
// # 引数
//
//   - t（*testing.T） テストの実行管理
//
// # 返り値
//
//   - なし
func TestImageMigration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "初版.db")
	ctx := t.Context()
	old, issue := legacyStore(t, path, schemaV1)
	defer old.Close()
	comment := Event{ID: 2, IssueID: issue.ID, Actor: "青木", Kind: "comment", Body: "移行前", Minutes: 10, CreatedAt: time.UnixMilli(2).UTC()}
	if _, err := old.db.Exec("INSERT INTO events VALUES (2, 1, '青木', 'comment', '移行前', 10, 2)"); err != nil {
		t.Fatal(err)
	}
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}

	// ----------------------------------------

	s := openTestStore(t, path)
	defer s.Close()
	var version int
	if err := s.db.QueryRow("PRAGMA user_version").Scan(&version); err != nil || version != 7 {
		t.Fatalf("移行後の版 %d %v", version, err)
	}
	if _, _, err := s.Image(ctx, issue.ID, comment.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("画像のない履歴 %v", err)
	}
	// 画像のデコードは HTTP 層が担当するため、ここではバイナリの保存と復元を検証します。
	data := []byte{0x00, 0x01, 0xff, 0x00}
	picture, err := s.AddImage(ctx, issue.ID, "青木", "移行後", "image/png", 20, data)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	// ----------------------------------------

	reopened := openTestStore(t, path)
	defer reopened.Close()
	events, err := reopened.Events(ctx, issue.ID)
	if err != nil || len(events) != 3 || events[0] != picture || events[1] != comment || events[2].Kind != "create" {
		t.Fatalf("移行後の履歴 %+v %v", events, err)
	}
	issues, err := reopened.Issues(ctx, issue.ProjectID)
	if err != nil || len(issues) != 1 || issues[0].Minutes != 30 || issues[0].Version != issue.Version {
		t.Fatalf("移行後の集計 %+v %v", issues, err)
	}
	imageType, got, err := reopened.Image(ctx, issue.ID, picture.ID)
	if err != nil || imageType != "image/png" || !bytes.Equal(got, data) {
		t.Fatalf("再起動後の画像 %q %v %v", imageType, got, err)
	}
	if _, _, err := reopened.Image(ctx, issue.ID+1, picture.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("異なるチケット番号による取得 %v", err)
	}
}

// ----------------------------------------

// TestImageBounds は画像単独の登録と形式・サイズの境界を検証します。
//
// # 引数
//
//   - t（*testing.T） テストの実行管理
//
// # 返り値
//
//   - なし
func TestImageBounds(t *testing.T) {
	s := openTestStore(t, ":memory:")
	defer s.Close()
	ctx := t.Context()
	issue := testIssue(t, s)
	data := make([]byte, MaxImageSize+1)
	for _, size := range []int{1, MaxImageSize} {
		e, err := s.AddImage(ctx, issue.ID, "青木", "", "image/jpeg", 0, data[:size])
		if err != nil || e.ImageType != "image/jpeg" || e.Kind != "comment" {
			t.Fatalf("画像単独での登録 %d バイト %+v %v", size, e, err)
		}
	}
	for _, invalid := range []struct {
		imageType string
		size      int
	}{
		{"image/jpeg", 0}, {"image/png", MaxImageSize + 1}, {"image/gif", 1}, {"", 1},
	} {
		_, err := s.AddImage(ctx, issue.ID, "青木", "画像あり", invalid.imageType, 0, data[:invalid.size])
		if !errors.Is(err, ErrInvalid) {
			t.Fatalf("不正な画像 %+v %v", invalid, err)
		}
	}
	if events, err := s.Events(ctx, issue.ID); err != nil || len(events) != 3 {
		t.Fatalf("画像の登録件数 %+v %v", events, err)
	}
}

// ----------------------------------------

// TestImageRollback は画像の保存失敗時にコメントや作業記録が残らないことを検証します。
//
// # 引数
//
//   - t（*testing.T） テストの実行管理
//
// # 返り値
//
//   - なし
func TestImageRollback(t *testing.T) {
	s := openTestStore(t, ":memory:")
	defer s.Close()
	ctx := t.Context()
	issue := testIssue(t, s)
	if _, err := s.db.Exec("CREATE TRIGGER fail BEFORE INSERT ON event_images BEGIN SELECT RAISE(ABORT, '画像の保存失敗'); END"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddImage(ctx, issue.ID, "青木", "添付", "image/png", 10, []byte{1}); err == nil {
		t.Fatal("画像の保存失敗が通知されませんでした")
	}
	if events, err := s.Events(ctx, issue.ID); err != nil || len(events) != 1 || events[0].Kind != "create" {
		t.Fatalf("画像の保存に失敗した履歴が残っています %+v %v", events, err)
	}
}
