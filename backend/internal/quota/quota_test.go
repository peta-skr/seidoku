package quota

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/peta-skr/seidoku/backend/internal/admin"
	"github.com/peta-skr/seidoku/backend/internal/testdb"
)

// テストケースの一覧は Issue #66 の1月2日のコメント（PR 4）にある。サブテストの名前の先頭の番号は、その一覧の番号。
//
// 1日3回は、quota.go の dailyLimit を使わずに、数字で書く。
// 使うと、その値が間違っていても、テストが一緒に間違って通ってしまうため。

// fixture は、上限のテストで使う DB と、テスト用の時計。
type fixture struct {
	ctx  context.Context
	pool *pgxpool.Pool
	now  time.Time // Limiter から見た今の時刻。書き換えると、時計が進む
}

// newFixture は、空の DB と、日本時間で1月10日の10時を指す時計を返す。
func newFixture(t *testing.T) *fixture {
	t.Helper()

	return &fixture{
		ctx:  t.Context(),
		pool: testdb.New(t),
		now:  time.Date(2027, 1, 10, 1, 0, 0, 0, time.UTC),
	}
}

// limiter は、月の上限と運営者の ID を決めて、f の DB と時計を使う Limiter を返す。
func (f *fixture) limiter(monthlyLimit, adminGitHubID int64) *Limiter {
	return NewLimiter(f.pool, func() time.Time { return f.now }, Config{
		MonthlyLimit: monthlyLimit,
		Admin:        admin.NewChecker(adminGitHubID),
	})
}

// insertUser は、GitHub の ID が githubID の利用者を入れて、利用者の ID を返す。
func (f *fixture) insertUser(t *testing.T, githubID int64) string {
	t.Helper()

	var id string
	err := f.pool.QueryRow(f.ctx,
		"INSERT INTO users (github_id, github_login) VALUES ($1, 'test') RETURNING id::text", githubID,
	).Scan(&id)
	if err != nil {
		t.Fatalf("insert user: %v", err)
	}
	return id
}

// take は、userID の利用者で Take を n 回呼ぶ。1回でも断られたら、テストを止める。
func (f *fixture) take(t *testing.T, l *Limiter, userID string, n int) {
	t.Helper()

	for i := range n {
		if err := l.Take(f.ctx, userID); err != nil {
			t.Fatalf("%d 回目の Take: %v", i+1, err)
		}
	}
}

// assertRefused は、userID の利用者が、Check でも Take でも want で断られることを確かめる。
func (f *fixture) assertRefused(t *testing.T, l *Limiter, userID string, want error) {
	t.Helper()

	if err := l.Check(f.ctx, userID); !errors.Is(err, want) {
		t.Errorf("Check = %v, want %v", err, want)
	}
	if err := l.Take(f.ctx, userID); !errors.Is(err, want) {
		t.Errorf("Take = %v, want %v", err, want)
	}
}

// assertCallCount は、DB に残っている、LLM を呼んだ記録の数を確かめる。
func (f *fixture) assertCallCount(t *testing.T, want int) {
	t.Helper()

	var got int
	if err := f.pool.QueryRow(f.ctx, "SELECT count(*) FROM llm_calls").Scan(&got); err != nil {
		t.Fatalf("count llm_calls: %v", err)
	}
	if got != want {
		t.Errorf("llm_calls の行 = %d, want %d", got, want)
	}
}

// takeAtOnce は、users の全員で Take を同時に呼び、通った数を返す。断られた人が want 以外のエラーなら、テストを落とす。
func (f *fixture) takeAtOnce(t *testing.T, l *Limiter, users []string, want error) int {
	t.Helper()

	// DB への接続を、先にそろえておく。つなぐのに時間がかかると、1人目が終わってから2人目が来て、同時にならない
	conns := make([]*pgxpool.Conn, min(len(users), int(f.pool.Config().MaxConns)))
	for i := range conns {
		conn, err := f.pool.Acquire(f.ctx)
		if err != nil {
			t.Fatalf("acquire: %v", err)
		}
		conns[i] = conn
	}
	for _, conn := range conns {
		conn.Release()
	}

	start := make(chan struct{})
	errs := make([]error, len(users))
	var wg sync.WaitGroup
	for i, user := range users {
		wg.Go(func() {
			<-start // 全員がそろってから、いっせいに呼ぶ
			errs[i] = l.Take(f.ctx, user)
		})
	}
	close(start)
	wg.Wait()

	passed := 0
	for i, err := range errs {
		switch {
		case err == nil:
			passed++
		case !errors.Is(err, want):
			t.Errorf("%d 番目の Take = %v, want nil か %v", i, err, want)
		}
	}
	return passed
}

func TestDailyLimit(t *testing.T) {
	t.Run("1 3回までは呼べて、4回目は断る", func(t *testing.T) {
		f := newFixture(t)
		l := f.limiter(1400, 0)
		user := f.insertUser(t, 1)

		f.take(t, l, user, 2)
		if err := l.Check(f.ctx, user); err != nil {
			t.Errorf("2回呼んだあとの Check = %v, want nil", err)
		}
		f.take(t, l, user, 1)

		f.assertRefused(t, l, user, ErrDailyLimit)
		f.assertCallCount(t, 3) // Check と、断った Take は、数えない
	})

	t.Run("5 日本時間の0時を過ぎると、また3回呼べる", func(t *testing.T) {
		f := newFixture(t)
		l := f.limiter(1400, 0)
		user := f.insertUser(t, 1)

		// 日本時間の1月10日 0時ちょうど。UTC では、まだ1月9日
		f.now = time.Date(2027, 1, 9, 15, 0, 0, 0, time.UTC)
		f.take(t, l, user, 3)

		// 日本時間の1月10日 23時59分59秒。まだ同じ日
		f.now = time.Date(2027, 1, 10, 14, 59, 59, 0, time.UTC)
		f.assertRefused(t, l, user, ErrDailyLimit)

		// 日本時間の1月11日 0時ちょうど
		f.now = time.Date(2027, 1, 10, 15, 0, 0, 0, time.UTC)
		f.take(t, l, user, 3)
		f.assertRefused(t, l, user, ErrDailyLimit)
	})

	t.Run("6 ほかの人が使い切っても、呼べる", func(t *testing.T) {
		f := newFixture(t)
		l := f.limiter(1400, 0)
		userA := f.insertUser(t, 1)
		userB := f.insertUser(t, 2)

		f.take(t, l, userA, 3)

		f.take(t, l, userB, 3)
	})

	t.Run("7 残り1回のときに同時に呼んでも、通るのは1つだけ", func(t *testing.T) {
		f := newFixture(t)
		l := f.limiter(1400, 0)
		user := f.insertUser(t, 1)
		f.take(t, l, user, 2)

		// 2つだけだと、守りがなくても、たまたま順番に通ることがある。数を増やして、重なりやすくする
		users := make([]string, 10)
		for i := range users {
			users[i] = user
		}
		if got := f.takeAtOnce(t, l, users, ErrDailyLimit); got != 1 {
			t.Errorf("通った数 = %d, want 1", got)
		}
		f.assertCallCount(t, 3)
	})
}

func TestMonthlyLimit(t *testing.T) {
	t.Run("9 全員の分を使い切ると、今日まだ呼んでいない人も断る", func(t *testing.T) {
		f := newFixture(t)
		l := f.limiter(3, 0)
		userA := f.insertUser(t, 1)
		userB := f.insertUser(t, 2)

		f.take(t, l, userA, 3)

		f.assertRefused(t, l, userB, ErrMonthlyLimit)
		// 両方の上限に達した人にも、月の上限だと伝える。明日になっても、登録できないため
		f.assertRefused(t, l, userA, ErrMonthlyLimit)
	})

	t.Run("10 日本時間の1日0時を過ぎると、また呼べる", func(t *testing.T) {
		f := newFixture(t)
		l := f.limiter(1, 0)
		user := f.insertUser(t, 1)

		// 日本時間の1月1日 0時ちょうど。UTC では、まだ12月31日
		f.now = time.Date(2026, 12, 31, 15, 0, 0, 0, time.UTC)
		f.take(t, l, user, 1)

		// 日本時間の1月31日 23時59分59秒
		f.now = time.Date(2027, 1, 31, 14, 59, 59, 0, time.UTC)
		f.assertRefused(t, l, user, ErrMonthlyLimit)

		// 日本時間の2月1日 0時ちょうど
		f.now = time.Date(2027, 1, 31, 15, 0, 0, 0, time.UTC)
		f.take(t, l, user, 1)
	})

	t.Run("11 残り1回のときに別の人が同時に呼んでも、通るのは1人だけ", func(t *testing.T) {
		f := newFixture(t)
		l := f.limiter(1, 0)
		users := make([]string, 10)
		for i := range users {
			users[i] = f.insertUser(t, int64(i+1))
		}

		if got := f.takeAtOnce(t, l, users, ErrMonthlyLimit); got != 1 {
			t.Errorf("通った数 = %d, want 1", got)
		}
		f.assertCallCount(t, 1)
	})

	t.Run("13 利用者を消しても、その人が使った回数は減らない", func(t *testing.T) {
		f := newFixture(t)
		l := f.limiter(3, 0)
		userA := f.insertUser(t, 1)
		userB := f.insertUser(t, 2)
		f.take(t, l, userA, 3)

		if _, err := f.pool.Exec(f.ctx, "DELETE FROM users WHERE id = $1", userA); err != nil {
			t.Fatalf("delete user: %v", err)
		}

		f.assertCallCount(t, 3)
		f.assertRefused(t, l, userB, ErrMonthlyLimit)
	})
}

func TestAdmin(t *testing.T) {
	const adminGitHubID = 777

	t.Run("15 運営者は、1日に4回目も呼べる。ほかの人は呼べない", func(t *testing.T) {
		f := newFixture(t)
		l := f.limiter(1400, adminGitHubID)
		admin := f.insertUser(t, adminGitHubID)
		other := f.insertUser(t, 1)

		f.take(t, l, admin, 4)
		if err := l.Check(f.ctx, admin); err != nil {
			t.Errorf("4回呼んだあとの Check = %v, want nil", err)
		}

		f.take(t, l, other, 3)
		f.assertRefused(t, l, other, ErrDailyLimit)
	})

	t.Run("16 運営者の分も月の回数に数え、月の上限に達したら断る", func(t *testing.T) {
		f := newFixture(t)
		l := f.limiter(4, adminGitHubID)
		admin := f.insertUser(t, adminGitHubID)
		other := f.insertUser(t, 1)

		f.take(t, l, admin, 4)

		f.assertRefused(t, l, other, ErrMonthlyLimit)
		f.assertRefused(t, l, admin, ErrMonthlyLimit)
	})

	t.Run("17 運営者を決めていなければ、全員が1日3回まで", func(t *testing.T) {
		f := newFixture(t)
		l := f.limiter(1400, 0)
		admin := f.insertUser(t, adminGitHubID)

		f.take(t, l, admin, 3)

		f.assertRefused(t, l, admin, ErrDailyLimit)
	})
}

func TestTakeFailure(t *testing.T) {
	t.Run("18 DB に届かないときは、上限とは別のエラーを返す", func(t *testing.T) {
		f := newFixture(t)
		l := f.limiter(1400, 0)
		user := f.insertUser(t, 1)
		f.pool.Close()

		for name, err := range map[string]error{"Check": l.Check(f.ctx, user), "Take": l.Take(f.ctx, user)} {
			if err == nil || errors.Is(err, ErrDailyLimit) || errors.Is(err, ErrMonthlyLimit) {
				t.Errorf("%s = %v, want 上限とは別のエラー", name, err)
			}
		}
	})

	t.Run("利用者の ID として読めない文字なら、数えずにエラーを返す", func(t *testing.T) {
		f := newFixture(t)
		l := f.limiter(1400, 0)

		// requireLogin を通し忘れた入り口では、ID が空になる
		if err := l.Take(f.ctx, ""); err == nil {
			t.Error("Take = nil, want エラー")
		}
		f.assertCallCount(t, 0)
	})
}
