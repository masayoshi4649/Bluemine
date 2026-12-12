package web

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"html/template"
	"net/http"
	"runtime"
	"strings"
)

//go:embed oss.html
var ossTemplate string

//go:embed notices/bluemine.txt
var bluemineLicense string

//go:embed static/vendor/bulma/LICENSE.txt
var bulmaLicense string

//go:embed static/vendor/tabler/LICENSE.txt
var tablerLicense string

//go:embed notices/cc-by-4.0.txt
var gopherLicense string

//go:embed notices/go.json
var goNotices []byte

// ossItem は一覧で表示する名称、版、使用箇所とライセンスの原文をまとめます。
type ossItem struct {
	Name, Version, Description, License, Notice string
}

// ----------------------------------------

// newOSSPage は埋め込んだ原文を HTML として解釈されないように展開し、ログイン前にも読める一覧を用意します。
//
// # 引数
//   - なし
//
// # 返り値
//   - http.HandlerFunc 生成済みの一覧を返すハンドラー。失敗時は nil
//   - error 同梱データの読み込みまたは HTML の生成に失敗した場合のエラー
func newOSSPage() (http.HandlerFunc, error) {
	var modules []ossItem
	if err := json.Unmarshal(goNotices, &modules); err != nil {
		return nil, err
	}
	for i := range modules {
		if modules[i].Name == "Go" {
			modules[i].Version = strings.TrimPrefix(runtime.Version(), "go")
			modules[i].Description = "実行環境と標準ライブラリ"
		}
	}
	sections := []struct {
		Title string
		Items []ossItem
	}{
		{"", []ossItem{
			{Name: "Bluemine 本体", Description: "© 2026 masayoshi4649", License: "MIT", Notice: bluemineLicense},
		}},
		{"画面で使用している OSS", []ossItem{
			{Name: "Bulma", Version: "1.0.4", Description: "画面のレイアウト、フォーム、配色", License: "MIT", Notice: bulmaLicense},
			{Name: "Tabler Icons", Version: "3.57.0", Description: "メニューやボタンのアイコン", License: "MIT", Notice: tablerLicense},
		}},
		{"ロゴの原作", []ossItem{
			{Name: "Go Gopher", Description: "Renee French 氏の原作を基に、青いアーチから顔を出す姿に描き直しました。", License: "CC BY 4.0", Notice: gopherLicense},
		}},
		{"Go とライブラリ", modules},
	}

	// ----------------------------------------

	tmpl, err := template.New("oss").Parse(ossTemplate)
	if err != nil {
		return nil, err
	}
	var page bytes.Buffer
	if err := tmpl.Execute(&page, sections); err != nil {
		return nil, err
	}
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(page.Bytes())
	}, nil
}
