// Package httpapi は、HTTP の入り口（ハンドラ）を置く。
// リクエストを読み、internal/article などの処理を呼び、結果やエラーを JSON の応答に直す。
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/peta-skr/seidoku/backend/internal/article"
	"github.com/peta-skr/seidoku/backend/internal/question"
	"github.com/peta-skr/seidoku/backend/internal/quota"
	"github.com/peta-skr/seidoku/backend/internal/urlnorm"
)

// ArticleService は、ArticleHandler が使う記事の処理。本物は *article.Service。
// interface で受け取るのは、テストで決まった記事やエラーを返す偽物に差し替えるため。
type ArticleService interface {
	RegisterByURL(ctx context.Context, userID, rawURL string) (article.Article, error)
	Get(ctx context.Context, id string) (article.Article, error)
	List(ctx context.Context) ([]article.ListItem, error)
}

// QuestionService は、ArticleHandler が使う問いの処理。本物は *question.Reader。
// interface で受け取る理由は、ArticleService と同じ。
type QuestionService interface {
	ListByArticle(ctx context.Context, articleID string) ([]question.ArticleQuestion, error)
	ListKeyPointsByArticle(ctx context.Context, articleID string) ([]question.QuestionKeyPoints, error)
}

// ArticleHandler は、記事についての入り口をまとめる。入り口ごとにメソッドを1つ持つ。
type ArticleHandler struct {
	service   ArticleService
	questions QuestionService
}

// NewArticleHandler は、s と q を使う ArticleHandler を返す。
func NewArticleHandler(s ArticleService, q QuestionService) *ArticleHandler {
	return &ArticleHandler{
		service:   s,
		questions: q,
	}
}

// registerRequest は、POST /articles で受け取る JSON。
type registerRequest struct {
	URL string `json:"url"`
}

// registerResponse は、POST /articles が成功したときに返す JSON。
// article.Article をそのまま返さず、返す項目をここで選ぶ（Article に項目が増えても、応答に勝手に出ないようにする）。
// 問いをまだ作っていなければ questions_generated_at が、問いの生成に失敗していなければ questions_failure_reason が null になる。
type registerResponse struct {
	ID                     string     `json:"id"`
	Title                  string     `json:"title"`
	QuestionsGeneratedAt   *time.Time `json:"questions_generated_at"`
	QuestionsFailureReason *string    `json:"questions_failure_reason"`
}

// getResponse は、GET /articles/{id} が成功したときに返す JSON。記事と、その問いの一覧。
// questions_generated_at と questions_failure_reason の読み方は、registerResponse と同じ。
// 問いがない記事（まだ作っていない、作れなかった）では、questions は null ではなく [] になる。
type getResponse struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	// SourceURL は、利用者が元の記事を開くための URL。記事の本文は返さないので、利用者はここから読む
	SourceURL              string             `json:"source_url"`
	QuestionsGeneratedAt   *time.Time         `json:"questions_generated_at"`
	QuestionsFailureReason *string            `json:"questions_failure_reason"`
	Questions              []questionResponse `json:"questions"`
}

// questionResponse は、getResponse の中の問い1つ。
// 読む前に見せる分だけを返す。要点と根拠は、答えになるので、ここには入れない。
// 順番の番号は返さない。questions の並びが、読む順番を表す。
type questionResponse struct {
	ID   string `json:"id"`
	Body string `json:"body"`
}

// listResponse は、GET /articles が成功したときに返す JSON。
// 出せる記事が1つもないとき、articles は null ではなく [] になる。
type listResponse struct {
	Articles []listItemResponse `json:"articles"`
}

// listItemResponse は、listResponse の中の記事1つ。
// 登録した日時は返さない。articles の並びが、新しく登録した順を表す。
type listItemResponse struct {
	ID            string `json:"id"`
	Title         string `json:"title"`
	SourceURL     string `json:"source_url"`
	QuestionCount int    `json:"question_count"`
	// Genre は、記事のジャンル。画面が、カードに付ける絵を選ぶのに使う。まだ付いていない記事では null
	Genre *string `json:"genre"`
}

// keyPointsResponse は、GET /articles/{id}/key-points が成功したときに返す JSON。
// 記事の全部の問いの、要点と根拠。問いがない記事では、questions は null ではなく [] になる。
type keyPointsResponse struct {
	Questions []questionKeyPointsResponse `json:"questions"`
}

// questionKeyPointsResponse は、keyPointsResponse の中の問い1つ。
// 問いの文は返さない。画面は、GET /articles/{id} で受け取った問いと、id で突き合わせる。
type questionKeyPointsResponse struct {
	ID        string             `json:"id"`
	KeyPoints []keyPointResponse `json:"key_points"`
}

// keyPointResponse は、要点1つと、その根拠の引用。
// 1つの引用が2つの要点を支えるときは、両方の要点に入れる。画面が、番号などで引用を探さなくて済むようにする。
type keyPointResponse struct {
	Body     string             `json:"body"`
	Evidence []evidenceResponse `json:"evidence"`
}

// evidenceResponse は、根拠の引用1つ。見出しのない位置の引用では、heading は null ではなく空文字になる。
type evidenceResponse struct {
	Quote   string `json:"quote"`
	Heading string `json:"heading"`
}

// errResponseInfo は、エラーの応答の中身。code は画面側が見分けに使う値、message は利用者にそのまま見せる文。
type errResponseInfo struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// errResponse は、失敗したときに返す JSON。{"error": {"code": ..., "message": ...}} の形になる。
type errResponse struct {
	Error errResponseInfo `json:"error"`
}

// apiError は、失敗の種類1つぶんの応答。ステータス・code・文を1つの値にまとめて、組み合わせを取り違えないようにする。
type apiError struct {
	status  int
	code    string
	message string
}

// エラーのときに返す応答。ステータス・code・文の組み合わせはここだけで決める。
// code は画面側が見分けに使う値なので、変えるときは画面側も直す。
var (
	// リクエストの形が悪い（400）。JSON として読めない、本文が大きすぎるなど。利用者の入力ではなく、画面側の間違い
	apiErrInvalidRequest = apiError{http.StatusBadRequest, "invalid_request", "リクエストを読み取れませんでした。ページを読み込み直して、もう一度試してください。"}

	// 利用者の入力が悪い（400）
	apiErrInvalidURL = apiError{http.StatusBadRequest, "invalid_url", "この URL は登録できません。URL を確かめてください。"}

	// 相手に届かなかった（502）。やり直せば通る可能性がある
	apiErrConnectFailed = apiError{http.StatusBadGateway, "fetch_connect_failed", "ページにつながりませんでした。URL を確かめるか、時間をおいてもう一度試してください。"}
	apiErrSiteError     = apiError{http.StatusBadGateway, "site_error", "ページのあるサイトで問題が起きています。時間をおいて、もう一度試してください。"}

	// 問いを作る API から、使える返事をもらえなかった（502）。つながらない、混雑、時間切れ、返事がスキーマに合わない。記事は登録したまま残り、もう一度登録すると、問いだけを作り直す
	apiErrGenerationUnavailable = apiError{http.StatusBadGateway, "generation_unavailable", "今は問いを作れませんでした。時間をおいて、もう一度登録してください。"}

	// 時間切れ（504）
	apiErrTimeout = apiError{http.StatusGatewayTimeout, "fetch_timeout", "ページの応答に時間がかかりすぎました。時間をおいて、もう一度試してください。"}

	// 記事として取れなかった（422）。やり直しても通らない
	apiErrPageNotFound    = apiError{http.StatusUnprocessableEntity, "page_not_found", "ページが見つかりませんでした。URL を確かめてください。"}
	apiErrPageForbidden   = apiError{http.StatusUnprocessableEntity, "page_forbidden", "このページは取得を断られました。ログインが必要なページなどは登録できません。"}
	apiErrBadStatus       = apiError{http.StatusUnprocessableEntity, "fetch_bad_status", "ページを取得できませんでした。URL を確かめてください。"}
	apiErrNotHTML         = apiError{http.StatusUnprocessableEntity, "not_html", "この URL は Web ページではありません。記事のページの URL を入力してください。"}
	apiErrTooLarge        = apiError{http.StatusUnprocessableEntity, "too_large", "ページが大きすぎるため、登録できません。"}
	apiErrContentNotFound = apiError{http.StatusUnprocessableEntity, "content_not_found", "ページから記事の本文を見つけられませんでした。"}

	// 登録できるページではない（422）。サイトが違うときも、記事でないページのときも、これになる
	apiErrPageNotAllowed = apiError{http.StatusUnprocessableEntity, "page_not_allowed", "今登録できるのは、Zenn と Qiita の記事のページだけです。記事を開いて、その URL を入れてください。"}

	// LLM を呼ぶ回数の上限に達した（429）。時間がたつと、また登録できる
	apiErrDailyLimit   = apiError{http.StatusTooManyRequests, "daily_limit_reached", "今日登録できるのは、3回までです。日本時間の0時を過ぎると、また登録できます。"}
	apiErrMonthlyLimit = apiError{http.StatusTooManyRequests, "monthly_limit_reached", "今月は、全員で登録できる回数の上限に達しました。来月になると、また登録できます。記事を読むことと、答えることは、そのままできます。"}

	// 記事がない（404）
	apiErrArticleNotFound = apiError{http.StatusNotFound, "article_not_found", "記事が見つかりませんでした。"}

	// こちらの失敗（500）
	apiErrInternal = apiError{http.StatusInternalServerError, "internal_error", "サーバーで問題が起きました。時間をおいて、もう一度試してください。"}

	// 書き込みを閉じている（403）
	apiErrWritesClosed = apiError{http.StatusForbidden, "writes_closed", "このサーバーでは、記事の登録と答えの記録を受け付けていません。"}
)

// requestBodyLimitByte は、リクエストの本文の上限（1MB）。URL が1つ入るだけなので、これで足りる。
const requestBodyLimitByte = 1 << 20

// Register は POST /articles の入り口。{"url": ...} を受け取り、その URL の記事を登録して返す。
// もう登録してある記事でも、新しく登録した記事でも、同じ 200 と記事を返す。
// requireLogin を通して使う。LLM を呼んだ回数を、ログインした人の分として数えるため。
// 失敗したときは、種類に合うステータスと errResponse を返す。
func (h *ArticleHandler) Register(w http.ResponseWriter, r *http.Request) {
	var req registerRequest

	// 本文の大きさに上限をかける。超えた本文は、下の Decode がエラーを返す
	r.Body = http.MaxBytesReader(w, r.Body, requestBodyLimitByte)

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {

		slog.InfoContext(r.Context(), "リクエストを読めなかった", "error", err)
		writeError(w, apiErrInvalidRequest)
		return
	}

	registered, err := h.service.RegisterByURL(r.Context(), currentUserID(r), req.URL)
	if err != nil {

		apiErr := newRegisterError(err)

		// こちらの失敗（500）は ERROR、それ以外は INFO で残す。
		// 応答では見分けられない失敗（内側の宛先を断ったなど）も、ここに出る err の文で見分けられる
		if apiErr.status == http.StatusInternalServerError {
			slog.ErrorContext(r.Context(), "記事の登録に失敗した", "error", err)
		} else {
			slog.InfoContext(r.Context(), "記事の登録に失敗した", "error", err)
		}

		writeError(w, apiErr)

		return
	}

	res := newRegisterResponse(registered)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(res)
}

// newRegisterResponse は、a を応答の形に詰め直す。
func newRegisterResponse(a article.Article) registerResponse {

	res := registerResponse{
		ID:                     a.ID,
		Title:                  a.Title,
		QuestionsGeneratedAt:   a.QuestionsGeneratedAt,
		QuestionsFailureReason: failureReasonOrNil(a),
	}

	return res
}

// failureReasonOrNil は、a の「問いを作れなかった理由」を、応答に入れる形で返す。
// Article は「失敗していない」を空文字で表すので、ここで null（nil）に直す。
func failureReasonOrNil(a article.Article) *string {
	if a.QuestionsFailureReason == "" {
		return nil
	}
	return &a.QuestionsFailureReason
}

// List は GET /articles の入り口。問いがある記事の一覧を、新しく登録した順に返す。
//
// 出せる記事が1つもないときも、200 で空の一覧を返す。記事がないのは、失敗ではないため。
func (h *ArticleHandler) List(w http.ResponseWriter, r *http.Request) {
	items, err := h.service.List(r.Context())
	if err != nil {
		// 空の一覧を返さない。記事がないのか、壊れているのかを、見分けられなくなるため
		slog.ErrorContext(r.Context(), "記事の一覧を読めなかった", "error", err)
		writeError(w, apiErrInternal)
		return
	}

	res := newListResponse(items)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(res)
}

// genreOrNil は、item のジャンルを、応答に入れる形で返す。
// ListItem は「まだ付いていない」を空文字で表すので、ここで null（nil）に直す。
func genreOrNil(item article.ListItem) *string {
	if item.Genre == "" {
		return nil
	}
	return &item.Genre
}

// newListResponse は、items を応答の形に詰め直す。
func newListResponse(items []article.ListItem) listResponse {

	// make で作るので、記事が0個でも nil にならず、JSON では [] になる
	as := make([]listItemResponse, 0, len(items))
	for _, item := range items {
		as = append(as, listItemResponse{
			ID:            item.ID,
			Title:         item.Title,
			SourceURL:     item.SourceURL,
			QuestionCount: item.QuestionCount,
			Genre:         genreOrNil(item),
		})
	}

	return listResponse{Articles: as}
}

// Get は GET /articles/{id} の入り口。id の記事と、その問いの一覧を返す。
// 返すのは読む前に見せる分だけで、要点と根拠は返さない。
//
// 問いがない記事も、200 で返す。まだ問いを作っていない記事は、questions が空で、日時と理由が null。
// 問いを作れなかった記事は、questions が空で、理由が入る。
// id の記事がないときは 404。id が UUID として読めないときも、そういう記事はないので 404。
func (h *ArticleHandler) Get(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	found, err := h.service.Get(r.Context(), id)
	if err != nil {
		if errors.Is(err, article.ErrNotFound) {
			slog.InfoContext(r.Context(), "記事が見つからなかった", "error", err)
			writeError(w, apiErrArticleNotFound)
			return
		}

		// TODO: 利用者が途中で接続を切ったとき（errors.Is(err, context.Canceled)）も、今はここに来て 500 になる。
		// こちらの失敗ではないので、500 と分ける（例：499 を返す）。下の、問いを読む呼び出しも同じ
		slog.ErrorContext(r.Context(), "記事を読めなかった", "error", err)
		writeError(w, apiErrInternal)
		return
	}

	// 記事を読んでから、問いを読む。2つの間に問いが保存されると、日時が null のまま問いが入った応答になるが、
	// 画面は問いがあればそれを出せる。逆の順だと、「問いを作れた記事なのに問いが空」という、読み方のない応答になりうる
	questions, err := h.questions.ListByArticle(r.Context(), found.ID)
	if err != nil {
		slog.ErrorContext(r.Context(), "記事の問いを読めなかった", "error", err)
		writeError(w, apiErrInternal)
		return
	}

	res := newGetResponse(found, questions)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(res)
}

// newGetResponse は、a と questions を応答の形に詰め直す。
func newGetResponse(a article.Article, questions []question.ArticleQuestion) getResponse {

	// make で作るので、問いが0個でも nil にならず、JSON では [] になる
	qs := make([]questionResponse, 0, len(questions))
	for _, q := range questions {
		qs = append(qs, questionResponse{
			ID:   q.ID,
			Body: q.Body,
		})
	}

	return getResponse{
		ID:                     a.ID,
		Title:                  a.Title,
		SourceURL:              a.SourceURL,
		QuestionsGeneratedAt:   a.QuestionsGeneratedAt,
		QuestionsFailureReason: failureReasonOrNil(a),
		Questions:              qs,
	}
}

// KeyPoints は GET /articles/{id}/key-points の入り口。id の記事の全部の問いについて、要点と根拠を返す。
// 答えになるものなので、GET /articles/{id} とは分けてある。画面は、利用者が「答えを見る」を押してから呼ぶ。
// 押したかどうかは、ここでは確かめない。
//
// 問いがない記事（まだ作っていない、作れなかった）は、200 で空の一覧を返す。
// id の記事がないとき、id が UUID として読めないときは、Get と同じく 404。
func (h *ArticleHandler) KeyPoints(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	// 記事の中身は返さないが、先に引く。問いがない記事（200）と、記事がないとき（404）を分けるため
	found, err := h.service.Get(r.Context(), id)
	if err != nil {
		if errors.Is(err, article.ErrNotFound) {
			slog.InfoContext(r.Context(), "記事が見つからなかった", "error", err)
			writeError(w, apiErrArticleNotFound)
			return
		}

		slog.ErrorContext(r.Context(), "記事を読めなかった", "error", err)
		writeError(w, apiErrInternal)
		return
	}

	questions, err := h.questions.ListKeyPointsByArticle(r.Context(), found.ID)
	if err != nil {
		slog.ErrorContext(r.Context(), "記事の要点と根拠を読めなかった", "error", err)
		writeError(w, apiErrInternal)
		return
	}

	res := newKeyPointsResponse(questions)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(res)
}

// newKeyPointsResponse は、questions を応答の形に詰め直す。
func newKeyPointsResponse(questions []question.QuestionKeyPoints) keyPointsResponse {

	// どの段の配列も make で作るので、中身が0個でも nil にならず、JSON では [] になる
	qs := make([]questionKeyPointsResponse, 0, len(questions))
	for _, q := range questions {

		keyPoints := make([]keyPointResponse, 0, len(q.KeyPoints))
		for _, kp := range q.KeyPoints {

			evidence := make([]evidenceResponse, 0, len(kp.Evidence))
			for _, e := range kp.Evidence {
				evidence = append(evidence, evidenceResponse{
					Quote:   e.Quote,
					Heading: e.Heading,
				})
			}

			keyPoints = append(keyPoints, keyPointResponse{
				Body:     kp.Body,
				Evidence: evidence,
			})
		}

		qs = append(qs, questionKeyPointsResponse{
			ID:        q.QuestionID,
			KeyPoints: keyPoints,
		})
	}

	return keyPointsResponse{Questions: qs}
}

// newRegisterError は、RegisterByURL が返したエラーを、利用者に返す応答に直す。
// どのエラーをどの応答にするかは、ここだけで決める。見分けられないエラーは、こちらの失敗（500）にする。
func newRegisterError(err error) apiError {

	var fe *article.FetchError

	if errors.Is(err, urlnorm.ErrInvalidURL) {
		return apiErrInvalidURL
	}

	if errors.Is(err, article.ErrPageNotAllowed) {
		return apiErrPageNotAllowed
	}

	if errors.Is(err, quota.ErrDailyLimit) {
		return apiErrDailyLimit
	}
	if errors.Is(err, quota.ErrMonthlyLimit) {
		return apiErrMonthlyLimit
	}

	if errors.As(err, &fe) {
		switch fe.Kind {
		case article.FetchTimeout:
			return apiErrTimeout
		case article.FetchBadStatus403:
			return apiErrPageForbidden
		case article.FetchBadStatus404:
			return apiErrPageNotFound
		case article.FetchBadStatus5xx:
			return apiErrSiteError
		// 内側の宛先を断ったことは利用者に教えない。つながらないときと同じ応答にする
		case article.FetchConnectFailed, article.FetchBlockedAddress:
			return apiErrConnectFailed
		case article.FetchBadStatusOther:
			return apiErrBadStatus
		case article.FetchNotHTML:
			return apiErrNotHTML
		case article.FetchTooLarge:
			return apiErrTooLarge
		case article.FetchContentNotFound:
			return apiErrContentNotFound
		}
	}

	// 問いの生成の失敗は、やり直せば通りそうなものだけを分ける。
	// ほかの種類（API キーの誤り、クレジット切れ、JSON として読めない返事、上限で切れた）は、待っても直るとは限らないので、下の 500 にする
	var ge *question.GenerateError
	if errors.As(err, &ge) && ge.Kind == question.GenerateUnavailable {
		return apiErrGenerationUnavailable
	}

	return apiErrInternal
}

// writeError は、e を errResponse の形の JSON にして w に書く。
func writeError(w http.ResponseWriter, e apiError) {

	res := errResponse{
		Error: errResponseInfo{
			Code:    e.code,
			Message: e.message,
		},
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(e.status)
	json.NewEncoder(w).Encode(res)
}
