package question

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/peta-skr/seidoku/backend/internal/testdb"
)

// テストケースの一覧は Issue #26 にある。サブテストの名前の先頭の番号は、その一覧の番号。
// 11 と 12（同時に呼ぶ）は、TestSaveQuestionsConcurrently と TestSaveQuestionsAndReasonConcurrently。
// 15 と 16 は一覧になく、書いていて足した。

// saveTestQuestions は、保存する問いのテストデータ。検証を通った形にしてある
// （要点は2〜3個、どの要点にも支える引用がある、Supports は要点の数まで）。
//
// 3つの問いに、一覧の 1〜3 で見るものを入れてある。
//   - 問い2の1つ目の引用は、要点を2つ支えている（Supports が [1, 2]）
//   - 問い3の1つ目の引用は、見出しが空
var saveTestQuestions = []VerifiedQuestion{
	{
		Body: "goroutine を止める合図を、context で伝えるのはなぜか。",
		KeyPoints: []string{
			"止める合図を、関数の呼び出しをまたいで伝えられる",
			"合図を受けた側が、自分で処理を終える",
		},
		Evidence: []Evidence{
			{
				Quote:    "context は、止める合図を関数の呼び出しをまたいで伝えます。",
				Heading:  "止める合図",
				Supports: []int{1},
			},
			{
				Quote:    "goroutine は外から止められないので、合図を受けた側が自分で処理を終えます。",
				Heading:  "止める合図",
				Supports: []int{2},
			},
		},
	},
	{
		Body: "期限のある context を作ったら、cancel を必ず呼ぶのはなぜか。",
		KeyPoints: []string{
			"期限が来る前に処理が終わっても、タイマーが残る",
			"cancel を呼ぶと、タイマーをすぐに片付けられる",
			"defer で呼ぶと、呼び忘れない",
		},
		Evidence: []Evidence{
			{
				Quote:    "期限より前に処理が終わってもタイマーは残るので、cancel を呼んで片付けます。",
				Heading:  "期限",
				Supports: []int{1, 2},
			},
			{
				Quote:    "作った直後に defer cancel() と書いておけば、呼び忘れません。",
				Heading:  "期限",
				Supports: []int{3},
			},
		},
	},
	{
		Body: "context に値を入れるのは、どんなときに限るか。",
		KeyPoints: []string{
			"リクエストごとに決まる値に限る",
			"関数の動きを変える値は、引数で渡す",
		},
		Evidence: []Evidence{
			{
				Quote:    "context に入れるのは、リクエストごとに決まる値だけにします。",
				Heading:  "",
				Supports: []int{1},
			},
			{
				Quote:    "関数の動きを変える値は、引数で渡します。",
				Heading:  "値",
				Supports: []int{2},
			},
		},
	},
}

// saveTestOtherQuestions は、saveTestQuestions とは中身の違う問い。
// 同じ記事に二度保存したときに、どちらが残ったかを見分けるのに使う。
var saveTestOtherQuestions = []VerifiedQuestion{
	{
		Body: "あとから来た保存の問い1",
		KeyPoints: []string{
			"あとから来た保存の要点1",
			"あとから来た保存の要点2",
		},
		Evidence: []Evidence{
			{Quote: "あとから来た保存の引用1", Heading: "", Supports: []int{1, 2}},
		},
	},
	{
		Body: "あとから来た保存の問い2",
		KeyPoints: []string{
			"あとから来た保存の要点3",
			"あとから来た保存の要点4",
		},
		Evidence: []Evidence{
			{Quote: "あとから来た保存の引用2", Heading: "", Supports: []int{1, 2}},
		},
	},
}

const (
	saveTestReason      = "この記事は短く、問いを2問作れませんでした。"
	saveTestOtherReason = "あとから来た理由"

	// unknownArticleID は、UUID の形をしているが、DB にない記事の ID。
	unknownArticleID = "00000000-0000-4000-8000-000000000000"

	// saveConcurrentRounds は、同時に呼ぶテストをくり返す回数。
	// 同時に呼んでも、たまたま順に動いて通ることがあるので、記事を替えて何度も呼ぶ。
	// 守りを「先に見てから入れる」形に壊すと、手元では20回とも落ちた。
	saveConcurrentRounds = 20
)

func TestSaveQuestions(t *testing.T) {
	t.Run("1 問いが3つなら、全部入り、番号が順に付く", func(t *testing.T) {
		ctx := context.Background()
		pool := testdb.New(t)
		articleID := insertTestArticle(t, ctx, pool, "a")
		// 保存しない記事も入れておく。行が1つしかないと、記事を絞っていなくてもテストが通ってしまうため
		otherID := insertTestArticle(t, ctx, pool, "b")

		if err := SaveQuestions(ctx, pool, articleID, saveTestQuestions, ""); err != nil {
			t.Fatalf("SaveQuestions: %v", err)
		}

		// 問い、要点、引用、結び付きが、渡したとおりに入っている
		got := selectSavedQuestions(t, ctx, pool, articleID)
		if want := sortedEvidence(saveTestQuestions); !reflect.DeepEqual(got, want) {
			t.Errorf("saved questions:\n got %+v\nwant %+v", got, want)
		}

		// 問いの番号は、配列の順に 1、2、3
		gotPositions := selectInts(t, ctx, pool,
			"SELECT position FROM questions WHERE article_id = $1 ORDER BY position", articleID)
		if want := []int{1, 2, 3}; !slices.Equal(gotPositions, want) {
			t.Errorf("question positions = %v, want %v", gotPositions, want)
		}

		// 要点の番号は、問いの中で 1 から付く（問い2は要点が3個）
		gotKeyPointPositions := selectInts(t, ctx, pool,
			`SELECT kp.position FROM key_points kp
			 JOIN questions q ON q.id = kp.question_id
			 WHERE q.article_id = $1 AND q.position = 2 ORDER BY kp.position`, articleID)
		if want := []int{1, 2, 3}; !slices.Equal(gotKeyPointPositions, want) {
			t.Errorf("key point positions of question 2 = %v, want %v", gotKeyPointPositions, want)
		}

		// 記事に日時が入り、理由は空
		result := selectArticleResult(t, ctx, pool, articleID)
		if !result.generatedAt.Valid {
			t.Errorf("questions_generated_at is NULL, want a time")
		}
		if result.reason.Valid {
			t.Errorf("questions_failure_reason = %q, want NULL", result.reason.String)
		}

		// もう片方の記事には、何も入っていない
		assertNothingSaved(t, ctx, pool, otherID)
	})

	t.Run("2 1つの引用が要点を2つ支えていたら、結び付きが2行入る", func(t *testing.T) {
		ctx := context.Background()
		pool := testdb.New(t)
		articleID := insertTestArticle(t, ctx, pool, "a")

		if err := SaveQuestions(ctx, pool, articleID, saveTestQuestions, ""); err != nil {
			t.Fatalf("SaveQuestions: %v", err)
		}

		// 問い2の1つ目の引用（Supports が [1, 2]）が結び付いている要点の番号
		quote := saveTestQuestions[1].Evidence[0].Quote
		got := selectInts(t, ctx, pool,
			`SELECT kp.position FROM evidence_key_points ekp
			 JOIN evidence_quotes eq ON eq.id = ekp.evidence_quote_id
			 JOIN key_points kp ON kp.id = ekp.key_point_id
			 WHERE eq.quote = $1 ORDER BY kp.position`, quote)
		if want := []int{1, 2}; !slices.Equal(got, want) {
			t.Errorf("key points supported by %q = %v, want %v", quote, got, want)
		}
	})

	t.Run("3 見出しが空の引用は、空文字のまま入る", func(t *testing.T) {
		ctx := context.Background()
		pool := testdb.New(t)
		articleID := insertTestArticle(t, ctx, pool, "a")

		if err := SaveQuestions(ctx, pool, articleID, saveTestQuestions, ""); err != nil {
			t.Fatalf("SaveQuestions: %v", err)
		}

		// 問い3の1つ目の引用は、見出しが空。NULL が入っていると、string には読めずにここで落ちる
		quote := saveTestQuestions[2].Evidence[0].Quote
		var heading string
		err := pool.QueryRow(ctx, "SELECT heading FROM evidence_quotes WHERE quote = $1", quote).Scan(&heading)
		if err != nil {
			t.Fatalf("select heading of %q: %v", quote, err)
		}
		if heading != "" {
			t.Errorf("heading of %q = %q, want %q", quote, heading, "")
		}
	})

	t.Run("4 記事の ID が DB になければ、エラーになり、問いは入らない", func(t *testing.T) {
		tests := []struct {
			name      string
			articleID string
		}{
			{name: "DB にない ID", articleID: unknownArticleID},
			{name: "UUID として読めない ID", articleID: "not-a-uuid"},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				ctx := context.Background()
				pool := testdb.New(t)
				// 別の記事はある。その記事にも、何も入らないことを見る
				otherID := insertTestArticle(t, ctx, pool, "a")

				err := SaveQuestions(ctx, pool, tt.articleID, saveTestQuestions, "")
				if !errors.Is(err, errArticleNotFound) {
					t.Errorf("SaveQuestions error = %v, want errArticleNotFound", err)
				}

				assertNothingSaved(t, ctx, pool, otherID)
			})
		}
	})

	t.Run("13, 14 問いが2問に届かなければ、エラーになり、何も入らない", func(t *testing.T) {
		tests := []struct {
			name      string
			questions []VerifiedQuestion
		}{
			{name: "13 問いが1個", questions: saveTestQuestions[:1]},
			{name: "14 問いが0個", questions: []VerifiedQuestion{}},
			{name: "14 問いが0個（nil）", questions: nil},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				ctx := context.Background()
				pool := testdb.New(t)
				articleID := insertTestArticle(t, ctx, pool, "a")

				err := SaveQuestions(ctx, pool, articleID, tt.questions, "")
				if !errors.Is(err, errTooFewQuestions) {
					t.Errorf("SaveQuestions error = %v, want errTooFewQuestions", err)
				}

				// 記事の日時も空のまま。日時だけが入ると、問いのない「問いを作れた記事」になる
				assertNothingSaved(t, ctx, pool, articleID)
			})
		}
	})

	t.Run("16 途中の問いで失敗したら、先に入れた問いも残らない", func(t *testing.T) {
		ctx := context.Background()
		pool := testdb.New(t)
		articleID := insertTestArticle(t, ctx, pool, "a")

		// 2つ目の問いの引用が、要点にない番号（3）を指している。検証を通った問いでは起きない形。
		// 1つ目の問いを入れたあとで失敗するので、トランザクションで取り消されることを見られる
		questions := []VerifiedQuestion{
			saveTestQuestions[0],
			{
				Body:      "要点にない番号を指す問い",
				KeyPoints: []string{"要点1", "要点2"},
				Evidence: []Evidence{
					{Quote: "引用", Heading: "", Supports: []int{1, 2, 3}},
				},
			},
		}

		err := SaveQuestions(ctx, pool, articleID, questions, "")
		if !errors.Is(err, errSupportsOutOfRange) {
			t.Errorf("SaveQuestions error = %v, want errSupportsOutOfRange", err)
		}

		assertNothingSaved(t, ctx, pool, articleID)
	})
}

func TestSaveFailureReason(t *testing.T) {
	t.Run("5 理由を残すと、記事に日時と理由が入り、問いは入らない", func(t *testing.T) {
		ctx := context.Background()
		pool := testdb.New(t)
		articleID := insertTestArticle(t, ctx, pool, "a")
		otherID := insertTestArticle(t, ctx, pool, "b")

		if err := SaveFailureReason(ctx, pool, articleID, saveTestReason); err != nil {
			t.Fatalf("SaveFailureReason: %v", err)
		}

		result := selectArticleResult(t, ctx, pool, articleID)
		if !result.generatedAt.Valid {
			t.Errorf("questions_generated_at is NULL, want a time")
		}
		if !result.reason.Valid || result.reason.String != saveTestReason {
			t.Errorf("questions_failure_reason = %+v, want %q", result.reason, saveTestReason)
		}
		if got := countQuestions(t, ctx, pool, articleID); got != 0 {
			t.Errorf("questions = %d, want 0", got)
		}

		// もう片方の記事には、何も入っていない
		assertNothingSaved(t, ctx, pool, otherID)
	})

	t.Run("6 記事の ID が DB になければ、エラーになる", func(t *testing.T) {
		tests := []struct {
			name      string
			articleID string
		}{
			{name: "DB にない ID", articleID: unknownArticleID},
			{name: "UUID として読めない ID", articleID: "not-a-uuid"},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				ctx := context.Background()
				pool := testdb.New(t)
				otherID := insertTestArticle(t, ctx, pool, "a")

				err := SaveFailureReason(ctx, pool, tt.articleID, saveTestReason)
				if !errors.Is(err, errArticleNotFound) {
					t.Errorf("SaveFailureReason error = %v, want errArticleNotFound", err)
				}

				assertNothingSaved(t, ctx, pool, otherID)
			})
		}
	})

	t.Run("15 理由が空なら、エラーになり、何も入らない", func(t *testing.T) {
		tests := []struct {
			name   string
			reason string
		}{
			{name: "空文字", reason: ""},
			{name: "空白だけ", reason: " \n\t　"},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				ctx := context.Background()
				pool := testdb.New(t)
				articleID := insertTestArticle(t, ctx, pool, "a")

				err := SaveFailureReason(ctx, pool, articleID, tt.reason)
				if !errors.Is(err, errEmptyFailureReason) {
					t.Errorf("SaveFailureReason error = %v, want errEmptyFailureReason", err)
				}

				assertNothingSaved(t, ctx, pool, articleID)
			})
		}
	})
}

// 同じ記事に、順に2回呼ぶ。先に書いたほうが残り、あとから来たほうは、何も入れずに成功で返る。
func TestSaveKeepsFirstResult(t *testing.T) {
	// 2つの保存の関数を、表に同じ形で並べられるように、記事の ID だけを受け取る関数に包む
	saveQuestions := func(questions []VerifiedQuestion) func(context.Context, *pgxpool.Pool, string) error {
		return func(ctx context.Context, pool *pgxpool.Pool, articleID string) error {
			return SaveQuestions(ctx, pool, articleID, questions, "")
		}
	}
	saveReason := func(reason string) func(context.Context, *pgxpool.Pool, string) error {
		return func(ctx context.Context, pool *pgxpool.Pool, articleID string) error {
			return SaveFailureReason(ctx, pool, articleID, reason)
		}
	}

	tests := []struct {
		name          string
		saveFirst     func(context.Context, *pgxpool.Pool, string) error
		saveSecond    func(context.Context, *pgxpool.Pool, string) error
		wantQuestions []VerifiedQuestion // 残る問い。nil は、問いが1つもないこと
		wantReason    string             // 残る理由。空文字は、理由がない（NULL）こと
	}{
		{
			name:          "7 問いを保存したあと、別の問いを保存する",
			saveFirst:     saveQuestions(saveTestQuestions),
			saveSecond:    saveQuestions(saveTestOtherQuestions),
			wantQuestions: saveTestQuestions,
			wantReason:    "",
		},
		{
			name:          "8 理由を残したあと、問いを保存する",
			saveFirst:     saveReason(saveTestReason),
			saveSecond:    saveQuestions(saveTestQuestions),
			wantQuestions: nil,
			wantReason:    saveTestReason,
		},
		{
			name:          "9 問いを保存したあと、理由を残す",
			saveFirst:     saveQuestions(saveTestQuestions),
			saveSecond:    saveReason(saveTestReason),
			wantQuestions: saveTestQuestions,
			wantReason:    "",
		},
		{
			name:          "10 理由を残したあと、別の理由を残す",
			saveFirst:     saveReason(saveTestReason),
			saveSecond:    saveReason(saveTestOtherReason),
			wantQuestions: nil,
			wantReason:    saveTestReason,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			pool := testdb.New(t)
			articleID := insertTestArticle(t, ctx, pool, "a")

			if err := tt.saveFirst(ctx, pool, articleID); err != nil {
				t.Fatalf("first save: %v", err)
			}
			first := selectArticleResult(t, ctx, pool, articleID)

			// あとから来た保存は、エラーにならない
			if err := tt.saveSecond(ctx, pool, articleID); err != nil {
				t.Fatalf("second save: %v", err)
			}
			second := selectArticleResult(t, ctx, pool, articleID)

			// 問いは、1回目のまま
			gotQuestions := selectSavedQuestions(t, ctx, pool, articleID)
			if want := sortedEvidence(tt.wantQuestions); !reflect.DeepEqual(gotQuestions, want) {
				t.Errorf("saved questions:\n got %+v\nwant %+v", gotQuestions, want)
			}

			// 理由も、1回目のまま
			if second.reason.String != tt.wantReason || second.reason.Valid != (tt.wantReason != "") {
				t.Errorf("questions_failure_reason = %+v, want %q", second.reason, tt.wantReason)
			}

			// 日時も、1回目のまま。2回目が記事の行を書き換えていれば、日時が進む
			if !second.generatedAt.Time.Equal(first.generatedAt.Time) {
				t.Errorf("questions_generated_at changed: first %v, second %v", first.generatedAt.Time, second.generatedAt.Time)
			}
		})
	}
}

// 同じ記事に、同時に2つ呼ぶ。どちらも成功で返り、残るのは片方の結果だけ。
// 順に呼ぶテスト（TestSaveKeepsFirstResult）では、「先に見てから入れる」形の守りの穴に気づけないので、
// 2つを本当に同時に走らせて確かめる。
func TestSaveQuestionsConcurrently(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)

	for i := range saveConcurrentRounds {
		articleID := insertTestArticle(t, ctx, pool, "a"+strconv.Itoa(i))
		// start を閉じるまで、2つの goroutine を待たせておく。閉じると、2つが同時に動き出す
		start := make(chan struct{})
		var wg sync.WaitGroup
		// goroutine の中では t.Fatal を呼べないので、結果をここに持ち帰る。2つは別々の要素に書く
		var errs [2]error

		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			errs[0] = SaveQuestions(ctx, pool, articleID, saveTestQuestions, "")
		}()

		go func() {
			defer wg.Done()
			<-start
			errs[1] = SaveQuestions(ctx, pool, articleID, saveTestOtherQuestions, "")
		}()

		close(start)
		wg.Wait()

		// あとから来たほうも、エラーにならない
		if errs[0] != nil {
			t.Errorf("round %d: first SaveQuestions: %v", i+1, errs[0])
		}
		if errs[1] != nil {
			t.Errorf("round %d: second SaveQuestions: %v", i+1, errs[1])
		}

		// 残るのは、片方の1組だけ。どちらが先に書くかは決まらないので、どちらかと同じなら通す
		got := selectSavedQuestions(t, ctx, pool, articleID)
		if !reflect.DeepEqual(got, sortedEvidence(saveTestQuestions)) && !reflect.DeepEqual(got, sortedEvidence(saveTestOtherQuestions)) {
			t.Errorf("round %d: saved questions match neither set:\n got %+v", i+1, got)
		}
	}
}

// 同じ記事に、問いの保存と、理由を残すのを、同時に呼ぶ。どちらも成功で返り、残るのは片方の結果だけ。
// 問いがあれば理由は空、理由があれば問いは 0。
func TestSaveQuestionsAndReasonConcurrently(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)

	for i := range saveConcurrentRounds {
		articleID := insertTestArticle(t, ctx, pool, "a"+strconv.Itoa(i))
		// start を閉じるまで、2つの goroutine を待たせておく。閉じると、2つが同時に動き出す
		start := make(chan struct{})
		var wg sync.WaitGroup
		// goroutine の中では t.Fatal を呼べないので、結果をここに持ち帰る。2つは別々の要素に書く
		var errs [2]error

		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			errs[0] = SaveQuestions(ctx, pool, articleID, saveTestQuestions, "")
		}()

		go func() {
			defer wg.Done()
			<-start
			errs[1] = SaveFailureReason(ctx, pool, articleID, saveTestReason)
		}()

		close(start)
		wg.Wait()

		// あとから来たほうも、エラーにならない
		if errs[0] != nil {
			t.Errorf("round %d: SaveQuestions: %v", i+1, errs[0])
		}
		if errs[1] != nil {
			t.Errorf("round %d: SaveFailureReason: %v", i+1, errs[1])
		}

		// 残るのは、片方の結果だけ。どちらが先に書くかは決まらないので、どちらかの形なら通す。
		//   - 問いの保存が先：問いが入り、理由は空（NULL）
		//   - 理由を残すのが先：理由が入り、問いは 0
		// 問いも理由もある（両方が書いた）と、どちらもない（どちらも書かなかった）は、通さない
		gotQuestions := selectSavedQuestions(t, ctx, pool, articleID)
		gotReason := selectArticleResult(t, ctx, pool, articleID).reason
		questionsWon := reflect.DeepEqual(gotQuestions, sortedEvidence(saveTestQuestions)) && !gotReason.Valid
		reasonWon := len(gotQuestions) == 0 && gotReason.Valid && gotReason.String == saveTestReason
		if !questionsWon && !reasonWon {
			t.Errorf("round %d: want only questions or only the reason:\n got questions %+v\n got reason %+v", i+1, gotQuestions, gotReason)
		}
	}
}

// insertTestArticle は、まだ問いを作っていない記事を1つ入れて、ID を返す。
// name は、記事どうしを見分けるための短い名前。final_url が重ならないようにするのに使う。
// source_url には、final_url と同じ値を入れる。ここを使うテストは、source_url を見ないため。
func insertTestArticle(t *testing.T, ctx context.Context, pool *pgxpool.Pool, name string) string {
	t.Helper()

	var id string
	err := pool.QueryRow(ctx,
		`INSERT INTO articles (final_url, source_url, title, content, content_hash)
		 VALUES ($1, $1, $2, $3, $4) RETURNING id::text`,
		"https://example.com/articles/"+name, "記事 "+name, "本文 "+name, "hash-"+name,
	).Scan(&id)
	if err != nil {
		t.Fatalf("insert article %s: %v", name, err)
	}
	return id
}

// articleResult は、記事の行のうち、問いを作った結果を表す2つの列。
type articleResult struct {
	generatedAt pgtype.Timestamptz // 問いを作った日時。Valid が false なら NULL
	reason      pgtype.Text        // 問いを作れなかった理由。Valid が false なら NULL
}

// selectArticleResult は、記事の「問いを作った日時」と「作れなかった理由」を DB から直接引く。
func selectArticleResult(t *testing.T, ctx context.Context, pool *pgxpool.Pool, articleID string) articleResult {
	t.Helper()

	var result articleResult
	err := pool.QueryRow(ctx,
		"SELECT questions_generated_at, questions_failure_reason FROM articles WHERE id = $1",
		articleID,
	).Scan(&result.generatedAt, &result.reason)
	if err != nil {
		t.Fatalf("select article %s: %v", articleID, err)
	}
	return result
}

// assertNothingSaved は、記事に問いが1つもなく、日時も理由も入っていないことを確かめる。
func assertNothingSaved(t *testing.T, ctx context.Context, pool *pgxpool.Pool, articleID string) {
	t.Helper()

	if got := countQuestions(t, ctx, pool, articleID); got != 0 {
		t.Errorf("questions = %d, want 0", got)
	}
	result := selectArticleResult(t, ctx, pool, articleID)
	if result.generatedAt.Valid {
		t.Errorf("questions_generated_at = %v, want NULL", result.generatedAt.Time)
	}
	if result.reason.Valid {
		t.Errorf("questions_failure_reason = %q, want NULL", result.reason.String)
	}
}

// countQuestions は、記事の問いの数を DB から直接数える。
// 問いが 0 なら、要点、引用、結び付きも 0（どれも問いへの FK を持つため）。
func countQuestions(t *testing.T, ctx context.Context, pool *pgxpool.Pool, articleID string) int {
	t.Helper()

	var count int
	err := pool.QueryRow(ctx, "SELECT count(*) FROM questions WHERE article_id = $1", articleID).Scan(&count)
	if err != nil {
		t.Fatalf("count questions of %s: %v", articleID, err)
	}
	return count
}

// selectInts は、整数の列を1つ返す SELECT を流して、値を並びのまま返す。
func selectInts(t *testing.T, ctx context.Context, pool *pgxpool.Pool, sql string, args ...any) []int {
	t.Helper()

	rows, err := pool.Query(ctx, sql, args...)
	if err != nil {
		t.Fatalf("query %q: %v", sql, err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowTo[int])
	if err != nil {
		t.Fatalf("read rows of %q: %v", sql, err)
	}
	return got
}

// selectSavedQuestions は、記事の問いを DB から読み、保存に渡した形（VerifiedQuestion）に組み立て直す。
// 問いと要点は position の順。引用は順番を持たないので、sortedEvidence と同じく引用の文の順に並べる。
// Supports は、結び付いている要点の position。問いが1つもなければ nil を返す。
func selectSavedQuestions(t *testing.T, ctx context.Context, pool *pgxpool.Pool, articleID string) []VerifiedQuestion {
	t.Helper()

	type row struct {
		ID   pgtype.UUID
		Text string
	}
	selectRows := func(sql string, id any) []row {
		rows, err := pool.Query(ctx, sql, id)
		if err != nil {
			t.Fatalf("query %q: %v", sql, err)
		}
		got, err := pgx.CollectRows(rows, pgx.RowToStructByPos[row])
		if err != nil {
			t.Fatalf("read rows of %q: %v", sql, err)
		}
		return got
	}

	var questions []VerifiedQuestion
	for _, q := range selectRows("SELECT id, body FROM questions WHERE article_id = $1 ORDER BY position", articleID) {
		question := VerifiedQuestion{Body: q.Text}

		for _, kp := range selectRows("SELECT id, body FROM key_points WHERE question_id = $1 ORDER BY position", q.ID) {
			question.KeyPoints = append(question.KeyPoints, kp.Text)
		}

		quotes, err := pool.Query(ctx, "SELECT id, quote, heading FROM evidence_quotes WHERE question_id = $1", q.ID)
		if err != nil {
			t.Fatalf("select evidence quotes: %v", err)
		}
		var quoteIDs []pgtype.UUID
		for quotes.Next() {
			var id pgtype.UUID
			var evidence Evidence
			if err := quotes.Scan(&id, &evidence.Quote, &evidence.Heading); err != nil {
				t.Fatalf("read evidence quote: %v", err)
			}
			quoteIDs = append(quoteIDs, id)
			question.Evidence = append(question.Evidence, evidence)
		}
		if err := quotes.Err(); err != nil {
			t.Fatalf("read evidence quotes: %v", err)
		}

		for i, quoteID := range quoteIDs {
			question.Evidence[i].Supports = selectInts(t, ctx, pool,
				`SELECT kp.position FROM evidence_key_points ekp
				 JOIN key_points kp ON kp.id = ekp.key_point_id
				 WHERE ekp.evidence_quote_id = $1 ORDER BY kp.position`, quoteID)
		}

		questions = append(questions, question)
	}

	return sortedEvidence(questions)
}

// sortedEvidence は、問いごとの引用を、引用の文の順に並べた写しを返す。もとの配列は変えない。
// DB の引用は順番を持たないので、渡した問いと読み戻した問いを比べる前に、両方をこれで並べる。
func sortedEvidence(questions []VerifiedQuestion) []VerifiedQuestion {
	if questions == nil {
		return nil
	}

	sorted := make([]VerifiedQuestion, len(questions))
	for i, q := range questions {
		sorted[i] = q
		sorted[i].Evidence = slices.Clone(q.Evidence)
		slices.SortFunc(sorted[i].Evidence, func(a, b Evidence) int {
			return strings.Compare(a.Quote, b.Quote)
		})
	}
	return sorted
}
