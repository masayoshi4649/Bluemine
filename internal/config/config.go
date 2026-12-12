// Package config は起動時に TOML 設定を集約し、値を検証します。
package config

import (
	"bytes"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/pelletier/go-toml/v2"
	"golang.org/x/crypto/bcrypt"
)

// Config は全ファイルを読み込んだ後の設定です。
type Config struct {
	Features  Features   `toml:"features"`
	Server    Server     `toml:"server"`
	MCP       MCP        `toml:"mcp"`
	Members   []string   `toml:"members"` // 旧設定の読み込み専用。参加者の決定には使いません。
	Users     []User     `toml:"users"`
	Templates []Template `toml:"templates"`
}

// Features はプロジェクトで個別指定していない機能の既定値です。
type Features struct {
	GroupAssignment bool `toml:"group_assignment"`
}

// MCP は標準入出力で動かすローカルの MCP サーバーの起動と書き込みの可否を設定します。
type MCP struct {
	Enabled    bool   `toml:"enabled"`
	AllowWrite bool   `toml:"allow_write"`
	Name       string `toml:"name"` // 旧設定の読み込み専用。記録者はトークンの所有者です。
}

// Server は待受先、データベースの絶対パス、画面の表示名を保持します。
type Server struct {
	Listen   string `toml:"listen"`
	Database string `toml:"database"`
	Name     string `toml:"name"`
}

// User は旧設定から初回に取り込む利用者です。パスワードのハッシュは画面に送信しません。
type User struct {
	Login        string `toml:"login" json:"login"`
	Name         string `toml:"name" json:"name"`
	PasswordHash string `toml:"password_hash" json:"-"`
	Admin        bool   `toml:"admin" json:"admin"`
	CanCreate    bool   `toml:"can_create" json:"canCreate"`
}

// Template はチケット作成時に適用できる定型文と確認項目です。
type Template struct {
	Name        string   `toml:"name" json:"name"`
	Kind        string   `toml:"kind" json:"kind"`
	Title       string   `toml:"title" json:"title"`
	Description string   `toml:"description" json:"description"`
	Checks      []string `toml:"checks" json:"checks"`
}

// ----------------------------------------

// Load は指定したディレクトリ直下の *.toml をファイル名順に読み込みます。
//
// # 引数
//   - dir（string） 設定ファイルを読み込むディレクトリ
//
// # 返り値
//   - Config 集約と検証を終えた設定
//   - error 読み込みまたは検証のエラー
func Load(dir string) (Config, error) {
	root, err := filepath.Abs(dir)
	if err != nil {
		return Config{}, fmt.Errorf("設定ディレクトリを特定できません。%w", err)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return Config{}, fmt.Errorf("設定ディレクトリを開けません。%w", err)
	}

	// ----------------------------------------

	cfg := Config{
		Server: Server{Listen: "127.0.0.1:8080", Database: "data/bluemine.db", Name: "Bluemine"},
		MCP:    MCP{Name: "MCP"},
	}
	sources := make(map[string]string)
	count := 0
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".toml") {
			continue
		}
		path := filepath.Join(root, entry.Name())
		if err := cfg.readFile(path, sources); err != nil {
			return Config{}, fmt.Errorf("設定ファイル %s の読み込みに失敗しました。%w", path, err)
		}
		count++
	}
	if count == 0 {
		return Config{}, fmt.Errorf("%s 直下に設定ファイル（*.toml）がありません", root)
	}

	// ----------------------------------------

	if err := cfg.validate(); err != nil {
		return Config{}, err
	}
	if !filepath.IsAbs(cfg.Server.Database) {
		cfg.Server.Database = filepath.Join(filepath.Dir(root), cfg.Server.Database)
	}
	return cfg, nil
}

// readFile はファイル間の設定の重複を検出し、値を読み込みます。
//
// # 引数
//   - path（string） 読み込む設定ファイルの絶対パス
//   - sources（map[string]string） 各設定キーを定義したファイルの記録
//
// # 返り値
//   - error ファイルの読み込み、キーの重複、TOML の解析に関するエラー
func (cfg *Config) readFile(path string, sources map[string]string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("ファイルを開けません。%w", err)
	}
	if !utf8.Valid(data) {
		return errors.New("UTF-8 で保存してください")
	}
	data = bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})

	// ----------------------------------------

	// 構造体へのデコードではキーの大文字・小文字が区別されないため、原文のキーも確認します。
	var raw map[string]any
	if err := toml.Unmarshal(data, &raw); err != nil {
		return decodeError("TOML の記述が不正です", err)
	}
	if err := checkCase(raw); err != nil {
		return err
	}
	for key := range raw {
		if prev, exists := sources[key]; exists {
			return fmt.Errorf("設定 %q は %s ですでに定義されています", key, prev)
		}
		sources[key] = path
	}

	// ----------------------------------------

	if err := toml.NewDecoder(bytes.NewReader(data)).DisallowUnknownFields().Decode(cfg); err != nil {
		var missing *toml.StrictMissingError
		if errors.As(err, &missing) && len(missing.Errors) > 0 {
			return fmt.Errorf("不明な設定 %q があります", strings.Join(missing.Errors[0].Key(), "."))
		}
		return decodeError("設定の型が不正です", err)
	}
	return nil
}

// decodeError はパスワードなどの入力値を含めずに TOML の誤りの位置を示します。
//
// # 引数
//   - message（string） 利用者に伝えるエラーの説明
//   - err（error） TOML の解析エラー
//
// # 返り値
//   - error 取得できた場合に行番号と列番号を含む設定エラー
func decodeError(message string, err error) error {
	var problem *toml.DecodeError
	if errors.As(err, &problem) {
		row, col := problem.Position()
		return fmt.Errorf("%d 行 %d 列目の%s", row, col, message)
	}
	return errors.New(message)
}

// checkCase はテーブルや配列の中も含めて設定キーの表記を確認します。
//
// # 引数
//   - value（any） 検査対象の TOML の値
//
// # 返り値
//   - error キーに大文字が含まれている場合のエラー
func checkCase(value any) error {
	switch v := value.(type) {
	case map[string]any:
		for k, child := range v {
			if k != strings.ToLower(k) {
				return fmt.Errorf("設定キー %q は小文字で指定してください", k)
			}
			if err := checkCase(child); err != nil {
				return err
			}
		}
	case []any:
		for _, item := range v {
			if err := checkCase(item); err != nil {
				return err
			}
		}
	}
	return nil
}

// ----------------------------------------

var (
	loginPattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,79}$`)
	// bcrypt.Cost が検証しない符号化文字と、ソルト・ダイジェストの末尾の余剰ビットも確認します。
	hashPattern = regexp.MustCompile(`^\$2[aby]\$[0-9]{2}\$[./A-Za-z0-9]{21}[.Oeu][./A-Za-z0-9]{30}[.CGKOSWaeimquy26]$`)
)

// validate はウェブサーバー、MCP、旧設定、認証、起票用テンプレートの設定を検証します。
//
// # 引数
//   - なし
//
// # 返り値
//   - error 最初に見つかった設定エラー
func (cfg Config) validate() error {
	host, port, err := net.SplitHostPort(cfg.Server.Listen)
	number, portErr := strconv.ParseUint(port, 10, 16)
	ip := net.ParseIP(host)
	if err != nil || portErr != nil || number == 0 || (ip == nil && host != "" && host != "localhost") {
		return errors.New("server.listen には IP アドレスまたは localhost と、1〜65535 のポート番号を指定してください")
	}
	// 端末外での初期登録は、データベースの利用者を確認できる起動時に制限します。
	if !validLine(cfg.Server.Name, 80) {
		return errors.New("server.name は 1〜80 文字で指定してください")
	}
	if strings.TrimSpace(cfg.Server.Database) == "" || strings.ContainsAny(cfg.Server.Database, "\r\n\x00") {
		return errors.New("server.database にデータベースのファイル名を指定してください")
	}
	if !validLine(cfg.MCP.Name, 80) {
		return errors.New("mcp.name は 1〜80 文字の 1 行で指定してください")
	}

	// ----------------------------------------

	members := make(map[string]bool)
	for i, name := range cfg.Members {
		if !validLine(name, 80) || members[name] {
			return fmt.Errorf("members の %d 件目は重複のない 1〜80 文字の名前にしてください", i+1)
		}
		members[name] = true
	}
	logins, names := make(map[string]bool), make(map[string]bool)
	for i, u := range cfg.Users {
		login := strings.ToLower(u.Login)
		if !loginPattern.MatchString(u.Login) || logins[login] {
			return fmt.Errorf("users の %d 件目の login が不正または重複しています", i+1)
		}
		if !validLine(u.Name, 80) || names[u.Name] {
			return fmt.Errorf("users の %d 件目の name は重複のない 1〜80 文字の名前にしてください", i+1)
		}
		if _, err := bcrypt.Cost([]byte(u.PasswordHash)); err != nil || !hashPattern.MatchString(u.PasswordHash) {
			return fmt.Errorf("users の %d 件目の password_hash が有効な bcrypt 形式ではありません", i+1)
		}
		logins[login], names[u.Name] = true, true
	}

	// ----------------------------------------

	templates := make(map[string]bool)
	for i, t := range cfg.Templates {
		if !validLine(t.Name, 80) || templates[t.Name] {
			return fmt.Errorf("templates の %d 件目の name は重複のない 1〜80 文字の名前にしてください", i+1)
		}
		templates[t.Name] = true
		if t.Kind != "task" && t.Kind != "bug" && t.Kind != "feature" {
			return fmt.Errorf("テンプレート %q の kind は task、bug、feature のいずれかにしてください", t.Name)
		}
		if utf8.RuneCountInString(t.Title) > 200 || strings.ContainsAny(t.Title, "\r\n\x00") ||
			utf8.RuneCountInString(t.Description) > 10000 || strings.ContainsRune(t.Description, 0) {
			return fmt.Errorf("テンプレート %q の件名は 200 文字、説明は 10000 文字以内にしてください", t.Name)
		}
		if len(t.Checks) > 100 {
			return fmt.Errorf("テンプレート %q の確認項目は 100 件以内にしてください", t.Name)
		}
		for _, check := range t.Checks {
			if !validLine(check, 200) {
				return fmt.Errorf("テンプレート %q の確認項目は 1〜200 文字で指定してください", t.Name)
			}
		}
	}
	return nil
}

// validLine は前後の空白や改行を含まない単一行の文字列か確認します。
//
// # 引数
//   - s（string） 検査対象の文字列
//   - limit（int） 許容する最大文字数
//
// # 返り値
//   - bool 条件を満たす場合は真
func validLine(s string, limit int) bool {
	return s != "" && strings.TrimSpace(s) == s && !strings.ContainsAny(s, "\r\n\x00") && utf8.RuneCountInString(s) <= limit
}
