package web

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/masayoshi4649/Bluemine/internal/store"
	"golang.org/x/crypto/bcrypt"
)

// registerAdministration は初期設定、個人設定、利用者とプロジェクト管理の経路を登録します。
//
// # 引数
//   - なし
//
// # 返り値
//   - なし
func (s *server) registerAdministration() {
	for path, handler := range map[string]http.HandlerFunc{
		"POST /api/setup":       s.setup,
		"POST /api/me/password": s.personal,
		"POST /api/me/token":    s.personal,
		"GET /api/users":        s.users, "POST /api/users": s.users, "PUT /api/users/{user}": s.users,
		"GET /api/groups": s.groups, "POST /api/groups": s.groups, "PUT /api/groups/{group}": s.groups,
		"GET /api/roles": s.roles, "POST /api/roles": s.roles, "PUT /api/roles/{role}": s.roles,
		"GET /api/projects/{project}/members":        s.members,
		"PUT /api/projects/{project}/members/{user}": s.setMembership,
		"PUT /api/projects/{project}/groups/{group}": s.setMembership,
	} {
		s.routes.HandleFunc(path, handler)
	}
}

// hashPassword はバイト数を確認し bcrypt でパスワードをハッシュ化します。
//
// # 引数
//   - password（string）新しいパスワード
//
// # 返り値
//   - string 生成したハッシュ
//   - error 長さの制限または計算時のエラー
func hashPassword(password string) (string, error) {
	if len(password) < 8 || len(password) > 72 || strings.TrimSpace(password) == "" {
		return "", fmt.Errorf("%w。パスワードは空白だけにせず、8〜72 バイトで指定してください", store.ErrInvalid)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(hash), err
}

// setup はループバック経由の初期設定に限り最初の管理者を登録します。
//
// # 引数
//   - w（http.ResponseWriter）応答の送信先
//   - r（*http.Request）最初の管理者の情報
//
// # 返り値
//   - なし
func (s *server) setup(w http.ResponseWriter, r *http.Request) {
	if !s.local || !localHost(r.RemoteAddr) || !localHost(r.Host) {
		respond(w, nil, store.ErrForbidden)
		return
	}
	ready, err := s.db.HasAccounts(r.Context())
	if err != nil {
		respond(w, nil, err)
		return
	}
	if ready {
		problem(w, 409, "初期設定は完了しています。ログインしてください")
		return
	}
	var input struct {
		Login    string `json:"login"`
		Name     string `json:"name"`
		Password string `json:"password"`
	}
	if !decode(w, r, &input) || !s.auth.reserve(w) {
		return
	}
	defer func() { <-s.auth.checks }()
	hash, err := hashPassword(input.Password)
	if err != nil {
		respond(w, nil, err)
		return
	}
	a := store.Account{Login: input.Login, Name: input.Name, Admin: true, CanCreate: true, Active: true, PasswordHash: hash}
	if err := s.db.Bootstrap(r.Context(), []store.Account{a}); err != nil {
		respond(w, nil, err)
		return
	}
	a, err = s.db.AccountByLogin(r.Context(), input.Login)
	if err != nil {
		respond(w, nil, err)
		return
	}
	s.auth.issue(w, r, a)
}

// personal は現在のパスワードを再確認し、パスワードまたは MCP トークンを更新します。
//
// # 引数
//   - w（http.ResponseWriter）応答の送信先
//   - r（*http.Request）本人確認情報と変更内容
//
// # 返り値
//   - なし
func (s *server) personal(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Password    string `json:"password"`
		NewPassword string `json:"newPassword"`
		Issue       bool   `json:"issue"`
	}
	if !decode(w, r, &input) || !s.auth.reserve(w) {
		return
	}
	defer func() { <-s.auth.checks }()
	a, _ := store.Current(r.Context())
	account, err := s.db.SessionAccount(r.Context(), a.ID, a.Version)
	if err != nil {
		respond(w, nil, err)
		return
	}
	if len(input.Password) > 72 || bcrypt.CompareHashAndPassword([]byte(account.PasswordHash), []byte(input.Password)) != nil {
		problem(w, 400, "現在のパスワードを確認してください")
		return
	}
	if r.URL.Path == "/api/me/token" {
		if input.Issue && !s.cfg.MCP.Enabled {
			problem(w, 400, "MCP は無効です。設定を確認してください")
			return
		}
		token, err := s.db.SetToken(r.Context(), input.Issue)
		respond(w, map[string]string{"token": token}, err)
		return
	}
	hash, err := hashPassword(input.NewPassword)
	if err != nil {
		respond(w, nil, err)
		return
	}
	saved, err := s.db.ChangePassword(r.Context(), hash)
	if err != nil {
		respond(w, nil, err)
		return
	}
	s.auth.issue(w, r, saved)
}

// ----------------------------------------

// users はシステム管理者に利用者の一覧と追加・変更を提供します。
//
// # 引数
//   - w（http.ResponseWriter）応答の送信先
//   - r（*http.Request）利用者の一覧取得または保存の要求
//
// # 返り値
//   - なし
func (s *server) users(w http.ResponseWriter, r *http.Request) {
	actor, _ := store.Current(r.Context())
	if !actor.Admin {
		respond(w, nil, store.ErrForbidden)
		return
	}
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		users, err := s.db.Accounts(r.Context(), false)
		respond(w, users, err)
		return
	}
	var input struct {
		store.Account
		Password string `json:"password"`
	}
	if !decode(w, r, &input) {
		return
	}
	a := input.Account
	a.ID = 0
	if r.Method == http.MethodPut {
		a.ID = id(w, r, "user")
		if a.ID == 0 {
			return
		}
		if a.ID == actor.ID && input.Password != "" {
			problem(w, 400, "自分のパスワードは個人設定から変更してください")
			return
		}
	}
	if input.Password != "" || a.ID == 0 {
		if !s.auth.reserve(w) {
			return
		}
		defer func() { <-s.auth.checks }()
		hash, err := hashPassword(input.Password)
		if err != nil {
			respond(w, nil, err)
			return
		}
		a.PasswordHash = hash
	}
	saved, err := s.db.SaveAccount(r.Context(), a)
	if err == nil && saved.ID == actor.ID {
		s.auth.renew(w, r, saved)
	}
	respond(w, saved, err)
}

// groups はグループの所属者一覧と一括更新をシステム管理者に提供します。
//
// # 引数
//   - w（http.ResponseWriter）応答の送信先
//   - r（*http.Request）グループの一覧取得または保存の要求
//
// # 返り値
//   - なし
func (s *server) groups(w http.ResponseWriter, r *http.Request) {
	actor, _ := store.Current(r.Context())
	if !actor.Admin {
		respond(w, nil, store.ErrForbidden)
		return
	}
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		groups, err := s.db.Groups(r.Context())
		if err != nil {
			respond(w, nil, err)
			return
		}
		users, err := s.db.Accounts(r.Context(), true)
		respond(w, map[string]any{"users": users, "groups": groups}, err)
		return
	}
	var group store.Group
	if !decode(w, r, &group) {
		return
	}
	group.ID = 0
	if r.Method == http.MethodPut {
		group.ID = id(w, r, "group")
		if group.ID == 0 {
			return
		}
	}
	saved, err := s.db.SaveGroup(r.Context(), group)
	respond(w, saved, err)
}

// roles は役割の権限一覧と追加・編集を管理者に提供します。
//
// # 引数
//   - w（http.ResponseWriter）応答の送信先
//   - r（*http.Request）ロールの一覧取得または保存の要求
//
// # 返り値
//   - なし
func (s *server) roles(w http.ResponseWriter, r *http.Request) {
	actor, _ := store.Current(r.Context())
	if !actor.Admin {
		respond(w, nil, store.ErrForbidden)
		return
	}
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		roles, err := s.db.Roles(r.Context())
		respond(w, roles, err)
		return
	}
	var role store.Role
	if !decode(w, r, &role) {
		return
	}
	role.ID = 0
	if r.Method == http.MethodPut {
		role.ID = id(w, r, "role")
		if role.ID == 0 {
			return
		}
	}
	saved, err := s.db.SaveRole(r.Context(), role)
	respond(w, saved, err)
}

// ----------------------------------------

// members は参加者の管理権限を確認してから、選択肢と現在の役割を返します。
//
// # 引数
//   - w（http.ResponseWriter）応答の送信先
//   - r（*http.Request）対象のプロジェクトを含む要求
//
// # 返り値
//   - なし
func (s *server) members(w http.ResponseWriter, r *http.Request) {
	project := id(w, r, "project")
	if project == 0 {
		return
	}
	ctx := r.Context()
	memberships, err := s.db.Memberships(ctx, project)
	if err != nil {
		respond(w, nil, err)
		return
	}
	assigned, err := s.db.GroupMemberships(ctx, project)
	if err != nil {
		respond(w, nil, err)
		return
	}
	groups := []map[string]any{}
	for _, row := range assigned {
		groups = append(groups, map[string]any{"groupId": row.UserID, "roleIds": row.RoleIDs})
	}
	options, err := s.db.MemberOptions(ctx, project)
	if err != nil {
		respond(w, nil, err)
		return
	}
	users, userErr := s.db.Accounts(ctx, true)
	roles, roleErr := s.db.Roles(ctx)
	respond(w, map[string]any{
		"users": users, "roles": roles, "memberships": memberships, "groups": options.Groups,
		"groupMemberships": groups, "manageGroups": options.ManageGroups, "lockedUserIds": options.LockedUserIDs,
	}, errors.Join(userErr, roleErr))
}

// setMembership は編集開始時のロールと一致する場合だけ、個人またはグループのロールを置き換えます。
//
// # 引数
//   - w（http.ResponseWriter）応答の送信先
//   - r（*http.Request）プロジェクト、参加対象、変更前と変更後のロールの配列。新規は変更前、参加解除は変更後を空配列にする
//
// # 返り値
//   - なし
func (s *server) setMembership(w http.ResponseWriter, r *http.Request) {
	project := id(w, r, "project")
	if project == 0 {
		return
	}
	var input struct {
		RoleIDs         []int64 `json:"roleIds"`
		PreviousRoleIDs []int64 `json:"previousRoleIds"`
	}
	if !decode(w, r, &input) {
		return
	}
	if input.RoleIDs == nil || input.PreviousRoleIDs == nil {
		problem(w, 400, "変更前と変更後のロールを配列で指定してください")
		return
	}
	var err error
	if r.PathValue("group") != "" {
		group := id(w, r, "group")
		if group == 0 {
			return
		}
		err = s.db.SetGroupMembership(r.Context(), project, group, input.RoleIDs, input.PreviousRoleIDs)
	} else {
		user := id(w, r, "user")
		if user == 0 {
			return
		}
		err = s.db.SetMembership(r.Context(), project, user, input.RoleIDs, input.PreviousRoleIDs)
	}
	if errors.Is(err, store.ErrConflict) {
		problem(w, http.StatusConflict, "参加者のロールが変更されました。最新の状態を確認してください")
		return
	}
	if err != nil {
		respond(w, nil, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
