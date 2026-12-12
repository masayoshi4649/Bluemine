package web

import (
	"crypto/rand"
	"errors"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/masayoshi4649/Bluemine/internal/store"
	"golang.org/x/crypto/bcrypt"
)

const cookieName = "bluemine_session"

type session struct {
	id, version int64
	until       time.Time
}

type sessions struct {
	db     *store.Store
	checks chan struct{}
	mu     sync.Mutex
	tokens map[string]session
}

// ----------------------------------------

// localHost は端末内での運用で、意図しないホスト名での接続を拒否するために使います。
//
// # 引数
//   - host（string） ポート番号を含むことがある接続先のホスト名または IP アドレス
//
// # 返り値
//   - bool localhost またはループバック IP アドレスなら真
func localHost(host string) bool {
	if name, _, err := net.SplitHostPort(host); err == nil {
		host = name
	}
	return strings.EqualFold(host, "localhost") || net.ParseIP(strings.Trim(host, "[]")).IsLoopback()
}

// actor は履歴に付ける認証済み利用者の表示名を返します。
//
// # 引数
//   - r（*http.Request）受信したリクエスト
//
// # 返り値
//   - string 操作者の表示名
func (s *sessions) actor(r *http.Request) string {
	a, _ := store.Current(r.Context())
	return a.Name
}

// authenticate は有効期限とデータベースの現行版を照合し、停止や設定変更を即座に反映します。
//
// # 引数
//   - r（*http.Request）認証対象のリクエスト
//
// # 返り値
//   - store.Account 認証できた利用者
//   - error 無効なセッションなら store.ErrNotFound、その他は読み取りエラー
func (s *sessions) authenticate(r *http.Request) (store.Account, error) {
	cookie, err := r.Cookie(cookieName)
	if err != nil {
		return store.Account{}, store.ErrNotFound
	}
	s.mu.Lock()
	t, ok := s.tokens[cookie.Value]
	s.mu.Unlock()
	if !ok || time.Now().After(t.until) {
		return store.Account{}, store.ErrNotFound
	}
	return s.db.SessionAccount(r.Context(), t.id, t.version)
}

// ----------------------------------------

// login はパスワードを照合してセッションを発行します。
//
// # 引数
//   - w（http.ResponseWriter）応答の送信先
//   - r（*http.Request）ログイン名とパスワード
//
// # 返り値
//   - なし
func (s *sessions) login(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Login    string `json:"login"`
		Password string `json:"password"`
	}
	if !decode(w, r, &req) {
		return
	}
	if req.Login == "" || req.Password == "" {
		problem(w, 400, "ログイン名とパスワードを入力してください")
		return
	}
	if !s.reserve(w) {
		return
	}
	defer func() { <-s.checks }()
	a, err := s.db.AccountByLogin(r.Context(), req.Login)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		respond(w, nil, err)
		return
	}
	// 未登録の場合も同程度の計算時間をかけます。
	hash := a.PasswordHash
	if err != nil {
		hash = "$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy"
	}
	if len(req.Password) > 72 || bcrypt.CompareHashAndPassword([]byte(hash), []byte(req.Password)) != nil || !a.Active {
		problem(w, 401, "ログイン名またはパスワードが違います")
		return
	}
	s.issue(w, r, a)
}

// reserve はパスワードのハッシュ計算の並列数を制限します。
//
// # 引数
//   - w（http.ResponseWriter）混雑時の応答先
//
// # 返り値
//   - bool 計算枠を取得できた場合は真。利用後に checks から取り出して解放します
func (s *sessions) reserve(w http.ResponseWriter) bool {
	select {
	case s.checks <- struct{}{}:
		return true
	default:
		problem(w, 429, "しばらく待ってから再度お試しください")
		return false
	}
}

// issue は古い識別子を破棄し、新しいセッションを本人に発行します。
//
// # 引数
//   - w（http.ResponseWriter）応答の送信先
//   - r（*http.Request）既存のセッションを含むリクエスト
//   - a（store.Account）本人確認の済んだ利用者
//
// # 返り値
//   - なし
func (s *sessions) issue(w http.ResponseWriter, r *http.Request, a store.Account) {
	s.renew(w, r, a)
	w.WriteHeader(http.StatusNoContent)
}

// renew は応答の本文を変えずに認証情報を差し替えます。
//
// # 引数
//   - w（http.ResponseWriter）Cookie の送信先
//   - r（*http.Request）以前のセッション
//   - a（store.Account）最新の認証情報
//
// # 返り値
//   - なし
func (s *sessions) renew(w http.ResponseWriter, r *http.Request, a store.Account) {
	now := time.Now()
	token := rand.Text()
	s.mu.Lock()
	for key, value := range s.tokens {
		if now.After(value.until) {
			delete(s.tokens, key)
		}
	}
	if previous, err := r.Cookie(cookieName); err == nil {
		delete(s.tokens, previous.Value)
	}
	s.tokens[token] = session{a.ID, a.Version, now.Add(12 * time.Hour)}
	s.mu.Unlock()
	setCookie(w, r, token, 12*60*60)
}

// logout は現在のブラウザーのセッションを無効にします。
//
// # 引数
//   - w（http.ResponseWriter） HTTP 応答の送信先
//   - r（*http.Request） 受信した HTTP リクエスト
//
// # 返り値
//   - なし
func (s *sessions) logout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(cookieName); err == nil {
		s.mu.Lock()
		delete(s.tokens, cookie.Value)
		s.mu.Unlock()
	}
	setCookie(w, r, "", -1)
	w.WriteHeader(http.StatusNoContent)
}

// setCookie はセッションの識別子をブラウザーに設定します。
//
// # 引数
//   - w（http.ResponseWriter） HTTP 応答の送信先
//   - r（*http.Request） 受信した HTTP リクエスト
//   - token（string） セッションの識別子
//   - age（int） Cookie の有効秒数。負の値で削除
//
// # 返り値
//   - なし
func setCookie(w http.ResponseWriter, r *http.Request, token string, age int) {
	http.SetCookie(w, &http.Cookie{
		Name: cookieName, Value: token, Path: "/api/", MaxAge: age,
		HttpOnly: true, SameSite: http.SameSiteStrictMode,
		Secure: r.TLS != nil || strings.HasPrefix(r.Header.Get("Origin"), "https://"),
	})
}
