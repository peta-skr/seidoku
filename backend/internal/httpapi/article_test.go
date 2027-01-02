package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/peta-skr/seidoku/backend/internal/article"
	"github.com/peta-skr/seidoku/backend/internal/question"
	"github.com/peta-skr/seidoku/backend/internal/quota"
	"github.com/peta-skr/seidoku/backend/internal/urlnorm"
)

// fakeArticleService は ArticleService の偽物。決めておいた記事とエラーをそのまま返す。
// 本物の Service とつながることは、このパッケージのテストでは確かめない。
type fakeArticleService struct {
	article article.Article    // RegisterByURL と Get が返す記事
	items   []article.ListItem // List が返す記事の一覧
	err     error              // どのメソッドも返すエラー
	called  bool               // RegisterByURL が呼ばれたか
	gotUser string             // RegisterByURL に渡された利用者の ID
	gotID   string             // Get に渡された ID
}

func (a *fakeArticleService) RegisterByURL(ctx context.Context, userID, rawURL string) (article.Article, error) {
	a.called = true
	a.gotUser = userID
	return a.article, a.err
}

func (a *fakeArticleService) Get(ctx context.Context, id string) (article.Article, error) {
	a.gotID = id
	return a.article, a.err
}

func (a *fakeArticleService) List(ctx context.Context) ([]article.ListItem, error) {
	return a.items, a.err
}

// Register が、RegisterByURL の結果（記事かエラー）を決めた形の応答に直すことを確かめる。
// Register は問いの処理（QuestionService）を使わないので、このファイルのテストでは nil を渡す。
func TestRegister(t *testing.T) {

	t.Run("成功", func(t *testing.T) {

		body := strings.NewReader(`{"url": "https://example.com/article"}`)
		req := httptest.NewRequest(http.MethodPost, "/articles", body)
		req.Header.Set("Content-Type", "application/json")

		fake := &fakeArticleService{
			// 登録したばかりの記事。問いはまだ作っていないので、日時と理由は入れない
			article: article.Article{
				ID:    "0193b3c4-7a5e-7c1f-9d2a-4b6e8f0a1c3d",
				Title: "Go の context を読む",
			},
			err: nil,
		}
		h := NewArticleHandler(fake, nil)
		rec := httptest.NewRecorder()
		asTestUser(h.Register)(rec, req)

		if rec.Code != http.StatusOK {
			t.Errorf("Status code: %d, want 200", rec.Code)
		}

		// LLM を呼んだ回数を、ログインした人の分として数えられるか
		if fake.gotUser != testUserID {
			t.Errorf("RegisterByURL に渡った利用者 = %q, want %q", fake.gotUser, testUserID)
		}

		recContentType := rec.Header().Get("Content-Type")

		if recContentType != "application/json" {
			t.Errorf("Content-Type: %q, want %q", recContentType, "application/json")
		}

		// キーが「ない」のか「あって null」なのかを見分けたいので、構造体ではなく map に読み戻す
		var got map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatalf("応答を JSON として読めない: %v\n本文: %s", err, rec.Body.String())
		}

		if got["id"] != fake.article.ID {
			t.Errorf("id = %v, want %q", got["id"], fake.article.ID)
		}

		if got["title"] != fake.article.Title {
			t.Errorf("title = %v, want %q", got["title"], fake.article.Title)
		}

		// 問いをまだ作っていない記事は、日時と理由のキーを省かずに null で返す
		v, ok := got["questions_generated_at"]
		if !ok || v != nil {
			t.Errorf("questions_generated_at = %v（キーがある: %t）, want null", v, ok)
		}

		v2, ok := got["questions_failure_reason"]
		if !ok || v2 != nil {
			t.Errorf("questions_failure_reason = %v（キーがある: %t）, want null", v2, ok)
		}

		// 成功の応答に error のキーがあると、画面側が失敗と見分けられない
		if v, ok := got["error"]; ok {
			t.Errorf("成功の応答に error のキーがある: %v", v)
		}

	})

	// RegisterByURL がエラーを返したとき。エラーの種類ごとの応答は、下の表 registerErrorTests に並べてある
	for _, tt := range registerErrorTests {
		t.Run(tt.name, func(t *testing.T) {
			body := strings.NewReader(`{"url": "https://example.com/article"}`)
			req := httptest.NewRequest(http.MethodPost, "/articles", body)
			req.Header.Set("Content-Type", "application/json")

			fake := &fakeArticleService{
				err: tt.err,
			}
			h := NewArticleHandler(fake, nil)
			rec := httptest.NewRecorder()
			h.Register(rec, req)

			assertErrorResponse(t, rec, tt.wantStatus, tt.wantCode, tt.wantMessage)
		})
	}
}

// registerErrorTests は、RegisterByURL が返したエラーと、そのとき返す応答の表。
// code は画面側が見分けに使う値なので、文字列で書く（article.go の値を変えたらテストが落ちるように）。
// 文は article.go の値と比べる（種類と文の組み合わせだけを見る。言い回しを直してもテストは落ちない）。
var registerErrorTests = []struct {
	name        string
	err         error // 偽物の RegisterByURL が返すエラー
	wantStatus  int
	wantCode    string
	wantMessage string
}{
	// 利用者の入力が悪い
	{
		name:        "入力の URL を整えられない",
		err:         fmt.Errorf("%w: URL が空", urlnorm.ErrInvalidURL),
		wantStatus:  http.StatusBadRequest,
		wantCode:    "invalid_url",
		wantMessage: apiErrInvalidURL.message,
	},

	// 登録できるページではない
	{
		name:        "登録できるサイトの記事のページではない",
		err:         fmt.Errorf("%w: https://example.com/", article.ErrPageNotAllowed),
		wantStatus:  http.StatusUnprocessableEntity,
		wantCode:    "page_not_allowed",
		wantMessage: apiErrPageNotAllowed.message,
	},

	// LLM を呼ぶ回数の上限に達した
	{
		name:        "1人1日の上限に達した",
		err:         quota.ErrDailyLimit,
		wantStatus:  http.StatusTooManyRequests,
		wantCode:    "daily_limit_reached",
		wantMessage: apiErrDailyLimit.message,
	},
	{
		name:        "全員で1か月の上限に達した",
		err:         quota.ErrMonthlyLimit,
		wantStatus:  http.StatusTooManyRequests,
		wantCode:    "monthly_limit_reached",
		wantMessage: apiErrMonthlyLimit.message,
	},

	// 相手に届かなかった。やり直せば通る可能性がある
	{
		name:        "つながらない",
		err:         &article.FetchError{Kind: article.FetchConnectFailed},
		wantStatus:  http.StatusBadGateway,
		wantCode:    "fetch_connect_failed",
		wantMessage: apiErrConnectFailed.message,
	},
	{
		// 断ったことを利用者に教えないので、つながらないときと同じ応答にする
		name:        "宛先がサーバーの内側なので断った",
		err:         &article.FetchError{Kind: article.FetchBlockedAddress},
		wantStatus:  http.StatusBadGateway,
		wantCode:    "fetch_connect_failed",
		wantMessage: apiErrConnectFailed.message,
	},
	{
		name:        "相手が 500 番台を返した",
		err:         &article.FetchError{Kind: article.FetchBadStatus5xx, StatusCode: 503},
		wantStatus:  http.StatusBadGateway,
		wantCode:    "site_error",
		wantMessage: apiErrSiteError.message,
	},
	{
		name:        "時間切れ",
		err:         &article.FetchError{Kind: article.FetchTimeout},
		wantStatus:  http.StatusGatewayTimeout,
		wantCode:    "fetch_timeout",
		wantMessage: apiErrTimeout.message,
	},

	// 問いを作る API に届かなかった。やり直せば通る可能性がある
	{
		name:        "問いを作る API が混んでいる",
		err:         &question.GenerateError{Kind: question.GenerateUnavailable},
		wantStatus:  http.StatusBadGateway,
		wantCode:    "generation_unavailable",
		wantMessage: apiErrGenerationUnavailable.message,
	},

	// 記事として取れなかった。やり直しても通らない
	{
		name:        "相手が 404 を返した",
		err:         &article.FetchError{Kind: article.FetchBadStatus404, StatusCode: 404},
		wantStatus:  http.StatusUnprocessableEntity,
		wantCode:    "page_not_found",
		wantMessage: apiErrPageNotFound.message,
	},
	{
		name:        "相手が 403 を返した",
		err:         &article.FetchError{Kind: article.FetchBadStatus403, StatusCode: 403},
		wantStatus:  http.StatusUnprocessableEntity,
		wantCode:    "page_forbidden",
		wantMessage: apiErrPageForbidden.message,
	},
	{
		name:        "相手がそのほかのステータスを返した",
		err:         &article.FetchError{Kind: article.FetchBadStatusOther, StatusCode: 410},
		wantStatus:  http.StatusUnprocessableEntity,
		wantCode:    "fetch_bad_status",
		wantMessage: apiErrBadStatus.message,
	},
	{
		name:        "HTML ではない",
		err:         &article.FetchError{Kind: article.FetchNotHTML},
		wantStatus:  http.StatusUnprocessableEntity,
		wantCode:    "not_html",
		wantMessage: apiErrNotHTML.message,
	},
	{
		name:        "ページが大きすぎる",
		err:         &article.FetchError{Kind: article.FetchTooLarge},
		wantStatus:  http.StatusUnprocessableEntity,
		wantCode:    "too_large",
		wantMessage: apiErrTooLarge.message,
	},
	{
		name:        "本文を見つけられない",
		err:         &article.FetchError{Kind: article.FetchContentNotFound},
		wantStatus:  http.StatusUnprocessableEntity,
		wantCode:    "content_not_found",
		wantMessage: apiErrContentNotFound.message,
	},

	// こちらの失敗
	{
		name:        "API のキーが違う",
		err:         &question.GenerateError{Kind: question.GenerateRequestRejected},
		wantStatus:  http.StatusInternalServerError,
		wantCode:    "internal_error",
		wantMessage: apiErrInternal.message,
	},
	{
		name:        "API の返事を読めない",
		err:         &question.GenerateError{Kind: question.GenerateInvalidOutput},
		wantStatus:  http.StatusInternalServerError,
		wantCode:    "internal_error",
		wantMessage: apiErrInternal.message,
	},
	{
		name:        "API の出力が上限で切れた",
		err:         &question.GenerateError{Kind: question.GenerateTruncated},
		wantStatus:  http.StatusInternalServerError,
		wantCode:    "internal_error",
		wantMessage: apiErrInternal.message,
	},
	{
		name:        "知らないエラー",
		err:         errors.New("DB が落ちた"),
		wantStatus:  http.StatusInternalServerError,
		wantCode:    "internal_error",
		wantMessage: apiErrInternal.message,
	},
}

// リクエストを読めないときは、RegisterByURL を呼ばずに 400 の invalid_request を返す。
func TestRegisterInvalidRequest(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{name: "JSON が途中で切れている", body: `{"url": `},
		{name: "JSON ではない", body: `url=https://example.com/article`},
		{name: "本文が空", body: ``},
		{name: "url が文字列ではない", body: `{"url": 123}`},
		{name: "本文が上限を1バイト超える", body: tooLargeRegisterBody()},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/articles", strings.NewReader(tt.body))
			req.Header.Set("Content-Type", "application/json")

			// エラーチェックを忘れて先へ進むと、この記事が 200 で返る
			fake := &fakeArticleService{
				article: article.Article{
					ID:    "0193b3c4-7a5e-7c1f-9d2a-4b6e8f0a1c3d",
					Title: "Go の context を読む",
				},
			}
			h := NewArticleHandler(fake, nil)
			rec := httptest.NewRecorder()
			h.Register(rec, req)

			// 読めないリクエストでは、取得も登録も始めない
			if fake.called {
				t.Errorf("RegisterByURL が呼ばれた")
			}

			assertErrorResponse(t, rec, http.StatusBadRequest, "invalid_request", apiErrInvalidRequest.message)
		})
	}
}

// tooLargeRegisterBody は、上限を1バイトだけ超える本文を返す。
// 中身は正しい JSON なので、上限をかけていなければ読めてしまう。
func tooLargeRegisterBody() string {
	const prefix = `{"url": "https://example.com/`
	const suffix = `"}`

	padding := requestBodyLimitByte + 1 - len(prefix) - len(suffix)
	return prefix + strings.Repeat("a", padding) + suffix
}

// assertErrorResponse は、応答が決めた形のエラー（{"error": {"code": ..., "message": ...}}）であることを確かめる。
// 見るのは、ステータス、Content-Type、code、文、記事のキーが付いていないこと。
func assertErrorResponse(t *testing.T, rec *httptest.ResponseRecorder, wantStatus int, wantCode, wantMessage string) {
	t.Helper()

	if rec.Code != wantStatus {
		t.Errorf("Status code: %d, want %d", rec.Code, wantStatus)
	}

	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type: %q, want %q", got, "application/json")
	}

	var got map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("応答を JSON として読めない: %v\n本文: %s", err, rec.Body.String())
	}

	errInfo, ok := got["error"].(map[string]any)
	if !ok {
		t.Fatalf("error がオブジェクトではない: %v\n本文: %s", got["error"], rec.Body.String())
	}

	if errInfo["code"] != wantCode {
		t.Errorf("code = %v, want %q", errInfo["code"], wantCode)
	}

	if errInfo["message"] != wantMessage {
		t.Errorf("message = %v, want %q", errInfo["message"], wantMessage)
	}

	// エラーの応答は error だけを返す。記事のキーは付けない
	for _, key := range []string{"id", "title", "questions_generated_at", "questions_failure_reason"} {
		if v, ok := got[key]; ok {
			t.Errorf("エラーの応答に %s のキーがある: %v", key, v)
		}
	}
}
