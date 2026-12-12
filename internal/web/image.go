package web

import (
	"bytes"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"mime"
	"net/http"
	"strconv"

	"github.com/masayoshi4649/Bluemine/internal/store"
)

const (
	maxImagePixels = 16_000_000
	// コメントと各パートのヘッダーに使える容量も制限します。
	maxImageRequest = store.MaxImageSize + (128 << 10)
)

// readImageForm は一時ファイルを作らず、画像とコメント、作業時間を各 1 件まで読み取ります。
//
// # 引数
//   - w（http.ResponseWriter） HTTP 応答の送信先
//   - r（*http.Request） 受信した HTTP リクエスト
//
// # 返り値
//   - map[string][]byte フォームの項目名ごとの内容
//   - error リクエストの読み込みまたは形式のエラー
func readImageForm(w http.ResponseWriter, r *http.Request) (map[string][]byte, error) {
	r.Body = http.MaxBytesReader(w, r.Body, maxImageRequest)
	reader, err := r.MultipartReader()
	if err != nil {
		return nil, err
	}
	fields := make(map[string][]byte)
	for {
		part, err := reader.NextPart()
		if err == io.EOF {
			// 最後の境界の後ろに残ったデータもリクエスト全体の上限に含めます。
			_, err = io.Copy(io.Discard, r.Body)
			return fields, err
		}
		if err != nil {
			return nil, err
		}
		name := part.FormName()
		if _, seen := fields[name]; seen || (name != "image" && name != "body" && name != "minutes") {
			return nil, errors.New("フォームに重複または不明な項目があります")
		}
		fields[name], err = io.ReadAll(part)
		if err != nil {
			return nil, err
		}
	}
}

// imageType はファイルの内容から形式と画素数を確認し、最後まで復号できる画像だけを受け付けます。
//
// # 引数
//   - w（http.ResponseWriter） 検証エラーの送信先
//   - data（[]byte） 添付されたファイルの内容
//
// # 返り値
//   - string 画像のメディア型。不正な場合は空文字列
func imageType(w http.ResponseWriter, data []byte) string {
	if len(data) == 0 {
		problem(w, http.StatusBadRequest, "画像を 1 枚選択してください")
		return ""
	}
	if len(data) > store.MaxImageSize {
		problem(w, http.StatusRequestEntityTooLarge, "画像は 4 MiB 以内にしてください")
		return ""
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "jpeg" && format != "png") {
		problem(w, http.StatusUnsupportedMediaType, "PNG または JPEG 形式の画像を指定してください")
		return ""
	}
	// 画像全体のメモリ確保に先立ち、積があふれないように除算で上限を判定します。
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > maxImagePixels/cfg.Height {
		problem(w, http.StatusRequestEntityTooLarge, "画像は 1,600 万画素以内にしてください")
		return ""
	}
	if _, _, err := image.Decode(bytes.NewReader(data)); err != nil {
		problem(w, http.StatusBadRequest, "画像が破損しているため読み込めません")
		return ""
	}
	return "image/" + format
}

// ----------------------------------------

// addImage はコメントと作業時間に画像を 1 枚添付し、保存した履歴を返します。
//
// # 引数
//   - w（http.ResponseWriter） HTTP 応答の送信先
//   - r（*http.Request） 受信した HTTP リクエスト
//
// # 返り値
//   - なし
func (s *server) addImage(w http.ResponseWriter, r *http.Request) {
	issue := id(w, r, "issue")
	if issue == 0 {
		return
	}
	if media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); media != "multipart/form-data" {
		problem(w, http.StatusUnsupportedMediaType, "画像は multipart/form-data 形式で送信してください")
		return
	}
	fields, err := readImageForm(w, r)
	if err != nil {
		var limit *http.MaxBytesError
		if errors.As(err, &limit) {
			problem(w, http.StatusRequestEntityTooLarge, "送信内容が大きすぎます")
		} else {
			problem(w, http.StatusBadRequest, "画像の送信内容を確認してください")
		}
		return
	}

	// ----------------------------------------

	var minutes int
	if value := fields["minutes"]; len(value) != 0 {
		minutes, err = strconv.Atoi(string(value))
		if err != nil {
			problem(w, http.StatusBadRequest, "作業時間は分単位の整数で指定してください")
			return
		}
	}
	data := fields["image"]
	media := imageType(w, data)
	if media == "" {
		return
	}
	event, err := s.db.AddImage(r.Context(), issue, s.auth.actor(r), string(fields["body"]), media, minutes, data)
	respond(w, event, err)
}

// image はチケットと履歴の両方に一致する添付画像を配信します。
//
// # 引数
//   - w（http.ResponseWriter） HTTP 応答の送信先
//   - r（*http.Request） 受信した HTTP リクエスト
//
// # 返り値
//   - なし
func (s *server) image(w http.ResponseWriter, r *http.Request) {
	issue := id(w, r, "issue")
	if issue == 0 {
		return
	}
	event := id(w, r, "event")
	if event == 0 {
		return
	}
	media, data, err := s.db.Image(r.Context(), issue, event)
	if err != nil {
		respond(w, nil, err)
		return
	}
	w.Header().Set("Content-Type", media)
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.Header().Set("Content-Security-Policy", "default-src 'none'")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(data)
}
