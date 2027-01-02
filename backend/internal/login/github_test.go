package login

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// テストケースの一覧は Issue #66 にある。

// githubTestUserJSON は、うまくいったときの GitHub の返事。使う項目だけを入れてある。
const githubTestUserJSON = `{"id": 5, "login": "test"}`

// githubTestTokenJSON は、コードを引き換えられたときの GitHub の返事。
const githubTestTokenJSON = `{"access_token": "test-token", "token_type": "bearer"}`

func TestFetchGithubUser(t *testing.T) {
	t.Run("成功", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// 偽のサーバーは、何が届いても 200 を返す。ヘッダーの間違いには、ここで見ないと気づけない
			if got, want := r.Header.Get("Authorization"), "Bearer test-token"; got != want {
				t.Errorf("Authorization = %q, want %q", got, want)
			}

			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(githubTestUserJSON))
		}))
		t.Cleanup(srv.Close)

		ctx := t.Context()

		s := NewService(nil, "test-client-id", "test-client-secret", testRedirectURL)
		s.githubURL = srv.URL

		id, name, err := s.fetchGithubUser(ctx, "test-token")
		if err != nil {
			t.Fatalf("fetchGithubUser: %v", err)
		}

		if id != 5 {
			t.Errorf("id = %d, want 5", id)
		}

		if name != "test" {
			t.Errorf("name = %q, want %q", name, "test")
		}
	})

	t.Run("失敗", func(t *testing.T) {
		tests := []struct {
			name   string
			status int
			body   string
		}{
			// 中身は成功のときと同じにして、ステータスだけを変える。
			// 本物の 401 のように ID のない中身にすると、ステータスを見なくても、ID がないほうで断れてしまう
			{"断られた（401）", http.StatusUnauthorized, githubTestUserJSON},
			{"GitHub の故障（500）", http.StatusInternalServerError, githubTestUserJSON},

			{"26 ID がない", http.StatusOK, `{"login": "test"}`},
			{"JSON が途中で切れている", http.StatusOK, `{"id": 5, "lo`},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(tt.status)
					w.Write([]byte(tt.body))
				}))
				t.Cleanup(srv.Close)

				ctx := t.Context()

				s := NewService(nil, "test-client-id", "test-client-secret", testRedirectURL)
				s.githubURL = srv.URL

				id, name, err := s.fetchGithubUser(ctx, "test-token")
				if err == nil {
					t.Fatalf("id = %d, name = %q, err = nil, want an error", id, name)
				}
			})
		}
	})
}

func TestExchangeCode(t *testing.T) {
	t.Run("成功", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if got, want := r.PostFormValue("code"), "test-code"; got != want {
				t.Errorf("code = %q, want %q", got, want)
			}

			// 19 PKCE の文字列を送っている。付け忘れてもログインはふつうに動くので、ここで見ないと気づけない
			if got, want := r.PostFormValue("code_verifier"), "test-verifier"; got != want {
				t.Errorf("code_verifier = %q, want %q", got, want)
			}

			if got, want := r.PostFormValue("redirect_uri"), testRedirectURL; got != want {
				t.Errorf("redirect_uri = %q, want %q", got, want)
			}

			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(githubTestTokenJSON))
		}))
		t.Cleanup(srv.Close)

		ctx := t.Context()

		s := NewService(nil, "test-client-id", "test-client-secret", testRedirectURL)
		s.oauth.Endpoint.TokenURL = srv.URL

		got, err := s.exchangeCode(ctx, "test-code", "test-verifier")
		if err != nil {
			t.Fatalf("exchangeCode: %v", err)
		}

		if got != "test-token" {
			t.Errorf("access token = %q, want %q", got, "test-token")
		}
	})

	t.Run("失敗", func(t *testing.T) {
		tests := []struct {
			name   string
			status int
			body   string
		}{
			// GitHub は、コードが違うときも 200 で返し、中身でエラーを伝える
			{"コードが違う", http.StatusOK, `{"error": "bad_verification_code"}`},
			// 中身は成功のときと同じにして、ステータスだけを変える
			{"GitHub の故障（500）", http.StatusInternalServerError, githubTestTokenJSON},
			{"アクセストークンがない", http.StatusOK, `{"token_type": "bearer"}`},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				// 偽のサーバーは別の goroutine で動くので、数えるのに atomic を使う
				var requests atomic.Int32

				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					requests.Add(1)
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(tt.status)
					w.Write([]byte(tt.body))
				}))
				t.Cleanup(srv.Close)

				ctx := t.Context()

				s := NewService(nil, "test-client-id", "test-client-secret", testRedirectURL)
				s.oauth.Endpoint.TokenURL = srv.URL

				got, err := s.exchangeCode(ctx, "test-code", "test-verifier")
				if err == nil {
					t.Fatalf("access token = %q, err = nil, want an error", got)
				}

				// 22 エラーの文はログに書くので、アクセストークン、コード、PKCE の文字列が入っていてはいけない
				for _, secret := range []string{"test-token", "test-code", "test-verifier"} {
					if strings.Contains(err.Error(), secret) {
						t.Errorf("エラーの文に %q が入っている: %v", secret, err)
					}
				}

				// NewService で AuthStyle を決めていないと、ライブラリが送り方を変えて、もう一度送る
				if n := requests.Load(); n != 1 {
					t.Errorf("requests = %d, want 1", n)
				}
			})
		}
	})
}
