// Package web は埋め込み画面と同一オリジンの JSON API を提供します。
package web

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/masayoshi4649/Bluemine/internal/config"
	"github.com/masayoshi4649/Bluemine/internal/store"
)

//go:embed static
var assets embed.FS

type server struct {
	cfg    config.Config
	local  bool
	db     *store.Store
	auth   sessions
	routes *http.ServeMux
}

// New は画面と API の経路を組み立てます。
//
// # 引数
//   - cfg（config.Config） 読み込み済みの起動設定
//   - db（*store.Store） プロジェクトとチケットの保存先
//
// # 返り値
//   - http.Handler 画面と API へのリクエストを処理するハンドラー
//   - error 初期設定または利用者の移行に関するエラー
func New(cfg config.Config, db *store.Store) (http.Handler, error) {
	local := cfg.Server.Listen == "" || localHost(cfg.Server.Listen)
	ctx := context.Background()
	ready, err := db.HasAccounts(ctx)
	if err != nil {
		return nil, err
	}
	if !ready && len(cfg.Users) > 0 {
		var users []store.Account
		for _, u := range cfg.Users {
			users = append(users, store.Account{Login: u.Login, Name: u.Name, Admin: u.Admin || len(cfg.Users) == 1, CanCreate: u.CanCreate, Active: true, PasswordHash: u.PasswordHash})
		}
		if err := db.Bootstrap(ctx, users); err != nil {
			return nil, err
		}
		ready = true
	}
	if !ready && !local {
		return nil, errors.New("端末外へ公開する前に 127.0.0.1 で起動し、最初の管理者を登録してください")
	}
	cfg.Users = nil
	s := &server{
		local:  local,
		cfg:    cfg,
		db:     db,
		routes: http.NewServeMux(),
		auth:   sessions{db: db, checks: make(chan struct{}, 2), tokens: make(map[string]session)},
	}
	s.registerAdministration()
	s.routes.HandleFunc("POST /api/login", s.auth.login)
	s.routes.HandleFunc("POST /api/logout", s.auth.logout)
	s.routes.HandleFunc("GET /api/workspace", s.workspace)
	s.routes.HandleFunc("POST /api/projects", s.saveProject)
	s.routes.HandleFunc("PUT /api/projects/{project}", s.saveProject)
	s.routes.HandleFunc("GET /api/projects/{project}/issues", s.issues)
	s.routes.HandleFunc("POST /api/projects/{project}/issues", s.saveIssue)
	s.routes.HandleFunc("PUT /api/issues/{issue}", s.saveIssue)
	s.routes.HandleFunc("GET /api/issues/{issue}/events", s.events)
	s.routes.HandleFunc("POST /api/issues/{issue}/events", s.addEvent)
	s.routes.HandleFunc("POST /api/issues/{issue}/images", s.addImage)
	s.routes.HandleFunc("GET /api/issues/{issue}/images/{event}", s.image)

	// ----------------------------------------

	oss, err := newOSSPage()
	if err != nil {
		return nil, err
	}
	s.routes.HandleFunc("GET /oss", oss)
	static, err := fs.Sub(assets, "static")
	if err != nil {
		panic(err)
	}
	s.routes.Handle("GET /", http.FileServerFS(static))
	return s, nil
}

// ServeHTTP は端末内限定の検査、外部サイトからの操作防止、利用者の認証を行います。
//
// # 引数
//   - w（http.ResponseWriter） HTTP 応答の送信先
//   - r（*http.Request） 受信した HTTP リクエスト
//
// # 返り値
//   - なし
func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' blob:; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cache-Control", "no-cache")
	if s.local && !localHost(r.Host) {
		problem(w, http.StatusForbidden, "端末内からのみ利用できます")
		return
	}
	if strings.HasPrefix(r.URL.Path, "/api/") {
		h.Set("Cache-Control", "no-store")
		if r.Header.Get("X-Bluemine") != "1" || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			problem(w, http.StatusForbidden, "この接続元からは操作できません")
			return
		}
		if r.URL.Path != "/api/login" && r.URL.Path != "/api/setup" {
			a, err := s.auth.authenticate(r)
			if errors.Is(err, store.ErrNotFound) {
				if r.URL.Path == "/api/workspace" && r.Method == http.MethodGet {
					ready, checkErr := s.db.HasAccounts(r.Context())
					if checkErr != nil {
						respond(w, nil, checkErr)
						return
					}
					if !ready && s.local && localHost(r.RemoteAddr) {
						respond(w, map[string]any{"setup": true, "name": s.cfg.Server.Name}, nil)
						return
					}
				}
				problem(w, http.StatusUnauthorized, "ログインしてください")
				return
			}
			if err != nil {
				respond(w, nil, err)
				return
			}
			r = r.WithContext(store.WithAccount(r.Context(), a))
		}
	}
	s.routes.ServeHTTP(w, r)
}

// ----------------------------------------

// decode はサイズを制限し、未知の項目や余分なデータを含まない JSON を読み込みます。
//
// # 引数
//   - w（http.ResponseWriter） HTTP 応答の送信先
//   - r（*http.Request） 受信した HTTP リクエスト
//   - dst（any） JSON の読み込み先を指すポインター
//
// # 返り値
//   - bool 読み込みに成功した場合は真
func decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	if media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); media != "application/json" {
		problem(w, http.StatusUnsupportedMediaType, "JSON 形式で送信してください")
		return false
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 512<<10))
	if err != nil {
		problem(w, http.StatusRequestEntityTooLarge, "入力データを読み込めません。サイズを確認してください")
		return false
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if !utf8.Valid(raw) || decoder.Decode(dst) != nil || decoder.Decode(new(any)) != io.EOF {
		problem(w, http.StatusBadRequest, "入力データの形式が正しくありません")
		return false
	}
	return true
}

// id は経路に指定された番号を検証します。
//
// # 引数
//   - w（http.ResponseWriter） HTTP 応答の送信先
//   - r（*http.Request） 受信した HTTP リクエスト
//   - key（string） 経路に含まれる変数の名前
//
// # 返り値
//   - int64 経路から取り出した正の番号。不正な場合は 0
func id(w http.ResponseWriter, r *http.Request, key string) int64 {
	n, err := strconv.ParseInt(r.PathValue(key), 10, 64)
	if err != nil || n < 1 {
		problem(w, http.StatusBadRequest, "番号が正しくありません")
		return 0
	}
	return n
}

// problem は利用者に表示するエラーを JSON で送ります。
//
// # 引数
//   - w（http.ResponseWriter） HTTP 応答の送信先
//   - status（int） 送信する HTTP ステータスコード
//   - message（string） 利用者に表示するエラーの説明
//
// # 返り値
//   - なし
func problem(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}

// respond は処理結果を返し、保存先の内部情報をエラー応答から除きます。
//
// # 引数
//   - w（http.ResponseWriter） HTTP 応答の送信先
//   - data（any） 処理の成功時に送信する内容
//   - err（error） 処理のエラー。成功時は nil
//
// # 返り値
//   - なし
func respond(w http.ResponseWriter, data any, err error) {
	switch {
	case err == nil:
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		if err := json.NewEncoder(w).Encode(data); err != nil {
			log.Printf("応答の送信に失敗しました。%v", err)
		}
	case errors.Is(err, store.ErrForbidden):
		problem(w, http.StatusForbidden, store.ErrForbidden.Error())
	case errors.Is(err, store.ErrInvalid):
		problem(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, store.ErrNotFound):
		problem(w, http.StatusNotFound, store.ErrNotFound.Error())
	case errors.Is(err, store.ErrConflict):
		problem(w, http.StatusConflict, err.Error())
	default:
		log.Printf("データ処理に失敗しました。%v", err)
		problem(w, http.StatusInternalServerError, "データを処理できませんでした")
	}
}

// ----------------------------------------

// workspace は画面で必要な設定とプロジェクトだけを返します。
//
// # 引数
//   - w（http.ResponseWriter） HTTP 応答の送信先
//   - r（*http.Request） 受信した HTTP リクエスト
//
// # 返り値
//   - なし
func (s *server) workspace(w http.ResponseWriter, r *http.Request) {
	projects, err := s.db.Projects(r.Context())
	a, _ := store.Current(r.Context())
	respond(w, map[string]any{
		"name": s.cfg.Server.Name, "actor": a.Name, "user": a, "templates": s.cfg.Templates, "projects": projects,
		"groupAssignmentDefault": s.cfg.Features.GroupAssignment, "mcpEnabled": s.cfg.MCP.Enabled, "mcpWrite": s.cfg.MCP.AllowWrite,
	}, err)
}

// saveProject は URL で作成と更新を区別してプロジェクトを保存します。
//
// # 引数
//   - w（http.ResponseWriter） HTTP 応答の送信先
//   - r（*http.Request） 受信した HTTP リクエスト
//
// # 返り値
//   - なし
func (s *server) saveProject(w http.ResponseWriter, r *http.Request) {
	var p store.Project
	if !decode(w, r, &p) {
		return
	}
	if r.Method == http.MethodPut {
		p.ID = id(w, r, "project")
		if p.ID == 0 {
			return
		}
	} else {
		p.ID, p.Version = 0, 0
	}
	saved, err := s.db.SaveProject(r.Context(), p)
	respond(w, saved, err)
}

// issues はプロジェクトに属するチケットを返します。
//
// # 引数
//   - w（http.ResponseWriter） HTTP 応答の送信先
//   - r（*http.Request） 受信した HTTP リクエスト
//
// # 返り値
//   - なし
func (s *server) issues(w http.ResponseWriter, r *http.Request) {
	if project := id(w, r, "project"); project > 0 {
		list, err := s.db.Issues(r.Context(), project)
		respond(w, list, err)
	}
}

// saveIssue は操作者をセッションから取得し、チケットを保存します。
//
// # 引数
//   - w（http.ResponseWriter） HTTP 応答の送信先
//   - r（*http.Request） 受信した HTTP リクエスト
//
// # 返り値
//   - なし
func (s *server) saveIssue(w http.ResponseWriter, r *http.Request) {
	var issue store.Issue
	if !decode(w, r, &issue) {
		return
	}
	if r.Method == http.MethodPut {
		issue.ID = id(w, r, "issue")
		if issue.ID == 0 {
			return
		}
	} else {
		issue.ID, issue.Version = 0, 0
		issue.ProjectID = id(w, r, "project")
		if issue.ProjectID == 0 {
			return
		}
	}
	saved, err := s.db.SaveIssue(r.Context(), issue, s.auth.actor(r))
	respond(w, saved, err)
}

// events は指定チケットの履歴を新しい順に返します。
//
// # 引数
//   - w（http.ResponseWriter） HTTP 応答の送信先
//   - r（*http.Request） 受信した HTTP リクエスト
//
// # 返り値
//   - なし
func (s *server) events(w http.ResponseWriter, r *http.Request) {
	if issue := id(w, r, "issue"); issue > 0 {
		list, err := s.db.Events(r.Context(), issue)
		respond(w, list, err)
	}
}

// addEvent はコメントと作業時間を記録します。
//
// # 引数
//   - w（http.ResponseWriter） HTTP 応答の送信先
//   - r（*http.Request） 受信した HTTP リクエスト
//
// # 返り値
//   - なし
func (s *server) addEvent(w http.ResponseWriter, r *http.Request) {
	var entry struct {
		Body    string `json:"body"`
		Minutes int    `json:"minutes"`
	}
	issue := id(w, r, "issue")
	if issue == 0 || !decode(w, r, &entry) {
		return
	}
	event, err := s.db.AddEvent(r.Context(), issue, s.auth.actor(r), entry.Body, entry.Minutes)
	respond(w, event, err)
}
