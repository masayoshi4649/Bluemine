package web

import (
	"errors"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/masayoshi4649/Bluemine/internal/config"
	"github.com/masayoshi4649/Bluemine/internal/store"
	"golang.org/x/crypto/bcrypt"
)

// TestLocalSetup は端末内から初回登録を完了するまで外部公開できないことを確認します。
//
// # 引数
//   - t（*testing.T） テストの実行と結果の記録
//
// # 返り値
//   - なし
func TestLocalSetup(t *testing.T) {
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, listen := range []string{":8080", "0.0.0.0:8080", "[::]:8080", "192.0.2.1:8080"} {
		if h, err := New(config.Config{Server: config.Server{Listen: listen}}, db); err == nil || h != nil {
			t.Fatalf("初期設定前に %s で起動できました", listen)
		}
	}

	// ----------------------------------------

	h, err := New(config.Config{Server: config.Server{Listen: "127.0.0.1:8080"}}, db)
	if err != nil {
		t.Fatal(err)
	}
	const setup = `{"login":"owner","name":"責任者","password":"first-password"}`
	req := httptest.NewRequest("POST", "https://localhost/api/setup", strings.NewReader(setup))
	req.RemoteAddr = "192.0.2.1:12345"
	req.Header.Set("X-Bluemine", "1")
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 403 {
		t.Fatalf("端末外からの初回登録に %d が返りました", rec.Code)
	}
	c := &testClient{t: t, handler: h}
	var ws struct{ Setup bool }
	c.api("GET", "/api/workspace", "", 200, &ws)
	if !ws.Setup {
		t.Fatal("端末内で初期設定が案内されません")
	}
	c.api("POST", "/api/setup", setup, 204, nil)
	c.api("POST", "/api/setup", setup, 409, nil)
	c.api("GET", "/api/workspace", "", 401, nil)
	if _, err := New(config.Config{Server: config.Server{Listen: ":8080"}}, db); err != nil {
		t.Fatalf("初期設定後の外部公開に失敗しました。%v", err)
	}
}

// ----------------------------------------

// legacyPasswordHash は旧設定の取り込み確認に使うパスワードハッシュを作ります。
//
// # 引数
//   - t（*testing.T） ハッシュの生成失敗を報告するテスト
//   - password（string） テスト用パスワード
//
// # 返り値
//   - string bcrypt 形式のパスワードハッシュ
func legacyPasswordHash(t *testing.T, password string) string {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	return string(hash)
}

// TestLegacyUsersRequireAdmin は旧設定に複数名いる場合、管理者の指定なしでは一人も登録されないことを確認します。
//
// # 引数
//   - t（*testing.T） テストの実行と結果の記録
//
// # 返り値
//   - なし
func TestLegacyUsersRequireAdmin(t *testing.T) {
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	cfg := config.Config{Users: []config.User{
		{Login: "worker", Name: "担当者", CanCreate: true, PasswordHash: legacyPasswordHash(t, "worker-password")},
		{Login: "owner", Name: "責任者", PasswordHash: legacyPasswordHash(t, "owner-password")},
	}}
	if h, err := New(cfg, db); !errors.Is(err, store.ErrInvalid) || h != nil {
		t.Fatalf("旧設定で管理者の指定がない場合の判定が不正です。%v", err)
	}
	if ready, err := db.HasAccounts(t.Context()); err != nil || ready {
		t.Fatalf("取り込み失敗後に利用者が未登録であることを確認できません。%v", err)
	}

	// ----------------------------------------

	cfg.Users[1].Admin = true
	if _, err := New(cfg, db); err != nil {
		t.Fatal(err)
	}
	for _, want := range cfg.Users {
		got, err := db.AccountByLogin(t.Context(), want.Login)
		if err != nil || !got.Active || got.Admin != want.Admin || got.CanCreate != want.CanCreate {
			t.Fatalf("%s の有効状態または権限を引き継げません。%v", want.Login, err)
		}
	}
}

// ----------------------------------------

// TestLegacyUsersImportedOnce は旧設定が一名なら管理者にし、再起動後は保存済みの利用者を維持することを確認します。
//
// # 引数
//   - t（*testing.T） テストの実行と結果の記録
//
// # 返り値
//   - なし
func TestLegacyUsersImportedOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "migration.db")
	cfg := config.Config{Users: []config.User{
		{Login: "owner", Name: "旧表示名", PasswordHash: legacyPasswordHash(t, "old-password")},
	}}
	newHash := legacyPasswordHash(t, "new-password")
	if !t.Run("初回起動", func(t *testing.T) {
		db, err := store.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		if _, err := New(cfg, db); err != nil {
			t.Fatal(err)
		}
		owner, err := db.AccountByLogin(t.Context(), "owner")
		if err != nil || !owner.Active || !owner.Admin || owner.PasswordHash != cfg.Users[0].PasswordHash {
			t.Fatalf("旧設定の一名を管理者として引き継げません。%v", err)
		}
		ctx := store.WithAccount(t.Context(), owner)
		owner.Name = "新表示名"
		owner.PasswordHash = newHash
		if _, err := db.SaveAccount(ctx, owner); err != nil {
			t.Fatal(err)
		}
	}) {
		return
	}

	// ----------------------------------------

	cfg.Users = append(cfg.Users, config.User{Login: "extra", Name: "後から追記", Admin: true, PasswordHash: legacyPasswordHash(t, "extra-password")})
	db, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := New(cfg, db); err != nil {
		t.Fatal(err)
	}
	owner, err := db.AccountByLogin(t.Context(), "owner")
	if err != nil || owner.Name != "新表示名" || owner.PasswordHash != newHash || !owner.Admin {
		t.Fatalf("再起動後に変更済みの管理者情報が維持されません。%v", err)
	}
	if _, err := db.AccountByLogin(t.Context(), "extra"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("初回以外の追記が無視されていません。%v", err)
	}
}
