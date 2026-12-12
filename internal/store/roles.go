package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// 既存プロジェクトの参加者を推測せず、システム管理者が明示的に参加者を指定します。
const schemaV5 = `
CREATE TABLE roles (
	id INTEGER PRIMARY KEY,
	name TEXT NOT NULL COLLATE NOCASE UNIQUE,
	permissions TEXT NOT NULL CHECK(json_valid(permissions)),
	version INTEGER NOT NULL DEFAULT 1
);
INSERT INTO roles(id, name, permissions) VALUES
	(1, 'プロジェクト管理者', '["view","project","members","create","edit","comment","time","attach"]'),
	(2, '開発者', '["view","create","edit","comment","time","attach"]'),
	(3, '報告者', '["view","create","comment","attach"]'),
	(4, '閲覧者', '["view"]');

CREATE TABLE memberships (
	project_id INTEGER NOT NULL REFERENCES projects(id),
	user_id INTEGER NOT NULL REFERENCES accounts(id),
	role_id INTEGER NOT NULL REFERENCES roles(id),
	PRIMARY KEY(project_id, user_id, role_id)
);
CREATE INDEX memberships_user ON memberships(user_id, project_id);

CREATE TABLE user_groups (
	id INTEGER PRIMARY KEY,
	name TEXT NOT NULL COLLATE NOCASE UNIQUE,
	version INTEGER NOT NULL DEFAULT 1
);
CREATE TABLE group_users (
	group_id INTEGER NOT NULL REFERENCES user_groups(id) ON DELETE CASCADE,
	user_id INTEGER NOT NULL REFERENCES accounts(id),
	PRIMARY KEY(group_id, user_id)
);
CREATE INDEX group_users_user ON group_users(user_id, group_id);
CREATE TABLE group_memberships (
	project_id INTEGER NOT NULL REFERENCES projects(id),
	group_id INTEGER NOT NULL REFERENCES user_groups(id) ON DELETE CASCADE,
	role_id INTEGER NOT NULL REFERENCES roles(id),
	PRIMARY KEY(project_id, group_id, role_id)
);
CREATE INDEX group_memberships_group ON group_memberships(group_id, project_id);

CREATE VIEW effective_memberships AS
	SELECT project_id, user_id, role_id FROM memberships
	UNION
	SELECT gm.project_id, gu.user_id, gm.role_id FROM group_memberships gm
	JOIN group_users gu ON gu.group_id = gm.group_id;

PRAGMA user_version = 5;
`

var allPermissions = []string{"view", "project", "members", "create", "edit", "comment", "time", "attach"}

// ----------------------------------------

// readRoles は役割を番号順に読み込み、権限の配列を復元します。
//
// # 引数
//
//   - ctx（context.Context） 操作の期限と中断の制御
//   - tx（*sql.Tx） 役割を照会するトランザクション
//
// # 返り値
//
//   - []Role 役割の一覧
//   - error 読み取りまたは復元のエラー
func readRoles(ctx context.Context, tx *sql.Tx) ([]Role, error) {
	rows, err := tx.QueryContext(ctx, "SELECT id, name, permissions, version, assignable FROM roles ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	roles := []Role{}
	for rows.Next() {
		var r Role
		var data []byte
		if err := rows.Scan(&r.ID, &r.Name, &data, &r.Version, &r.Assignable); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(data, &r.Permissions); err != nil {
			return nil, err
		}
		roles = append(roles, r)
	}
	return roles, rows.Err()
}

// Roles は役割の選択肢と付与される権限を取得します。
//
// # 引数
//
//   - ctx（context.Context） 認証済み利用者と操作の期限
//
// # 返り値
//
//   - []Role 全プロジェクトに共通の役割
//   - error 認証または読み取りのエラー
func (s *Store) Roles(ctx context.Context) ([]Role, error) {
	if _, ok := Current(ctx); !ok {
		return nil, ErrForbidden
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err := currentAccount(ctx, tx); err != nil {
		return nil, err
	}
	return readRoles(ctx, tx)
}

// SaveRole はシステム管理者による役割の登録と更新を行います。役割番号 1 は固定です。
//
// # 引数
//
//   - ctx（context.Context） 認証済み利用者と操作の期限
//   - r（Role） 保存内容。番号 0 は新規登録、既存の役割は現在の版を指定
//
// # 返り値
//
//   - Role 保存後の役割
//   - error 権限不足、入力の不備、未検出、競合または保存のエラー
func (s *Store) SaveRole(ctx context.Context, r Role) (Role, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Role{}, err
	}
	defer tx.Rollback()
	if err := checkAdmin(ctx, tx); err != nil {
		return Role{}, err
	}
	if r.ID == 1 {
		return Role{}, ErrForbidden
	}

	// ----------------------------------------

	r.Name = strings.TrimSpace(r.Name)
	if err := validateText("ロール名", r.Name, true, 80); err != nil {
		return Role{}, err
	}
	if strings.ContainsAny(r.Name, "\r\n") {
		return Role{}, fmt.Errorf("%w。ロール名に改行を含めることはできません", ErrInvalid)
	}
	if !slices.Contains(r.Permissions, "view") {
		return Role{}, fmt.Errorf("%w。閲覧権限が必要です", ErrInvalid)
	}
	for n, permission := range r.Permissions {
		if !slices.Contains(allPermissions, permission) || slices.Contains(r.Permissions[:n], permission) {
			return Role{}, fmt.Errorf("%w。不明または重複した権限があります", ErrInvalid)
		}
	}
	raw, err := json.Marshal(r.Permissions)
	if err != nil {
		return Role{}, err
	}
	var duplicate bool
	err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM roles WHERE name = ? AND id <> ?)", r.Name, r.ID).Scan(&duplicate)
	if err != nil {
		return Role{}, err
	}
	if duplicate {
		return Role{}, fmt.Errorf("%w。同じ名前のロールがあります", ErrInvalid)
	}

	// ----------------------------------------

	if r.ID == 0 {
		err = tx.QueryRowContext(ctx, "INSERT INTO roles(name, permissions, assignable) VALUES (?, ?, ?) RETURNING id, version",
			r.Name, string(raw), r.Assignable).Scan(&r.ID, &r.Version)
	} else {
		version, readErr := readVersion(ctx, tx, "SELECT version FROM roles WHERE id = ?", r.ID)
		if readErr != nil {
			return Role{}, readErr
		}
		if version != r.Version {
			return Role{}, ErrConflict
		}
		err = tx.QueryRowContext(ctx, "UPDATE roles SET name = ?, permissions = ?, assignable = ?, version = version + 1 WHERE id = ? RETURNING version",
			r.Name, string(raw), r.Assignable, r.ID).Scan(&r.Version)
	}
	if err != nil {
		return Role{}, err
	}
	return r, tx.Commit()
}

// ----------------------------------------

// Memberships は参加者管理権限を確認し、各利用者に付与した役割を取得します。
//
// # 引数
//
//   - ctx（context.Context） 認証済み利用者と操作の期限
//   - projectID（int64） プロジェクト番号
//
// # 返り値
//
//   - []Membership 無効化された利用者を含む参加者と役割の一覧
//   - error 権限不足、未検出または読み取りエラー
func (s *Store) Memberships(ctx context.Context, projectID int64) ([]Membership, error) {
	return s.listMemberships(ctx, projectID, false)
}

// GroupMemberships はプロジェクトに直接参加するグループとその役割を取得します。
//
// # 引数
//
//   - ctx（context.Context） 認証済み利用者と操作の期限
//   - projectID（int64） プロジェクト番号
//
// # 返り値
//
//   - []Membership グループ番号を UserID に格納した参加情報の一覧
//   - error 権限不足、未検出または読み取りエラー
func (s *Store) GroupMemberships(ctx context.Context, projectID int64) ([]Membership, error) {
	return s.listMemberships(ctx, projectID, true)
}

// listMemberships は直接割り当てられた役割を対象ごとに集約します。
//
// # 引数
//
//   - ctx（context.Context） 認証済み利用者と操作の期限
//   - projectID（int64） プロジェクト番号
//   - group（bool） グループを取得するときは真、個人の場合は偽
//
// # 返り値
//
//   - []Membership 対象の番号と役割の一覧
//   - error 権限不足、未検出または読み取りエラー
func (s *Store) listMemberships(ctx context.Context, projectID int64, group bool) ([]Membership, error) {
	if _, ok := Current(ctx); !ok {
		return nil, ErrForbidden
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err := projectAccess(ctx, tx, projectID, "members"); err != nil {
		return nil, err
	}
	query := "SELECT user_id, role_id FROM memberships WHERE project_id = ? ORDER BY user_id, role_id"
	if group {
		query = "SELECT group_id, role_id FROM group_memberships WHERE project_id = ? ORDER BY group_id, role_id"
	}
	rows, err := tx.QueryContext(ctx, query, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Membership{}
	for rows.Next() {
		var userID, roleID int64
		if err := rows.Scan(&userID, &roleID); err != nil {
			return nil, err
		}
		if len(list) == 0 || list[len(list)-1].UserID != userID {
			list = append(list, Membership{UserID: userID})
		}
		member := &list[len(list)-1]
		member.RoleIDs = append(member.RoleIDs, roleID)
	}
	return list, rows.Err()
}

// SetMembership は１人に付与する役割を一括で置き換えます。
// システム管理者以外は、自分自身や自分の権限を超える役割の割り当てを変更できません。
//
// # 引数
//
//   - ctx（context.Context） 認証済み利用者と操作の期限
//   - projectID（int64） プロジェクト番号
//   - userID（int64） 対象の利用者番号
//   - roleIDs（[]int64） 付与する役割番号。空なら参加を解除
//   - previousRoleIDs（[]int64） 編集開始時に本人に直接付与されていた役割番号。新規参加は空の配列
//
// # 返り値
//
//   - error 権限不足、未検出、入力の不備、直接付与された役割の競合または保存のエラー
func (s *Store) SetMembership(ctx context.Context, projectID, userID int64, roleIDs, previousRoleIDs []int64) error {
	return s.setMembership(ctx, projectID, userID, roleIDs, previousRoleIDs, false)
}

// SetGroupMembership は管理者によるグループ単位の参加と役割の変更を行います。
//
// # 引数
//
//   - ctx（context.Context） 認証済み利用者と操作の期限
//   - projectID（int64） プロジェクト番号
//   - groupID（int64） 対象のグループ番号
//   - roleIDs（[]int64） 付与する役割番号。空なら参加を解除
//   - previousRoleIDs（[]int64） 編集開始時にグループに付与されていた役割番号。新規参加は空の配列
//
// # 返り値
//
//   - error 権限不足、未検出、入力の不備、グループの役割の競合または保存のエラー
func (s *Store) SetGroupMembership(ctx context.Context, projectID, groupID int64, roleIDs, previousRoleIDs []int64) error {
	return s.setMembership(ctx, projectID, groupID, roleIDs, previousRoleIDs, true)
}

// setMembership は利用者またはグループに直接付与する役割を検証し、一括で確定します。
//
// # 引数
//
//   - ctx（context.Context） 認証済み利用者と操作の期限
//   - projectID（int64） プロジェクト番号
//   - targetID（int64） 利用者またはグループの番号
//   - roleIDs（[]int64） 付与する役割番号。空なら参加を解除
//   - previousRoleIDs（[]int64） 編集開始時に直接付与されていた役割番号。順不同で新規参加は空の配列
//   - group（bool） グループの場合は真、個人の場合は偽
//
// # 返り値
//
//   - error 権限不足、未検出、入力の不備、役割の競合または保存のエラー
func (s *Store) setMembership(ctx context.Context, projectID, targetID int64, roleIDs, previousRoleIDs []int64, group bool) error {
	if _, ok := Current(ctx); !ok {
		return ErrForbidden
	}
	if previousRoleIDs == nil {
		return fmt.Errorf("%w。変更前のロールを指定してください", ErrInvalid)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	access, err := projectAccess(ctx, tx, projectID, "members")
	if err != nil {
		return err
	}
	if !access.account.Admin {
		if err := access.checkMembershipChange(ctx, tx, projectID, targetID, group, roleIDs); err != nil {
			return err
		}
	}
	check := "SELECT active FROM accounts WHERE id = ?"
	current := "SELECT json_group_array(role_id ORDER BY role_id) FROM memberships WHERE project_id = ? AND user_id = ?"
	remove := "DELETE FROM memberships WHERE project_id = ? AND user_id = ?"
	insert := "INSERT INTO memberships(project_id, user_id, role_id) VALUES (?, ?, ?)"
	if group {
		check = "SELECT 1 FROM user_groups WHERE id = ?"
		current = "SELECT json_group_array(role_id ORDER BY role_id) FROM group_memberships WHERE project_id = ? AND group_id = ?"
		remove = "DELETE FROM group_memberships WHERE project_id = ? AND group_id = ?"
		insert = "INSERT INTO group_memberships(project_id, group_id, role_id) VALUES (?, ?, ?)"
	}
	var active bool
	err = tx.QueryRowContext(ctx, check, targetID).Scan(&active)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}

	// ----------------------------------------

	// 間接的な権限は含めず、置き換える対象だけを同じトランザクション内で照合します。
	var raw []byte
	if err := tx.QueryRowContext(ctx, current, projectID, targetID).Scan(&raw); err != nil {
		return err
	}
	var assigned []int64
	if err := json.Unmarshal(raw, &assigned); err != nil {
		return err
	}
	expected := slices.Clone(previousRoleIDs)
	slices.Sort(expected)
	if !slices.Equal(expected, assigned) {
		return ErrConflict
	}
	if !active && len(roleIDs) > 0 {
		return fmt.Errorf("%w。無効な利用者にはロールを割り当てられません", ErrInvalid)
	}

	// ----------------------------------------

	roles, err := readRoles(ctx, tx)
	if err != nil {
		return err
	}
	available := make(map[int64]Role, len(roles))
	for _, role := range roles {
		available[role.ID] = role
	}
	seen := make(map[int64]bool)
	for _, id := range roleIDs {
		role, ok := available[id]
		if !ok || seen[id] {
			return fmt.Errorf("%w。ロール番号が存在しないか重複しています", ErrInvalid)
		}
		if !access.allows(role.Permissions...) {
			return ErrForbidden
		}
		seen[id] = true
	}

	// ----------------------------------------

	if _, err := tx.ExecContext(ctx, remove, projectID, targetID); err != nil {
		return err
	}
	for _, id := range roleIDs {
		if _, err := tx.ExecContext(ctx, insert, projectID, targetID, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}
