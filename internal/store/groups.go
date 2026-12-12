package store

import (
	"context"
	"fmt"
	"strings"
)

// Group はプロジェクトにまとめて参加する利用者の集合です。
type Group struct {
	Assignable bool    `json:"assignable"`
	ID         int64   `json:"id"`
	Name       string  `json:"name"`
	UserIDs    []int64 `json:"userIds"`
	Version    int64   `json:"version"`
}

// Groups はシステム管理者に、空のグループを含めてグループごとの利用者を返します。
//
// # 引数
//   - ctx（context.Context）認証済みの操作者
//
// # 返り値
//   - []Group グループ一覧
//   - error 権限または取得時のエラー
func (s *Store) Groups(ctx context.Context) ([]Group, error) {
	if err := checkAdmin(ctx, s.db); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT g.id,g.name,g.version,g.assignable,COALESCE(gu.user_id,0)
 FROM user_groups g LEFT JOIN group_users gu ON gu.group_id=g.id ORDER BY g.id,gu.user_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	groups := []Group{}
	for rows.Next() {
		var g Group
		var uid int64
		if err := rows.Scan(&g.ID, &g.Name, &g.Version, &g.Assignable, &uid); err != nil {
			return nil, err
		}
		if len(groups) == 0 || groups[len(groups)-1].ID != g.ID {
			g.UserIDs = []int64{}
			groups = append(groups, g)
		}
		if uid > 0 {
			current := &groups[len(groups)-1]
			current.UserIDs = append(current.UserIDs, uid)
		}
	}
	return groups, rows.Err()
}

// ----------------------------------------

// SaveGroup は管理者によるグループ名と所属者の変更を一括で確定します。
//
// # 引数
//   - ctx（context.Context）操作者と処理の期限
//   - g（Group）グループと利用者番号。番号が 0 のグループは新規登録
//
// # 返り値
//   - Group 保存後のグループ
//   - error 権限、入力、版の競合または保存時のエラー
func (s *Store) SaveGroup(ctx context.Context, g Group) (Group, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Group{}, err
	}
	defer tx.Rollback()
	if err := checkAdmin(ctx, tx); err != nil {
		return Group{}, err
	}
	g.Name = strings.TrimSpace(g.Name)
	if err := validateText("グループ名", g.Name, true, 80); err != nil {
		return Group{}, err
	}
	if strings.ContainsAny(g.Name, "\r\n") {
		return Group{}, ErrInvalid
	}
	var duplicate bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM user_groups WHERE name=? AND id<>?)", g.Name, g.ID).Scan(&duplicate); err != nil {
		return Group{}, err
	}
	if duplicate {
		return Group{}, fmt.Errorf("%w。同名のグループがあります", ErrInvalid)
	}
	if g.ID == 0 {
		err = tx.QueryRowContext(ctx, "INSERT INTO user_groups(name,assignable) VALUES (?,?) RETURNING id,version", g.Name, g.Assignable).Scan(&g.ID, &g.Version)
	} else {
		version, err := readVersion(ctx, tx, "SELECT version FROM user_groups WHERE id=?", g.ID)
		if err != nil {
			return Group{}, err
		}
		if version != g.Version {
			return Group{}, ErrConflict
		}
		if err := tx.QueryRowContext(ctx, "UPDATE user_groups SET name=?,assignable=?,version=version+1 WHERE id=? RETURNING version", g.Name, g.Assignable, g.ID).Scan(&g.Version); err != nil {
			return Group{}, err
		}
		_, err = tx.ExecContext(ctx, "DELETE FROM group_users WHERE group_id=?", g.ID)
		if err != nil {
			return Group{}, err
		}
	}
	if err != nil {
		return Group{}, err
	}

	// ----------------------------------------

	seen := map[int64]bool{}
	for _, uid := range g.UserIDs {
		if seen[uid] || uid < 1 {
			return Group{}, ErrInvalid
		}
		seen[uid] = true
		result, err := tx.ExecContext(ctx, "INSERT INTO group_users(group_id,user_id) SELECT ?,id FROM accounts WHERE id=?", g.ID, uid)
		if err != nil {
			return Group{}, err
		}
		if count, err := result.RowsAffected(); err != nil || count != 1 {
			return Group{}, fmt.Errorf("%w。利用者が存在しません", ErrInvalid)
		}
	}
	return g, tx.Commit()
}
