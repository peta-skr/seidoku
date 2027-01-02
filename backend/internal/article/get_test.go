package article

import (
	"errors"
	"testing"
	"time"

	"github.com/peta-skr/seidoku/backend/internal/testdb"
)

// Get が、ID の記事を DB から引いて返すことを確かめる。
// 記事のデータ（articleA、articleB）は、register_test.go のものを使う。
func TestServiceGet(t *testing.T) {
	ctx := t.Context()
	pool := testdb.New(t)

	// どのケースでも A と B の両方を入れておく。行が1つしかないと、
	// WHERE が抜けていてもテストが通ってしまうため。
	registeredA, err := register(ctx, pool, articleA)
	if err != nil {
		t.Fatalf("register(A): %v", err)
	}
	registeredB, err := register(ctx, pool, articleB)
	if err != nil {
		t.Fatalf("register(B): %v", err)
	}

	// B は、問いを作れなかった記事にする
	failedAt := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	const failureReason = "根拠のある問いが2問に満たなかった"
	_, err = pool.Exec(ctx,
		"UPDATE articles SET questions_generated_at = $1, questions_failure_reason = $2 WHERE id = $3",
		failedAt, failureReason, registeredB.ID,
	)
	if err != nil {
		t.Fatalf("update article B: %v", err)
	}

	// Get は取得をしないので、fetcher は渡さない
	svc := newTestService(pool, nil, nil, nil)

	t.Run("まだ問いを作っていない記事", func(t *testing.T) {
		got, err := svc.Get(ctx, registeredA.ID)
		if err != nil {
			t.Fatalf("Get(A): %v", err)
		}

		if got.ID != registeredA.ID {
			t.Errorf("ID = %q, want %q", got.ID, registeredA.ID)
		}
		if got.Title != articleA.Title {
			t.Errorf("Title = %q, want %q", got.Title, articleA.Title)
		}
		// 元の記事を開くための URL は、整えた final_url ではなく、整える前の値が返る
		if got.SourceURL != articleA.SourceURL {
			t.Errorf("SourceURL = %q, want %q", got.SourceURL, articleA.SourceURL)
		}
		if got.QuestionsGeneratedAt != nil {
			t.Errorf("QuestionsGeneratedAt = %v, want nil", got.QuestionsGeneratedAt)
		}
		if got.QuestionsFailureReason != "" {
			t.Errorf("QuestionsFailureReason = %q, want %q", got.QuestionsFailureReason, "")
		}
	})

	t.Run("問いを作れなかった記事", func(t *testing.T) {
		got, err := svc.Get(ctx, registeredB.ID)
		if err != nil {
			t.Fatalf("Get(B): %v", err)
		}

		if got.ID != registeredB.ID {
			t.Errorf("ID = %q, want %q", got.ID, registeredB.ID)
		}
		if got.Title != articleB.Title {
			t.Errorf("Title = %q, want %q", got.Title, articleB.Title)
		}
		if got.SourceURL != articleB.SourceURL {
			t.Errorf("SourceURL = %q, want %q", got.SourceURL, articleB.SourceURL)
		}
		if got.QuestionsGeneratedAt == nil || !got.QuestionsGeneratedAt.Equal(failedAt) {
			t.Errorf("QuestionsGeneratedAt = %v, want %v", got.QuestionsGeneratedAt, failedAt)
		}
		if got.QuestionsFailureReason != failureReason {
			t.Errorf("QuestionsFailureReason = %q, want %q", got.QuestionsFailureReason, failureReason)
		}
	})

	notFoundTests := []struct {
		name string
		id   string
	}{
		{name: "記事の ID が DB にない", id: "0193b3c4-ffff-7fff-bfff-ffffffffffff"},
		{name: "ID が UUID として読めない", id: "not-a-uuid"},
		{name: "ID が空", id: ""},
	}
	for _, tt := range notFoundTests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := svc.Get(ctx, tt.id)
			if !errors.Is(err, ErrNotFound) {
				t.Errorf("Get(%q) error = %v, want ErrNotFound", tt.id, err)
			}
		})
	}
}

// 登録が返す記事にも、元の記事を開くための URL が入ることを確かめる。
// 新しく入れたときと、入力 URL がもう登録してあるときで、記事を引くクエリが違うため、両方を見る。
func TestRegisterReturnsSourceURL(t *testing.T) {
	ctx := t.Context()
	pool := testdb.New(t)

	first, err := register(ctx, pool, articleA)
	if err != nil {
		t.Fatalf("register(A): %v", err)
	}
	if first.SourceURL != articleA.SourceURL {
		t.Errorf("1回目: SourceURL = %q, want %q", first.SourceURL, articleA.SourceURL)
	}

	// 入力 URL がもう登録してあるので、前から指している記事（A）が返る
	second, err := register(ctx, pool, sameURLAsA)
	if err != nil {
		t.Fatalf("register(sameURLAsA): %v", err)
	}
	if second.SourceURL != articleA.SourceURL {
		t.Errorf("2回目: SourceURL = %q, want %q (A の SourceURL)", second.SourceURL, articleA.SourceURL)
	}
}
