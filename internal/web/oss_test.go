package web

import (
	"encoding/json"
	"html"
	"net/http/httptest"
	"os"
	"runtime"
	"strings"
	"testing"

	"github.com/masayoshi4649/Bluemine/internal/config"
)

// TestOSSPage は未ログインで一覧を開けることと、本体と各部品の原文が個別に収録されることを確認します。
//
// # 引数
//   - t（*testing.T） テストの実行と結果の記録
//
// # 返り値
//   - なし
func TestOSSPage(t *testing.T) {
	c := newTestClient(t, config.Config{})
	c.cookie = nil
	rec := c.send(httptest.NewRequest("GET", "http://localhost/oss", nil), 200)
	if rec.Header().Get("Content-Type") != "text/html; charset=utf-8" || rec.Header().Get("Content-Security-Policy") == "" {
		t.Error("OSS 一覧の配信ヘッダーが正しくありません")
	}
	page := html.UnescapeString(rec.Body.String())
	for _, text := range []string{
		"/theme.js", "/vendor/bulma/bulma.min.css", "Bluemine 本体", "画面で使用している OSS", "ロゴの原作",
		"Go とライブラリ", "Renee French", "CC BY 4.0", "https://go.dev/blog/gopher",
		"github.com/modelcontextprotocol/go-sdk", "modernc.org/sqlite", "github.com/pelletier/go-toml/v2",
	} {
		if !strings.Contains(page, text) {
			t.Errorf("OSS 一覧に必要な表示がありません。%s", text)
		}
	}
	if strings.Contains(page, `src="http`) || strings.Contains(page, `src="//`) || strings.Contains(page, "/app.js") {
		t.Error("OSS 一覧が外部の素材または作業画面の読み込みに依存しています")
	}

	// ----------------------------------------

	license, err := os.ReadFile("../../LICENSE")
	if err != nil {
		t.Fatal(err)
	}
	if string(license) != bluemineLicense {
		t.Error("本体の原文が LICENSE と一致しません。scripts/update-licenses.ps1 で更新してください")
	}
	var modules []ossItem
	if err := json.Unmarshal(goNotices, &modules); err != nil {
		t.Fatal(err)
	}
	rows := strings.Split(page, "<details>")[1:]
	if len(rows) != 4+len(modules) {
		t.Fatalf("本体、画面部品、ロゴ、Go とライブラリを個別に開けません。項目数 %d", len(rows))
	}
	for i, notice := range []string{bluemineLicense, bulmaLicense, tablerLicense, gopherLicense} {
		if notice == "" || !strings.Contains(rows[i], notice) {
			t.Errorf("%d 番目の項目に対応する原文がありません", i+1)
		}
	}
	for i, module := range modules {
		if module.Name == "Go" {
			module.Version = strings.TrimPrefix(runtime.Version(), "go")
		}
		for _, field := range []string{module.Name, module.Version, module.License, module.Notice} {
			if field == "" || !strings.Contains(rows[i+4], field) {
				t.Errorf("%s の名称、版、ライセンス名または原文が不足しています", module.Name)
			}
		}
	}
}
