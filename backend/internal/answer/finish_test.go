package answer

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/peta-skr/seidoku/backend/internal/testdb"
)

// テストケースの一覧は Issue #29 にある。サブテストの名前の先頭の番号は、その一覧の番号。
// 20（同時に呼ぶ）は、TestFinishConcurrently。12〜15（表の制約）は internal/db、
// 16〜19（HTTP の入り口）は internal/httpapi にある。

const (
	// unknownArticleID は、UUID の形をしているが、DB にない記事の ID。
	unknownArticleID = "00000000-0000-4000-8000-000000000000"

	// finishConcurrentRounds は、同時に呼ぶテストをくり返す回数。
	// 同時に呼んでも、たまたま順に動いて通ることがあるので、記事を替えて何度も呼ぶ。
	finishConcurrentRounds = 20
)

// savedAnswer は、DB に入っている答えの行。
type savedAnswer struct {
	QuestionID string
	Answer     string
	GaveUp     bool
	FinishedAt time.Time
}

func TestFinish(t *testing.T) {
	t.Run("1 全部の答えを送ると、問いの数だけ、同じ日時で入る", func(t *testing.T) {
		f := newFixture(t)
		answers := answersFor(f.questions)

		if err := f.service.Finish(f.ctx, f.user, f.article, answers); err != nil {
			t.Fatalf("Finish: %v", err)
		}

		got := selectAnswers(t, f.ctx, f.pool, f.user)
		assertAnswers(t, got, answers)
		for i, row := range got {
			if !row.FinishedAt.Equal(got[0].FinishedAt) {
				t.Errorf("finished_at of row %d = %v, want %v", i+1, row.FinishedAt, got[0].FinishedAt)
			}
		}
	})

	t.Run("2 書きかけで要点を見て終えた問いは、文がそのまま入り、印が付く", func(t *testing.T) {
		f := newFixture(t)
		answers := answersFor(f.questions)
		answers[1].Text = "MVCC では、読み取りが"
		answers[1].GaveUp = true

		if err := f.service.Finish(f.ctx, f.user, f.article, answers); err != nil {
			t.Fatalf("Finish: %v", err)
		}
		assertAnswers(t, selectAnswers(t, f.ctx, f.pool, f.user), answers)
	})

	t.Run("3 何も書かずに要点を見て終えた問いは、空の答えで入り、印が付く", func(t *testing.T) {
		f := newFixture(t)
		answers := answersFor(f.questions)
		answers[2].Text = ""
		answers[2].GaveUp = true

		if err := f.service.Finish(f.ctx, f.user, f.article, answers); err != nil {
			t.Fatalf("Finish: %v", err)
		}
		assertAnswers(t, selectAnswers(t, f.ctx, f.pool, f.user), answers)
	})

	// 断るケース。どれも、エラーの種類と、1行も入っていないことを見る
	rejected := []struct {
		name string
		// input は、ふつうに通る答えから、断られる要求を作る
		input func(f fixture, answers []Answer) (articleID string, _ []Answer)
		want  error
	}{
		{
			name: "4 答えが足りない",
			input: func(f fixture, answers []Answer) (string, []Answer) {
				return f.article, answers[:2]
			},
			want: ErrQuestionsMismatch,
		},
		{
			name: "5 別の記事の問いが混ざっている（数は同じ）",
			input: func(f fixture, answers []Answer) (string, []Answer) {
				answers[2].QuestionID = f.otherQuestions[0]
				return f.article, answers
			},
			want: ErrQuestionsMismatch,
		},
		{
			name: "5 別の記事の問いが、余分に付いている",
			input: func(f fixture, answers []Answer) (string, []Answer) {
				return f.article, append(answers, Answer{QuestionID: f.otherQuestions[0], Text: "余分な答え"})
			},
			want: ErrQuestionsMismatch,
		},
		{
			name: "5 問いの ID が UUID として読めない",
			input: func(f fixture, answers []Answer) (string, []Answer) {
				answers[2].QuestionID = "not-a-uuid"
				return f.article, answers
			},
			want: ErrQuestionsMismatch,
		},
		{
			name: "6 同じ問いが2回入っている（数は同じ）",
			input: func(f fixture, answers []Answer) (string, []Answer) {
				answers[2].QuestionID = answers[0].QuestionID
				return f.article, answers
			},
			want: ErrQuestionsMismatch,
		},
		{
			name: "6 全部の問いに加えて、同じ問いがもう1つ入っている",
			input: func(f fixture, answers []Answer) (string, []Answer) {
				return f.article, append(answers, answers[0])
			},
			want: ErrQuestionsMismatch,
		},
		{
			name: "7 要点を見ていない問いの答えが、空",
			input: func(f fixture, answers []Answer) (string, []Answer) {
				answers[2].Text = ""
				return f.article, answers
			},
			want: ErrEmptyAnswer,
		},
		{
			name: "7 要点を見ていない問いの答えが、空白だけ",
			input: func(f fixture, answers []Answer) (string, []Answer) {
				answers[2].Text = " \t\n　" // 最後は全角の空白
				return f.article, answers
			},
			want: ErrEmptyAnswer,
		},
		{
			name: "8 記事が DB にない",
			input: func(f fixture, answers []Answer) (string, []Answer) {
				return unknownArticleID, answers
			},
			want: ErrArticleNotFound,
		},
		{
			name: "8 記事の ID が UUID として読めない",
			input: func(f fixture, answers []Answer) (string, []Answer) {
				return "not-a-uuid", answers
			},
			want: ErrArticleNotFound,
		},
		{
			name: "11 答えが0個",
			input: func(f fixture, answers []Answer) (string, []Answer) {
				return f.article, nil
			},
			want: ErrQuestionsMismatch,
		},
		{
			name: "11 問いがない記事に、答えが0個",
			input: func(f fixture, answers []Answer) (string, []Answer) {
				return f.emptyArticle, nil
			},
			want: ErrQuestionsMismatch,
		},
	}
	for _, tt := range rejected {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			articleID, answers := tt.input(f, answersFor(f.questions))

			err := f.service.Finish(f.ctx, f.user, articleID, answers)
			if !errors.Is(err, tt.want) {
				t.Errorf("Finish error = %v, want %v", err, tt.want)
			}
			if got := selectAnswers(t, f.ctx, f.pool, f.user); len(got) != 0 {
				t.Errorf("saved answers = %+v, want none", got)
			}
		})
	}

	t.Run("9 二度目の「終える」は、成功で返り、1回目の記録が残る", func(t *testing.T) {
		f := newFixture(t)
		if err := f.service.Finish(f.ctx, f.user, f.article, answersFor(f.questions)); err != nil {
			t.Fatalf("first Finish: %v", err)
		}
		first := selectAnswers(t, f.ctx, f.pool, f.user)

		if err := f.service.Finish(f.ctx, f.user, f.article, otherAnswersFor(f.questions)); err != nil {
			t.Fatalf("second Finish: %v", err)
		}

		// 答えも、印も、日時も、1回目のまま
		if got := selectAnswers(t, f.ctx, f.pool, f.user); !reflect.DeepEqual(got, first) {
			t.Errorf("answers after second Finish:\n got %+v\nwant %+v", got, first)
		}
	})

	t.Run("10 別の利用者が同じ記事を終えると、その人の分が入り、先の人の分は変わらない", func(t *testing.T) {
		f := newFixture(t)
		otherUser := insertUser(t, f.ctx, f.pool)
		if err := f.service.Finish(f.ctx, f.user, f.article, answersFor(f.questions)); err != nil {
			t.Fatalf("Finish by first user: %v", err)
		}
		first := selectAnswers(t, f.ctx, f.pool, f.user)

		if err := f.service.Finish(f.ctx, otherUser, f.article, otherAnswersFor(f.questions)); err != nil {
			t.Fatalf("Finish by second user: %v", err)
		}

		assertAnswers(t, selectAnswers(t, f.ctx, f.pool, otherUser), otherAnswersFor(f.questions))
		if got := selectAnswers(t, f.ctx, f.pool, f.user); !reflect.DeepEqual(got, first) {
			t.Errorf("answers of first user:\n got %+v\nwant %+v", got, first)
		}
	})
}

// 20 同じ記事の「終える」を、同時に2つ呼ぶ。どちらも成功で返り、残るのは片方の1組だけ。
// 2つ目は、答えの並びを逆にして渡す。渡された順に入れていると、互いに待って止まるので、そこも確かめる。
func TestFinishConcurrently(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	service := NewService(pool)
	user := insertUser(t, ctx, pool)

	for i := range finishConcurrentRounds {
		articleID, questions := insertArticle(t, ctx, pool, "a"+strconv.Itoa(i), 3)
		reversed := otherAnswersFor(questions)
		slices.Reverse(reversed)

		// start を閉じるまで、2つの goroutine を待たせておく。閉じると、2つが同時に動き出す
		start := make(chan struct{})
		var wg sync.WaitGroup
		// goroutine の中では t.Fatal を呼べないので、結果をここに持ち帰る。2つは別々の要素に書く
		var errs [2]error

		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			errs[0] = service.Finish(ctx, user, articleID, answersFor(questions))
		}()
		go func() {
			defer wg.Done()
			<-start
			errs[1] = service.Finish(ctx, user, articleID, reversed)
		}()
		close(start)
		wg.Wait()

		for j, err := range errs {
			if err != nil {
				t.Errorf("round %d: Finish %d: %v", i+1, j+1, err)
			}
		}

		// どちらが先に書くかは決まらないので、どちらかの組と同じなら通す。2つが混ざっていたら落ちる
		var got []Answer
		for _, row := range selectAnswers(t, ctx, pool, user) {
			if slices.Contains(questions, row.QuestionID) {
				got = append(got, Answer{QuestionID: row.QuestionID, Text: row.Answer, GaveUp: row.GaveUp})
			}
		}
		if !reflect.DeepEqual(got, answersFor(questions)) && !reflect.DeepEqual(got, otherAnswersFor(questions)) {
			t.Errorf("round %d: saved answers match neither set:\n got %+v", i+1, got)
		}
	}
}

// fixture は、Finish のテストで使う DB と、そこに入れた行の ID。
type fixture struct {
	ctx            context.Context
	pool           *pgxpool.Pool
	service        *Service
	user           string
	article        string   // 問いが3つある記事
	questions      []string // article の問い。記事の中での順
	otherQuestions []string // 別の記事の問い
	emptyArticle   string   // 問いがない記事
}

// newFixture は、空の DB に利用者1人と記事3つを入れて返す。
func newFixture(t *testing.T) fixture {
	t.Helper()

	f := fixture{ctx: context.Background(), pool: testdb.New(t)}
	f.service = NewService(f.pool)
	f.user = insertUser(t, f.ctx, f.pool)
	f.article, f.questions = insertArticle(t, f.ctx, f.pool, "a", 3)
	_, f.otherQuestions = insertArticle(t, f.ctx, f.pool, "b", 3)
	f.emptyArticle, _ = insertArticle(t, f.ctx, f.pool, "empty", 0)
	return f
}

// answersFor は、questions の全部の問いに、文のある答えを付けて返す。
func answersFor(questions []string) []Answer {
	answers := make([]Answer, 0, len(questions))
	for i, id := range questions {
		answers = append(answers, Answer{QuestionID: id, Text: "答え" + strconv.Itoa(i+1)})
	}
	return answers
}

// otherAnswersFor は、answersFor とは文も印も違う答えを返す。どちらの答えが残ったかを見分けるのに使う。
func otherAnswersFor(questions []string) []Answer {
	answers := make([]Answer, 0, len(questions))
	for i, id := range questions {
		answers = append(answers, Answer{QuestionID: id, Text: "別の答え" + strconv.Itoa(i+1), GaveUp: true})
	}
	return answers
}

// insertUser は、利用者を1人入れて、その ID を返す。
func insertUser(t *testing.T, ctx context.Context, pool *pgxpool.Pool) string {
	t.Helper()

	var id string
	if err := pool.QueryRow(ctx, "INSERT INTO users (github_id, github_login) SELECT coalesce(max(github_id), 0) + 1, 'test' FROM users RETURNING id::text").Scan(&id); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	return id
}

// insertArticle は、記事1つと、その問いを questionCount 個入れて、ID を返す。
//
// 問いは、番号の大きいほうから入れる。入れた順と記事の中での順が同じだと、
// 並べ替えを忘れていても気づけないため。
func insertArticle(t *testing.T, ctx context.Context, pool *pgxpool.Pool, name string, questionCount int) (articleID string, questionIDs []string) {
	t.Helper()

	err := pool.QueryRow(ctx,
		`INSERT INTO articles (final_url, source_url, title, content, content_hash)
		 VALUES ($1, $1, $2, $3, $4) RETURNING id::text`,
		"https://example.com/articles/"+name, "記事 "+name, "本文 "+name, "hash-"+name,
	).Scan(&articleID)
	if err != nil {
		t.Fatalf("insert article %s: %v", name, err)
	}

	questionIDs = make([]string, questionCount)
	for position := questionCount; position >= 1; position-- {
		err := pool.QueryRow(ctx,
			"INSERT INTO questions (article_id, position, body) VALUES ($1, $2, $3) RETURNING id::text",
			articleID, position, "問い"+strconv.Itoa(position),
		).Scan(&questionIDs[position-1])
		if err != nil {
			t.Fatalf("insert question %d of %s: %v", position, name, err)
		}
	}
	return articleID, questionIDs
}

// selectAnswers は、利用者の答えを DB から直接引く。並びは、記事の中での問いの順。
func selectAnswers(t *testing.T, ctx context.Context, pool *pgxpool.Pool, userID string) []savedAnswer {
	t.Helper()

	rows, err := pool.Query(ctx,
		`SELECT qa.question_id::text, qa.answer, qa.gave_up, qa.finished_at
		 FROM question_answers qa JOIN questions q ON q.id = qa.question_id
		 WHERE qa.user_id = $1 ORDER BY q.article_id, q.position`, userID)
	if err != nil {
		t.Fatalf("select answers: %v", err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowToStructByPos[savedAnswer])
	if err != nil {
		t.Fatalf("read answers: %v", err)
	}
	return got
}

// assertAnswers は、DB から引いた答えが want と同じことを確かめる。日時は見ない。
func assertAnswers(t *testing.T, got []savedAnswer, want []Answer) {
	t.Helper()

	gotAnswers := make([]Answer, 0, len(got))
	for _, row := range got {
		gotAnswers = append(gotAnswers, Answer{QuestionID: row.QuestionID, Text: row.Answer, GaveUp: row.GaveUp})
	}
	if !reflect.DeepEqual(gotAnswers, want) {
		t.Errorf("saved answers:\n got %+v\nwant %+v", gotAnswers, want)
	}
}
