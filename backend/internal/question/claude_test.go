package question

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

// llmOutputJSON は、LLM が返すテキスト（構造化出力の JSON）の例。問いが2つある。
// 文章はテスト用に書いたもので、実在の記事ではない。
const llmOutputJSON = `{
  "questions": [
    {
      "body": "バッファのないチャネルに送る側は、いつまで待たされるか。",
      "key_points": [
        "受け取る側が受け取るまで待たされる",
        "送る側と受け取る側の足並みがそろう"
      ],
      "evidence": [
        {
          "quote": "バッファのないチャネルでは、受け取る側が現れるまで、送る側は先に進めません。",
          "heading": "バッファのないチャネル",
          "supports": [1, 2]
        }
      ]
    },
    {
      "body": "バッファのあるチャネルで、送る側が待たされるのはどんなときか。",
      "key_points": [
        "バッファがいっぱいのとき"
      ],
      "evidence": [
        {
          "quote": "バッファに空きがあるあいだは、送る側は待たずに次へ進めます。",
          "heading": "バッファのあるチャネル",
          "supports": [1]
        }
      ]
    }
  ],
  "not_generated_reason": "",
  "genre": "Go",
  "self_report": {
    "unit_fit": "中心が1つで、問いを作りやすい長さだった。",
    "difficulties": "2つの問いの要点が重ならないようにするところで迷った。"
  }
}`

// llmOutputWant は、llmOutputJSON を読んだときに Generate が返すはずの値。
// llmOutputJSON を変えたら、こちらも合わせて変える。
var llmOutputWant = LLMResult{
	Questions: []Question{
		{
			Body: "バッファのないチャネルに送る側は、いつまで待たされるか。",
			KeyPoints: []string{
				"受け取る側が受け取るまで待たされる",
				"送る側と受け取る側の足並みがそろう",
			},
			Evidence: []Evidence{
				{
					Quote:    "バッファのないチャネルでは、受け取る側が現れるまで、送る側は先に進めません。",
					Heading:  "バッファのないチャネル",
					Supports: []int{1, 2},
				},
			},
		},
		{
			Body: "バッファのあるチャネルで、送る側が待たされるのはどんなときか。",
			KeyPoints: []string{
				"バッファがいっぱいのとき",
			},
			Evidence: []Evidence{
				{
					Quote:    "バッファに空きがあるあいだは、送る側は待たずに次へ進めます。",
					Heading:  "バッファのあるチャネル",
					Supports: []int{1},
				},
			},
		},
	},
	NotGeneratedReason: "",
	Genre:              "Go",
	SelfReport: SelfReport{
		UnitFit:      "中心が1つで、問いを作りやすい長さだった。",
		Difficulties: "2つの問いの要点が重ならないようにするところで迷った。",
	},
}

// generateTestTitle と generateTestContent は、Generate に渡す記事の題と本文。
// llmOutputJSON の引用（quote）と見出し（heading）は、この本文から取ってある。
// 文章はテスト用に書いたもので、実在の記事ではない。
const (
	generateTestTitle   = "チャネルで送る側が待たされるとき"
	generateTestContent = `## バッファのないチャネル

バッファのないチャネルでは、受け取る側が現れるまで、送る側は先に進めません。送る側と受け取る側は、値を渡す瞬間に足並みがそろいます。

## バッファのあるチャネル

バッファに空きがあるあいだは、送る側は待たずに次へ進めます。バッファがいっぱいになると、受け取る側が1つ取り出すまで、送る側は待たされます。
`
)

// messageResponse は、Claude の API が成功のときに返す応答（JSON）を作る。
// text は LLM が返したテキスト、stopReason は stop_reason に入れる値（"end_turn" など）。
// 本物の応答と同じく、テキストの前に thinking のブロックを1つ置く。
func messageResponse(t *testing.T, text, stopReason string) string {
	t.Helper()

	return messageResponseOf(t, []map[string]any{
		{"type": "thinking", "thinking": "", "signature": "sig_test"},
		{"type": "text", "text": text},
	}, stopReason)
}

// messageResponseWithoutText は、テキストのブロックがない応答（thinking だけ）を作る。
// 返事にテキストがないときの扱いを確かめるのに使う。
func messageResponseWithoutText(t *testing.T, stopReason string) string {
	t.Helper()

	return messageResponseOf(t, []map[string]any{
		{"type": "thinking", "thinking": "", "signature": "sig_test"},
	}, stopReason)
}

// messageResponseOf は、content に渡したブロックをそのまま入れた応答を作る。
// ふつうは messageResponse か messageResponseWithoutText を使う。ブロックの並びを確かめるテストだけ、直接使う。
func messageResponseOf(t *testing.T, content []map[string]any, stopReason string) string {
	t.Helper()

	body := map[string]any{
		"id":            "msg_test",
		"type":          "message",
		"role":          "assistant",
		"model":         defaultModel,
		"content":       content,
		"stop_reason":   stopReason,
		"stop_sequence": nil,
		"usage":         map[string]any{"input_tokens": 100, "output_tokens": 50},
	}

	b, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal response: %v", err)
	}
	return string(b)
}

// newTestGenerator は、偽の API サーバーに向けた ClaudeGenerator を作る。
// サーバーは、どの要求にも status と body をそのまま返す。テストが終わるとサーバーは閉じる。
// SDK の自動のやり直しは止めてあるので、失敗の応答でも要求は1回だけになる。
func newTestGenerator(t *testing.T, status int, body string) *ClaudeGenerator {
	t.Helper()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)

	return newTestGeneratorFor(srv.URL)
}

// newTestGeneratorFor は、url に向けた ClaudeGenerator を作る。
// SDK の自動のやり直しは止める。opts には、テストごとに足したい SDK の設定を渡す。
// 決まった応答を返すサーバーでよいテストは、newTestGenerator を使う。
func newTestGeneratorFor(url string, opts ...option.RequestOption) *ClaudeGenerator {
	base := []option.RequestOption{
		option.WithBaseURL(url),
		option.WithAPIKey("test-key"),
		option.WithMaxRetries(0),
	}

	return NewClaudeGenerator(anthropic.NewClient(append(base, opts...)...))
}

// newHangingServer は、要求を受け取っても返事をしない偽の API サーバーを立てて、その URL を返す。
// 要求が届くと arrived に1つ送るので、テストは「要求が届いたあと」を待てる。
// サーバーは、相手が接続を切るか、テストが終わるまで返事をしないまま待つ。
func newHangingServer(t *testing.T) (url string, arrived <-chan struct{}) {
	t.Helper()

	ch := make(chan struct{}, 1)
	done := make(chan struct{})

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 受け取る側がいなくても止まらないように、送れなければ捨てる
		select {
		case ch <- struct{}{}:
		default:
		}

		select {
		case <-r.Context().Done():
		case <-done:
		}
	}))

	// Cleanup は後に登録したものから動く。先に done を閉じてハンドラを終わらせないと、
	// srv.Close が、返事を待っている要求の終わりを待ち続けてしまう
	t.Cleanup(srv.Close)
	t.Cleanup(func() { close(done) })

	return srv.URL, ch
}

// apiErrorBody は、Claude の API が失敗のときに返す応答（JSON）の例。
// SDK はステータスで失敗を見分けるので、中身はどのステータスでも同じものを使う。
const apiErrorBody = `{"type":"error","error":{"type":"api_error","message":"test error"}}`

func TestGenerate(t *testing.T) {
	t.Run("成功", func(t *testing.T) {

		g := newTestGenerator(t, http.StatusOK, messageResponse(t, llmOutputJSON, "end_turn"))

		got, err := g.Generate(t.Context(), generateTestTitle, generateTestContent)
		if err != nil {
			t.Fatalf("Generate: %v", err)
		}

		// 階層のどこか1つでも読めていなければ落ちるように、全体を比べる
		if !reflect.DeepEqual(got, llmOutputWant) {
			t.Errorf("Generate の結果が違う\n got: %s\nwant: %s", indentJSON(t, got), indentJSON(t, llmOutputWant))
		}
	})

	t.Run("text のブロックが2つあれば、最後のブロックを読む", func(t *testing.T) {
		// 1つ目は書きかけの JSON。こちらを読むと、JSON として読めずに失敗する
		g := newTestGenerator(t, http.StatusOK, messageResponseOf(t, []map[string]any{
			{"type": "text", "text": `{"questions": [{"body": "バッファの`},
			{"type": "thinking", "thinking": "", "signature": "sig_test"},
			{"type": "text", "text": llmOutputJSON},
		}, "end_turn"))

		got, err := g.Generate(t.Context(), generateTestTitle, generateTestContent)
		if err != nil {
			t.Fatalf("Generate: %v", err)
		}

		if !reflect.DeepEqual(got, llmOutputWant) {
			t.Errorf("Generate の結果が違う\n got: %s\nwant: %s", indentJSON(t, got), indentJSON(t, llmOutputWant))
		}
	})

	tests := []struct {
		name     string
		status   int
		body     string
		wantKind GenerateErrorKind
	}{
		// 返事は届いたが、そのまま使えない
		{"出力が上限で切れた", http.StatusOK, messageResponse(t, `{"questions": [{"body": "バッファの`, "max_tokens"), GenerateTruncated},
		{"モデルが断った", http.StatusOK, messageResponse(t, "", "refusal"), GenerateRefused},
		{"JSON として読めない", http.StatusOK, messageResponse(t, `これは JSON ではありません`, "end_turn"), GenerateInvalidOutput},
		{"text のブロックがない", http.StatusOK, messageResponseWithoutText(t, "end_turn"), GenerateInvalidOutput},
		{"知らない終わり方", http.StatusOK, messageResponse(t, llmOutputJSON, "pause_turn"), GenerateInvalidOutput},

		// 返事がスキーマに合わなかった。もう一度送れば通ることがあるので、つながらないときと同じ種類にする。
		// 中身が JSON として読めても使わないことを確かめるため、正しい JSON を入れておく
		{"返事がスキーマに合わなかった", http.StatusOK, messageResponse(t, llmOutputJSON, "schema_enforcement_failed"), GenerateUnavailable},

		// API が失敗のステータスを返した。こちらを直さないと通らないもの
		{"400 要求の形の誤り", http.StatusBadRequest, apiErrorBody, GenerateRequestRejected},
		{"401 API キーの誤り", http.StatusUnauthorized, apiErrorBody, GenerateRequestRejected},
		{"402 支払いの問題", http.StatusPaymentRequired, apiErrorBody, GenerateRequestRejected},
		{"403 権限がない", http.StatusForbidden, apiErrorBody, GenerateRequestRejected},
		{"413 要求が大きすぎる", http.StatusRequestEntityTooLarge, apiErrorBody, GenerateRequestRejected},

		// API が失敗のステータスを返した。待ってやり直せば通るかもしれないもの
		{"429 要求が多すぎる", http.StatusTooManyRequests, apiErrorBody, GenerateUnavailable},
		{"500 API 側のエラー", http.StatusInternalServerError, apiErrorBody, GenerateUnavailable},
		{"529 API が混んでいる", 529, apiErrorBody, GenerateUnavailable}, // net/http に定数がない
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {

			g := newTestGenerator(t, tt.status, tt.body)

			_, err := g.Generate(t.Context(), generateTestTitle, generateTestContent)

			assertGenerateErrorKind(t, err, tt.wantKind)
		})
	}
}

// assertGenerateErrorKind は、err が *GenerateError で、種類が want であることを確かめる。
func assertGenerateErrorKind(t *testing.T, err error, want GenerateErrorKind) {
	t.Helper()

	if err == nil {
		t.Fatal("err = nil, want *GenerateError")
	}

	var ge *GenerateError
	if !errors.As(err, &ge) {
		t.Fatalf("err = %v, *GenerateError ではない", err)
	}
	if ge.Kind != want {
		t.Errorf("Kind = %v, want %v", ge.Kind, want)
	}
}

// TestGenerateNoResponse は、API から返事が届かなかったときの Generate を確かめる。
// 決まった応答を返すサーバーでは作れない場面なので、TestGenerate の表とは別にしてある。
func TestGenerateNoResponse(t *testing.T) {
	t.Run("つながらない", func(t *testing.T) {
		// サーバーを立ててすぐ閉じ、だれも待っていない URL を作る
		srv := httptest.NewServer(http.NotFoundHandler())
		url := srv.URL
		srv.Close()

		g := newTestGeneratorFor(url)

		_, err := g.Generate(t.Context(), generateTestTitle, generateTestContent)

		assertGenerateErrorKind(t, err, GenerateUnavailable)
	})

	t.Run("時間切れ", func(t *testing.T) {
		url, _ := newHangingServer(t)

		// 返事が来ないので、Generate が自分の期限（timeLimit）で待つのをやめる。
		// 既定の100秒を待たずに済むよう、期限を 50 ミリ秒に書き換える
		g := newTestGeneratorFor(url)
		g.timeLimit = 50 * time.Millisecond

		_, err := g.Generate(t.Context(), generateTestTitle, generateTestContent)

		assertGenerateErrorKind(t, err, GenerateUnavailable)
	})

	t.Run("取り消された", func(t *testing.T) {
		url, arrived := newHangingServer(t)

		g := newTestGeneratorFor(url)

		// 要求がサーバーに届いてから取り消す（届く前に取り消すと、API を呼ぶ前に終わってしまう）
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		go func() {
			<-arrived
			cancel()
		}()

		_, err := g.Generate(ctx, generateTestTitle, generateTestContent)

		// 取り消しは失敗の種類にしない。呼ぶ側が errors.Is で見分けられるよう、ctx のエラーがそのまま返る
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("err = %v, want context.Canceled", err)
		}

		var ge *GenerateError
		if errors.As(err, &ge) {
			t.Errorf("err = %v, *GenerateError に包まれている", err)
		}
	})

	t.Run("キーもサインインもない", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			t.Error("要求が送られた")
		}))
		defer srv.Close()
		url := srv.URL

		t.Setenv("ANTHROPIC_API_KEY", "")
		t.Setenv("ANTHROPIC_AUTH_TOKEN", "")
		t.Setenv("ANTHROPIC_PROFILE", "")
		t.Setenv("ANTHROPIC_CONFIG_DIR", t.TempDir())

		g := NewClaudeGenerator(anthropic.NewClient(
			option.WithBaseURL(url),
			option.WithMaxRetries(0),
		))

		_, err := g.Generate(t.Context(), generateTestTitle, generateTestContent)

		assertGenerateErrorKind(t, err, GenerateRequestRejected)
	})

	t.Run("返事の途中で切れた", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Content-Length", "1000")
			w.Write([]byte("{type:"))
		}))
		defer srv.Close()
		url := srv.URL

		g := newTestGeneratorFor(url)

		_, err := g.Generate(t.Context(), generateTestTitle, generateTestContent)

		assertGenerateErrorKind(t, err, GenerateUnavailable)
	})
}

func TestGenerateRequest(t *testing.T) {
	t.Run("user メッセージに、題と本文がタグに入って渡る", func(t *testing.T) {
		body := sentRequest(t)

		// 届いた要求のうち、user メッセージまでの道（messages[0].content[0].text）だけを読む。
		// 構造体にない項目（model、system など）は、json.Unmarshal が捨てる。
		// 送られる JSON では、< が Unicode のエスケープ（u003c）に置き換わっている。
		// 文字列のまま比べると合わないので、JSON として読んで、元の文字に戻す
		var req struct {
			Messages []struct {
				Content []struct {
					Text string `json:"text"`
				} `json:"content"`
			} `json:"messages"`
		}
		if err := json.Unmarshal(body, &req); err != nil {
			t.Fatalf("要求を JSON として読めない: %v\n%s", err, body)
		}
		if len(req.Messages) != 1 || len(req.Messages[0].Content) != 1 {
			t.Fatalf("メッセージとその中身は、1つずつのはず\n%s", body)
		}

		// 期待値は、generateUserMessage を使わずに、タグを手で書く。同じ関数で作ると、形を変えても落ちない。
		// 文字列全体を比べるので、タグの名前、順、改行のどれが変わっても落ちる。
		// generateTestContent は改行で終わるので、</content> の前に空行が1つ入る
		want := "<article>\n" +
			"<title>" + generateTestTitle + "</title>\n" +
			"<content>\n" +
			generateTestContent + "\n" +
			"</content>\n" +
			"</article>"

		if got := req.Messages[0].Content[0].Text; got != want {
			t.Errorf("user メッセージが違う\n got: %q\nwant: %q", got, want)
		}
	})

	t.Run("system に、プロンプトのファイルの中身が渡る", func(t *testing.T) {
		body := sentRequest(t)

		// system は、テキストのブロックの配列で送られる（system[0].text）
		var req struct {
			System []struct {
				Text string `json:"text"`
			} `json:"system"`
		}
		if err := json.Unmarshal(body, &req); err != nil {
			t.Fatalf("要求を JSON として読めない: %v\n%s", err, body)
		}

		// 埋め込んだ変数（prompt）とではなく、ファイルを読んで比べる。
		// go:embed の行を書きまちがえると、prompt が空のままビルドが通る。変数と比べると、空どうしで合ってしまう
		want, err := os.ReadFile("prompt.md")
		if err != nil {
			t.Fatalf("prompt.md を読めない: %v", err)
		}
		if len(want) == 0 {
			t.Fatal("prompt.md が空")
		}

		if len(req.System) != 1 {
			t.Fatalf("system のブロックの数 = %d, want 1\n%s", len(req.System), body)
		}
		if got := req.System[0].Text; got != string(want) {
			t.Errorf("system が prompt.md の中身と違う（got %d バイト、want %d バイト）\n got: %q", len(got), len(want), got)
		}
	})

	t.Run("スキーマで、key_points が evidence より先に渡る", func(t *testing.T) {
		body := sentRequest(t)

		// 問い1つ分の項目（output_config.format.schema.properties.questions.items.properties）までたどる。
		// 最後を json.RawMessage（JSON の文字のまま）で受けるのは、項目の順を見るため。map に読むと順が失われる
		var req struct {
			OutputConfig struct {
				Format struct {
					Schema struct {
						Properties struct {
							Questions struct {
								Items struct {
									Properties json.RawMessage `json:"properties"`
								} `json:"items"`
							} `json:"questions"`
						} `json:"properties"`
					} `json:"schema"`
				} `json:"format"`
			} `json:"output_config"`
		}
		if err := json.Unmarshal(body, &req); err != nil {
			t.Fatalf("要求を JSON として読めない: %v\n%s", err, body)
		}

		// 構造化出力は、スキーマに書いた順で項目を出力する。
		// 根拠（evidence）は要点の番号を指すので、要点（key_points）を先に書かせたい
		keys := objectKeys(t, req.OutputConfig.Format.Schema.Properties.Questions.Items.Properties)
		keyPoints := slices.Index(keys, "key_points")
		evidence := slices.Index(keys, "evidence")
		if keyPoints == -1 || evidence == -1 || keyPoints > evidence {
			t.Errorf("問いの項目の順 = %v, key_points が evidence より先にあるはず", keys)
		}
	})

	t.Run("モデルは、Claude Sonnet 5.6 で渡る", func(t *testing.T) {
		body := sentRequest(t)

		var req struct {
			Model string `json:"model"`
		}
		if err := json.Unmarshal(body, &req); err != nil {
			t.Fatalf("要求を JSON として読めない: %v\n%s", err, body)
		}

		// 期待値は、定数（defaultModel）を使わずに、文字で書く。月の上限の回数は、このモデルで測った費用が根拠なので、
		// モデルを変えたときに、ここで落ちて気づけるようにする
		if got, want := req.Model, "claude-sonnet-5-6"; got != want {
			t.Errorf("model = %q, want %q", got, want)
		}
	})

	t.Run("考える深さ（effort）が、medium で渡る", func(t *testing.T) {
		body := sentRequest(t)

		// effort は、スキーマと同じ output_config の中に入る（output_config.effort）
		var req struct {
			OutputConfig struct {
				Effort string `json:"effort"`
			} `json:"output_config"`
		}
		if err := json.Unmarshal(body, &req); err != nil {
			t.Fatalf("要求を JSON として読めない: %v\n%s", err, body)
		}

		// 期待値は、定数（defaultEffort）を使わずに、文字で書く。
		// effort を送らないと、モデルの既定の深さで動く。既定はモデルごとに違うので、送り忘れに気づけるようにする。
		// 出力の上限と時間切れは、medium で測った数字が根拠。深さを変えたときも、ここで落ちて気づける
		if got, want := req.OutputConfig.Effort, "medium"; got != want {
			t.Errorf("output_config.effort = %q, want %q", got, want)
		}
	})
}

// 15（Issue #66 の PR 5）問いを作るのを待つのは、100秒まで。
// 公開するときに使う Vercel は120秒までしか待たない。記事の取得の10秒と合わせて、それに収まる長さにしてある。
func TestDefaultTimeLimit(t *testing.T) {
	g := newTestGenerator(t, http.StatusOK, "")

	if want := 100 * time.Second; g.timeLimit != want {
		t.Errorf("timeLimit = %v, want %v", g.timeLimit, want)
	}
}

// sentRequest は、Generate を1回呼び、偽の API サーバーに届いた要求の本文（JSON）を返す。
// サーバーは成功の応答を返す。Generate が失敗したときと、要求が届かなかったときは、テストを止める。
func sentRequest(t *testing.T) []byte {
	t.Helper()

	// ハンドラは別の goroutine で動くので、本文はチャネルで受け取る
	bodies := make(chan []byte, 1)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 返事を書き始めると要求の本文を読めなくなることがあるので、先に読む
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("要求の本文を読めない: %v", err)
		}
		bodies <- body

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(messageResponse(t, llmOutputJSON, "end_turn")))
	}))
	t.Cleanup(srv.Close)

	g := newTestGeneratorFor(srv.URL)
	if _, err := g.Generate(t.Context(), generateTestTitle, generateTestContent); err != nil {
		t.Fatalf("Generate: %v", err)
	}

	select {
	case body := <-bodies:
		return body
	default:
		t.Fatal("要求がサーバーに届いていない")
		return nil
	}
}

// objectKeys は、JSON のオブジェクト raw のキーを、書かれている順に返す。
// map に読むと順が失われるので、json.Decoder で先頭から1つずつ読む。
func objectKeys(t *testing.T, raw json.RawMessage) []string {
	t.Helper()

	dec := json.NewDecoder(bytes.NewReader(raw))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		t.Fatalf("JSON のオブジェクトではない（err = %v）: %s", err, raw)
	}

	var keys []string
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			t.Fatalf("キーを読めない: %v", err)
		}
		key, ok := tok.(string)
		if !ok {
			t.Fatalf("キーが文字列ではない: %v", tok)
		}
		keys = append(keys, key)

		// キーの値は使わないので、読み飛ばす
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			t.Fatalf("%s の値を読めない: %v", key, err)
		}
	}
	return keys
}

// indentJSON は、テストが落ちたときに見比べやすいよう、v を字下げした JSON の文字列にする。
func indentJSON(t *testing.T, v any) string {
	t.Helper()

	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return string(b)
}
