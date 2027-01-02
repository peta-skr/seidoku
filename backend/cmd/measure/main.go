// Command measure は、本物の API で問いを生成して、引用が本文と合う割合と、かかる時間を測る。
//
// 本番と同じ道（article.Fetcher で本文を取り、question.ClaudeGenerator で問いを作る）を通す。
// 測るだけで、DB には何も書かない。
//
// 使い方（backend/ で流す）：
//
//	go run ./cmd/measure            # 記事を取得して、何回 API を呼ぶかを出すだけ。API は呼ばない
//	go run ./cmd/measure -call-api  # 本物の API を呼ぶ。クレジットを使う
//
// 結果は、-out のフォルダに、1回の生成につき1つの JSON と、全体の表（summary.md）で書き出す。
// API の認証は SDK に任せる。環境変数 ANTHROPIC_API_KEY があればそれを、なければ ant auth login のサインインを使う。
package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
	"github.com/peta-skr/seidoku/backend/internal/article"
	"github.com/peta-skr/seidoku/backend/internal/question"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "measure:", err)
		os.Exit(1)
	}
}

// material は、測る記事1本。experiments/question-trial/materials.json の1件から、使う項目だけを読む。
type material struct {
	ID   string `json:"id"`
	Slug string `json:"slug"`
	URL  string `json:"url"`
}

// fetched は、取得できた記事1本。本文は、本番で保存するのと同じ形（Markdown 風の文字列）。
type fetched struct {
	material
	article.FetchResult
}

func run() error {
	materialsPath := flag.String("materials", "../experiments/question-trial/materials.json", "測る記事の一覧（JSON）")
	ids := flag.String("ids", "01,02,03,04,05", "測る記事の id。カンマで区切る")
	runs := flag.Int("runs", 2, "記事1本を何回ずつ流すか")
	outDir := flag.String("out", "", "結果を書き出すフォルダ。省くと ../experiments/question-measure/results/<日時>")
	cacheDir := flag.String("cache", "../experiments/question-measure/.cache", "取得した本文を置くフォルダ。git には入れない")
	callAPI := flag.Bool("call-api", false, "本物の API を呼ぶ。付けないと、記事を取得して計画を出すだけ")
	flag.Parse()

	if *runs < 1 {
		return errors.New("-runs は 1 以上にする")
	}

	// Ctrl+C で止めたら、流している途中の生成を取り消して終わる
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	materials, err := loadMaterials(*materialsPath, strings.Split(*ids, ","))
	if err != nil {
		return err
	}

	// 本文は記事ごとに1回だけ取得し、同じ本文を何回かの生成に使う。
	// 取り直すと、そのあいだに記事が書き換わったときに、同じ記事の結果どうしを比べられなくなる
	fetcher := article.NewFetcher()
	var articles []fetched
	for _, m := range materials {
		res, err := fetcher.Fetch(ctx, m.URL, nil)
		if err != nil {
			return fmt.Errorf("%s の取得に失敗: %w", m.ID, err)
		}
		articles = append(articles, fetched{material: m, FetchResult: res})
		fmt.Printf("取得 %s  %6d字  %s\n", m.ID, utf8.RuneCountInString(res.Content), res.Title)

		if err := writeFile(filepath.Join(*cacheDir, m.ID+"-"+m.Slug+".md"), []byte(res.Content)); err != nil {
			return err
		}
	}

	calls := len(articles) * *runs
	if !*callAPI {
		fmt.Printf("\nAPI は呼んでいない。-call-api を付けると、%d本 × %d回 = %d回 呼ぶ。\n", len(articles), *runs, calls)
		return nil
	}

	if *outDir == "" {
		*outDir = filepath.Join("../experiments/question-measure/results", time.Now().Format("2006-01-02-1504"))
	}

	// 要求と返事をのぞくミドルウェアを、SDK のクライアントに付ける。Generate は問いの候補しか返さないので、
	// 使ったトークンの数や stop_reason は、ここで読む。
	// SDK の自動のやり直しは止める。やり直しが入ると、1回の生成にかかる時間と、呼んだ回数が見えなくなる
	var ex exchange
	client := anthropic.NewClient(
		option.WithMaxRetries(0),
		option.WithMiddleware(ex.middleware),
	)
	generator := question.NewClaudeGenerator(client)

	fmt.Printf("\n本物の API を %d回 呼ぶ。結果は %s\n\n", calls, *outDir)

	var records []record
	for _, a := range articles {
		for n := 1; n <= *runs; n++ {
			if ctx.Err() != nil {
				return writeSummary(*outDir, records, ctx.Err())
			}

			rec := measure(ctx, generator, &ex, a, n)
			records = append(records, rec)
			fmt.Println(rec.line())

			name := fmt.Sprintf("%s-%s-run%d.json", a.ID, a.Slug, n)
			if err := writeJSON(filepath.Join(*outDir, name), rec); err != nil {
				return err
			}
		}
	}

	return writeSummary(*outDir, records, nil)
}

// measure は、記事1本について生成を1回流し、結果と、測ったものをまとめて返す。
// 生成が失敗しても止めずに、失敗の種類を記録して返す。失敗のしかたも、測りたいものの1つ。
func measure(ctx context.Context, generator question.Generator, ex *exchange, a fetched, n int) record {
	sum := sha256.Sum256([]byte(a.Content))
	rec := record{
		ID:            a.ID,
		Slug:          a.Slug,
		Run:           n,
		URL:           a.URL,
		FinalURL:      a.FinalURL,
		Title:         a.Title,
		ContentChars:  utf8.RuneCountInString(a.Content),
		ContentSHA256: hex.EncodeToString(sum[:]),
		StartedAt:     time.Now(),
	}

	ex.reset()
	start := time.Now()
	result, err := generator.Generate(ctx, a.Title, a.Content)
	rec.ElapsedSec = time.Since(start).Seconds()
	rec.Sent, rec.Got = ex.sent, ex.got

	if err != nil {
		rec.Error = newRunError(err)
		return rec
	}

	rec.Result = &result
	rec.Questions = checkQuestions(result, a.Title, a.Content)
	rec.Totals = totalsOf(rec.Questions)
	return rec
}

// loadMaterials は、path の一覧から、ids にある記事だけを、ids の順で返す。
func loadMaterials(path string, ids []string) ([]material, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var all []material
	if err := json.Unmarshal(data, &all); err != nil {
		return nil, fmt.Errorf("%s を読めない: %w", path, err)
	}

	var picked []material
	for _, id := range ids {
		id = strings.TrimSpace(id)
		i := slices.IndexFunc(all, func(m material) bool { return m.ID == id })
		if i == -1 {
			return nil, fmt.Errorf("%s に id %q の記事がない", path, id)
		}
		picked = append(picked, all[i])
	}
	return picked, nil
}

// writeJSON は、v を字下げした JSON にして path に書く。
func writeJSON(path string, v any) error {
	var buf strings.Builder
	enc := json.NewEncoder(&buf)
	// 既定では < や > が Unicode のエスケープになる。人が読むファイルなので、そのままの文字で書く
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return err
	}
	return writeFile(path, []byte(buf.String()))
}

// writeFile は、フォルダがなければ作ってから、data を path に書く。
func writeFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}
