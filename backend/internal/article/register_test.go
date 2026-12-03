package article_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/peta-skr/seidoku/backend/internal/article"
	"github.com/peta-skr/seidoku/backend/internal/db"
	"github.com/peta-skr/seidoku/backend/internal/testdb"
)

//   1. 成功したとき
//      - 返ってきた Article の Title が渡した値で、QuestionsGeneratedAt が nil、QuestionsFailureReason が空文字
//      - articles に行があり、content_hash が content の SHA-256 の16進数と一致する
//      - article_urls に入力 URL の行があり、article_id が返ってきた ID と同じ
//   2. 2本目が失敗したとき
//      - 同じ入力 URL で、FinalURL だけ変えて2回呼ぶ。2回目はエラーが返り、2回目の FinalURL の行が articles に残っていない
//   3. 1本目が失敗したとき
//      - 同じ FinalURL で2回呼ぶと、2回目はエラーが返る

// 記事 A と B は成功するデータ。URL は urlnorm で整えたあとの形にしてある。
//
// A は入力 URL と final_url をわざと変えてある。同じ値だと、実装が2つを
// 取り違えていてもテストが通ってしまうため。
var articleA = article.RegisterParam{
	URL:      "https://example.com/go-context",
	FinalURL: "https://example.com/articles/go-context",
	Title:    "Go の context を理解する",
	Content:  "Go の context は、キャンセルと期限を関数の間で伝える仕組みです。",
}

// B は転送がなかった記事。入力 URL と final_url が同じ。
var articleB = article.RegisterParam{
	URL:      "https://example.com/articles/short-note",
	FinalURL: "https://example.com/articles/short-note",
	Title:    "短いメモ",
	Content:  "短いメモです。",
}

// content の SHA-256。sha256sum で別に計算した値。
const (
	hashA = "abf1ccb1c8e53927ddf3b37ef0c05608476d68135b9783a99a22c84c9290f8d3"
	hashB = "282804a85de1c2eb98c0a8883107c1b2da096b4cda745c3eb28f4cdc5ac1b8c6"
)

// 2本目（article_urls）が失敗するデータ。入力 URL だけ A と同じ。
var sameURLAsA = article.RegisterParam{
	URL:      "https://example.com/go-context",
	FinalURL: "https://example.com/articles/another",
	Title:    "別の記事",
	Content:  "別の本文です。",
}

// 1本目（articles）が失敗するデータ。final_url だけ A と同じ。
var sameFinalURLAsA = article.RegisterParam{
	URL:      "https://example.com/another-entrance",
	FinalURL: "https://example.com/articles/go-context",
	Title:    "別のタイトル",
	Content:  "別の本文です。",
}

func TestRegister(t *testing.T) {
	t.Run("2本とも成功", func(t *testing.T) {
		ctx := context.Background()
		pool := testdb.New(t)

		q := db.New(pool)

		// 登録
		gotA, err := article.Register(ctx, pool, articleA)
		if err != nil {
			t.Fatalf("Register(A): %v", err)
		}

		gotB, err := article.Register(ctx, pool, articleB)
		if err != nil {
			t.Fatalf("Register(B): %v", err)
		}

		// ID確認
		registeredA, err := q.GetRegisteredArticle(ctx, articleA.URL)
		if err != nil {
			t.Fatalf("GetRegisteredArticle(%q): %v", articleA.URL, err)
		}
		if gotA.ID != registeredA.ID.String() {
			t.Errorf("A: ID = %q, want %q", gotA.ID, registeredA.ID.String())
		}

		registeredB, err := q.GetRegisteredArticle(ctx, articleB.URL)
		if err != nil {
			t.Fatalf("GetRegisteredArticle(%q): %v", articleB.URL, err)
		}
		if gotB.ID != registeredB.ID.String() {
			t.Errorf("B: ID = %q, want %q", gotB.ID, registeredB.ID.String())
		}

		// content_hash確認
		contentHashA := selectContentHash(t, ctx, pool, gotA.ID)
		if contentHashA != hashA {
			t.Errorf("A: content_hash = %q, want %q", contentHashA, hashA)
		}

		contentHashB := selectContentHash(t, ctx, pool, gotB.ID)
		if contentHashB != hashB {
			t.Errorf("B: content_hash = %q, want %q", contentHashB, hashB)
		}

		// 他フィールド確認
		if gotA.Title != articleA.Title {
			t.Errorf("A: Title = %q, want %q", gotA.Title, articleA.Title)
		}
		if gotA.QuestionsGeneratedAt != nil {
			t.Errorf("A: QuestionsGeneratedAt = %v, want nil", gotA.QuestionsGeneratedAt)
		}
		if gotA.QuestionsFailureReason != "" {
			t.Errorf("A: QuestionsFailureReason = %q, want %q", gotA.QuestionsFailureReason, "")
		}

		if gotB.Title != articleB.Title {
			t.Errorf("B: Title = %q, want %q", gotB.Title, articleB.Title)
		}
		if gotB.QuestionsGeneratedAt != nil {
			t.Errorf("B: QuestionsGeneratedAt = %v, want nil", gotB.QuestionsGeneratedAt)
		}
		if gotB.QuestionsFailureReason != "" {
			t.Errorf("B: QuestionsFailureReason = %q, want %q", gotB.QuestionsFailureReason, "")
		}

	})

	t.Run("2本目が失敗", func(t *testing.T) {
		ctx := context.Background()
		pool := testdb.New(t)

		// 登録
		_, err := article.Register(ctx, pool, articleA)
		if err != nil {
			t.Fatalf("Register(A): %v", err)
		}

		_, err = article.Register(ctx, pool, sameURLAsA)
		if err == nil {
			t.Fatalf("Register(sameURLAsA) error = nil, want error")
		}

		// 1本目で入った articles の行が、ロールバックで消えているか
		count := countArticlesByFinalURL(t, ctx, pool, sameURLAsA.FinalURL)
		if count != 0 {
			t.Errorf("articles with final_url %q = %d rows, want 0", sameURLAsA.FinalURL, count)
		}

	})

	t.Run("1本目が失敗", func(t *testing.T) {
		ctx := context.Background()
		pool := testdb.New(t)

		q := db.New(pool)

		// 登録
		_, err := article.Register(ctx, pool, articleA)
		if err != nil {
			t.Fatalf("Register(A): %v", err)
		}

		_, err = article.Register(ctx, pool, sameFinalURLAsA)
		if err == nil {
			t.Fatalf("Register(sameFinalURLAsA) error = nil, want error")
		}

		// 入力 URL の行が article_urls に入っていないか
		_, err = q.GetRegisteredArticle(ctx, sameFinalURLAsA.URL)
		if !errors.Is(err, pgx.ErrNoRows) {
			t.Errorf("GetRegisteredArticle(%q) error = %v, want pgx.ErrNoRows", sameFinalURLAsA.URL, err)
		}

	})
}

// selectContentHash は、id の記事の content_hash を DB から直接引く。
// アプリ本体は content_hash を ID で引かないので、sqlc のクエリにはしていない。
func selectContentHash(t *testing.T, ctx context.Context, pool *pgxpool.Pool, id string) string {
	t.Helper()

	var gotHash string
	err := pool.QueryRow(ctx,
		"SELECT content_hash FROM articles WHERE id = $1",
		id,
	).Scan(&gotHash)
	if err != nil {
		t.Fatalf("select content_hash of %s: %v", id, err)
	}

	return gotHash
}

// countArticlesByFinalURL は、final_url が一致する articles の行の数を DB から直接数える。
func countArticlesByFinalURL(t *testing.T, ctx context.Context, pool *pgxpool.Pool, finalURL string) int64 {
	t.Helper()

	var count int64
	err := pool.QueryRow(ctx,
		"SELECT count(*) FROM articles WHERE final_url = $1",
		finalURL,
	).Scan(&count)
	if err != nil {
		t.Fatalf("count articles with final_url %s: %v", finalURL, err)
	}

	return count
}
