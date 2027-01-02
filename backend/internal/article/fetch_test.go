package article

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"
)

// テスト用のページ。文章はこのテストのために書いたもの。
const (
	fetchTestTitle = "読んだ記事を忘れないための三つの習慣"
	// 本文の中の一文。Content に本文が入っているかを見るのに使う
	fetchTestSentence = "忘れかけたころに思い出す作業が、記憶をいちばん強くします。"
	fetchTestPage     = `<!DOCTYPE html>
<html lang="ja">
<head>
<meta charset="utf-8">
<title>読んだ記事を忘れないための三つの習慣</title>
</head>
<body>
<header>
<nav><a href="/">ホーム</a> <a href="/about">このサイトについて</a></nav>
</header>
<main>
<article>
<h1>読んだ記事を忘れないための三つの習慣</h1>
<p>技術記事を読んで「なるほど」と思っても、一週間たつと中身をほとんど思い出せないことがあります。読んだ時間が無駄になったように感じますが、これは記憶の仕組みから見れば自然なことです。人は使わない知識から順に忘れていきます。</p>
<p>この文章では、読んだ内容を長く覚えておくために、私が続けている三つの習慣を紹介します。どれも特別な道具は要らず、今日から始められます。</p>
<h2>読む前に問いを立てる</h2>
<p>記事を開いたら、本文を読む前に見出しだけを眺めて、何が分かれば読んだ意味があるのかを一つか二つ書き出します。問いを持って読むと、答えに当たる段落で自然に注意が向きます。漫然と最後まで目を通すよりも、読み終えたあとに残るものがはっきりします。</p>
<h2>自分の言葉で言い直す</h2>
<p>読み終えたら、記事を閉じて、要点を自分の言葉で説明してみます。うまく説明できない部分は、まだ理解できていない部分です。そこだけをもう一度読み直せば、短い時間で穴を埋められます。</p>
<h2>間を空けて思い出す</h2>
<p>翌日、三日後、一週間後というように、少しずつ間を空けて同じ問いに答え直します。忘れかけたころに思い出す作業が、記憶をいちばん強くします。答えられなかった問いは、間隔を短くしてもう一度試します。</p>
<p>三つの習慣に共通しているのは、読むだけで終わらせず、頭の中から取り出す機会を作ることです。まずは次に読む一本の記事で、問いを一つ立てるところから試してみてください。</p>
</article>
</main>
<footer><p>このページの文章はテスト用に書いたものです。</p></footer>
</body>
</html>`
)

func TestFetch(t *testing.T) {

	t.Run("成功", func(t *testing.T) {

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(fetchTestPage))
		}))
		t.Cleanup(srv.Close)

		ctx := t.Context()

		f := newTestFetcher()

		got, err := f.Fetch(ctx, srv.URL, nil)
		if err != nil {
			t.Fatalf("Fetch: %v", err)
		}

		if got.FinalURL != srv.URL {
			t.Errorf("FinalURL = %q, want %q", got.FinalURL, srv.URL)
		}
		if got.Title != fetchTestTitle {
			t.Errorf("Title = %q, want %q", got.Title, fetchTestTitle)
		}
		if !strings.Contains(got.Content, fetchTestSentence) {
			t.Errorf("Content に %q が入っていない: %q", fetchTestSentence, got.Content)
		}
	})

	t.Run("ステータス", func(t *testing.T) {

		tests := []struct {
			name     string
			status   int
			wantKind FetchErrorKind
		}{
			{"404", http.StatusNotFound, FetchBadStatus404},
			{"403", http.StatusForbidden, FetchBadStatus403},
			{"500", http.StatusInternalServerError, FetchBadStatus5xx},
			{"503", http.StatusServiceUnavailable, FetchBadStatus5xx},
			{"そのほか（410）", http.StatusGone, FetchBadStatusOther},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {

				// 本文は成功のときと同じにして、ステータスだけを変える
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Content-Type", "text/html")
					w.WriteHeader(tt.status)
					w.Write([]byte(fetchTestPage))
				}))
				t.Cleanup(srv.Close)

				ctx := t.Context()

				f := newTestFetcher()

				_, err := f.Fetch(ctx, srv.URL, nil)
				if err == nil {
					t.Fatal("err = nil, want *FetchError")
				}

				var fe *FetchError
				if !errors.As(err, &fe) {
					t.Fatalf("err = %v, *FetchError ではない", err)
				}
				if fe.Kind != tt.wantKind {
					t.Errorf("Kind = %v, want %v", fe.Kind, tt.wantKind)
				}
				if fe.StatusCode != tt.status {
					t.Errorf("StatusCode = %d, want %d", fe.StatusCode, tt.status)
				}
			})
		}
	})

	t.Run("Content-Type", func(t *testing.T) {

		tests := []struct {
			name        string
			contentType string // 空文字のときはヘッダーを付けない
			wantOK      bool
		}{
			{"HTML", "text/html", true},
			{"HTMLでcharset付き", "text/html; charset=utf-8", true},
			{"XHTML", "application/xhtml+xml", true},
			{"JSON", "application/json", false},
			{"ヘッダーなし", "", false},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {

				// 本文は成功のときと同じにして、Content-Type だけを変える
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if tt.contentType == "" {
						// 何も設定しないと、サーバーが本文から推測して付ける。nil を入れると付けない
						w.Header()["Content-Type"] = nil
					} else {
						w.Header().Set("Content-Type", tt.contentType)
					}
					w.WriteHeader(http.StatusOK)
					w.Write([]byte(fetchTestPage))
				}))
				t.Cleanup(srv.Close)

				ctx := t.Context()

				f := newTestFetcher()

				_, err := f.Fetch(ctx, srv.URL, nil)

				if tt.wantOK {
					if err != nil {
						t.Fatalf("Fetch: %v", err)
					}
					return
				}

				if err == nil {
					t.Fatal("err = nil, want *FetchError")
				}

				var fe *FetchError
				if !errors.As(err, &fe) {
					t.Fatalf("err = %v, *FetchError ではない", err)
				}
				if fe.Kind != FetchNotHTML {
					t.Errorf("Kind = %v, want %v", fe.Kind, FetchNotHTML)
				}
			})
		}
	})

	t.Run("本文なし", func(t *testing.T) {

		// body が空の HTML。go-readability は本文を見つけられない
		const emptyPage = `<html><body></body></html>`

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(emptyPage))
		}))
		t.Cleanup(srv.Close)

		ctx := t.Context()

		f := newTestFetcher()

		_, err := f.Fetch(ctx, srv.URL, nil)
		if err == nil {
			t.Fatal("err = nil, want *FetchError")
		}

		var fe *FetchError
		if !errors.As(err, &fe) {
			t.Fatalf("err = %v, *FetchError ではない", err)
		}
		if fe.Kind != FetchContentNotFound {
			t.Errorf("Kind = %v, want %v", fe.Kind, FetchContentNotFound)
		}
	})

	t.Run("サイズ", func(t *testing.T) {

		// 返す本文は変えずに、上限のほうを動かす
		pageSize := int64(len(fetchTestPage))

		tests := []struct {
			name      string
			limitSize int64
			wantOK    bool
		}{
			{"上限ちょうど", pageSize, true},
			{"上限を1バイト超える", pageSize - 1, false},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {

				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Content-Type", "text/html")
					w.WriteHeader(http.StatusOK)
					w.Write([]byte(fetchTestPage))
				}))
				t.Cleanup(srv.Close)

				ctx := t.Context()

				f := newTestFetcher()
				f.limitSize = tt.limitSize

				_, err := f.Fetch(ctx, srv.URL, nil)

				if tt.wantOK {
					if err != nil {
						t.Fatalf("Fetch: %v", err)
					}
					return
				}

				if err == nil {
					t.Fatal("err = nil, want *FetchError")
				}

				var fe *FetchError
				if !errors.As(err, &fe) {
					t.Fatalf("err = %v, *FetchError ではない", err)
				}
				if fe.Kind != FetchTooLarge {
					t.Errorf("Kind = %v, want %v", fe.Kind, FetchTooLarge)
				}
			})
		}
	})

	t.Run("転送", func(t *testing.T) {

		mux := http.NewServeMux()
		mux.HandleFunc("/old", func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "/new", http.StatusFound)
		})
		mux.HandleFunc("/new", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(fetchTestPage))
		})

		srv := httptest.NewServer(mux)
		t.Cleanup(srv.Close)

		ctx := t.Context()

		f := newTestFetcher()

		got, err := f.Fetch(ctx, srv.URL+"/old", nil)
		if err != nil {
			t.Fatalf("Fetch: %v", err)
		}

		if got.FinalURL != srv.URL+"/new" {
			t.Errorf("FinalURL = %q, want %q", got.FinalURL, srv.URL+"/new")
		}
	})

	t.Run("User-Agent", func(t *testing.T) {

		var gotUA string

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotUA = r.Header.Get("User-Agent")
			w.Header().Set("Content-Type", "text/html")
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(fetchTestPage))
		}))
		t.Cleanup(srv.Close)

		ctx := t.Context()

		f := newTestFetcher()

		_, err := f.Fetch(ctx, srv.URL, nil)
		if err != nil {
			t.Fatalf("Fetch: %v", err)
		}

		if gotUA != fetchUserAgent {
			t.Errorf("User-Agent = %q, want %q", gotUA, fetchUserAgent)
		}

	})

	t.Run("つながらない", func(t *testing.T) {

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
		url := srv.URL
		srv.Close()

		ctx := t.Context()

		f := newTestFetcher()

		_, err := f.Fetch(ctx, url, nil)
		if err == nil {
			t.Fatal("err = nil, want *FetchError")
		}

		var fe *FetchError
		if !errors.As(err, &fe) {
			t.Fatalf("err = %v, *FetchError ではない", err)
		}
		if fe.Kind != FetchConnectFailed {
			t.Errorf("Kind = %v, want %v", fe.Kind, FetchConnectFailed)
		}

	})

	t.Run("時間切れ", func(t *testing.T) {

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			<-r.Context().Done()
		}))
		t.Cleanup(srv.Close)

		ctx := t.Context()

		f := newTestFetcher()
		f.client.Timeout = 50 * time.Millisecond

		_, err := f.Fetch(ctx, srv.URL, nil)
		if err == nil {
			t.Fatal("err = nil, want *FetchError")
		}

		var fe *FetchError
		if !errors.As(err, &fe) {
			t.Fatalf("err = %v, *FetchError ではない", err)
		}
		if fe.Kind != FetchTimeout {
			t.Errorf("Kind = %v, want %v", fe.Kind, FetchTimeout)
		}

	})

	t.Run("本文の途中で時間切れ", func(t *testing.T) {

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			w.WriteHeader(http.StatusOK)
			w.Write([]byte("<html>"))
			// ここまでを先に送る。応答の頭は届くので、時間切れは本文を読んでいる途中で起きる
			w.(http.Flusher).Flush()
			<-r.Context().Done()
		}))
		t.Cleanup(srv.Close)

		ctx := t.Context()

		f := newTestFetcher()
		f.client.Timeout = 50 * time.Millisecond

		_, err := f.Fetch(ctx, srv.URL, nil)
		if err == nil {
			t.Fatal("err = nil, want *FetchError")
		}

		var fe *FetchError
		if !errors.As(err, &fe) {
			t.Fatalf("err = %v, *FetchError ではない", err)
		}
		if fe.Kind != FetchTimeout {
			t.Errorf("Kind = %v, want %v", fe.Kind, FetchTimeout)
		}

	})

	t.Run("呼ぶ側がキャンセルした", func(t *testing.T) {

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(fetchTestPage))
		}))
		t.Cleanup(srv.Close)

		// Fetch を呼ぶ前にキャンセルしておく
		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		f := newTestFetcher()

		_, err := f.Fetch(ctx, srv.URL, nil)
		if err == nil {
			t.Fatal("err = nil, want context.Canceled")
		}

		// キャンセルは利用者に見せる失敗ではないので、FetchError にせずそのまま返す
		if !errors.Is(err, context.Canceled) {
			t.Errorf("err = %v, context.Canceled ではない", err)
		}
		var fe *FetchError
		if errors.As(err, &fe) {
			t.Errorf("err = %v, *FetchError にはしない", err)
		}
	})

}

// isBlockedAddr のテストケース。
// input は netip.ParseAddr に渡す IP アドレスの文字列、want は isBlockedAddr が返す値（true なら断る）。
// ネットワークは使わない。つなぐ直前に確かめる部分は、httptest を使う別のテストで見る。
var isBlockedAddrTests = []struct {
	name  string
	input string
	want  bool
}{
	// 断る：種類ごとの代表
	{
		name:  "ループバックは断る",
		input: "127.0.0.1",
		want:  true,
	},
	{
		name:  "IPv6のループバックは断る",
		input: "::1",
		want:  true,
	},
	{
		name:  "プライベート（10.0.0.0/8）は断る",
		input: "10.0.0.1",
		want:  true,
	},
	{
		name:  "プライベート（192.168.0.0/16）は断る",
		input: "192.168.1.1",
		want:  true,
	},
	{
		name:  "IPv6のプライベート（fc00::/7）は断る",
		input: "fd00::1",
		want:  true,
	},
	{
		name:  "リンクローカルは断る（クラウドのメタデータの宛先）",
		input: "169.254.169.254",
		want:  true,
	},
	{
		name:  "IPv6のリンクローカルは断る",
		input: "fe80::1",
		want:  true,
	},
	{
		name:  "未指定は断る",
		input: "0.0.0.0",
		want:  true,
	},
	{
		name:  "IPv6の未指定は断る",
		input: "::",
		want:  true,
	},
	{
		name:  "CGNAT（100.64.0.0/10）は断る",
		input: "100.64.0.1",
		want:  true,
	},
	{
		name:  "マルチキャストは断る",
		input: "224.0.0.1",
		want:  true,
	},
	{
		name:  "IPv6のマルチキャストは断る",
		input: "ff02::1",
		want:  true,
	},

	// 範囲の境目：端のアドレスは範囲に入るので断り、1つ外は通す
	{
		name:  "プライベート（172.16.0.0/12）の最初のアドレスは断る",
		input: "172.16.0.0",
		want:  true,
	},
	{
		name:  "プライベート（172.16.0.0/12）の1つ前は通す",
		input: "172.15.255.255",
		want:  false,
	},
	{
		name:  "プライベート（172.16.0.0/12）の最後のアドレスは断る",
		input: "172.31.255.255",
		want:  true,
	},
	{
		name:  "プライベート（172.16.0.0/12）の1つ後は通す",
		input: "172.32.0.0",
		want:  false,
	},
	{
		name:  "CGNAT（100.64.0.0/10）の1つ前は通す",
		input: "100.63.255.255",
		want:  false,
	},
	{
		name:  "CGNAT（100.64.0.0/10）の最後のアドレスは断る",
		input: "100.127.255.255",
		want:  true,
	},
	{
		name:  "CGNAT（100.64.0.0/10）の1つ後は通す",
		input: "100.128.0.0",
		want:  false,
	},

	// 通す：普通の宛先
	{
		name:  "公開のアドレスは通す",
		input: "8.8.8.8",
		want:  false,
	},
	{
		name:  "IPv6の公開のアドレスは通す",
		input: "2001:4860:4860::8888",
		want:  false,
	},

	// IPv6 の形で書いた IPv4（::ffff:a.b.c.d）。中の IPv4 で判定する
	{
		name:  "IPv6の形で書いたループバックは断る",
		input: "::ffff:127.0.0.1",
		want:  true,
	},
	{
		name:  "IPv6の形で書いたプライベートは断る",
		input: "::ffff:10.0.0.1",
		want:  true,
	},
}

func TestIsBlockedAddr(t *testing.T) {
	for _, tt := range isBlockedAddrTests {
		t.Run(tt.name, func(t *testing.T) {
			addr, err := netip.ParseAddr(tt.input)
			if err != nil {
				t.Fatalf("netip.ParseAddr: %v", err)
			}

			got := isBlockedAddr(addr)

			if got != tt.want {
				t.Fatalf("isBlockedAddr(%q) = %v, want %v", tt.input, got, tt.want)
			}
		})
	}
}

// つなぐ直前に宛先を確かめる部分のテスト。どの宛先を断るかの判定は TestIsBlockedAddr で見る。
// どのケースも、対策がなければ取得できてしまうように、サーバーは動かしたままにする。
func TestFetchBlockedAddress(t *testing.T) {
	t.Run("内側の宛先は断る", func(t *testing.T) {

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(fetchTestPage))
		}))
		t.Cleanup(srv.Close)

		ctx := t.Context()

		// newTestFetcher ではなく、本番と同じ作り方の Fetcher を使う。
		// httptest のサーバーは 127.0.0.1 に立つので、断られる
		f := NewFetcher()

		_, err := f.Fetch(ctx, srv.URL, nil)
		if err == nil {
			t.Fatal("err = nil, want *FetchError")
		}

		var fe *FetchError
		if !errors.As(err, &fe) {
			t.Fatalf("err = %v, *FetchError ではない", err)
		}
		if fe.Kind != FetchBlockedAddress {
			t.Errorf("Kind = %v, want %v", fe.Kind, FetchBlockedAddress)
		}

	})

	t.Run("名前で渡しても断る", func(t *testing.T) {

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(fetchTestPage))
		}))
		t.Cleanup(srv.Close)

		ctx := t.Context()

		f := NewFetcher()

		// URL のホスト名ではなく、名前解決のあとの IP を見ていることを確かめる。
		// localhost は 127.0.0.1（と ::1）に解決される
		_, err := f.Fetch(ctx, strings.Replace(srv.URL, "127.0.0.1", "localhost", 1), nil)
		if err == nil {
			t.Fatal("err = nil, want *FetchError")
		}

		var fe *FetchError
		if !errors.As(err, &fe) {
			t.Fatalf("err = %v, *FetchError ではない", err)
		}
		if fe.Kind != FetchBlockedAddress {
			t.Errorf("Kind = %v, want %v", fe.Kind, FetchBlockedAddress)
		}

	})

	t.Run("転送先が内側なら断る", func(t *testing.T) {

		mux := http.NewServeMux()
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "http://10.0.0.1/", http.StatusFound)
		})

		srv := httptest.NewServer(mux)
		t.Cleanup(srv.Close)

		ctx := t.Context()

		// 最初の接続（127.0.0.1）は newTestFetcher なので通る。
		// 転送先の 10.0.0.1 はプライベートなので、本番の判定で断られる
		f := newTestFetcher()

		_, err := f.Fetch(ctx, srv.URL, nil)
		if err == nil {
			t.Fatal("err = nil, want *FetchError")
		}

		var fe *FetchError
		if !errors.As(err, &fe) {
			t.Fatalf("err = %v, *FetchError ではない", err)
		}
		if fe.Kind != FetchBlockedAddress {
			t.Errorf("Kind = %v, want %v", fe.Kind, FetchBlockedAddress)
		}

	})

	t.Run("判定が nil なら断る", func(t *testing.T) {

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(fetchTestPage))
		}))
		t.Cleanup(srv.Close)

		ctx := t.Context()

		// 判定を入れ忘れた Fetcher は、確かめずにつなぐのではなく、どこにもつながない。
		// nil の関数を呼んで panic しないことも、このテストで分かる
		f := NewFetcher()
		f.isBlocked = nil

		_, err := f.Fetch(ctx, srv.URL, nil)
		if err == nil {
			t.Fatal("err = nil, want *FetchError")
		}

		var fe *FetchError
		if !errors.As(err, &fe) {
			t.Fatalf("err = %v, *FetchError ではない", err)
		}
		if fe.Kind != FetchBlockedAddress {
			t.Errorf("Kind = %v, want %v", fe.Kind, FetchBlockedAddress)
		}

	})
}

// newTestFetcher は、httptest のサーバーにつなげる Fetcher を返す。
// NewFetcher で作り、宛先の判定だけを isTestBlockedAddr に差し替える。ほかの設定は本番と同じ。
func newTestFetcher() *Fetcher {

	f := NewFetcher()
	f.isBlocked = isTestBlockedAddr

	return f
}

// isTestBlockedAddr は、テスト用の Fetcher に入れる宛先の判定。
// ループバックだけを通し、ほかは本番の isBlockedAddr と同じ宛先を断る。
// httptest のサーバーは 127.0.0.1 に立つので、ループバックを断るとテストからつなげない。
func isTestBlockedAddr(addr netip.Addr) bool {
	if addr.IsLoopback() {
		return false
	}

	return isBlockedAddr(addr)
}
