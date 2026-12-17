package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"

	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

// exchange は、API との1往復（要求と返事）から、測るのに要る項目を抜き出して持つ。
// SDK のミドルウェアとして動き、Generate が呼ぶたびに中身が入れ替わる。
//
// 生成は1つずつ順に流すので、排他はしていない。同時に流す形に変えるなら、要求ごとに分ける必要がある。
type exchange struct {
	sent sentRequest
	got  gotResponse
}

// sentRequest は、API に送った要求のうち、結果を比べるときに要る設定。
// ClaudeGenerator の中の値は外から見えないので、実際に送られた JSON から読む。
type sentRequest struct {
	Model     string `json:"model"`
	MaxTokens int64  `json:"max_tokens"`
	// Effort は考える深さ。要求で指定していないときは空文字で、モデルの既定で動く
	Effort string `json:"effort"`
}

// gotResponse は、API の返事のうち、測るのに要る項目。
type gotResponse struct {
	// Status は HTTP のステータス。返事が届かなかったときは 0
	Status int `json:"status"`
	// RequestID は、問い合わせのときに Anthropic に伝える番号
	RequestID  string `json:"request_id"`
	StopReason string `json:"stop_reason"`
	// StopCategory は、モデルが返事を断ったとき（stop_reason が refusal）の理由の種類
	StopCategory string `json:"stop_category"`
	InputTokens  int64  `json:"input_tokens"`
	// OutputTokens は出力のトークンの数。考えるのに使った分（ThinkingTokens）を含む。出力の上限は、この数にかかる
	OutputTokens   int64 `json:"output_tokens"`
	ThinkingTokens int64 `json:"thinking_tokens"`
	// Usage は、返事の usage をそのまま残したもの。上の数字にない項目（キャッシュなど）を、あとから見られるようにする。
	// 上の数字が 0 のときに、項目がなかったのか、値が 0 だったのかも、ここで見分けられる
	Usage json.RawMessage `json:"usage,omitempty"`
	// ErrorBody は、ステータスが 200 でないときの返事の本文
	ErrorBody string `json:"error_body,omitempty"`
}

// reset は、前の往復の中身を消す。返事が届かずに終わったときに、前の値が残らないようにする。
func (e *exchange) reset() {
	*e = exchange{}
}

// middleware は、SDK が要求を送る前と、返事を受け取ったあとに呼ばれる。
// 要求と返事の本文は1回しか読めないので、読んだあと、同じ中身を読める形に戻してから次へ渡す。
func (e *exchange) middleware(req *http.Request, next option.MiddlewareNext) (*http.Response, error) {
	if req.Body != nil {
		body, err := io.ReadAll(req.Body)
		req.Body.Close()
		if err != nil {
			return nil, err
		}
		req.Body = io.NopCloser(bytes.NewReader(body))

		var sent struct {
			Model        string `json:"model"`
			MaxTokens    int64  `json:"max_tokens"`
			OutputConfig struct {
				Effort string `json:"effort"`
			} `json:"output_config"`
		}
		// 読めなくても、要求はそのまま送る。測るための処理で、生成を失敗させない
		if json.Unmarshal(body, &sent) == nil {
			e.sent = sentRequest{Model: sent.Model, MaxTokens: sent.MaxTokens, Effort: sent.OutputConfig.Effort}
		}
	}

	resp, err := next(req)
	if err != nil {
		return resp, err
	}

	body, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		// 返事の途中で切れた。SDK が自分で読んだときと同じように、エラーとして返す
		return nil, err
	}
	resp.Body = io.NopCloser(bytes.NewReader(body))

	e.got = gotResponse{Status: resp.StatusCode, RequestID: resp.Header.Get("request-id")}
	if resp.StatusCode != http.StatusOK {
		e.got.ErrorBody = string(body)
		return resp, nil
	}

	var got struct {
		StopReason  string `json:"stop_reason"`
		StopDetails struct {
			Category string `json:"category"`
		} `json:"stop_details"`
		RawUsage json.RawMessage `json:"usage"`
	}
	var usage struct {
		Usage struct {
			InputTokens         int64 `json:"input_tokens"`
			OutputTokens        int64 `json:"output_tokens"`
			OutputTokensDetails struct {
				ThinkingTokens int64 `json:"thinking_tokens"`
			} `json:"output_tokens_details"`
		} `json:"usage"`
	}
	if json.Unmarshal(body, &got) == nil {
		e.got.StopReason = got.StopReason
		e.got.StopCategory = got.StopDetails.Category
		e.got.Usage = got.RawUsage
	}
	if json.Unmarshal(body, &usage) == nil {
		e.got.InputTokens = usage.Usage.InputTokens
		e.got.OutputTokens = usage.Usage.OutputTokens
		e.got.ThinkingTokens = usage.Usage.OutputTokensDetails.ThinkingTokens
	}
	return resp, nil
}
