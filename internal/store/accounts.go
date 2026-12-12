package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

var ErrForbidden = errors.New("この操作を行う権限がありません")

const schemaV4 = `
CREATE TABLE accounts (
 id INTEGER PRIMARY KEY,
 login TEXT NOT NULL UNIQUE COLLATE NOCASE,
 name TEXT NOT NULL UNIQUE,
 password_hash TEXT NOT NULL,
 admin INTEGER NOT NULL,
 can_create INTEGER NOT NULL,
 active INTEGER NOT NULL,
 version INTEGER NOT NULL DEFAULT 1,
 token_digest BLOB UNIQUE
);
PRAGMA user_version = 4;
`

// Account はログインと権限判定に使用する利用者です。ハッシュは応答に含めません。
type Account struct {
	ID           int64  `json:"id"`
	Login        string `json:"login"`
	Name         string `json:"name"`
	Admin        bool   `json:"admin"`
	CanCreate    bool   `json:"canCreate"`
	Active       bool   `json:"active"`
	Version      int64  `json:"version"`
	PasswordHash string `json:"-"`
}

type accountKey struct{}

const accountFields = "id, login, name, admin, can_create, active, version"

var loginFormat = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,79}$`)

// ----------------------------------------

// WithAccount は認証した利用者を操作のコンテキストに結び付けます。
//
// # 引数
//   - ctx（context.Context）元の処理
//   - a（Account）認証済みの利用者
//
// # 返り値
//   - context.Context パスワードを除いた利用者を持つ処理
func WithAccount(ctx context.Context, a Account) context.Context {
	a.PasswordHash = ""
	return context.WithValue(ctx, accountKey{}, a)
}

// Current は操作中の利用者を取り出します。
//
// # 引数
//   - ctx（context.Context）処理のコンテキスト
//
// # 返り値
//   - Account 操作者。未設定時は零値
//   - bool 操作者を設定済みなら真
func Current(ctx context.Context) (Account, bool) {
	a, ok := ctx.Value(accountKey{}).(Account)
	return a, ok
}

// lookupAccount は認証や版の確認に必要な利用者を１人取得します。
//
// # 引数
//   - ctx（context.Context）処理の期限
//   - db（rowReader）接続またはトランザクション
//   - where（string）内部で定義した検索条件
//   - args（...any）条件の値
//
// # 返り値
//   - Account 照合用のハッシュを含む利用者
//   - error 対象がない場合は ErrNotFound、その他は読み取りエラー
func lookupAccount(ctx context.Context, db rowReader, where string, args ...any) (Account, error) {
	var a Account
	err := db.QueryRowContext(ctx, "SELECT "+accountFields+", password_hash FROM accounts WHERE "+where, args...).Scan(&a.ID, &a.Login, &a.Name, &a.Admin, &a.CanCreate, &a.Active, &a.Version, &a.PasswordHash)
	if errors.Is(err, sql.ErrNoRows) {
		return Account{}, ErrNotFound
	}
	return a, err
}

// HasAccounts は初期設定済みかどうかを確認します。
//
// # 引数
//   - ctx（context.Context）処理の期限
//
// # 返り値
//   - bool 登録済みの利用者がいれば真
//   - error 読み取りエラー
func (s *Store) HasAccounts(ctx context.Context) (bool, error) {
	var ready bool
	err := s.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM accounts)").Scan(&ready)
	return ready, err
}

// AccountByLogin はパスワードの照合対象を取得します。
//
// # 引数
//   - ctx（context.Context）処理の期限
//   - login（string）ログイン名
//
// # 返り値
//   - Account 照合対象の利用者
//   - error 未登録または読み取りのエラー
func (s *Store) AccountByLogin(ctx context.Context, login string) (Account, error) {
	return lookupAccount(ctx, s.db, "login=?", login)
}

// SessionAccount は停止やパスワード変更をセッションに反映します。
//
// # 引数
//   - ctx（context.Context）処理の期限
//   - id（int64）利用者番号
//   - version（int64）認証時の利用者の版
//
// # 返り値
//   - Account 現在も認証が有効な利用者
//   - error 失効時は ErrNotFound、その他は読み取りエラー
func (s *Store) SessionAccount(ctx context.Context, id, version int64) (Account, error) {
	return lookupAccount(ctx, s.db, "id=? AND active=1 AND version=?", id, version)
}

// checkAdmin は書き込みと同じトランザクションで管理権限を確認します。
//
// # 引数
//   - ctx（context.Context）操作者の情報
//   - db（rowReader）権限の照会先
//
// # 返り値
//   - error 権限がない場合は ErrForbidden、その他は読み取りエラー
func checkAdmin(ctx context.Context, db rowReader) error {
	a, ok := Current(ctx)
	if !ok || !a.Admin {
		return ErrForbidden
	}
	_, err := lookupAccount(ctx, db, "id=? AND version=? AND active=1 AND admin=1", a.ID, a.Version)
	if errors.Is(err, ErrNotFound) {
		return ErrForbidden
	}
	return err
}

// ----------------------------------------

// saveAccount は利用者名の重複と版を検査して保存し、名前変更時は既存の担当者表記を更新します。
//
// # 引数
//   - ctx（context.Context）処理の期限
//   - tx（*sql.Tx）書き込み先
//   - a（Account）新規または更新対象。更新時にハッシュが空なら変更しない
//
// # 返り値
//   - Account 保存された利用者
//   - error 入力・重複・版の不一致または保存時のエラー
func saveAccount(ctx context.Context, tx *sql.Tx, a Account) (Account, error) {
	a.Name = strings.TrimSpace(a.Name)
	if !loginFormat.MatchString(a.Login) {
		return Account{}, fmt.Errorf("%w。ログイン名は半角英数字で始まる80文字以内の英数字と . _ - で指定してください", ErrInvalid)
	}
	if err := validateText("表示名", a.Name, true, 80); err != nil {
		return Account{}, err
	}
	if strings.ContainsAny(a.Name, "\r\n") {
		return Account{}, ErrInvalid
	}
	if a.ID == 0 || a.PasswordHash != "" {
		if _, err := bcrypt.Cost([]byte(a.PasswordHash)); err != nil {
			return Account{}, fmt.Errorf("%w。パスワードが必要です", ErrInvalid)
		}
	}
	var duplicate bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM accounts WHERE (login=? OR name=?) AND id<>?)", a.Login, a.Name, a.ID).Scan(&duplicate); err != nil {
		return Account{}, err
	}
	if duplicate {
		return Account{}, fmt.Errorf("%w。ログイン名または表示名が重複しています", ErrInvalid)
	}

	// ----------------------------------------

	if a.ID == 0 {
		err := tx.QueryRowContext(ctx, "INSERT INTO accounts(login,name,password_hash,admin,can_create,active) VALUES (?,?,?,?,?,?) RETURNING id,version", a.Login, a.Name, a.PasswordHash, a.Admin, a.CanCreate, a.Active).Scan(&a.ID, &a.Version)
		return a, err
	}
	prev, err := lookupAccount(ctx, tx, "id=?", a.ID)
	if err != nil {
		return Account{}, err
	}
	if prev.Version != a.Version {
		return Account{}, ErrConflict
	}
	if a.Login != prev.Login {
		return Account{}, fmt.Errorf("%w。ログイン名は変更できません", ErrInvalid)
	}
	if a.PasswordHash == "" {
		a.PasswordHash = prev.PasswordHash
	}
	if a.Name != prev.Name {
		if _, err := tx.ExecContext(ctx, "UPDATE issues SET assignee=?,version=version+1 WHERE assignee_user_id=?", a.Name, a.ID); err != nil {
			return Account{}, err
		}
	}
	revoke := a.PasswordHash != prev.PasswordHash || !a.Active || a.Admin != prev.Admin || a.CanCreate != prev.CanCreate
	err = tx.QueryRowContext(ctx, `UPDATE accounts SET name=?,password_hash=?,admin=?,can_create=?,active=?,version=version+1,
 token_digest=CASE WHEN ? THEN NULL ELSE token_digest END WHERE id=? RETURNING version`, a.Name, a.PasswordHash, a.Admin, a.CanCreate, a.Active, revoke, a.ID).Scan(&a.Version)
	return a, err
}

// Bootstrap は利用者が一人もいないときだけ全初期アカウントをまとめて作ります。
//
// # 引数
//   - ctx（context.Context）処理の期限
//   - users（[]Account）少なくとも一人の有効な管理者を含む初期値
//
// # 返り値
//   - error 登録済みなら ErrConflict、ほかに入力または登録時のエラー
func (s *Store) Bootstrap(ctx context.Context, users []Account) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var ready bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM accounts)").Scan(&ready); err != nil {
		return err
	}
	if ready {
		return ErrConflict
	}
	admin := false
	for _, u := range users {
		u.ID = 0
		admin = admin || u.Active && u.Admin
		if _, err := saveAccount(ctx, tx, u); err != nil {
			return err
		}
	}
	if !admin {
		return fmt.Errorf("%w。初期利用者に管理者を指定してください", ErrInvalid)
	}
	return tx.Commit()
}

// SaveAccount は管理者が利用者を追加、編集、停止します。
//
// # 引数
//   - ctx（context.Context）操作する管理者の情報
//   - a（Account）保存する利用者
//
// # 返り値
//   - Account 保存後の利用者
//   - error 権限・入力・競合または保存時のエラー
func (s *Store) SaveAccount(ctx context.Context, a Account) (Account, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Account{}, err
	}
	defer tx.Rollback()
	if err := checkAdmin(ctx, tx); err != nil {
		return Account{}, err
	}
	actor, _ := Current(ctx)
	if actor.ID == a.ID && (!a.Active || !a.Admin) {
		return Account{}, fmt.Errorf("%w。自分自身の停止や管理者の解除はできません", ErrInvalid)
	}
	saved, err := saveAccount(ctx, tx, a)
	if err != nil {
		return Account{}, err
	}
	saved.PasswordHash = ""
	return saved, tx.Commit()
}

// Accounts は管理者にだけ利用者の設定を開示します。
//
// # 引数
//   - ctx（context.Context）操作者の情報
//   - directory（bool）参加者選択用に番号・表示名・有効状態だけを取得する場合は真
//
// # 返り値
//   - []Account 利用者の一覧
//   - error 権限または読み取りのエラー
func (s *Store) Accounts(ctx context.Context, directory bool) ([]Account, error) {
	if _, ok := Current(ctx); !ok {
		return nil, ErrForbidden
	}
	if !directory {
		if err := checkAdmin(ctx, s.db); err != nil {
			return nil, err
		}
	}
	rows, err := s.db.QueryContext(ctx, "SELECT "+accountFields+" FROM accounts ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	users := []Account{}
	for rows.Next() {
		var a Account
		if err := rows.Scan(&a.ID, &a.Login, &a.Name, &a.Admin, &a.CanCreate, &a.Active, &a.Version); err != nil {
			return nil, err
		}
		if directory {
			a = Account{ID: a.ID, Name: a.Name, Active: a.Active}
		}
		users = append(users, a)
	}
	return users, rows.Err()
}

// ----------------------------------------

// ChangePassword は本人のパスワードを更新し、古いセッションと連携トークンを失効させます。
//
// # 引数
//   - ctx（context.Context）認証した本人の情報
//   - hash（string）照合後に生成した新しい bcrypt ハッシュ
//
// # 返り値
//   - Account 更新後の利用者
//   - error 競合、入力または更新時のエラー
func (s *Store) ChangePassword(ctx context.Context, hash string) (Account, error) {
	a, ok := Current(ctx)
	if !ok {
		return Account{}, ErrForbidden
	}
	if _, err := bcrypt.Cost([]byte(hash)); err != nil {
		return Account{}, ErrInvalid
	}
	err := s.db.QueryRowContext(ctx, `UPDATE accounts SET password_hash=?,token_digest=NULL,version=version+1
 WHERE id=? AND version=? AND active=1 RETURNING version`, hash, a.ID, a.Version).Scan(&a.Version)
	if errors.Is(err, sql.ErrNoRows) {
		return Account{}, ErrConflict
	}
	return a, err
}

// SetToken は本人の MCP 用トークンを更新し、ハッシュだけを保存します。
//
// # 引数
//   - ctx（context.Context）認証した本人の情報
//   - issue（bool）発行時は真、失効時は偽
//
// # 返り値
//   - string 新しく発行した値。失効時は空
//   - error 権限または保存時のエラー
func (s *Store) SetToken(ctx context.Context, issue bool) (string, error) {
	a, ok := Current(ctx)
	if !ok {
		return "", ErrForbidden
	}
	var token string
	var digest []byte
	if issue {
		token = rand.Text() + rand.Text()
		sum := sha256.Sum256([]byte(token))
		digest = sum[:]
	}
	res, err := s.db.ExecContext(ctx, "UPDATE accounts SET token_digest=? WHERE id=? AND version=? AND active=1", digest, a.ID, a.Version)
	if err != nil {
		return "", err
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return "", ErrForbidden
	}
	return token, nil
}

// TokenAccount はツールを呼ぶたびにトークンと利用者の有効状態を照合します。
//
// # 引数
//   - ctx（context.Context）処理の期限
//   - token（string）標準入出力サーバーが環境変数から取得した秘密値
//
// # 返り値
//   - Account 利用者の情報
//   - error 失効、停止または照合時のエラー
func (s *Store) TokenAccount(ctx context.Context, token string) (Account, error) {
	if token == "" {
		return Account{}, ErrForbidden
	}
	digest := sha256.Sum256([]byte(token))
	a, err := lookupAccount(ctx, s.db, "token_digest=? AND active=1", digest[:])
	a.PasswordHash = ""
	if errors.Is(err, ErrNotFound) {
		return Account{}, ErrForbidden
	}
	return a, err
}
