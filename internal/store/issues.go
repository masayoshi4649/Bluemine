package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// ----------------------------------------

var (
	kinds      = map[string]string{"task": "タスク", "bug": "バグ", "feature": "機能"}
	statuses   = map[string]string{"todo": "未着手", "doing": "進行中", "review": "レビュー中", "done": "完了"}
	priorities = map[string]string{"low": "低", "normal": "通常", "high": "高", "urgent": "緊急"}
)

// validateText は必須入力、文字コード、上限文字数を確認します。
//
// # 引数
//
//   - label（string） 項目名
//   - value（string） 入力値
//   - required（bool） 必須指定
//   - limit（int） 許容する最大文字数
//
// # 返り値
//
//   - error 入力エラー
func validateText(label, value string, required bool, limit int) error {
	switch {
	case required && strings.TrimSpace(value) == "":
		return fmt.Errorf("%w。%sは必須です", ErrInvalid, label)
	case !utf8.ValidString(value) || strings.ContainsRune(value, 0):
		return fmt.Errorf("%w。%sに使用できない文字があります", ErrInvalid, label)
	case utf8.RuneCountInString(value) > limit:
		return fmt.Errorf("%w。%sは%d文字以内で入力してください", ErrInvalid, label, limit)
	}
	return nil
}

// validateIssue はチケットの入力を検証し、余分な空白と未指定のリストを整えます。
//
// # 引数
//
//   - i（*Issue） 保存対象のチケット
//
// # 返り値
//
//   - error 入力エラー
func validateIssue(i *Issue) error {
	i.Title = strings.TrimSpace(i.Title)
	i.Assignee = strings.TrimSpace(i.Assignee)
	i.AssigneeGroupName = ""
	if i.AssigneeGroupID < 0 || i.AssigneeGroupID != 0 && i.Assignee != "" {
		return fmt.Errorf("%w。担当者は個人またはグループのどちらかを指定してください", ErrInvalid)
	}
	if err := validateText("件名", i.Title, true, 200); err != nil {
		return err
	}
	if err := validateText("説明", i.Description, false, 10000); err != nil {
		return err
	}
	if err := validateText("担当者", i.Assignee, false, 80); err != nil {
		return err
	}
	if kinds[i.Kind] == "" || statuses[i.Status] == "" || priorities[i.Priority] == "" {
		return fmt.Errorf("%w。種別、状態、優先度を選択してください", ErrInvalid)
	}

	// ----------------------------------------

	for _, date := range []string{i.Start, i.Due} {
		if date != "" {
			if d, err := time.Parse(time.DateOnly, date); err != nil || d.Year() == 0 {
				return fmt.Errorf("%w。日付は年4桁、月2桁、日2桁の形式で指定してください", ErrInvalid)
			}
		}
	}
	if i.Start != "" && i.Due != "" && i.Start > i.Due {
		return fmt.Errorf("%w。期日は開始日以降にしてください", ErrInvalid)
	}

	// ----------------------------------------

	if len(i.Checks) > 100 {
		return fmt.Errorf("%w。チェック項目は100件以内で入力してください", ErrInvalid)
	}
	// 呼び出し元のチェック項目を直接書き換えないようにコピーします。
	i.Checks = append([]Check{}, i.Checks...)
	for j := range i.Checks {
		i.Checks[j].Text = strings.TrimSpace(i.Checks[j].Text)
		if err := validateText("チェック項目", i.Checks[j].Text, true, 200); err != nil {
			return err
		}
	}
	return nil
}

// ----------------------------------------

const issueSelect = `
	SELECT i.id, i.project_id, COALESCE(i.parent_id, 0), i.title, i.description, i.kind, i.status, i.priority, i.assignee,
		COALESCE(i.assignee_user_id, 0), COALESCE(i.assignee_group_id, 0), COALESCE(g.name, ''),
		i.start_date, i.due_date, i.checks, i.version, i.updated_ms,
		COALESCE((SELECT SUM(e.minutes) FROM events e WHERE e.issue_id = i.id), 0)
	FROM issues i LEFT JOIN user_groups g ON g.id = i.assignee_group_id`

// scanIssue は１行を読み、日時とチェック項目を復元します。
//
// # 引数
//
//   - row（interface{ Scan(...any) error }） 読み取り対象の１行
//
// # 返り値
//
//   - Issue 復元したチケット
//   - error 読み取りまたは復元のエラー
func scanIssue(row interface{ Scan(...any) error }) (Issue, error) {
	var i Issue
	var updated int64
	var checks string
	err := row.Scan(&i.ID, &i.ProjectID, &i.ParentID, &i.Title, &i.Description, &i.Kind, &i.Status, &i.Priority,
		&i.Assignee, &i.AssigneeUserID, &i.AssigneeGroupID, &i.AssigneeGroupName, &i.Start, &i.Due, &checks, &i.Version, &updated, &i.Minutes)
	if errors.Is(err, sql.ErrNoRows) {
		return Issue{}, ErrNotFound
	}
	if err != nil {
		return Issue{}, err
	}
	i.UpdatedAt = time.UnixMilli(updated).UTC()
	if err := json.Unmarshal([]byte(checks), &i.Checks); err != nil {
		return Issue{}, err
	}
	return i, nil
}

// Issue は指定した番号のチケットを取得します。
//
// # 引数
//
//   - ctx（context.Context） 操作の期限と中断の制御
//   - id（int64） チケット番号
//
// # 返り値
//
//   - Issue 取得したチケット
//   - error 権限不足、未検出または読み取りエラー
func (s *Store) Issue(ctx context.Context, id int64) (Issue, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return Issue{}, err
	}
	defer tx.Rollback()
	if _, err := issueAccess(ctx, tx, id); err != nil {
		return Issue{}, err
	}
	return scanIssue(tx.QueryRowContext(ctx, issueSelect+" WHERE i.id = ?", id))
}

// Issues は指定したプロジェクトの全チケットを番号の降順に取得します。
//
// # 引数
//
//   - ctx（context.Context） 操作の期限と中断の制御
//   - projectID（int64） プロジェクト番号
//
// # 返り値
//
//   - []Issue チケット一覧
//   - error 権限不足、未検出または読み取りエラー
func (s *Store) Issues(ctx context.Context, projectID int64) ([]Issue, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err := projectAccess(ctx, tx, projectID); err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, issueSelect+" WHERE i.project_id = ? ORDER BY i.id DESC", projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	issues := []Issue{}
	for rows.Next() {
		i, err := scanIssue(rows)
		if err != nil {
			return nil, err
		}
		issues = append(issues, i)
	}
	return issues, rows.Err()
}

// ----------------------------------------

// validateParent は親候補の所属を確認し、既存チケットの子孫を親にする変更を防ぎます。
//
// # 引数
//
//   - ctx（context.Context） 操作の期限と中断の制御
//   - tx（*sql.Tx） チケットを保存するトランザクション
//   - i（Issue） 保存予定のチケット。ParentID が 0 の場合は親なし
//
// # 返り値
//
//   - error 親の指定または読み取りのエラー
func validateParent(ctx context.Context, tx *sql.Tx, i Issue) error {
	if i.ParentID == 0 {
		return nil
	}
	if i.ParentID == i.ID {
		return fmt.Errorf("%w。自分自身を親チケットには指定できません", ErrInvalid)
	}
	var projectID int64
	err := tx.QueryRowContext(ctx, "SELECT project_id FROM issues WHERE id = ?", i.ParentID).Scan(&projectID)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("%w。親チケットが見つかりません", ErrInvalid)
	}
	if err != nil {
		return err
	}
	if projectID != i.ProjectID {
		return fmt.Errorf("%w。同じプロジェクトの親チケットを指定してください", ErrInvalid)
	}
	if i.ID == 0 {
		return nil
	}

	// ----------------------------------------

	// 親候補から上へたどります。UNION は同じ番号の再訪を除き、深さに依存せず終了します。
	var cycle bool
	err = tx.QueryRowContext(ctx, `
		WITH RECURSIVE ancestors(id) AS (
			VALUES (?)
			UNION
			SELECT i.parent_id FROM issues i JOIN ancestors a ON i.id = a.id
			WHERE i.parent_id IS NOT NULL
		)
		SELECT EXISTS(SELECT 1 FROM ancestors WHERE id = ?)`, i.ParentID, i.ID).Scan(&cycle)
	if err != nil {
		return err
	}
	if cycle {
		return fmt.Errorf("%w。親子関係が循環するため、子孫を親チケットには指定できません", ErrInvalid)
	}
	return nil
}

// SaveIssue は版と所属を確認し、チケットの保存と履歴の追加を同時に確定します。
//
// # 引数
//
//   - ctx（context.Context） 操作の期限と中断の制御
//   - i（Issue） 保存対象のチケット。ID が 0 の場合は新規作成
//   - actor（string） 内部処理用の記録者。認証時は利用者の表示名を使う
//
// # 返り値
//
//   - Issue 保存後のチケット。変更がなければ履歴と版を増やさず現行値を返す
//   - error 権限不足、入力、競合または保存のエラー
func (s *Store) SaveIssue(ctx context.Context, i Issue, actor string) (Issue, error) {
	if err := validateIssue(&i); err != nil {
		return Issue{}, err
	}
	checks, err := json.Marshal(i.Checks)
	if err != nil {
		return Issue{}, err
	}

	// ----------------------------------------

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Issue{}, err
	}
	defer tx.Rollback()
	var access accessRights
	if i.ID == 0 {
		access, err = projectAccess(ctx, tx, i.ProjectID, "create")
	} else {
		access, err = issueAccess(ctx, tx, i.ID, "edit")
	}
	if err != nil {
		return Issue{}, err
	}
	if access.account.ID != 0 {
		actor = access.account.Name
	}
	if err := validateText("記録者", actor, true, 80); err != nil {
		return Issue{}, err
	}

	// ----------------------------------------

	event := Event{Actor: actor, Kind: "create", Body: "チケットを作成しました"}
	var old Issue
	i.Minutes = 0
	if i.ID != 0 {
		old, err = scanIssue(tx.QueryRowContext(ctx, issueSelect+" WHERE i.id = ?", i.ID))
		if err != nil {
			return Issue{}, err
		}
		if old.ProjectID != i.ProjectID {
			return Issue{}, fmt.Errorf("%w。所属プロジェクトは変更できません", ErrInvalid)
		}
		if old.Version != i.Version {
			return Issue{}, ErrConflict
		}
		i.Minutes = old.Minutes
	}
	if err := s.resolveAssignee(ctx, tx, &i, old); err != nil {
		return Issue{}, err
	}
	if i.ID == 0 {
		if i.ParentID != 0 {
			event.Body += fmt.Sprintf("（親チケット #%d）", i.ParentID)
		}
		if i.AssigneeGroupID != 0 {
			event.Body += "（担当 " + assigneeLabel(i) + "）"
		}
	} else {
		event.Kind = "update"
		event.Body = describeChanges(old, i)
		if event.Body == "" {
			return old, nil
		}
	}
	if old.ParentID != i.ParentID {
		if err := validateParent(ctx, tx, i); err != nil {
			return Issue{}, err
		}
	}

	// ----------------------------------------

	i.UpdatedAt = time.Now().UTC().Truncate(time.Millisecond)
	args := []any{i.Title, i.Description, i.Kind, i.Status, i.Priority, i.Assignee,
		i.Start, i.Due, string(checks), i.UpdatedAt.UnixMilli(), i.ParentID, i.AssigneeGroupID, i.AssigneeUserID}
	if i.ID == 0 {
		err = tx.QueryRowContext(ctx, `
			INSERT INTO issues(title, description, kind, status, priority, assignee, start_date, due_date, checks, updated_ms, parent_id, assignee_group_id, assignee_user_id, project_id)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NULLIF(?, 0), NULLIF(?, 0), NULLIF(?, 0), ?) RETURNING id, version`,
			append(args, i.ProjectID)...).Scan(&i.ID, &i.Version)
	} else {
		err = tx.QueryRowContext(ctx, `
			UPDATE issues SET title = ?, description = ?, kind = ?, status = ?, priority = ?, assignee = ?,
				start_date = ?, due_date = ?, checks = ?, updated_ms = ?, parent_id = NULLIF(?, 0), assignee_group_id = NULLIF(?, 0), assignee_user_id = NULLIF(?, 0), version = version + 1
			WHERE id = ? RETURNING version`, append(args, i.ID)...).Scan(&i.Version)
	}
	if err != nil {
		return Issue{}, err
	}
	event.IssueID = i.ID
	event.CreatedAt = i.UpdatedAt
	if err := insertEvent(ctx, tx, &event); err != nil {
		return Issue{}, err
	}
	return i, tx.Commit()
}
