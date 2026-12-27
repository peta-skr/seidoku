package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/peta-skr/seidoku/backend/internal/answer"
)

// AnswerService は、AnswerHandler が使う答えの処理。本物は *answer.Service。
// interface で受け取る理由は、ArticleService と同じ。
type AnswerService interface {
	Finish(ctx context.Context, userID, articleID string, answers []answer.Answer) error
	Get(ctx context.Context, userID, articleID string) (answer.Record, error)
}

// AnswerHandler は、利用者が書いた答えについての入り口をまとめる。
type AnswerHandler struct {
	service AnswerService
}

// NewAnswerHandler は、s を使う AnswerHandler を返す。
func NewAnswerHandler(s AnswerService) *AnswerHandler {
	return &AnswerHandler{
		service: s,
	}
}

// finishRequest は、POST /articles/{id}/answers で受け取る JSON。
type finishRequest struct {
	Answers []answerRequest `json:"answers"`
}

// answerRequest は、finishRequest の中の、問い1つの答え。
type answerRequest struct {
	QuestionID string `json:"question_id"`
	Answer     string `json:"answer"`
	GaveUp     bool   `json:"gave_up"`
}

// getAnswersResponse は、GET /articles/{id}/answers が成功したときに返す JSON。
// まだ読み終えていない記事では、finished_at が null、answers が [] になる。
type getAnswersResponse struct {
	FinishedAt *time.Time       `json:"finished_at"`
	Answers    []answerResponse `json:"answers"`
}

// answerResponse は、getAnswersResponse の中の、問い1つの答え。項目は answerRequest と同じ。
// 問いの文は返さない。画面は、GET /articles/{id} で受け取った問いと、question_id で突き合わせる。
type answerResponse struct {
	QuestionID string `json:"question_id"`
	Answer     string `json:"answer"`
	GaveUp     bool   `json:"gave_up"`
}

// apiErrEmptyAnswer は、要点を見て終えていない問いの答えが空のときの応答（400）。
var apiErrEmptyAnswer = apiError{http.StatusBadRequest, "empty_answer", "答えが空の問いがあります。答えを書くか、要点を見て終えてください。"}

// Finish は POST /articles/{id}/answers の入り口。記事の全部の問いの答えを受け取り、読み終えたことを記録する。
// 成功したら、本文なしの 204 を返す。同じ記事で二度目に届いたときも 204 で、先の記録は変わらない。
// 失敗したときは、種類に合うステータスと errResponse を返す。
func (h *AnswerHandler) Finish(w http.ResponseWriter, r *http.Request) {
	var req finishRequest

	// 本文の大きさの上限は、記事の登録と同じ 1MB。手で書いた答えが数個なら、これで足りる
	r.Body = http.MaxBytesReader(w, r.Body, requestBodyLimitByte)

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		slog.InfoContext(r.Context(), "リクエストを読めなかった", "error", err)
		writeError(w, apiErrInvalidRequest)
		return
	}

	answers := make([]answer.Answer, 0, len(req.Answers))
	for _, a := range req.Answers {
		answers = append(answers, answer.Answer{
			QuestionID: a.QuestionID,
			Text:       a.Answer,
			GaveUp:     a.GaveUp,
		})
	}

	if err := h.service.Finish(r.Context(), currentUserID(r), r.PathValue("id"), answers); err != nil {
		apiErr := newFinishError(err)

		// こちらの失敗（500）は ERROR、それ以外は INFO で残す
		if apiErr.status == http.StatusInternalServerError {
			slog.ErrorContext(r.Context(), "答えの記録に失敗した", "error", err)
		} else {
			slog.InfoContext(r.Context(), "答えの記録に失敗した", "error", err)
		}

		writeError(w, apiErr)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// Get は GET /articles/{id}/answers の入り口。利用者が、記事を読み終えたときに書いた答えを返す。
// 画面は、読み終えた記事を開き直したときに、これを使って、入力欄の代わりに書いた答えを出す。
//
// まだ読み終えていない記事も、200 で返す。id の記事がないとき、id が UUID として読めないときは 404。
func (h *AnswerHandler) Get(w http.ResponseWriter, r *http.Request) {
	record, err := h.service.Get(r.Context(), currentUserID(r), r.PathValue("id"))
	if err != nil {
		if errors.Is(err, answer.ErrArticleNotFound) {
			slog.InfoContext(r.Context(), "記事が見つからなかった", "error", err)
			writeError(w, apiErrArticleNotFound)
			return
		}

		slog.ErrorContext(r.Context(), "書いた答えを読めなかった", "error", err)
		writeError(w, apiErrInternal)
		return
	}

	res := newGetAnswersResponse(record)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(res)
}

// newGetAnswersResponse は、record を応答の形に詰め直す。
func newGetAnswersResponse(record answer.Record) getAnswersResponse {
	// make で作るので、答えが0個でも nil にならず、JSON では [] になる
	answers := make([]answerResponse, 0, len(record.Answers))
	for _, a := range record.Answers {
		answers = append(answers, answerResponse{
			QuestionID: a.QuestionID,
			Answer:     a.Text,
			GaveUp:     a.GaveUp,
		})
	}

	return getAnswersResponse{
		FinishedAt: record.FinishedAt,
		Answers:    answers,
	}
}

// newFinishError は、Finish が返したエラーを、利用者に返す応答に直す。
// 見分けられないエラーは、こちらの失敗（500）にする。
func newFinishError(err error) apiError {
	switch {
	case errors.Is(err, answer.ErrArticleNotFound):
		return apiErrArticleNotFound
	// 画面がふつうに動いていれば届かない。画面側の間違いなので、JSON を読めないときと同じ応答にする
	case errors.Is(err, answer.ErrQuestionsMismatch):
		return apiErrInvalidRequest
	case errors.Is(err, answer.ErrEmptyAnswer):
		return apiErrEmptyAnswer
	}
	return apiErrInternal
}
