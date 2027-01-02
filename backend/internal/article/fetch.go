package article

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"syscall"
	"time"
)

// Fetcher は記事のページを取得して、本文を取り出す。
// タイムアウトのように取得のたびに変わらない設定を持つ。NewFetcher で作る。
type Fetcher struct {
	client    *http.Client
	limitSize int64
	userAgent string
	// isBlocked は、つなぐ直前に宛先の IP を受け取り、つないではいけない宛先なら true を返す。
	// NewFetcher が isBlockedAddr を入れる。nil のときは、どの宛先にもつながない
	isBlocked func(netip.Addr) bool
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
	fetchMaxRedirects  = 10 // 転送をたどる回数の上限。http.Client が、何も指定しないときに使う数と同じ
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
	FetchBlockedAddress                            // 宛先がサーバーの内側（ループバックやプライベートなど）なので、つながなかった
)

// FetchError は Fetch が返す、利用者に理由を見せられる失敗。
// errors.As で取り出して Kind を見る。
type FetchError struct {
	Kind       FetchErrorKind
	Err        error // もとになったエラー。なければnil
	StatusCode int   // 応答のステータス。ステータスが理由の失敗のときだけ入る
}

// Error は、失敗の種類と、あればステータスと、もとになったエラーを1行にして返す。ログに出す文になる。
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

// Unwrap は、もとになったエラーを返す。errors.Is と errors.As が、これを通して中のエラーまで見る。
func (e *FetchError) Unwrap() error {
	return e.Err
}

// String は、種類の名前を返す。ログで種類を見分けるための文で、利用者には見せない。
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
	case FetchBlockedAddress:
		return "blocked address"
	default:
		return "unknown"
	}
}

// NewFetcher は既定の設定（タイムアウト10秒、サイズの上限5MB）の Fetcher を作る。
// 作った Fetcher は、サーバーの内側の宛先（isBlockedAddr が断る宛先）にはつながない。
func NewFetcher() *Fetcher {
	f := &Fetcher{
		limitSize: fetchLimitSizeByte,
		userAgent: fetchUserAgent,
		isBlocked: isBlockedAddr,
	}

	// Control に渡した関数は、名前解決が済んで IP が決まったあと、つなぐ直前に毎回呼ばれる。
	// 転送でつなぎ直すときも呼ばれるので、URL のホスト名を見るだけでは防げない宛先も確かめられる
	dialer := &net.Dialer{Control: f.checkAddr}

	// 既定の Transport の設定を写して、2つだけ変える。
	// 環境変数のプロキシは使わない。プロキシを通すと、Control が見る IP がプロキシのものになり、確かめる意味がなくなる
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.DialContext = dialer.DialContext

	f.client = &http.Client{
		Timeout:   fetchTimeoutSec * time.Second,
		Transport: transport,
	}

	return f
}

// errBlockedAddr は、つないではいけない宛先だったときに checkAddr が返すエラー。
// transportError がこれを見つけて FetchBlockedAddress にする。
var errBlockedAddr = errors.New("blocked address")

// checkAddr は net.Dialer の Control に渡す関数。つなぐ直前の宛先を f.isBlocked で確かめる。
// address は "127.0.0.1:8080" や "[::1]:8080" のように、名前解決が済んだ IP とポート。
//
// f.isBlocked は呼ばれるたびに読むので、Fetcher を作ったあとで差し替えても効く。
// nil のときは、確かめる手段がないので、どの宛先も断る。
func (f *Fetcher) checkAddr(network, address string, _ syscall.RawConn) error {
	addrPort, err := netip.ParseAddrPort(address)
	if err != nil {
		// IP として読めない宛先は、確かめられないので断る
		return fmt.Errorf("%w: cannot parse %q", errBlockedAddr, address)
	}

	if f.isBlocked == nil || f.isBlocked(addrPort.Addr()) {
		return errBlockedAddr
	}

	return nil
}

// cgnatPrefix は、通信事業者が内側で使う範囲（RFC 6598）。
// netip.Addr にはこの範囲を判定するメソッドがないので、範囲を自分で持つ。
var cgnatPrefix = netip.MustParsePrefix("100.64.0.0/10")

// isBlockedAddr は、addr が取得でつないではいけない宛先（サーバーの内側）なら true を返す。
// 断るのは、ループバック、プライベート、リンクローカル、未指定、CGNAT、マルチキャスト。
func isBlockedAddr(addr netip.Addr) bool {
	// 中身のない値（netip.Addr{}）は、下のどの判定も false になる。通さずに断る
	if !addr.IsValid() {
		return true
	}

	// ::ffff:127.0.0.1 のように IPv6 の形で書いた IPv4 を、中の IPv4 に戻す。
	// 戻さないと、下の判定が IPv6 のアドレスとして見るので、ループバックでも false になる
	addr = addr.Unmap()

	return addr.IsLoopback() ||
		addr.IsPrivate() ||
		addr.IsLinkLocalUnicast() ||
		addr.IsUnspecified() ||
		addr.IsMulticast() ||
		cgnatPrefix.Contains(addr)
}

// redirectRefusedError は、転送先を確かめる関数が返したエラーを包む。
// transportError が、つながらなかったときのエラーと見分けるのに使う。
type redirectRefusedError struct {
	err error
}

func (e *redirectRefusedError) Error() string {
	return e.err.Error()
}

// Fetch は rawURL のページを取得して、記事の題と本文を返す。
// rawURL は利用者が入力したままの URL を渡す（整える前のもの）。
//
// checkRedirect は、転送されるたびに、次の URL につなぐ前に呼ばれる。エラーを返すと、つながずにやめて、そのエラーを返す。
// 最初の rawURL では呼ばれない。nil なら、どこへ転送されても、たどる。
//
// 利用者に理由を見せられる失敗は *FetchError で返す。
// ctx がキャンセルされたときは、見せる相手がいないので *FetchError にせず、
// errors.Is(err, context.Canceled) が真になるエラーをそのまま返す。
func (f *Fetcher) Fetch(ctx context.Context, rawURL string, checkRedirect func(next *url.URL) error) (FetchResult, error) {

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return FetchResult{}, err
	}

	req.Header.Set("User-Agent", f.userAgent)

	// 転送先の確かめ方は呼ぶたびに違うので、client を写して入れる。接続を持つ Transport は、写しても同じものを使い回す
	client := *f.client
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		// CheckRedirect を入れると、標準の回数の上限がなくなるので、ここで止める
		if len(via) >= fetchMaxRedirects {
			return fmt.Errorf("stopped after %d redirects", fetchMaxRedirects)
		}
		if checkRedirect == nil {
			return nil
		}
		if err := checkRedirect(req.URL); err != nil {
			return &redirectRefusedError{err: err}
		}
		return nil
	}

	resp, err := client.Do(req)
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

	article, err := extractArticle(data, resp.Request.URL)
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

	// 転送先を確かめる関数が断った。通信の失敗ではないので、もとのエラーをそのまま返す
	var refused *redirectRefusedError
	if errors.As(err, &refused) {
		return refused.err
	}

	// つなぐ直前に checkAddr が断った
	if errors.Is(err, errBlockedAddr) {
		return &FetchError{Kind: FetchBlockedAddress, Err: err}
	}

	// 時間切れ。client の Timeout でも、ctx の期限でも Timeout() が真になる
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return &FetchError{Kind: FetchTimeout, Err: err}
	}

	return &FetchError{Kind: FetchConnectFailed, Err: err}
}
