package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
)

// accessRights は単一トランザクションで確認した利用者と実効権限です。
type accessRights struct {
	account     Account
	version     int64
	permissions []string
}

// currentAccount は処理時点の利用者を照会し、無効化や認証後の版の変更を検出します。
//
// # 引数
//
//   - ctx（context.Context） 操作する利用者と処理の制御
//   - tx（*sql.Tx） 操作と権限の確認を同時に行うトランザクション
//
// # 返り値
//
//   - Account 認証に使う情報を除いた最新の利用者。初期化前の内部処理では番号 0 の管理者
//   - error 利用者の失効または読み取りエラー
func currentAccount(ctx context.Context, tx *sql.Tx) (Account, error) {
	current, ok := Current(ctx)
	if !ok {
		// 利用者を登録する前の内部処理だけが認証を省略できます。
		var ready bool
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM accounts)").Scan(&ready); err != nil {
			return Account{}, err
		}
		if ready {
			return Account{}, ErrForbidden
		}
		return Account{Admin: true, CanCreate: true, Active: true}, nil
	}
	var a Account
	err := tx.QueryRowContext(ctx, `
		SELECT id, login, name, admin, can_create, active, version FROM accounts
		WHERE id = ? AND active = 1 AND version = ?`, current.ID, current.Version).
		Scan(&a.ID, &a.Login, &a.Name, &a.Admin, &a.CanCreate, &a.Active, &a.Version)
	if errors.Is(err, sql.ErrNoRows) {
		return Account{}, ErrForbidden
	}
	return a, err
}

// allows は指定した操作の権限をすべて持つか確認します。
//
// # 引数
//
//   - required（...string） 必要な権限。指定なしの場合は制限なし
//
// # 返り値
//
//   - bool すべての操作が可能な場合は真
func (a accessRights) allows(required ...string) bool {
	for _, permission := range required {
		if !slices.Contains(a.permissions, permission) {
			return false
		}
	}
	return true
}

// ----------------------------------------

// permissionsFor は利用者に直接またはグループ経由で付与された権限の和集合を取得します。
//
// # 引数
//
//   - ctx（context.Context） 処理の制御
//   - tx（*sql.Tx） 権限を照会するトランザクション
//   - projectID（int64） プロジェクト番号
//   - userID（int64） 対象の利用者番号
//
// # 返り値
//
//   - []string 重複しない権限の一覧。参加していない場合は空
//   - error 読み取りエラー
func permissionsFor(ctx context.Context, tx *sql.Tx, projectID, userID int64) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT DISTINCT j.value FROM effective_memberships m
		JOIN roles r ON r.id = m.role_id JOIN json_each(r.permissions) j
		WHERE m.project_id = ? AND m.user_id = ?`, projectID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var permissions []string
	for rows.Next() {
		var permission string
		if err := rows.Scan(&permission); err != nil {
			return nil, err
		}
		permissions = append(permissions, permission)
	}
	return permissions, rows.Err()
}

// projectAccess は対象のプロジェクトに対する閲覧権限と操作別の権限を検証します。
//
// # 引数
//
//   - ctx（context.Context） 操作する利用者と処理の制御
//   - tx（*sql.Tx） 操作と権限の確認を同時に行うトランザクション
//   - projectID（int64） プロジェクト番号
//   - required（...string） 閲覧以外に必要な権限
//
// # 返り値
//
//   - accessRights 確認済みの利用者と権限
//   - error 権限不足、未検出または読み取りエラー
func projectAccess(ctx context.Context, tx *sql.Tx, projectID int64, required ...string) (accessRights, error) {
	a, err := currentAccount(ctx, tx)
	if err != nil {
		return accessRights{}, err
	}
	return verifyAccess(ctx, tx, a, projectID, required)
}

// verifyAccess は認証が有効な利用者について案件の版と実効権限を調べます。
//
// # 引数
//
//   - ctx（context.Context） 処理の制御
//   - tx（*sql.Tx） 操作と権限の確認を同時に行うトランザクション
//   - a（Account） 確認済みの利用者
//   - projectID（int64） プロジェクト番号
//   - required（[]string） 閲覧以外に必要な権限
//
// # 返り値
//
//   - accessRights 利用者、案件の版、実効権限
//   - error 権限不足、未検出または読み取りエラー
func verifyAccess(ctx context.Context, tx *sql.Tx, a Account, projectID int64, required []string) (accessRights, error) {
	version, err := readVersion(ctx, tx, projectVersion, projectID)
	if err != nil {
		return accessRights{}, err
	}
	access := accessRights{account: a, version: version, permissions: allPermissions}
	if !a.Admin {
		access.permissions, err = permissionsFor(ctx, tx, projectID, a.ID)
		if err != nil {
			return accessRights{}, err
		}
	}
	if !access.allows("view") || !access.allows(required...) {
		return accessRights{}, ErrForbidden
	}
	return access, nil
}

// issueAccess は保存済みチケットの実際の所属先を使って操作権限を検証します。
//
// # 引数
//
//   - ctx（context.Context） 操作する利用者と処理の制御
//   - tx（*sql.Tx） 操作と権限の確認を同時に行うトランザクション
//   - issueID（int64） 対象のチケット番号
//   - required（...string） 閲覧以外に必要な権限
//
// # 返り値
//
//   - accessRights 確認済みの利用者と権限
//   - error 権限不足、未検出または読み取りエラー
func issueAccess(ctx context.Context, tx *sql.Tx, issueID int64, required ...string) (accessRights, error) {
	a, err := currentAccount(ctx, tx)
	if err != nil {
		return accessRights{}, err
	}
	var projectID int64
	err = tx.QueryRowContext(ctx, "SELECT project_id FROM issues WHERE id = ?", issueID).Scan(&projectID)
	if errors.Is(err, sql.ErrNoRows) {
		return accessRights{}, ErrNotFound
	}
	if err != nil {
		return accessRights{}, err
	}
	return verifyAccess(ctx, tx, a, projectID, required)
}

// ----------------------------------------

// canManageGroups はシステム管理者権限または管理者の役割の有無を検証します。
//
// # 引数
//
//   - ctx（context.Context） 処理の制御
//   - tx（*sql.Tx） 役割を照会するトランザクション
//   - projectID（int64） 対象のプロジェクト番号
//
// # 返り値
//
//   - bool グループへの役割付与が可能な場合は真
//   - error 読み取りエラー
func (a accessRights) canManageGroups(ctx context.Context, tx *sql.Tx, projectID int64) (bool, error) {
	if a.account.Admin {
		return true, nil
	}
	var manager bool
	err := tx.QueryRowContext(ctx, `
		SELECT EXISTS(SELECT 1 FROM effective_memberships
		WHERE project_id = ? AND user_id = ? AND role_id = 1)`, projectID, a.account.ID).Scan(&manager)
	return manager, err
}

// MemberOptions は参加者の設定に必要なグループと編集できない利用者をまとめます。
type MemberOptions struct {
	ManageGroups  bool
	Groups        []GroupOption
	LockedUserIDs []int64
}

// MemberOptions は参加者管理の権限に応じて候補を絞り、各グループの所属者を公開せずに返します。
//
// # 引数
//   - ctx（context.Context）認証済みの操作者と処理の期限
//   - projectID（int64）参加者を設定するプロジェクトの番号
//
// # 返り値
//   - MemberOptions 操作者に開示できるグループと変更対象から除外する利用者
//   - error 操作者の権限が不足している場合や照会できなかった場合のエラー
func (s *Store) MemberOptions(ctx context.Context, projectID int64) (MemberOptions, error) {
	options := MemberOptions{Groups: []GroupOption{}, LockedUserIDs: []int64{}}
	if _, ok := Current(ctx); !ok {
		return options, ErrForbidden
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return options, err
	}
	defer tx.Rollback()
	access, err := projectAccess(ctx, tx, projectID, "members")
	if err != nil {
		return options, err
	}
	options.ManageGroups, err = access.canManageGroups(ctx, tx, projectID)
	if err != nil {
		return options, err
	}
	if !access.account.Admin {
		options.LockedUserIDs = append(options.LockedUserIDs, access.account.ID)
	}
	if !options.ManageGroups {
		ids, err := access.higherMembers(ctx, tx, projectID, 0)
		if err != nil {
			return options, err
		}
		options.LockedUserIDs = append(options.LockedUserIDs, ids...)
	}

	// ----------------------------------------

	rows, err := tx.QueryContext(ctx, `
        SELECT id, name FROM user_groups g WHERE ? OR EXISTS (
            SELECT 1 FROM group_memberships m WHERE m.project_id = ? AND m.group_id = g.id
        ) ORDER BY g.id`, options.ManageGroups, projectID)
	if err != nil {
		return options, err
	}
	defer rows.Close()
	for rows.Next() {
		var group GroupOption
		if err := rows.Scan(&group.ID, &group.Name); err != nil {
			return options, err
		}
		options.Groups = append(options.Groups, group)
	}
	return options, rows.Err()
}

// higherMembers は操作者の権限を超える参加者を画面と保存処理で同じ条件により判定します。
//
// # 引数
//   - ctx（context.Context）処理の期限
//   - tx（*sql.Tx）操作者の権限を確認したトランザクション
//   - projectID（int64）対象のプロジェクトの番号
//   - targetID（int64）調べる利用者の番号。0 なら全員
//
// # 返り値
//   - []int64 案件の管理者、または所属グループを含め操作者にない権限を持つ利用者の番号
//   - error 権限を比較できない場合のエラー
func (a accessRights) higherMembers(ctx context.Context, tx *sql.Tx, projectID, targetID int64) ([]int64, error) {
	allowed, err := json.Marshal(a.permissions)
	if err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `
        SELECT DISTINCT m.user_id FROM effective_memberships m
        JOIN roles r ON r.id = m.role_id JOIN json_each(r.permissions) j
        WHERE m.project_id = ? AND (? = 0 OR m.user_id = ?)
        AND (m.role_id = 1 OR j.value NOT IN (SELECT value FROM json_each(?)))
        ORDER BY m.user_id`, projectID, targetID, targetID, string(allowed))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// checkMembershipChange はシステム管理者以外による自己昇格や上位権限の剥奪を防ぎます。
//
// # 引数
//
//   - ctx（context.Context） 処理の制御
//   - tx（*sql.Tx） 参加者を更新するトランザクション
//   - projectID（int64） プロジェクト番号
//   - targetID（int64） 対象の利用者またはグループ番号
//   - group（bool） グループに役割を割り当てる場合は真
//   - roleIDs（[]int64） 変更後の役割番号。空なら参加を解除
//
// # 返り値
//
//   - error 権限不足または読み取りエラー
func (a accessRights) checkMembershipChange(ctx context.Context, tx *sql.Tx, projectID, targetID int64, group bool, roleIDs []int64) error {
	if !group && a.account.ID == targetID {
		return ErrForbidden
	}
	manager, err := a.canManageGroups(ctx, tx, projectID)
	if err != nil {
		return err
	}
	if manager {
		return nil
	}
	if group || slices.Contains(roleIDs, 1) {
		return ErrForbidden
	}
	higher, err := a.higherMembers(ctx, tx, projectID, targetID)
	if err != nil {
		return err
	}
	if len(higher) != 0 {
		return ErrForbidden
	}
	return nil
}

// resolveAssignee は変更時に担当者の資格と利用者番号を検証し、グループ名を保存先から取得します。
//
// # 引数
//
//   - ctx（context.Context） 処理の制御
//   - tx（*sql.Tx） チケットを更新するトランザクション
//   - i（*Issue） 変更後の担当者とプロジェクトを含むチケット
//   - old（Issue） 既存のチケット。起票時は零値
//
// # 返り値
//
//   - error 担当者として指定できない場合の入力エラーまたは読み取りエラー
func (s *Store) resolveAssignee(ctx context.Context, tx *sql.Tx, i *Issue, old Issue) error {
	requestedUserID := i.AssigneeUserID
	i.AssigneeUserID = 0
	if old.Assignee == i.Assignee && old.AssigneeGroupID == i.AssigneeGroupID && (requestedUserID == 0 || requestedUserID == old.AssigneeUserID) {
		i.AssigneeUserID = old.AssigneeUserID
		i.AssigneeGroupName = old.AssigneeGroupName
		return nil
	}
	if i.AssigneeGroupID != 0 {
		err := tx.QueryRowContext(ctx, `
			SELECT g.name FROM user_groups g JOIN group_memberships m ON m.group_id = g.id
			JOIN roles r ON r.id = m.role_id JOIN projects p ON p.id = m.project_id
			WHERE p.id = ? AND g.id = ? AND g.assignable = 1 AND r.assignable = 1
			AND COALESCE(p.group_assignment, ?) = 1`,
			i.ProjectID, i.AssigneeGroupID, s.groupAssignmentDefault.Load()).Scan(&i.AssigneeGroupName)
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("%w。このプロジェクトで担当に指定できるグループを選択してください", ErrInvalid)
		}
		return err
	}

	// ----------------------------------------

	if _, ok := Current(ctx); !ok || i.Assignee == "" {
		return nil
	}
	err := tx.QueryRowContext(ctx, `
        SELECT a.id FROM effective_memberships m JOIN accounts a ON a.id = m.user_id
        JOIN roles r ON r.id = m.role_id
        WHERE m.project_id = ? AND a.name = ? AND a.active = 1 AND r.assignable = 1 LIMIT 1`,
		i.ProjectID, i.Assignee).Scan(&i.AssigneeUserID)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && requestedUserID != 0 && requestedUserID != i.AssigneeUserID) {
		return fmt.Errorf("%w。担当者は担当可能なロールを持つ有効な参加者から選択してください", ErrInvalid)
	}
	return err
}

// ----------------------------------------

// visibleProjects は閲覧可能なプロジェクト、実効権限、担当者候補をまとめて取得します。
//
// # 引数
//
//   - ctx（context.Context） 処理の制御
//   - tx（*sql.Tx） 読み取りまたは更新中のトランザクション
//   - a（Account） 有効性を確認済みの利用者
//   - projectID（int64） 取得するプロジェクト番号。0 は全件
//
// # 返り値
//
//   - []Project 作成順のプロジェクト一覧。該当なしの場合は空
//   - error 読み取りまたは復元のエラー
func (s *Store) visibleProjects(ctx context.Context, tx *sql.Tx, a Account, projectID int64) ([]Project, error) {
	var myGroups []byte
	if err := tx.QueryRowContext(ctx, "SELECT json_group_array(group_id ORDER BY group_id) FROM group_users WHERE user_id = ?", a.ID).Scan(&myGroups); err != nil {
		return nil, err
	}
	var groupIDs []int64
	if err := json.Unmarshal(myGroups, &groupIDs); err != nil {
		return nil, err
	}

	// ----------------------------------------

	rows, err := tx.QueryContext(ctx, `
		WITH rights AS (
			SELECT m.project_id, json_group_array(DISTINCT j.value) AS permissions
			FROM effective_memberships m JOIN roles r ON r.id = m.role_id JOIN json_each(r.permissions) j
			WHERE m.user_id = ? GROUP BY m.project_id HAVING MAX(j.value = 'view')
		), eligible AS (
			SELECT DISTINCT m.project_id, a.id, a.name
			FROM effective_memberships m JOIN accounts a ON a.id = m.user_id
			JOIN roles r ON r.id = m.role_id WHERE a.active = 1 AND r.assignable = 1
		), members AS (
			SELECT project_id, json_group_object(name, id) AS ids FROM eligible GROUP BY project_id
		), groups_available AS (
			SELECT m.project_id, json_group_array(DISTINCT json_object('id', g.id, 'name', g.name) ORDER BY g.name) AS options
			FROM group_memberships m JOIN user_groups g ON g.id = m.group_id
			JOIN roles r ON r.id = m.role_id WHERE g.assignable = 1 AND r.assignable = 1 GROUP BY m.project_id
		)
		SELECT p.id, p.name, p.description, p.version, COALESCE(r.permissions, '[]'), COALESCE(m.ids, '{}'),
			p.group_assignment, COALESCE(g.options, '[]')
		FROM projects p LEFT JOIN rights r ON r.project_id = p.id LEFT JOIN members m ON m.project_id = p.id
		LEFT JOIN groups_available g ON g.project_id = p.id
		WHERE (? OR r.project_id IS NOT NULL) AND (? = 0 OR p.id = ?) ORDER BY p.id`, a.ID, a.Admin, projectID, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	projects := []Project{}
	for rows.Next() {
		var p Project
		var rights, members, groups []byte
		if err := rows.Scan(&p.ID, &p.Name, &p.Description, &p.Version, &rights, &members, &p.GroupAssignment, &groups); err != nil {
			return nil, err
		}
		if a.Admin {
			p.Permissions = slices.Clone(allPermissions)
		} else if err := json.Unmarshal(rights, &p.Permissions); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(members, &p.MemberIDs); err != nil {
			return nil, err
		}
		p.Members = make([]string, 0, len(p.MemberIDs))
		for name := range p.MemberIDs {
			p.Members = append(p.Members, name)
		}
		slices.Sort(p.Members)
		p.MyGroupIDs = slices.Clone(groupIDs)
		p.GroupAssignmentEnabled = s.groupAssignmentDefault.Load()
		if p.GroupAssignment != nil {
			p.GroupAssignmentEnabled = *p.GroupAssignment
		}
		p.AssignableGroups = []GroupOption{}
		if p.GroupAssignmentEnabled {
			if err := json.Unmarshal(groups, &p.AssignableGroups); err != nil {
				return nil, err
			}
		}
		projects = append(projects, p)
	}
	return projects, rows.Err()
}
