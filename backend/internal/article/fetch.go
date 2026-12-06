package article

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"time"

	"codeberg.org/readeck/go-readability/v2"
)

// Fetcher は記事のページを取得して、本文を取り出す。
// タイムアウトのように取得のたびに変わらない設定を持つ。NewFetcher で作る。
type Fetcher struct {
	client    *http.Client
	limitSize int64
	userAgent string
}

// FetchResult は取得できた記事。
type FetchResult struct {
	// FinalURL は転送をたどって最後に着いた URL。整えていないので、整えるのは呼ぶ側
	FinalURL string
	Title    string
	// Content は本文を toMarkdown で Markdown 風の文字列にしたもの
	Content string
}

const (
	fetchTimeoutSec    = 10
	fetchLimitSizeByte = 5 * 1024 * 1024
	fetchUserAgent     = "seidoku/0.1 (+https://github.com/peta-skr/seidoku)"
)

// FetchErrorKind は取得に失敗した理由の種類。
// 呼ぶ側が、利用者に見せる文をこの種類で出し分ける。
type FetchErrorKind int

const (
	FetchConnectFailed   FetchErrorKind = iota + 1 // つながらない、または途中で接続が切れた
	FetchTimeout                                   // 時間切れ
	FetchBadStatus404                              // ステータスが 404
	FetchBadStatus403                              // ステータスが 403
	FetchBadStatus5xx                              // ステータスが 500 番台
	FetchBadStatusOther                            // ステータスが上のどれでもなく、200 でもない
	FetchNotHTML                                   // Content-Type が HTML ではない（ヘッダーがないときも含む）
	FetchTooLarge                                  // 応答がサイズの上限を超えた
	FetchContentNotFound                           // HTML から記事の本文を見つけられなかった
)

// FetchError は Fetch が返す、利用者に理由を見せられる失敗。
// errors.As で取り出して Kind を見る。
type FetchError struct {
	Kind       FetchErrorKind
	Err        error // もとになったエラー。なければnil
	StatusCode int   // 応答のステータス。ステータスが理由の失敗のときだけ入る
}

func (e *FetchError) Error() string {

	msg := fmt.Sprintf("fetch: %s", e.Kind)

	if e.StatusCode != 0 {
		msg += fmt.Sprintf(" (statusCode %d)", e.StatusCode)
	}
	if e.Err != nil {
		msg += fmt.Sprintf(": %v", e.Err)
	}
	return msg
}

func (e *FetchError) Unwrap() error {
	return e.Err
}

func (k FetchErrorKind) String() string {
	switch k {
	case FetchConnectFailed:
		return "connect failed"
	case FetchTimeout:
		return "timeout"
	case FetchBadStatus404:
		return "not found"
	case FetchBadStatus403:
		return "forbidden"
	case FetchBadStatus5xx:
		return "server error"
	case FetchBadStatusOther:
		return "bad status"
	case FetchNotHTML:
		return "not html"
	case FetchTooLarge:
		return "too large"
	case FetchContentNotFound:
		return "no readable content"
	default:
		return "unknown"
	}
}

// NewFetcher は既定の設定（タイムアウト10秒、サイズの上限5MB）の Fetcher を作る。
func NewFetcher() *Fetcher {
	return &Fetcher{
		client:    &http.Client{Timeout: fetchTimeoutSec * time.Second},
		limitSize: fetchLimitSizeByte,
		userAgent: fetchUserAgent,
	}
}

// Fetch は rawURL のページを取得して、記事の題と本文を返す。
// rawURL は利用者が入力したままの URL を渡す（整える前のもの）。
//
// 利用者に理由を見せられる失敗は *FetchError で返す。
// ctx がキャンセルされたときは、見せる相手がいないので *FetchError にせず、
// errors.Is(err, context.Canceled) が真になるエラーをそのまま返す。
func (f *Fetcher) Fetch(ctx context.Context, rawURL string) (FetchResult, error) {

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return FetchResult{}, err
	}

	req.Header.Set("User-Agent", f.userAgent)

	resp, err := f.client.Do(req)
	if err != nil {
		return FetchResult{}, transportError(err)
	}
	defer resp.Body.Close()

	code := resp.StatusCode

	// ステータスチェック
	if code != http.StatusOK {

		var kind FetchErrorKind

		switch {
		case code == http.StatusNotFound:
			kind = FetchBadStatus404
		case code == http.StatusForbidden:
			kind = FetchBadStatus403
		case code >= 500 && code <= 599:
			kind = FetchBadStatus5xx
		default:
			kind = FetchBadStatusOther
		}

		fetchError := &FetchError{
			Kind:       kind,
			StatusCode: code,
		}

		return FetchResult{}, fetchError
	}

	// Content-Typeチェック
	// ParseMediaType は "; charset=utf-8" などを切り離し、種類を小文字にして返す。
	// ヘッダーがないときは空文字が返るので、下の比較で落ちる。
	// エラーは見ない。"; charset" のように後ろの書き方だけが崩れているときも種類は返ってくるので、それで判断する
	mediaType, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if mediaType != "text/html" && mediaType != "application/xhtml+xml" {
		return FetchResult{}, &FetchError{Kind: FetchNotHTML}
	}

	// サイズチェック
	// 上限より1バイト多く読めるようにして、上限ちょうどの本文と、上限を超える本文を見分ける
	data, err := io.ReadAll(io.LimitReader(resp.Body, f.limitSize+1))
	if err != nil {
		return FetchResult{}, transportError(err)
	}

	if int64(len(data)) > f.limitSize {
		return FetchResult{}, &FetchError{Kind: FetchTooLarge}
	}

	article, err := readability.FromReader(bytes.NewReader(data), resp.Request.URL)
	if err != nil {
		return FetchResult{}, err
	}

	// 本文が空でないかチェック
	if article.Node == nil {
		return FetchResult{}, &FetchError{Kind: FetchContentNotFound}
	}

	mdContent, err := toMarkdown(article.Node)
	if err != nil {
		return FetchResult{}, err
	}

	return FetchResult{
		FinalURL: resp.Request.URL.String(),
		Title:    article.Title(),
		Content:  mdContent,
	}, nil
}

// transportError は、通信の途中（つなぐとき、本文を読んでいるとき）で起きたエラーを、Fetch が返すエラーにする。
func transportError(err error) error {

	// キャンセルは利用者に見せる失敗ではないので、そのまま返す
	if errors.Is(err, context.Canceled) {
		return err
	}

	// 時間切れ。client の Timeout でも、ctx の期限でも Timeout() が真になる
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return &FetchError{Kind: FetchTimeout, Err: err}
	}

	return &FetchError{Kind: FetchConnectFailed, Err: err}
}
