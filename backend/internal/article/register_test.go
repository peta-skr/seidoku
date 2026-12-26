package article

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/peta-skr/seidoku/backend/internal/db"
	"github.com/peta-skr/seidoku/backend/internal/testdb"
)

//   1. 新しい記事のとき
//      - 返ってきた Article の Title が渡した値で、QuestionsGeneratedAt が nil、QuestionsFailureReason が空文字
//      - articles に行があり、content_hash が content の SHA-256 の16進数と一致する
//      - source_url に、渡した SourceURL がそのまま入っている
//      - article_urls に入力 URL の行があり、article_id が返ってきた ID と同じ
//   2. 入力 URL が登録済みのとき
//      - 同じ入力 URL で、FinalURL だけ変えて2回呼ぶ。2回目は成功し、1回目の記事が返る
//      - 2回目の FinalURL の行が articles に残っていない
//   3. final_url が登録済みのとき
//      - 同じ FinalURL で、入力 URL だけ変えて2回呼ぶ。2回目は成功し、1回目の記事が返る
//      - article_urls に2回目の入力 URL の行が足され、article_id が1回目の記事の ID と同じ
//      - 記事の source_url は、1回目の値のまま

// 記事 A と B は成功するデータ。URL は urlnorm で整えたあとの形にしてある。
//
// A は入力 URL と final_url をわざと変えてある。同じ値だと、実装が2つを
// 取り違えていてもテストが通ってしまうため。
// SourceURL は、整える前の形（www. あり、末尾の / あり）にしてある。理由は同じ。
var articleA = registerParam{
	URL:       "https://example.com/go-context",
	FinalURL:  "https://example.com/articles/go-context",
	SourceURL: "https://www.example.com/articles/go-context/",
	Title:     "Go の context を理解する",
	Content:   "Go の context は、キャンセルと期限を関数の間で伝える仕組みです。",
}

// B は転送がなかった記事。入力 URL と final_url が同じ。
var articleB = registerParam{
	URL:       "https://example.com/articles/short-note",
	FinalURL:  "https://example.com/articles/short-note",
	SourceURL: "https://example.com/articles/short-note",
	Title:     "短いメモ",
	Content:   "短いメモです。",
}

// content の SHA-256。sha256sum で別に計算した値。
const (
	hashA = "abf1ccb1c8e53927ddf3b37ef0c05608476d68135b9783a99a22c84c9290f8d3"
	hashB = "282804a85de1c2eb98c0a8883107c1b2da096b4cda745c3eb28f4cdc5ac1b8c6"
)

// 入力 URL だけ A と同じデータ。入力 URL はもう A を指しているので、register は A の記事を返す。
var sameURLAsA = registerParam{
	URL:       "https://example.com/go-context",
	FinalURL:  "https://example.com/articles/another",
	SourceURL: "https://example.com/articles/another",
	Title:     "別の記事",
	Content:   "別の本文です。",
}

// final_url だけ A と同じデータ。記事はもうあるので、register は入力 URL を A の記事に足して、A の記事を返す。
// SourceURL は A と違う形（www. なし、末尾の / なし）にしてある。A の SourceURL が書き換わらないことを見るため。
var sameFinalURLAsA = registerParam{
	URL:       "https://example.com/another-entrance",
	FinalURL:  "https://example.com/articles/go-context",
	SourceURL: "https://example.com/articles/go-context",
	Title:     "別のタイトル",
	Content:   "別の本文です。",
}

func TestRegister(t *testing.T) {
	t.Run("2本とも成功", func(t *testing.T) {
		ctx := context.Background()
		pool := testdb.New(t)

		q := db.New(pool)

		// 登録
		gotA, err := register(ctx, pool, articleA)
		if err != nil {
			t.Fatalf("register(A): %v", err)
		}

		gotB, err := register(ctx, pool, articleB)
		if err != nil {
			t.Fatalf("register(B): %v", err)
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

		// source_url確認。整える前の形のまま入っているか
		sourceURLA := selectSourceURL(t, ctx, pool, gotA.ID)
		if sourceURLA != articleA.SourceURL {
			t.Errorf("A: source_url = %q, want %q", sourceURLA, articleA.SourceURL)
		}

		sourceURLB := selectSourceURL(t, ctx, pool, gotB.ID)
		if sourceURLB != articleB.SourceURL {
			t.Errorf("B: source_url = %q, want %q", sourceURLB, articleB.SourceURL)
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

	t.Run("入力 URL が登録済みなら、その記事を返す", func(t *testing.T) {
		ctx := context.Background()
		pool := testdb.New(t)

		// 登録
		gotA, err := register(ctx, pool, articleA)
		if err != nil {
			t.Fatalf("register(A): %v", err)
		}

		gotA2, err := register(ctx, pool, sameURLAsA)
		if err != nil {
			t.Fatalf("register(sameURLAsA): %v", err)
		}

		if gotA.ID != gotA2.ID {
			t.Errorf("register(sameURLAsA): ID = %q, want %q (A の ID)", gotA2.ID, gotA.ID)
		}

		// 2回目の final_url の記事が、取り消されて articles に残っていないか。
		// 残ると、どの URL からも指されない記事になる
		count := countArticlesByFinalURL(t, ctx, pool, sameURLAsA.FinalURL)
		if count != 0 {
			t.Errorf("articles with final_url %q = %d rows, want 0", sameURLAsA.FinalURL, count)
		}

	})

	t.Run("final_url が登録済みなら、その記事に入力 URL を足す", func(t *testing.T) {
		ctx := context.Background()
		pool := testdb.New(t)

		q := db.New(pool)

		// 登録
		gotA, err := register(ctx, pool, articleA)
		if err != nil {
			t.Fatalf("register(A): %v", err)
		}

		gotA2, err := register(ctx, pool, sameFinalURLAsA)
		if err != nil {
			t.Fatalf("register(sameFinalURLAsA): %v", err)
		}
		if gotA.ID != gotA2.ID {
			t.Errorf("register(sameFinalURLAsA): ID = %q, want %q (A の ID)", gotA2.ID, gotA.ID)
		}

		// 2回目の入力 URL が article_urls に足されて、A の記事を指しているか
		a, err := q.GetRegisteredArticle(ctx, sameFinalURLAsA.URL)
		if err != nil {
			t.Fatalf("GetRegisteredArticle(%q): %v", sameFinalURLAsA.URL, err)
		}
		if gotA.ID != a.ID.String() {
			t.Errorf("GetRegisteredArticle(%q): ID = %q, want %q (A の ID)", sameFinalURLAsA.URL, a.ID.String(), gotA.ID)
		}

		// A の source_url が、2回目の値に書き換わっていないか
		sourceURL := selectSourceURL(t, ctx, pool, gotA.ID)
		if sourceURL != articleA.SourceURL {
			t.Errorf("source_url = %q, want %q (A の SourceURL)", sourceURL, articleA.SourceURL)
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

// selectSourceURL は、id の記事の source_url を DB から直接引く。
func selectSourceURL(t *testing.T, ctx context.Context, pool *pgxpool.Pool, id string) string {
	t.Helper()

	var got string
	err := pool.QueryRow(ctx,
		"SELECT source_url FROM articles WHERE id = $1",
		id,
	).Scan(&got)
	if err != nil {
		t.Fatalf("select source_url of %s: %v", id, err)
	}

	return got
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
