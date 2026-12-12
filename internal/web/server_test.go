package web

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/masayoshi4649/Bluemine/internal/config"
	"github.com/masayoshi4649/Bluemine/internal/store"
	"golang.org/x/crypto/bcrypt"
)

// testClient はテストごとのサーバーと、送信するセッション Cookie を保持します。
type testClient struct {
	t       *testing.T
	handler http.Handler
	cookie  *http.Cookie
}

// newTestClient はテスト専用のメモリ上のデータベースを使ってサーバーを用意します。
//
// # 引数
//   - t（*testing.T） テストの実行と結果の記録
//   - cfg（config.Config） 読み込み済みの起動設定
//
// # 返り値
//   - *testClient テスト用のサーバーにリクエストを送るクライアント
func newTestClient(t *testing.T, cfg config.Config) *testClient {
	t.Helper()
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	handler, err := New(cfg, db)
	if err != nil {
		t.Fatal(err)
	}
	c := &testClient{t: t, handler: handler}
	if len(cfg.Users) == 0 {
		initial := c.api("POST", "/api/setup", `{"login":"admin","name":"ローカル利用者","password":"initial-secret"}`, 204, nil)
		c.cookie = initial.Result().Cookies()[0]
	}
	return c
}

// send はハンドラーにリクエストを渡して応答の状態を検証します。
//
// # 引数
//   - req（*http.Request） テスト用のリクエスト
//   - want（int） 期待する HTTP ステータスコード
//
// # 返り値
//   - *httptest.ResponseRecorder 記録した HTTP 応答
func (c *testClient) send(req *http.Request, want int) *httptest.ResponseRecorder {
	c.t.Helper()
	req.RemoteAddr = "127.0.0.1:12345"
	if c.cookie != nil && req.Header.Get("Cookie") == "" {
		req.AddCookie(c.cookie)
	}
	rec := httptest.NewRecorder()
	c.handler.ServeHTTP(rec, req)
	if rec.Code != want {
		c.t.Fatalf("%s %s で %d を期待しましたが %d が返りました。%s", req.Method, req.URL.Path, want, rec.Code, rec.Body)
	}
	return rec
}

// api は画面と同じヘッダーで API を呼び、JSON 応答を検証します。
//
// # 引数
//   - method（string） HTTP メソッド
//   - path（string） 送信先の経路
//   - body（string） リクエスト本文
//   - want（int） 期待する HTTP ステータスコード
//   - dst（any） JSON 応答の格納先を指すポインター。格納しない場合は nil
//
// # 返り値
//   - *httptest.ResponseRecorder 記録した HTTP 応答
func (c *testClient) api(method, path, body string, want int, dst any) *httptest.ResponseRecorder {
	c.t.Helper()
	req := httptest.NewRequest(method, "https://localhost"+path, strings.NewReader(body))
	req.Header.Set("X-Bluemine", "1")
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	if c.cookie != nil {
		req.AddCookie(c.cookie)
	}
	rec := c.send(req, want)
	if rec.Header().Get("Cache-Control") != "no-store" {
		c.t.Fatal("API 応答のキャッシュが禁止されていません")
	}
	if want == http.StatusNoContent {
		if rec.Body.Len() != 0 {
			c.t.Fatal("本文のない応答にデータが含まれます")
		}
		return rec
	}

	// ----------------------------------------

	var failure struct{ Error string }
	if want >= 400 {
		dst = &failure
	}
	if !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") ||
		!json.Valid(rec.Body.Bytes()) || (dst != nil && json.Unmarshal(rec.Body.Bytes(), dst) != nil) {
		c.t.Fatalf("%s の JSON 応答が正しくありません", path)
	}
	if want >= 400 && failure.Error == "" {
		c.t.Fatalf("%s のエラー説明がありません", path)
	}
	return rec
}

// ----------------------------------------

// TestProjectIssues はプロジェクト作成からチケットの更新競合、時間記録、履歴表示までを確認します。
//
// # 引数
//   - t（*testing.T） テストの実行と結果の記録
//
// # 返り値
//   - なし
func TestProjectIssues(t *testing.T) {
	c := newTestClient(t, config.Config{})
	var p store.Project
	c.api("POST", "/api/projects", `{"id":88,"version":9,"name":"開発"}`, 200, &p)
	if p.ID <= 0 || p.ID == 88 || p.Version != 1 {
		t.Fatalf("新規プロジェクトの番号と版が不正です。%+v", p)
	}
	path := fmt.Sprintf("/api/projects/%d", p.ID)
	const rename = `{"id":99,"name":"運用","version":1}`
	c.api("PUT", path, rename, 200, &p)
	c.api("PUT", path, rename, 409, nil)
	c.api("POST", "/api/projects", `{"name":"運用"}`, 409, nil)
	var ws struct{ Projects []store.Project }
	c.api("GET", "/api/workspace", "", 200, &ws)
	if p.Name != "運用" || p.Version != 2 || !reflect.DeepEqual(ws.Projects, []store.Project{p}) {
		t.Fatal("プロジェクト名の変更が反映されません")
	}

	// ----------------------------------------

	issues := path + "/issues"
	var issue store.Issue
	c.api("POST", issues, `{"projectId":99,"title":"確認","kind":"task","status":"todo","priority":"normal","minutes":400}`, 200, &issue)
	if issue.ProjectID != p.ID || issue.ID <= 0 || issue.Version != 1 || issue.Minutes != 0 {
		t.Fatalf("作成時の所属、版、作業時間が不正です。%+v", issue)
	}
	item := fmt.Sprintf("/api/issues/%d", issue.ID)
	change := fmt.Sprintf(`{"id":99,"projectId":%d,"version":1,"title":"確認","kind":"task",
		"status":"doing","priority":"normal","checks":[{"text":"手順書","done":true}]}`, p.ID)
	c.api("PUT", item, change, 200, &issue)
	c.api("PUT", item, change, 409, nil)
	c.api("POST", item+"/events", `{"body":"確認済み","minutes":25}`, 200, nil)
	var list []store.Issue
	c.api("GET", issues, "", 200, &list)
	if len(list) != 1 || list[0].Version != 2 || list[0].Status != "doing" ||
		len(list[0].Checks) != 1 || !list[0].Checks[0].Done || list[0].Minutes != 25 {
		t.Fatalf("チケットの一覧が更新されません。%+v", list)
	}
	var events []store.Event
	c.api("GET", item+"/events", "", 200, &events)
	if len(events) != 3 || events[0].Body != "確認済み" || events[0].Actor != "ローカル利用者" ||
		events[1].Kind != "update" || events[2].Kind != "create" {
		t.Fatalf("履歴の内容または順序が不正です。%+v", events)
	}
}

// ----------------------------------------

// TestLogin は認証、記録者の決定、セッションの再発行と破棄を確認します。
//
// # 引数
//   - t（*testing.T） テストの実行と結果の記録
//
// # 返り値
//   - なし
func TestLogin(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("検証用パスワード"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	c := newTestClient(t, config.Config{
		Server: config.Server{Name: "検証環境"}, Members: []string{"担当者"},
		Users:     []config.User{{Login: "abc", Name: "田中", PasswordHash: string(hash)}},
		Templates: []config.Template{{Name: "改修", Kind: "bug"}},
	})
	const login = `{"login":"ABC","password":"検証用パスワード"}`
	c.api("GET", "/api/workspace", "", 401, nil)
	c.api("POST", "/api/projects", `{"name":"開発"}`, 401, nil)
	c.api("POST", "/api/login", `{"login":"ABC","password":"誤り"}`, 401, nil)
	c.api("POST", "/api/login", `{"login":"不明","password":"検証用パスワード"}`, 401, nil)
	rec := c.api("POST", "/api/login", login, 204, nil)
	cookies := rec.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Value == "" || cookies[0].MaxAge <= 0 || cookies[0].Path != "/api/" ||
		!cookies[0].Secure || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteStrictMode {
		t.Fatal("セッション Cookie の属性が不正です")
	}

	// ----------------------------------------

	c.cookie = cookies[0]
	var ws struct {
		Name, Actor string
		User        store.Account
		Templates   []config.Template
	}
	rec = c.api("GET", "/api/workspace", "", 200, &ws)
	if ws.Name != "検証環境" || ws.Actor != "田中" || !ws.User.Admin || ws.User.Login != "abc" || strings.Contains(rec.Body.String(), "担当者") ||
		len(ws.Templates) != 1 || ws.Templates[0].Kind != "bug" || strings.Contains(rec.Body.String(), string(hash)) {
		t.Fatal("利用者または公開する設定が正しくありません")
	}
	var p store.Project
	c.api("POST", "/api/projects", `{"name":"開発"}`, 200, &p)
	var ticket store.Issue
	c.api("POST", fmt.Sprintf("/api/projects/%d/issues", p.ID),
		`{"title":"作業","kind":"task","status":"todo","priority":"normal"}`, 200, &ticket)
	path := fmt.Sprintf("/api/issues/%d/events", ticket.ID)
	c.api("POST", path, `{"actor":"別人","body":"確認"}`, 400, nil)
	var entry store.Event
	c.api("POST", path, `{"body":"確認"}`, 200, &entry)
	if entry.Actor != "田中" {
		t.Fatalf("記録者が認証した利用者と異なります。%+v", entry)
	}

	// ----------------------------------------

	rec = c.api("POST", "/api/login", login, 204, nil)
	c.api("GET", "/api/workspace", "", 401, nil)
	if cookies = rec.Result().Cookies(); len(cookies) != 1 {
		t.Fatal("セッション Cookie が再発行されません")
	}
	c.cookie = cookies[0]
	rec = c.api("POST", "/api/logout", "", 204, nil)
	if cookies := rec.Result().Cookies(); len(cookies) != 1 || cookies[0].MaxAge >= 0 {
		t.Fatal("ログアウト時に Cookie が破棄されません")
	}
	c.api("GET", "/api/workspace", "", 401, nil)
}

// ----------------------------------------

// TestRejectedRequests は受け付けない接続元、ヘッダー、入力値と番号を確認します。
//
// # 引数
//   - t（*testing.T） テストの実行と結果の記録
//
// # 返り値
//   - なし
func TestRejectedRequests(t *testing.T) {
	c := newTestClient(t, config.Config{})
	c.send(httptest.NewRequest("GET", "http://example.org/", nil), 403)
	req := httptest.NewRequest("GET", "http://127.0.0.1:8080/api/workspace", nil)
	c.send(req, 403)
	req.Header.Set("X-Bluemine", "1")
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	c.send(req, 403)
	req = httptest.NewRequest("POST", "http://[::1]:8080/api/projects", strings.NewReader("{}"))
	req.Header.Set("X-Bluemine", "1")
	req.Header.Set("Content-Type", "text/plain")
	c.send(req, 415)

	// ----------------------------------------

	for _, data := range []string{`{"name":""}`, `{"name":"案件","unknown":true}`, `{"name":"案件"}{}`, "{", "{\"name\":\"\xff\"}"} {
		c.api("POST", "/api/projects", data, 400, nil)
	}
	c.api("POST", "/api/projects", strings.Repeat(" ", 512*1024+1), 413, nil)
	c.api("POST", "/api/login", "{}", 400, nil)
	c.api("GET", "/api/projects/0/issues", "", 400, nil)
	c.api("GET", "/api/issues/abc/events", "", 400, nil)
	c.api("GET", "/api/projects/1/issues", "", 404, nil)
	c.api("GET", "/api/issues/1/events", "", 404, nil)
}

// TestStoreError は保存先で生じたエラーの詳細が API 応答に漏れないことを確認します。
//
// # 引数
//   - t（*testing.T） テストの実行と結果の記録
//
// # 返り値
//   - なし
func TestStoreError(t *testing.T) {
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	handler, err := New(config.Config{}, db)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	c := testClient{t: t, handler: handler}
	rec := c.api("GET", "/api/workspace", "", 500, nil)
	if strings.Contains(rec.Body.String(), "sql:") {
		t.Fatal("データベースの内部エラーが返されました")
	}
}

// ----------------------------------------

// TestEmbeddedAssets は公開対象の画面と静的ファイルの配信、および SVG の構文を検証します。
//
// # 引数
//   - t（*testing.T） テストの実行と結果の記録
//
// # 返り値
//   - なし
func TestEmbeddedAssets(t *testing.T) {
	c := newTestClient(t, config.Config{})
	for path, media := range map[string]string{
		"/": "text/html", "/app.js": "javascript", "/views.js": "javascript", "/schedule.js": "javascript", "/tree.js": "javascript",
		"/admin.js": "javascript", "/admin.css": "text/css", "/gantt.js": "javascript", "/timeline.js": "javascript", "/gantt.css": "text/css",
		"/style.css": "text/css", "/views.css": "text/css", "/schedule.css": "text/css", "/icons.svg": "image/svg+xml",
		"/theme.js": "javascript", "/vendor/bulma/bulma.min.css": "text/css",
		"/vendor/bulma/LICENSE.txt": "text/plain", "/vendor/tabler/LICENSE.txt": "text/plain",
		"/mark.svg": "image/svg+xml", "/landscape.svg": "image/svg+xml",
	} {
		rec := c.send(httptest.NewRequest("GET", "http://localhost"+path, nil), 200)
		if rec.Body.Len() == 0 || !strings.Contains(rec.Header().Get("Content-Type"), media) ||
			rec.Header().Get("Content-Security-Policy") == "" || rec.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("画面または配信ヘッダーが正しくありません。%s", path)
		}
		if media == "image/svg+xml" {
			var svg struct {
				XMLName xml.Name `xml:"http://www.w3.org/2000/svg svg"`
			}
			if err := xml.Unmarshal(rec.Body.Bytes(), &svg); err != nil {
				t.Errorf("SVG の形式が正しくありません。%s %v", path, err)
			}
		}
		switch path {
		case "/":
			html := rec.Body.String()
			for _, file := range []string{"/theme.js", "/vendor/bulma/bulma.min.css"} {
				if !strings.Contains(html, file) {
					t.Errorf("トップページに同梱ファイルへの参照がありません。%s", file)
				}
			}
			if strings.Count(html, `href="/oss"`) != 2 || strings.Contains(html, "LICENSE.txt") ||
				strings.Contains(html, "Jeremy Thomas") || strings.Contains(html, "Paweł Kuna") {
				t.Error("ログイン画面と個人設定には各部品の著作権表示を直接置かず、OSS 一覧へ案内してください")
			}
			if strings.Contains(html, "https://") || strings.Contains(html, "http://") || strings.Contains(html, `="//`) {
				t.Error("トップページに外部サイトへの参照があります")
			}
		case "/vendor/bulma/bulma.min.css":
			if !strings.Contains(rec.Body.String(), "prefers-color-scheme:dark") || !strings.Contains(rec.Body.String(), "bulma.io v1.0.4") {
				t.Error("ダークモード対応の Bulma 1.0.4 が配信されていません")
			}
		case "/vendor/bulma/LICENSE.txt", "/vendor/tabler/LICENSE.txt":
			if !strings.Contains(rec.Body.String(), "MIT") || !strings.Contains(rec.Body.String(), "Copyright") {
				t.Errorf("ライセンスまたは著作権表示がありません。%s", path)
			}
		}
	}
	c.send(httptest.NewRequest("GET", "http://localhost/conf/server.toml", nil), 404)
}
