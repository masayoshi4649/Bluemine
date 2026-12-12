package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// parentLabel は変更履歴に表示する親チケットの番号を整えます。
//
// # 引数
//
//   - id（int64） 親チケット番号。0 は親なし
//
// # 返り値
//
//   - string 番号付きの表示名または親がない場合の空文字列
func parentLabel(id int64) string {
	if id == 0 {
		return ""
	}
	return fmt.Sprintf("#%d", id)
}

// assigneeLabel は履歴で個人とグループを区別できるよう担当者を表記します。
//
// # 引数
//
//   - i（Issue） 表記する担当者を持つチケット
//
// # 返り値
//
//   - string 担当の種別と名前。未割り当てなら空文字列
func assigneeLabel(i Issue) string {
	if i.AssigneeGroupID != 0 {
		return fmt.Sprintf("グループ #%d %s", i.AssigneeGroupID, i.AssigneeGroupName)
	}
	if i.Assignee != "" && i.AssigneeUserID == 0 {
		return "旧担当名 " + i.Assignee
	}
	if i.Assignee != "" {
		return "個人 " + i.Assignee
	}
	return ""
}

// describeChanges はチケットの編集前後を比較し、変更点を日本語でまとめます。
//
// # 引数
//
//   - old（Issue） 編集前のチケット
//   - next（Issue） 編集後のチケット
//
// # 返り値
//
//   - string 変更履歴の本文または変更がない場合の空文字列
func describeChanges(old, next Issue) string {
	var changes []string
	for _, item := range []struct{ label, before, after string }{
		{"件名", old.Title, next.Title},
		{"親チケット", parentLabel(old.ParentID), parentLabel(next.ParentID)},
		{"種別", kinds[old.Kind], kinds[next.Kind]},
		{"状態", statuses[old.Status], statuses[next.Status]},
		{"優先度", priorities[old.Priority], priorities[next.Priority]},
		{"担当者", assigneeLabel(old), assigneeLabel(next)},
		{"開始日", old.Start, next.Start},
		{"期日", old.Due, next.Due},
	} {
		if item.before == item.after {
			continue
		}
		if item.before == "" {
			item.before = "未設定"
		}
		if item.after == "" {
			item.after = "未設定"
		}
		changes = append(changes, fmt.Sprintf("%s「%s」→「%s」", item.label, item.before, item.after))
	}
	if old.Description != next.Description {
		changes = append(changes, "説明を変更")
	}
	if !slices.Equal(old.Checks, next.Checks) {
		done := 0
		for _, check := range next.Checks {
			if check.Done {
				done++
			}
		}
		changes = append(changes, fmt.Sprintf("チェック項目を変更（%d/%d 完了）", done, len(next.Checks)))
	}
	return strings.Join(changes, "\n")
}

// ----------------------------------------

// insertEvent は指定したトランザクションに履歴を追加し、採番した番号を設定します。
//
// # 引数
//
//   - ctx（context.Context） 操作の期限と中断の制御
//   - tx（*sql.Tx） 更新中のトランザクション
//   - e（*Event） 追加する履歴
//
// # 返り値
//
//   - error 保存エラー
func insertEvent(ctx context.Context, tx *sql.Tx, e *Event) error {
	return tx.QueryRowContext(ctx, `
		INSERT INTO events(issue_id, actor, kind, body, minutes, created_ms)
		VALUES (?, ?, ?, ?, ?, ?) RETURNING id`,
		e.IssueID, e.Actor, e.Kind, e.Body, e.Minutes, e.CreatedAt.UnixMilli()).Scan(&e.ID)
}

// AddEvent はコメントや作業時間を追記し、版を保ったままチケットの更新日時を変更します。
//
// # 引数
//
//   - ctx（context.Context） 操作の期限と中断の制御
//   - issueID（int64） チケット番号
//   - actor（string） 内部処理用の記録者。認証時は利用者の表示名を使う
//   - body（string） コメント本文
//   - minutes（int） 作業時間の分数。0 の場合は本文が必須
//
// # 返り値
//
//   - Event 保存した履歴
//   - error 権限不足、入力または保存のエラー
func (s *Store) AddEvent(ctx context.Context, issueID int64, actor, body string, minutes int) (Event, error) {
	return s.addComment(ctx, Event{IssueID: issueID, Actor: actor, Body: body, Minutes: minutes}, nil)
}

// AddImage は画像１枚をコメントや作業時間とともに記録します。画像だけでも登録できます。
//
// # 引数
//
//   - ctx（context.Context） 操作の期限と中断の制御
//   - issueID（int64） チケット番号
//   - actor（string） 内部処理用の記録者。認証時は利用者の表示名を使う
//   - body（string） コメント本文
//   - imageType（string） 画像形式
//   - minutes（int） 作業時間の分数
//   - data（[]byte） 呼び出し元で内容を検証した画像
//
// # 返り値
//
//   - Event 保存した履歴
//   - error 権限不足、入力または保存のエラー
func (s *Store) AddImage(ctx context.Context, issueID int64, actor, body, imageType string, minutes int, data []byte) (Event, error) {
	if imageType != "image/png" && imageType != "image/jpeg" {
		return Event{}, fmt.Errorf("%w。画像は PNG または JPEG を選んでください", ErrInvalid)
	}
	if len(data) == 0 || len(data) > MaxImageSize {
		return Event{}, fmt.Errorf("%w。画像は 1 バイト以上 4 MiB 以下にしてください", ErrInvalid)
	}
	e := Event{IssueID: issueID, Actor: actor, Body: body, Minutes: minutes, ImageType: imageType}
	return s.addComment(ctx, e, data)
}

// addComment はコメント、画像、チケットの更新日時を同時に確定します。
//
// # 引数
//
//   - ctx（context.Context） 操作の期限と中断の制御
//   - e（Event） 記録内容
//   - data（[]byte） 添付画像。画像なしの場合は nil
//
// # 返り値
//
//   - Event 保存した履歴
//   - error 権限不足、入力または保存のエラー
func (s *Store) addComment(ctx context.Context, e Event, data []byte) (Event, error) {
	if e.Minutes < 0 || e.Minutes > 1440 {
		return Event{}, fmt.Errorf("%w。作業時間は0〜1440分で入力してください", ErrInvalid)
	}
	if err := validateText("コメント", e.Body, e.Minutes == 0 && e.ImageType == "", 10000); err != nil {
		return Event{}, err
	}

	// ----------------------------------------

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Event{}, err
	}
	defer tx.Rollback()
	var required []string
	if e.Body != "" {
		required = append(required, "comment")
	}
	if e.Minutes > 0 {
		required = append(required, "time")
	}
	if e.ImageType != "" {
		required = append(required, "attach")
	}
	access, err := issueAccess(ctx, tx, e.IssueID, required...)
	if err != nil {
		return Event{}, err
	}
	if access.account.ID != 0 {
		e.Actor = access.account.Name
	}
	if err := validateText("記録者", e.Actor, true, 80); err != nil {
		return Event{}, err
	}

	// ----------------------------------------

	e.Kind = "comment"
	e.CreatedAt = time.Now().UTC().Truncate(time.Millisecond)
	if err := insertEvent(ctx, tx, &e); err != nil {
		return Event{}, err
	}
	if e.ImageType != "" {
		_, err := tx.ExecContext(ctx, "INSERT INTO event_images(event_id, image_type, data) VALUES (?, ?, ?)", e.ID, e.ImageType, data)
		if err != nil {
			return Event{}, err
		}
	}
	_, err = tx.ExecContext(ctx, "UPDATE issues SET updated_ms = ? WHERE id = ?", e.CreatedAt.UnixMilli(), e.IssueID)
	if err != nil {
		return Event{}, err
	}
	return e, tx.Commit()
}

// ----------------------------------------

// Image はチケットと履歴の両方の番号が一致する添付画像を取得します。
//
// # 引数
//
//   - ctx（context.Context） 操作の期限と中断の制御
//   - issueID（int64） チケット番号
//   - eventID（int64） 履歴の番号
//
// # 返り値
//
//   - string 画像形式。未検出の場合は空文字列
//   - []byte 画像本体。未検出の場合は nil
//   - error 権限不足、未検出を示す ErrNotFound または読み取りエラー
func (s *Store) Image(ctx context.Context, issueID, eventID int64) (string, []byte, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return "", nil, err
	}
	defer tx.Rollback()
	if _, err := issueAccess(ctx, tx, issueID); err != nil {
		return "", nil, err
	}
	var imageType string
	var data []byte
	err = tx.QueryRowContext(ctx, `
		SELECT i.image_type, i.data FROM event_images i JOIN events e ON e.id = i.event_id
		WHERE e.issue_id = ? AND e.id = ?`, issueID, eventID).Scan(&imageType, &data)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil, ErrNotFound
	}
	return imageType, data, err
}

// Events はチケットに関する更新とコメントの履歴を新しい順に取得します。
//
// # 引数
//
//   - ctx（context.Context） 操作の期限と中断の制御
//   - issueID（int64） チケット番号
//
// # 返り値
//
//   - []Event 履歴一覧
//   - error 権限不足、未検出または読み取りエラー
func (s *Store) Events(ctx context.Context, issueID int64) ([]Event, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err := issueAccess(ctx, tx, issueID); err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT e.id, e.issue_id, e.actor, e.kind, e.body, e.minutes, e.created_ms, COALESCE(i.image_type, '')
		FROM events e LEFT JOIN event_images i ON i.event_id = e.id
		WHERE e.issue_id = ? ORDER BY e.id DESC`, issueID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	events := []Event{}
	for rows.Next() {
		var e Event
		var created int64
		if err := rows.Scan(&e.ID, &e.IssueID, &e.Actor, &e.Kind, &e.Body, &e.Minutes, &created, &e.ImageType); err != nil {
			return nil, err
		}
		e.CreatedAt = time.UnixMilli(created).UTC()
		events = append(events, e)
	}
	return events, rows.Err()
}
