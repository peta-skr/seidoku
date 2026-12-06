package article

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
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

		f := NewFetcher()

		got, err := f.Fetch(ctx, srv.URL)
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

				f := NewFetcher()

				_, err := f.Fetch(ctx, srv.URL)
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

				f := NewFetcher()

				_, err := f.Fetch(ctx, srv.URL)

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

		f := NewFetcher()

		_, err := f.Fetch(ctx, srv.URL)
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

				f := NewFetcher()
				f.limitSize = tt.limitSize

				_, err := f.Fetch(ctx, srv.URL)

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

		f := NewFetcher()

		got, err := f.Fetch(ctx, srv.URL+"/old")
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

		f := NewFetcher()

		_, err := f.Fetch(ctx, srv.URL)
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

		f := NewFetcher()

		_, err := f.Fetch(ctx, url)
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

		f := NewFetcher()
		f.client.Timeout = 50 * time.Millisecond

		_, err := f.Fetch(ctx, srv.URL)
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

		f := NewFetcher()
		f.client.Timeout = 50 * time.Millisecond

		_, err := f.Fetch(ctx, srv.URL)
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

		f := NewFetcher()

		_, err := f.Fetch(ctx, srv.URL)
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
