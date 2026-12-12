package web

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/masayoshi4649/Bluemine/internal/config"
	"github.com/masayoshi4649/Bluemine/internal/store"
)

// imageRequest は画像投稿用のリクエストを作り、拡張子と申告形式が実際の画像と異なるようにします。
//
// # 引数
//   - t（*testing.T） テストの実行と結果の記録
//   - path（string） 画像の投稿先の経路
//   - data（[]byte） 画像の内容。未指定の場合は nil
//   - fields（map[string]string） フォームに追加する項目名と値
//
// # 返り値
//   - *http.Request 投稿用のリクエスト
func imageRequest(t *testing.T, path string, data []byte, fields map[string]string) *http.Request {
	t.Helper()
	var buf bytes.Buffer
	form := multipart.NewWriter(&buf)
	if data != nil {
		part, err := form.CreateFormFile("image", "添付.txt")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	for k, v := range fields {
		if err := form.WriteField(k, v); err != nil {
			t.Fatal(err)
		}
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", "https://localhost"+path, &buf)
	req.Header.Set("X-Bluemine", "1")
	req.Header.Set("Content-Type", form.FormDataContentType())
	return req
}

// ----------------------------------------

// TestImage は画像付きコメントの登録、画像だけの登録、履歴と画像の取得を確認します。
//
// # 引数
//   - t（*testing.T） テストの実行と結果の記録
//
// # 返り値
//   - なし
func TestImage(t *testing.T) {
	c := newTestClient(t, config.Config{})
	var p store.Project
	c.api("POST", "/api/projects", `{"name":"添付の確認"}`, 200, &p)
	issues := fmt.Sprintf("/api/projects/%d/issues", p.ID)
	var first, second store.Issue
	const issue = `{"title":"画面確認","kind":"task","status":"todo","priority":"normal"}`
	c.api("POST", issues, issue, 200, &first)
	c.api("POST", issues, issue, 200, &second)
	path := fmt.Sprintf("/api/issues/%d/images", first.ID)

	// ----------------------------------------

	pixels := image.NewGray(image.Rect(0, 0, 2, 2))
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, pixels); err != nil {
		t.Fatal(err)
	}
	fields := map[string]string{"body": "修正後の画面です", "minutes": "30"}
	result := c.send(imageRequest(t, path, encoded.Bytes(), fields), 200)
	var event store.Event
	if err := json.Unmarshal(result.Body.Bytes(), &event); err != nil {
		t.Fatal(err)
	}
	if event.IssueID != first.ID || event.ImageType != "image/png" || event.Actor != "ローカル利用者" ||
		event.Minutes != 30 || event.Body != fields["body"] {
		t.Fatalf("添付時の履歴が正しくありません。%+v", event)
	}
	file := fmt.Sprintf("%s/%d", path, event.ID)
	req := httptest.NewRequest("GET", "https://localhost"+file, nil)
	c.send(req, 403)
	req.Header.Set("X-Bluemine", "1")
	result = c.send(req, 200)
	if !bytes.Equal(result.Body.Bytes(), encoded.Bytes()) || result.Header().Get("Content-Type") != "image/png" ||
		result.Header().Get("X-Content-Type-Options") != "nosniff" ||
		result.Header().Get("Content-Security-Policy") != "default-src 'none'" || result.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("添付画像または配信ヘッダーが正しくありません")
	}
	c.api("GET", fmt.Sprintf("/api/issues/%d/images/%d", second.ID, event.ID), "", 404, nil)
	auth := &testClient{t: t, handler: c.handler}
	auth.api("GET", file, "", 401, nil)
	auth.send(imageRequest(t, path, encoded.Bytes(), nil), 401)

	// ----------------------------------------

	encoded.Reset()
	if err := jpeg.Encode(&encoded, pixels, nil); err != nil {
		t.Fatal(err)
	}
	c.send(imageRequest(t, path, encoded.Bytes(), nil), 200)
	var events []store.Event
	c.api("GET", fmt.Sprintf("/api/issues/%d/events", first.ID), "", 200, &events)
	if len(events) != 3 || events[0].ImageType != "image/jpeg" || events[1].ImageType != "image/png" ||
		events[2].ImageType != "" {
		t.Fatalf("履歴に画像の形式が反映されません。%+v", events)
	}
}

// TestInvalidImage は不正なフォーム、画像の破損、サイズ超過、画素数超過を拒否することを確認します。
//
// # 引数
//   - t（*testing.T） テストの実行と結果の記録
//
// # 返り値
//   - なし
func TestInvalidImage(t *testing.T) {
	c := newTestClient(t, config.Config{})
	const path = "/api/issues/1/images"
	c.api("POST", path, "{}", 415, nil)
	c.api("GET", path+"/0", "", 400, nil)
	c.send(imageRequest(t, path, nil, nil), 400)
	c.send(imageRequest(t, path, []byte("画像以外"), nil), 415)
	var data bytes.Buffer
	if err := png.Encode(&data, image.NewGray(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	c.send(imageRequest(t, path, data.Bytes()[:data.Len()-8], nil), 400)
	for _, fields := range []map[string]string{{"minutes": "0.5"}, {"actor": "別人"}, {"image": "重複"}} {
		c.send(imageRequest(t, path, data.Bytes(), fields), 400)
	}

	// ----------------------------------------

	data.Reset()
	if err := png.Encode(&data, image.NewGray(image.Rect(0, 0, 4001, 4000))); err != nil {
		t.Fatal(err)
	}
	c.send(imageRequest(t, path, data.Bytes(), nil), 413)
	for _, size := range []int{store.MaxImageSize + 1, maxImageRequest + 1} {
		req := imageRequest(t, path, make([]byte, size), nil)
		req.ContentLength = -1
		c.send(req, 413)
	}
	req := imageRequest(t, path, nil, nil)
	req.Body = io.NopCloser(io.MultiReader(req.Body, bytes.NewReader(make([]byte, maxImageRequest))))
	req.ContentLength = -1
	c.send(req, 413)
}
