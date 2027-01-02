package session

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/peta-skr/seidoku/backend/internal/testdb"
)

// テストケースの一覧は Issue #66 にある。サブテストの名前の先頭の番号は、その一覧の番号。
//
// 30日や1日は、session.go の lifetime や day を使わずに書く。
// 使うと、その値が間違っていても、テストが一緒に間違って通ってしまうため。

// fixture は、ログインの状態のテストで使う DB と、そこに入れた利用者、テスト用の時計。
type fixture struct {
	ctx     context.Context
	pool    *pgxpool.Pool
	service *Service
	user    string
	now     time.Time // service から見た今の時刻。書き換えると、時計が進む
}

// newFixture は、空の DB に利用者を1人入れて返す。
//
// ポインタで返すのは、テストが書き換える now と、service が見る now を、同じものにするため。
func newFixture(t *testing.T) *fixture {
	t.Helper()

	pool := testdb.New(t)

	f := &fixture{
		ctx:  t.Context(),
		pool: pool,
		now:  time.Date(2027, 1, 1, 10, 0, 0, 0, time.UTC),
	}

	f.service = NewService(pool, func() time.Time { return f.now })
	f.user = insertUser(t, t.Context(), pool)

	return f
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

// selectExpiresAt は、DB に入っている期限を返す。ログインの状態が1つだけの利用者に使う。
func selectExpiresAt(t *testing.T, ctx context.Context, pool *pgxpool.Pool, userID string) time.Time {
	t.Helper()

	var expiresAt time.Time
	if err := pool.QueryRow(ctx, "SELECT expires_at FROM sessions WHERE user_id = $1", userID).Scan(&expiresAt); err != nil {
		t.Fatalf("select expires_at: %v", err)
	}
	return expiresAt
}

func TestSession(t *testing.T) {
	t.Run("1 ログイン中の印は通り、その利用者が返る", func(t *testing.T) {
		f := newFixture(t)

		token, err := f.service.Create(f.ctx, f.user)
		if err != nil {
			t.Fatalf("Create: %v", err)
		}

		user, err := f.service.Authenticate(f.ctx, token)
		if err != nil {
			t.Fatalf("Authenticate: %v", err)
		}

		if f.user != user {
			t.Errorf("Authenticate = %s, want %s", user, f.user)
		}
	})

	t.Run("2 ログアウトした印は、断る", func(t *testing.T) {
		f := newFixture(t)

		token, err := f.service.Create(f.ctx, f.user)
		if err != nil {
			t.Fatalf("Create: %v", err)
		}
		if err := f.service.Delete(f.ctx, token); err != nil {
			t.Fatalf("Delete: %v", err)
		}

		_, err = f.service.Authenticate(f.ctx, token)
		if !errors.Is(err, ErrSessionNotFound) {
			t.Errorf("Authenticate error = %v, want %v", err, ErrSessionNotFound)
		}
	})

	t.Run("3 最後に使ってから30日たっていなければ、通る", func(t *testing.T) {
		f := newFixture(t)

		token, err := f.service.Create(f.ctx, f.user)
		if err != nil {
			t.Fatalf("Create: %v", err)
		}

		// 30日の1秒前まで進める
		f.now = f.now.Add(30*24*time.Hour - time.Second)

		if _, err := f.service.Authenticate(f.ctx, token); err != nil {
			t.Errorf("Authenticate: %v", err)
		}
	})

	t.Run("4 ちょうど30日たった瞬間から、断る", func(t *testing.T) {
		f := newFixture(t)

		token, err := f.service.Create(f.ctx, f.user)
		if err != nil {
			t.Fatalf("Create: %v", err)
		}

		// 30日進める
		f.now = f.now.Add(30 * 24 * time.Hour)

		_, err = f.service.Authenticate(f.ctx, token)
		if !errors.Is(err, ErrSessionNotFound) {
			t.Errorf("Authenticate error = %v, want %v", err, ErrSessionNotFound)
		}
	})

	t.Run("5 1日以上たって使うと、期限が、使った時から30日後になる", func(t *testing.T) {
		f := newFixture(t)

		token, err := f.service.Create(f.ctx, f.user)
		if err != nil {
			t.Fatalf("Create: %v", err)
		}

		// 10日進める。ちょうど1日だと、前の期限に1日足す間違いと、同じ期限になってしまう
		f.now = f.now.Add(10 * 24 * time.Hour)

		if _, err := f.service.Authenticate(f.ctx, token); err != nil {
			t.Fatalf("Authenticate: %v", err)
		}

		got := selectExpiresAt(t, f.ctx, f.pool, f.user)
		want := f.now.Add(30 * 24 * time.Hour)
		if !got.Equal(want) {
			t.Errorf("expires_at = %s, want %s", got, want)
		}
	})

	t.Run("5 ちょうど1日たって使っても、期限が延びる", func(t *testing.T) {
		f := newFixture(t)

		token, err := f.service.Create(f.ctx, f.user)
		if err != nil {
			t.Fatalf("Create: %v", err)
		}

		// 1日進める
		f.now = f.now.Add(24 * time.Hour)

		if _, err := f.service.Authenticate(f.ctx, token); err != nil {
			t.Fatalf("Authenticate: %v", err)
		}

		got := selectExpiresAt(t, f.ctx, f.pool, f.user)
		want := f.now.Add(30 * 24 * time.Hour)
		if !got.Equal(want) {
			t.Errorf("expires_at = %s, want %s", got, want)
		}
	})

	t.Run("6 1日たっていなければ、使っても期限は変わらない", func(t *testing.T) {
		f := newFixture(t)

		token, err := f.service.Create(f.ctx, f.user)
		if err != nil {
			t.Fatalf("Create: %v", err)
		}
		want := selectExpiresAt(t, f.ctx, f.pool, f.user)

		// 1日の1秒前まで進める
		f.now = f.now.Add(24*time.Hour - time.Second)

		if _, err := f.service.Authenticate(f.ctx, token); err != nil {
			t.Fatalf("Authenticate: %v", err)
		}

		got := selectExpiresAt(t, f.ctx, f.pool, f.user)
		if !got.Equal(want) {
			t.Errorf("expires_at = %s, want %s", got, want)
		}
	})

	t.Run("7 でたらめな文字や、空の文字は、断る", func(t *testing.T) {
		f := newFixture(t)

		// 使える印が1つある中で試す。印を見ずに行を返す間違いにも気づけるようにするため
		if _, err := f.service.Create(f.ctx, f.user); err != nil {
			t.Fatalf("Create: %v", err)
		}

		for _, token := range []string{"でたらめな文字", ""} {
			_, err := f.service.Authenticate(f.ctx, token)
			if !errors.Is(err, ErrSessionNotFound) {
				t.Errorf("Authenticate(%q) error = %v, want %v", token, err, ErrSessionNotFound)
			}
		}
	})

	t.Run("8 期限が切れた印を使っても、期限は延びない", func(t *testing.T) {
		f := newFixture(t)

		token, err := f.service.Create(f.ctx, f.user)
		if err != nil {
			t.Fatalf("Create: %v", err)
		}
		want := selectExpiresAt(t, f.ctx, f.pool, f.user)

		// 30日進める
		f.now = f.now.Add(30 * 24 * time.Hour)

		// 断ることは4で見ているので、ここでは期限だけを見る
		f.service.Authenticate(f.ctx, token)

		got := selectExpiresAt(t, f.ctx, f.pool, f.user)
		if !got.Equal(want) {
			t.Errorf("expires_at = %s, want %s", got, want)
		}
	})

	t.Run("9 利用者が2人いるとき、それぞれの印で、それぞれの利用者が返る", func(t *testing.T) {
		f := newFixture(t)

		users := []string{f.user, insertUser(t, f.ctx, f.pool)}

		// 2人分を作ってから確かめる。1人ずつだと、いちばん新しい印の利用者を返す間違いに気づけない
		var tokens []string
		for _, user := range users {
			token, err := f.service.Create(f.ctx, user)
			if err != nil {
				t.Fatalf("Create: %v", err)
			}
			tokens = append(tokens, token)
		}

		for i, want := range users {
			got, err := f.service.Authenticate(f.ctx, tokens[i])
			if err != nil {
				t.Fatalf("Authenticate: %v", err)
			}
			if got != want {
				t.Errorf("Authenticate = %s, want %s", got, want)
			}
		}
	})

	t.Run("10 同じ利用者で2回作ると、違う印になる", func(t *testing.T) {
		f := newFixture(t)

		first, err := f.service.Create(f.ctx, f.user)
		if err != nil {
			t.Fatalf("Create: %v", err)
		}
		second, err := f.service.Create(f.ctx, f.user)
		if err != nil {
			t.Fatalf("Create: %v", err)
		}

		if first == second {
			t.Errorf("2回とも同じ印になった: %s", first)
		}
	})

	t.Run("11 DB には、渡した印の文字がそのまま入っていない", func(t *testing.T) {
		f := newFixture(t)

		token, err := f.service.Create(f.ctx, f.user)
		if err != nil {
			t.Fatalf("Create: %v", err)
		}

		// 行を丸ごと文字にして読む。どの列に入っていても気づけるようにするため
		var row string
		if err := f.pool.QueryRow(f.ctx, "SELECT sessions::text FROM sessions").Scan(&row); err != nil {
			t.Fatalf("select session: %v", err)
		}
		if strings.Contains(row, token) {
			t.Errorf("印 %s が、DB の行にそのまま入っている: %s", token, row)
		}
	})

	t.Run("12 片方の端末でログアウトしても、もう片方は使える", func(t *testing.T) {
		f := newFixture(t)

		pc, err := f.service.Create(f.ctx, f.user)
		if err != nil {
			t.Fatalf("Create: %v", err)
		}
		phone, err := f.service.Create(f.ctx, f.user)
		if err != nil {
			t.Fatalf("Create: %v", err)
		}

		if err := f.service.Delete(f.ctx, pc); err != nil {
			t.Fatalf("Delete: %v", err)
		}

		if _, err := f.service.Authenticate(f.ctx, phone); err != nil {
			t.Errorf("Authenticate: %v", err)
		}
	})

	t.Run("13 もう無効な印でログアウトしても、エラーにならない", func(t *testing.T) {
		t.Run("ログアウト済み", func(t *testing.T) {
			f := newFixture(t)

			token, err := f.service.Create(f.ctx, f.user)
			if err != nil {
				t.Fatalf("Create: %v", err)
			}
			if err := f.service.Delete(f.ctx, token); err != nil {
				t.Fatalf("Delete: %v", err)
			}

			if err := f.service.Delete(f.ctx, token); err != nil {
				t.Errorf("2回目の Delete: %v", err)
			}
		})

		t.Run("期限切れ", func(t *testing.T) {
			f := newFixture(t)

			token, err := f.service.Create(f.ctx, f.user)
			if err != nil {
				t.Fatalf("Create: %v", err)
			}

			// 30日進める
			f.now = f.now.Add(30 * 24 * time.Hour)

			if err := f.service.Delete(f.ctx, token); err != nil {
				t.Errorf("Delete: %v", err)
			}
		})

		t.Run("でたらめな文字", func(t *testing.T) {
			f := newFixture(t)

			if err := f.service.Delete(f.ctx, "でたらめな文字"); err != nil {
				t.Errorf("Delete: %v", err)
			}
		})
	})

	t.Run("14 DB の失敗は、「ログインしていない」とは別のエラーになる", func(t *testing.T) {
		f := newFixture(t)

		token, err := f.service.Create(f.ctx, f.user)
		if err != nil {
			t.Fatalf("Create: %v", err)
		}

		// 接続を閉じて、DB につながらない状態にする
		f.pool.Close()

		_, err = f.service.Authenticate(f.ctx, token)
		if err == nil || errors.Is(err, ErrSessionNotFound) {
			t.Errorf("Authenticate error = %v, want DB の失敗のエラー", err)
		}
	})
}
