package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

// writeConfig はテスト専用の設定ファイルを作ります。
//
// # 引数
//   - t（*testing.T） テストの実行と結果の記録
//   - dir（string） 保存先のディレクトリ
//   - name（string） 設定ファイル名
//   - body（string） 書き込む設定内容
//
// # 返り値
//   - なし
func writeConfig(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
}

// ----------------------------------------

// TestDefaults は設定ディレクトリの探索範囲、既定値、相対パスの起点を確認します。
//
// # 引数
//   - t（*testing.T） テストの実行と結果の記録
//
// # 返り値
//   - なし
func TestDefaults(t *testing.T) {
	dir := t.TempDir()
	writeConfig(t, dir, "sample.toml.example", "無視するファイル")
	child := filepath.Join(dir, "sub.toml")
	if err := os.Mkdir(child, 0700); err != nil {
		t.Fatal(err)
	}
	writeConfig(t, child, "nested.toml", "無視するファイル")
	if _, err := Load(dir); err == nil {
		t.Fatal("直下に *.toml がない場合に読み込めました")
	}

	// ----------------------------------------

	writeConfig(t, dir, "main.toml", "\ufeff# 既定値を利用します\n")
	cfg, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := Server{Listen: "127.0.0.1:8080", Name: "Bluemine", Database: filepath.Join(filepath.Dir(dir), "data", "bluemine.db")}
	if cfg.Server != want {
		t.Fatalf("既定値が異なります。取得 %v、期待値 %v", cfg.Server, want)
	}
	if cfg.MCP != (MCP{Name: "MCP"}) {
		t.Fatalf("MCP の既定値が異なります。取得 %+v", cfg.MCP)
	}
	if cfg.Features.GroupAssignment {
		t.Fatal("既定でグループへの割り当てが有効です")
	}
}

// TestMCP は MCP の有効化と書き込み許可を別々に設定できることを確認します。
//
// # 引数
//   - t（*testing.T） テストの実行と結果の記録
//
// # 返り値
//   - なし
func TestMCP(t *testing.T) {
	dir := t.TempDir()
	writeConfig(t, dir, "server.toml", "[server]\nname='検証環境'")
	writeConfig(t, dir, "mcp.toml", "[mcp]\nenabled=true")
	cfg, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MCP != (MCP{Enabled: true, Name: "MCP"}) {
		t.Fatalf("MCP の読み取り専用設定が異なります。取得 %+v", cfg.MCP)
	}

	// ----------------------------------------

	name := strings.Repeat("名", 80)
	writeConfig(t, dir, "mcp.toml", fmt.Sprintf("[mcp]\nenabled=true\nallow_write=true\nname=%q", name))
	cfg, err = Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MCP != (MCP{Enabled: true, AllowWrite: true, Name: name}) || cfg.Server.Name != "検証環境" {
		t.Fatalf("MCP の書き込み許可または旧設定の記録者名が異なります。取得 %+v", cfg.MCP)
	}
}

// TestLoad は複数ファイルから設定を集約し、認証時の外部待受を許可することを確認します。
//
// # 引数
//   - t（*testing.T） テストの実行と結果の記録
//
// # 返り値
//   - なし
func TestLoad(t *testing.T) {
	dir := t.TempDir()
	hash, err := bcrypt.GenerateFromPassword([]byte("検証用"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	writeConfig(t, dir, "30-users.toml", fmt.Sprintf(`[[users]]
login = "user_1"
name = "田中"
admin = true
can_create = true
password_hash = "%s"`, hash))
	writeConfig(t, dir, "10-main.toml", `members = ["田中", "山本"]
[features]
group_assignment = true
[server]
listen = ":8200"
database = "保存先/案件.db"
name = "開発室"`)
	writeConfig(t, dir, "20-templates.toml", `[[templates]]
name = "調査依頼"
kind = "bug"
title = "【調査】 "
description = "再現手順\n期待する結果"
checks = ["調査", "報告"]

[[templates]]
name = "新機能"
kind = "feature"`)

	// ----------------------------------------

	cfg, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Server.Database != filepath.Join(filepath.Dir(dir), "保存先", "案件.db") ||
		cfg.Server.Listen != ":8200" || cfg.Server.Name != "開発室" {
		t.Fatalf("サーバー設定が異なります。取得 %v", cfg.Server)
	}
	if !cfg.Features.GroupAssignment {
		t.Fatal("グループへの割り当ての有効化が反映されません")
	}
	if len(cfg.Members) != 2 || len(cfg.Templates) != 2 || cfg.Templates[0].Checks[1] != "報告" ||
		len(cfg.Users) != 1 || cfg.Users[0].PasswordHash != string(hash) {
		t.Fatal("分割した設定が正しく反映されません")
	}
	if !cfg.Users[0].Admin || !cfg.Users[0].CanCreate {
		t.Fatal("旧設定の管理者指定またはプロジェクト作成権限が反映されません")
	}
	encoded, err := json.Marshal(cfg.Users)
	if err != nil || strings.Contains(string(encoded), string(hash)) {
		t.Fatal("利用者情報をハッシュなしで出力できません")
	}
}

// TestPaths は絶対パスを維持し、IPv6 のループバックを利用できることを確認します。
//
// # 引数
//   - t（*testing.T） テストの実行と結果の記録
//
// # 返り値
//   - なし
func TestPaths(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "記録.db")
	writeConfig(t, dir, "main.toml", fmt.Sprintf("[server]\nlisten='[::1]:8080'\ndatabase=%q", path))
	cfg, err := Load(dir)
	if err != nil || cfg.Server.Database != path {
		t.Fatalf("絶対パスの設定を読み込めません。取得 %q、エラー %v", cfg.Server.Database, err)
	}
}

// ----------------------------------------

// TestDuplicate は先に読み込んだ設定を後のファイルで上書きできないことを確認します。
//
// # 引数
//   - t（*testing.T） テストの実行と結果の記録
//
// # 返り値
//   - なし
func TestDuplicate(t *testing.T) {
	dir := t.TempDir()
	writeConfig(t, dir, "20.toml", "[server]\nname='二番目'")
	writeConfig(t, dir, "10.toml", "[server]\nname='一番目'")
	_, err := Load(dir)
	if err == nil || !strings.Contains(err.Error(), "20.toml") || !strings.Contains(err.Error(), "10.toml") {
		t.Fatalf("重複している両方のファイル名が必要です。エラー %v", err)
	}
}

// TestInvalid は不明なキーと不正な値を指定した場合に読み込みが失敗することを確認します。
//
// # 引数
//   - t（*testing.T） テストの実行と結果の記録
//
// # 返り値
//   - なし
func TestInvalid(t *testing.T) {
	dir := t.TempDir()
	cases := map[string]string{
		"UTF-8 以外": "#\xff",
		"構文":       "[server",
		"型":        "members=1",
		"重複キー":     "members=[]\nmembers=[]",
		"不明なキー":    "server.port=1234",
		"不明なテーブル":  "[unknown]",
		"大文字のキー":   "server.Name='表示名'",

		"ポートなし":             "server.listen='127.0.0.1'",
		"ポート番号の上限超過":        "server.listen='127.0.0.1:65536'",
		"空のパス":              "server.database=' '",
		"空の名前":              "server.name=''",
		"旧 MCP 設定の空の記録者名":   "mcp.name=''",
		"旧 MCP 設定の記録者名の長さ":  fmt.Sprintf("mcp.name=%q", strings.Repeat("名", 81)),
		"旧 MCP 設定の改行入り記録者名": `mcp.name="担当\n者"`,
		"MCP の不正な書き込み許可":    "mcp.allow_write='true'",
		"担当者の重複":            "members=['山本','山本']",
		"担当者の長さ":            fmt.Sprintf("members=[%q]", strings.Repeat("名", 81)),
		"ハッシュ未指定":           "[[users]]\nlogin='abc'\nname='山本'",
		"ハッシュ不正":            "[[users]]\nlogin='abc'\nname='山本'\npassword_hash='平文'",
		"テンプレート種別":          "[[templates]]\nname='確認'\nkind='none'",
		"テンプレート名の重複":        strings.Repeat("[[templates]]\nname='確認'\nkind='task'\n", 2),
		"確認項目の空白":           "[[templates]]\nname='確認'\nkind='task'\nchecks=[' ']",
		"確認項目の件数超過":         "[[templates]]\nname='確認'\nkind='task'\nchecks=[" + strings.Repeat("'項目',", 101) + "]",
	}
	for name, data := range cases {
		writeConfig(t, dir, "main.toml", data)
		if _, err := Load(dir); err == nil {
			t.Errorf("%s を拒否できません", name)
		}
	}
}

// TestDuplicateUsers は利用者の表記と重複を検証します。
//
// # 引数
//   - t（*testing.T） テストの実行と結果の記録
//
// # 返り値
//   - なし
func TestDuplicateUsers(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("検証用"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	const user = "[[users]]\nlogin=%q\nname=%q\npassword_hash=%q\n"
	first := fmt.Sprintf(user, "abc", "田中", hash)
	dir := t.TempDir()
	for _, second := range []string{
		fmt.Sprintf(user, "ABC", "山本", hash),
		fmt.Sprintf(user, "xyz", "田中", hash),
		fmt.Sprintf(user, "山本", "山本", hash),
		fmt.Sprintf(user, "xyz", "山本", string(hash[:59])+"!"),
	} {
		writeConfig(t, dir, "users.toml", first+second)
		if _, err := Load(dir); err == nil {
			t.Fatal("利用者情報の不備を検出できません")
		}
	}
}
