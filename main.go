// Bluemine はプロジェクトとチケットを管理するウェブサーバーと MCP サーバーを提供します。
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/masayoshi4649/Bluemine/internal/config"
	"github.com/masayoshi4649/Bluemine/internal/mcpserver"
	"github.com/masayoshi4649/Bluemine/internal/store"
	"github.com/masayoshi4649/Bluemine/internal/web"
	"golang.org/x/crypto/bcrypt"
	"golang.org/x/term"
)

// main は起動オプションを読み取り、サーバーまたはパスワードのハッシュ生成を実行します。
// 起動失敗時は終了コード 1、不正な引数を指定したときは 2 で終了します。
//
// # 引数
//   - なし
//
// # 返り値
//   - なし
func main() {
	dir := flag.String("conf", "conf", "設定ファイルのあるフォルダ")
	hash := flag.Bool("hash-password", false, "標準入力のパスワードから設定用のハッシュを生成して終了")
	mcp := flag.Bool("mcp", false, "標準入出力で MCP サーバーを起動")
	flag.Parse()
	if flag.NArg() != 0 || (*hash && *mcp) {
		flag.Usage()
		os.Exit(2)
	}
	if *hash {
		if err := printHash(os.Stdin, os.Stdout); err != nil {
			log.Fatal(err)
		}
		return
	}

	// ----------------------------------------

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, *dir, *mcp); err != nil && !errors.Is(err, context.Canceled) {
		log.Fatal(err)
	}
}

// ----------------------------------------

// printHash は対話端末では入力を表示せず、利用者設定用のハッシュを出力します。
//
// # 引数
//   - in（*os.File） パスワードの入力元
//   - out（io.Writer） ハッシュの出力先
//
// # 返り値
//   - error 入出力、長さの検証または変換に失敗した場合のエラー
func printHash(in *os.File, out io.Writer) error {
	var password []byte
	var err error
	fd := int(in.Fd())
	if term.IsTerminal(fd) {
		fmt.Fprint(os.Stderr, "パスワードを入力してください（8〜72 バイト） ")
		password, err = term.ReadPassword(fd)
		fmt.Fprintln(os.Stderr)
	} else {
		var line string
		line, err = bufio.NewReader(io.LimitReader(in, 75)).ReadString('\n')
		password = []byte(strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r"))
	}
	if err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("パスワードを読み取れませんでした。%w", err)
	}
	if len(password) < 8 || len(password) > 72 {
		return errors.New("パスワードは 8〜72 バイトで指定してください")
	}
	hash, err := bcrypt.GenerateFromPassword(password, bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("ハッシュを作成できませんでした。%w", err)
	}
	_, err = fmt.Fprintln(out, string(hash))
	return err
}

// ----------------------------------------

// run は設定を読み込み、選択された方式でサーバーを起動します。
//
// # 引数
//   - ctx（context.Context） 停止通知
//   - dir（string） 設定フォルダ
//   - mcp（bool） 標準入出力で MCP を使う場合は真
//
// # 返り値
//   - error 設定の読み込み、起動、実行または終了時のエラー
func run(ctx context.Context, dir string, mcp bool) error {
	cfg, err := config.Load(dir)
	if err != nil {
		return fmt.Errorf("設定を読み込めませんでした。%w", err)
	}
	if mcp {
		if !cfg.MCP.Enabled {
			return errors.New("MCP は無効です。設定の [mcp] で enabled = true を指定してください")
		}
		return serve(ctx, cfg, nil)
	}
	listener, err := net.Listen("tcp", cfg.Server.Listen)
	if err != nil {
		return fmt.Errorf("待ち受けを開始できませんでした。%w", err)
	}
	defer listener.Close()
	return serve(ctx, cfg, listener)
}

// serve は保存先を用意し、終了通知に応じて処理中のリクエストを待って停止します。
//
// # 引数
//   - ctx（context.Context） 停止通知
//   - cfg（config.Config） 検証済みの設定
//   - listener（net.Listener） HTTP の待ち受け先。標準入出力による MCP の場合は nil
//
// # 返り値
//   - error 保存先の準備、起動、処理または終了時のエラー
func serve(ctx context.Context, cfg config.Config, listener net.Listener) error {
	db, err := store.Open(cfg.Server.Database)
	if err != nil {
		return fmt.Errorf("保存先を開けませんでした。%w", err)
	}
	defer db.Close()
	db.SetGroupAssignmentDefault(cfg.Features.GroupAssignment)
	if listener == nil {
		return mcpserver.Run(ctx, db, cfg.MCP)
	}

	// ----------------------------------------

	handler, err := web.New(cfg, db)
	if err != nil {
		return err
	}
	server := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       time.Minute,
		MaxHeaderBytes:    32 << 10,
	}
	log.Printf("%s を起動しました。 http://%s/", cfg.Server.Name, listener.Addr())
	stopped := make(chan error, 1)
	go func() { stopped <- server.Serve(listener) }()
	select {
	case err := <-stopped:
		return fmt.Errorf("サーバーが停止しました。%w", err)
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return server.Shutdown(shutdown)
	}
}
