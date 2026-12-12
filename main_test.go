package main

import (
	"context"
	"encoding/json"

	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/masayoshi4649/Bluemine/internal/config"

	"golang.org/x/crypto/bcrypt"
)

// TestServer は通常のサーバーが初回登録を求め、設定した保存先を使うことを確認します。
//
// # 引数
//   - t（*testing.T） 起動と停止の検証に使用するテスト
//
// # 返り値
//   - なし
func TestServer(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "conf")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "server.toml"), []byte("[server]\ndatabase = '通常用.db'"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	stopped := make(chan error, 1)
	go func() { stopped <- serve(ctx, cfg, listener) }()

	// ----------------------------------------

	req, err := http.NewRequestWithContext(ctx, "GET", "http://"+listener.Addr().String()+"/api/workspace", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-Bluemine", "1")
	client := &http.Client{Timeout: 5 * time.Second}
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var state struct{ Setup bool }
	if err := json.NewDecoder(res.Body).Decode(&state); err != nil || !state.Setup {
		t.Fatalf("初回管理者の設定画面を取得できません。%v", err)
	}
	stop()
	if err := <-stopped; err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(cfg.Server.Database); err != nil {
		t.Fatalf("指定した保存先を使用していません。%v", err)
	}
}

// ----------------------------------------

// TestHash は標準入力の改行処理とハッシュの照合、バイト数の制限を確認します。
//
// # 引数
//   - t（*testing.T） 照合結果と境界値を検証するテスト
//
// # 返り値
//   - なし
func TestHash(t *testing.T) {
	for _, value := range []string{"短い", "テスト用パスワード", strings.Repeat("a", 72), strings.Repeat("b", 73)} {
		in, err := os.CreateTemp(t.TempDir(), "入力-*")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := in.WriteString(value + "\r\n"); err != nil {
			t.Fatal(err)
		}
		if _, err := in.Seek(0, 0); err != nil {
			t.Fatal(err)
		}
		var out strings.Builder
		err = printHash(in, &out)
		in.Close()
		if len(value) < 8 || len(value) > 72 {
			if err == nil || out.Len() != 0 {
				t.Error("長さの制限が無効です")
			}
			continue
		}
		if err != nil || bcrypt.CompareHashAndPassword([]byte(strings.TrimSpace(out.String())), []byte(value)) != nil {
			t.Errorf("照合に失敗しました。%v", err)
		}
	}
}
