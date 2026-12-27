package answer

import (
	"errors"
	"reflect"
	"testing"
)

// 書いた答えの読み出しのテスト。テストケースの一覧は Issue #30 の12月27日のコメントにある。
// サブテストの名前の先頭の番号は、その一覧の番号。6〜9（HTTP の入り口）は internal/httpapi にある。
func TestGet(t *testing.T) {
	t.Run("1 読み終えた記事では、日時と全部の答えが、問いの順に返る", func(t *testing.T) {
		f := newFixture(t)
		answers := answersFor(f.questions)
		answers[1].Text = ""
		answers[1].GaveUp = true

		// 問いの順とは違う順で渡す。渡した順のまま返していても気づけるようにするため
		sent := []Answer{answers[2], answers[0], answers[1]}
		if err := f.service.Finish(f.ctx, f.user, f.article, sent); err != nil {
			t.Fatalf("Finish: %v", err)
		}

		got, err := f.service.Get(f.ctx, f.user, f.article)
		if err != nil {
			t.Fatalf("Get: %v", err)
		}
		if !reflect.DeepEqual(got.Answers, answers) {
			t.Errorf("Answers:\n got %+v\nwant %+v", got.Answers, answers)
		}

		// 今の時刻とは比べない。DB とテストの時計がずれていると落ちるので、DB に入った値と比べる
		want := selectAnswers(t, f.ctx, f.pool, f.user)[0].FinishedAt
		if got.FinishedAt == nil || !got.FinishedAt.Equal(want) {
			t.Errorf("FinishedAt = %v, want %v", got.FinishedAt, want)
		}
	})

	t.Run("2 まだ読み終えていない記事では、日時がなく、答えが空の一覧になる", func(t *testing.T) {
		f := newFixture(t)
		assertNotFinished(t, f, f.article)
	})

	t.Run("3 ほかの利用者だけが読み終えた記事は、まだ読み終えていない記事と同じになる", func(t *testing.T) {
		f := newFixture(t)
		other := insertUser(t, f.ctx, f.pool)
		if err := f.service.Finish(f.ctx, other, f.article, answersFor(f.questions)); err != nil {
			t.Fatalf("Finish: %v", err)
		}

		assertNotFinished(t, f, f.article)
	})

	t.Run("4 別の記事に書いた答えは、混ざらない", func(t *testing.T) {
		f := newFixture(t)
		otherArticle, otherQuestions := insertArticle(t, f.ctx, f.pool, "c", 2)
		if err := f.service.Finish(f.ctx, f.user, otherArticle, otherAnswersFor(otherQuestions)); err != nil {
			t.Fatalf("Finish other article: %v", err)
		}

		// 別の記事だけを読み終えたとき
		assertNotFinished(t, f, f.article)

		// 両方を読み終えたとき
		answers := answersFor(f.questions)
		if err := f.service.Finish(f.ctx, f.user, f.article, answers); err != nil {
			t.Fatalf("Finish: %v", err)
		}
		got, err := f.service.Get(f.ctx, f.user, f.article)
		if err != nil {
			t.Fatalf("Get: %v", err)
		}
		if !reflect.DeepEqual(got.Answers, answers) {
			t.Errorf("Answers:\n got %+v\nwant %+v", got.Answers, answers)
		}
	})

	notFoundTests := []struct {
		name      string
		articleID string
	}{
		{"5 記事が DB にない", unknownArticleID},
		{"5 記事の ID が UUID として読めない", "abc"},
	}
	for _, tt := range notFoundTests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			if _, err := f.service.Get(f.ctx, f.user, tt.articleID); !errors.Is(err, ErrArticleNotFound) {
				t.Errorf("err = %v, want ErrArticleNotFound", err)
			}
		})
	}
}

// assertNotFinished は、f.user が articleID の記事を、まだ読み終えていないことになっているかを確かめる。
func assertNotFinished(t *testing.T, f fixture, articleID string) {
	t.Helper()

	got, err := f.service.Get(f.ctx, f.user, articleID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.FinishedAt != nil {
		t.Errorf("FinishedAt = %v, want nil", got.FinishedAt)
	}
	if got.Answers == nil || len(got.Answers) != 0 {
		t.Errorf("Answers = %#v, want 空の配列（nil ではない）", got.Answers)
	}
}
