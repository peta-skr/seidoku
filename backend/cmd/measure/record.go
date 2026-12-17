package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/peta-skr/seidoku/backend/internal/question"
)

// record は、生成1回の結果。1つの JSON のファイルになる。
// 本文そのものは入れない。字数とハッシュだけを残す。
type record struct {
	ID            string    `json:"id"`
	Slug          string    `json:"slug"`
	Run           int       `json:"run"`
	URL           string    `json:"url"`
	FinalURL      string    `json:"final_url"`
	Title         string    `json:"title"`
	ContentChars  int       `json:"content_chars"`
	ContentSHA256 string    `json:"content_sha256"`
	StartedAt     time.Time `json:"started_at"`
	// ElapsedSec は、Generate を呼んでから戻るまでの秒数
	ElapsedSec float64     `json:"elapsed_sec"`
	Sent       sentRequest `json:"sent"`
	Got        gotResponse `json:"got"`
	// Error は、生成が失敗したときの種類と文。成功なら nil
	Error *runError `json:"error"`
	// Result は、LLM が返した問いの候補そのまま。失敗なら nil
	Result *question.LLMResult `json:"result"`
	// Questions と Totals は、Result を題と本文に照らした結果。失敗なら nil
	Questions []questionCheck `json:"questions"`
	Totals    *totals         `json:"totals"`
}

// runError は、生成の失敗。
type runError struct {
	// Kind は question.GenerateErrorKind の名前。取り消しなど、種類のない失敗では空文字
	Kind    string `json:"kind"`
	Message string `json:"message"`
}

func newRunError(err error) *runError {
	re := &runError{Message: err.Error()}
	var ge *question.GenerateError
	if errors.As(err, &ge) {
		re.Kind = ge.Kind.String()
	}
	return re
}

// questionCheck は、問い1つを本文と照らした結果。
//
// ここでするのは、数えるための照合だけ。合わない問いを捨てる、並べ直すといった本番の処理（Issue #25）は、ここにはない。
type questionCheck struct {
	KeyPoints int `json:"key_points"`
	// UnsupportedKeyPoints は、どの引用にも指されていない要点の数
	UnsupportedKeyPoints int `json:"unsupported_key_points"`
	// FirstQuotePos は、本文と合った引用のうち、いちばん前にあるものの位置（バイト）。1つも合わなければ -1
	FirstQuotePos int          `json:"first_quote_pos"`
	Quotes        []quoteCheck `json:"quotes"`
}

// quoteCheck は、根拠の引用1つを本文と照らした結果。
type quoteCheck struct {
	// Exact は、引用が本文に一字一句そのままある
	Exact bool `json:"exact"`
	// Loose は、空白と改行の違いを無視すれば、引用が本文にある
	Loose bool `json:"loose"`
	// InTitle は、引用が題の中にある。題は本文に入っていないので、題からの引用は本文と合わない
	InTitle bool `json:"in_title"`
	// HeadingFound は、見出しが本文の見出しの行にある。見出しが空のときも true
	HeadingFound bool `json:"heading_found"`
	// HeadingIsTitle は、見出しとして題が書かれている
	HeadingIsTitle bool `json:"heading_is_title"`
	// SupportsInRange は、指している要点の番号が、どれも 1 から要点の数までに入っている
	SupportsInRange bool `json:"supports_in_range"`
}

// totals は、生成1回の中の合計。表（summary.md）の1行になる。
type totals struct {
	Questions int `json:"questions"`
	// KeyPointsOutOfRange は、要点の数が 2〜3個ではない問いの数
	KeyPointsOutOfRange  int `json:"key_points_out_of_range"`
	UnsupportedKeyPoints int `json:"unsupported_key_points"`
	Quotes               int `json:"quotes"`
	QuotesExact          int `json:"quotes_exact"`
	QuotesLoose          int `json:"quotes_loose"`
	QuotesInTitle        int `json:"quotes_in_title"`
	HeadingsNotFound     int `json:"headings_not_found"`
	HeadingsAreTitle     int `json:"headings_are_title"`
	SupportsOutOfRange   int `json:"supports_out_of_range"`
	// InBodyOrder は、問いが本文に出てくる順に並んでいる（問いごとの、いちばん前の引用の位置で見る）
	InBodyOrder bool `json:"in_body_order"`
}

// checkQuestions は、LLM が返した問いを1つずつ、題と本文に照らす。
func checkQuestions(result question.LLMResult, title, content string) []questionCheck {
	headings := headingsOf(content)
	looseContent := removeSpaces(content)

	checks := make([]questionCheck, 0, len(result.Questions))
	for _, q := range result.Questions {
		qc := questionCheck{KeyPoints: len(q.KeyPoints), FirstQuotePos: -1}
		supported := make([]bool, len(q.KeyPoints))

		for _, ev := range q.Evidence {
			pos := strings.Index(content, ev.Quote)
			c := quoteCheck{
				Exact:           pos != -1,
				Loose:           strings.Contains(looseContent, removeSpaces(ev.Quote)),
				InTitle:         strings.Contains(title, ev.Quote),
				HeadingFound:    ev.Heading == "" || headings[strings.TrimSpace(ev.Heading)],
				HeadingIsTitle:  ev.Heading != "" && strings.TrimSpace(ev.Heading) == strings.TrimSpace(title),
				SupportsInRange: true,
			}
			if pos != -1 && (qc.FirstQuotePos == -1 || pos < qc.FirstQuotePos) {
				qc.FirstQuotePos = pos
			}

			// 要点の番号は 1 始まり
			for _, n := range ev.Supports {
				if n < 1 || n > len(q.KeyPoints) {
					c.SupportsInRange = false
					continue
				}
				supported[n-1] = true
			}
			qc.Quotes = append(qc.Quotes, c)
		}

		for _, ok := range supported {
			if !ok {
				qc.UnsupportedKeyPoints++
			}
		}
		checks = append(checks, qc)
	}
	return checks
}

// totalsOf は、問いごとの結果を、生成1回の合計にまとめる。
func totalsOf(checks []questionCheck) *totals {
	t := &totals{Questions: len(checks), InBodyOrder: true}
	last := -1
	for _, qc := range checks {
		if qc.KeyPoints < 2 || qc.KeyPoints > 3 {
			t.KeyPointsOutOfRange++
		}
		t.UnsupportedKeyPoints += qc.UnsupportedKeyPoints

		// 引用が1つも合わなかった問いは、位置が分からないので、順の判定から外す
		if qc.FirstQuotePos != -1 {
			if qc.FirstQuotePos < last {
				t.InBodyOrder = false
			}
			last = qc.FirstQuotePos
		}

		for _, c := range qc.Quotes {
			t.Quotes++
			if c.Exact {
				t.QuotesExact++
			}
			if c.Loose {
				t.QuotesLoose++
			}
			if c.InTitle {
				t.QuotesInTitle++
			}
			if !c.HeadingFound {
				t.HeadingsNotFound++
			}
			if c.HeadingIsTitle {
				t.HeadingsAreTitle++
			}
			if !c.SupportsInRange {
				t.SupportsOutOfRange++
			}
		}
	}
	return t
}

// headingsOf は、本文（Markdown 風の文字列）の見出しの行から、見出しの文を集める。
// 見出しの行は、# が1つ以上と空白で始まる行。
func headingsOf(content string) map[string]bool {
	headings := make(map[string]bool)
	for line := range strings.SplitSeq(content, "\n") {
		text := strings.TrimLeft(line, "#")
		if text == line || !strings.HasPrefix(text, " ") {
			continue
		}
		headings[strings.TrimSpace(text)] = true
	}
	return headings
}

// removeSpaces は、s から空白と改行をすべて取り除く。
func removeSpaces(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, s)
}

// line は、流している途中で画面に出す1行。
func (r record) line() string {
	head := fmt.Sprintf("%s 回%d  %6.1f秒", r.ID, r.Run, r.ElapsedSec)
	if r.Error != nil {
		return fmt.Sprintf("%s  失敗 %s: %s", head, r.Error.Kind, r.Error.Message)
	}
	return fmt.Sprintf("%s  出力 %5d トークン（考える分 %5d）  問い %d  引用 %d/%d",
		head, r.Got.OutputTokens, r.Got.ThinkingTokens, r.Totals.Questions, r.Totals.QuotesExact, r.Totals.Quotes)
}

// writeSummary は、全部の結果を1つの表にして、dir の summary.md に書く。
// stopped は、途中で止めたときの理由。最後まで流したときは nil。
func writeSummary(dir string, records []record, stopped error) error {
	if len(records) == 0 {
		return stopped
	}

	var b strings.Builder
	first := records[0]
	effort := first.Sent.Effort
	if effort == "" {
		effort = "指定なし（モデルの既定）"
	}

	b.WriteString("# 測った結果\n\n")
	b.WriteString("このファイルは `backend/cmd/measure` が書き出したものです。\n\n")
	fmt.Fprintf(&b, "- 測った日時：%s\n", first.StartedAt.Format("2006-01-02 15:04 MST"))
	fmt.Fprintf(&b, "- モデル：`%s`\n", first.Sent.Model)
	fmt.Fprintf(&b, "- 出力の上限：%d トークン\n", first.Sent.MaxTokens)
	fmt.Fprintf(&b, "- 考える深さ（effort）：%s\n", effort)
	if stopped != nil {
		fmt.Fprintf(&b, "- 途中で止めた：%v\n", stopped)
	}

	b.WriteString("\n## 時間と量\n\n")
	b.WriteString("| 記事 | 回 | 本文の字数 | 秒 | 入力 | 出力 | うち考える分 | 終わり方 |\n")
	b.WriteString("|---|---|---|---|---|---|---|---|\n")
	for _, r := range records {
		end := r.Got.StopReason
		if r.Error != nil {
			end = "失敗：" + r.Error.Kind
		}
		fmt.Fprintf(&b, "| %s | %d | %d | %.1f | %d | %d | %d | %s |\n",
			r.ID, r.Run, r.ContentChars, r.ElapsedSec, r.Got.InputTokens, r.Got.OutputTokens, r.Got.ThinkingTokens, end)
	}

	b.WriteString("\n## 問いと引用\n\n")
	b.WriteString("引用の「一致」は、本文に一字一句そのままある数。「空白を無視」は、空白と改行の違いを無視すればある数。\n\n")
	b.WriteString("| 記事 | 回 | 問い | 要点が2〜3個でない問い | 引用 | 一致 | 空白を無視 | 題からの引用 | 本文にない見出し | 題を書いた見出し | 範囲の外の番号 | 指されていない要点 | 本文の順 |\n")
	b.WriteString("|---|---|---|---|---|---|---|---|---|---|---|---|---|\n")
	var sum totals
	for _, r := range records {
		if r.Error != nil {
			fmt.Fprintf(&b, "| %s | %d | 失敗 | | | | | | | | | | |\n", r.ID, r.Run)
			continue
		}
		t := r.Totals
		order := "はい"
		if !t.InBodyOrder {
			order = "いいえ"
		}
		fmt.Fprintf(&b, "| %s | %d | %d | %d | %d | %d | %d | %d | %d | %d | %d | %d | %s |\n",
			r.ID, r.Run, t.Questions, t.KeyPointsOutOfRange, t.Quotes, t.QuotesExact, t.QuotesLoose,
			t.QuotesInTitle, t.HeadingsNotFound, t.HeadingsAreTitle, t.SupportsOutOfRange, t.UnsupportedKeyPoints, order)

		sum.Questions += t.Questions
		sum.Quotes += t.Quotes
		sum.QuotesExact += t.QuotesExact
		sum.QuotesLoose += t.QuotesLoose
	}
	fmt.Fprintf(&b, "\n合計：問い %d、引用 %d件のうち、一致 %d件、空白を無視すれば %d件。\n",
		sum.Questions, sum.Quotes, sum.QuotesExact, sum.QuotesLoose)

	if err := writeFile(filepath.Join(dir, "summary.md"), []byte(b.String())); err != nil {
		return err
	}
	fmt.Printf("\n表を %s に書いた。\n", filepath.Join(dir, "summary.md"))
	return stopped
}
