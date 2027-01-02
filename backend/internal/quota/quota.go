// Package quota は、LLM を呼べる回数の上限を守る。
//
// 上限は2つある。1人が1日に呼べる回数と、全員で1か月に呼べる回数。どちらも日本時間で区切る。
// 数えるのは、問いができた回数ではなく、LLM を呼んだ回数。費用は、問いを作れなかったときにもかかるため。
package quota

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/peta-skr/seidoku/backend/internal/db"
)

// 上限に達したときのエラー。errors.Is で見分ける。両方に達しているときは、ErrMonthlyLimit になる。
var (
	// ErrDailyLimit は、その利用者が、今日の分を使い切った。日本時間の0時を過ぎると、また呼べる
	ErrDailyLimit = errors.New("quota: daily limit reached")
	// ErrMonthlyLimit は、全員で、今月の分を使い切った。来月になると、また呼べる
	ErrMonthlyLimit = errors.New("quota: monthly limit reached")
)

const (
	// dailyLimit は、1人が1日に LLM を呼べる回数
	dailyLimit = 3
	// DefaultMonthlyLimit は、全員で1か月に LLM を呼べる回数の、既定の値。
	// 測った費用（1回あたり平均で約0.06ドル）から決めた（ADR 0003）
	DefaultMonthlyLimit = 1400
)

// jst は日本時間。LoadLocation を使わないのは、タイムゾーンのデータがない環境でも動くようにするため。
// 日本には夏時間がないので、いつも9時間のずれでよい
var jst = time.FixedZone("JST", 9*60*60)

// Config は、上限の設定。
type Config struct {
	// MonthlyLimit は、全員で1か月に LLM を呼べる回数。0 なら、だれも呼べない
	MonthlyLimit int64
	// AdminGitHubID は、運営者の GitHub の ID。この人だけは、1日の上限に入れない。0 なら、運営者はいないものとして扱う
	AdminGitHubID int64
}

// Limiter は、LLM を呼んだ回数を DB に残し、上限に達していたら断る。
type Limiter struct {
	pool   *pgxpool.Pool
	now    func() time.Time // 今の時刻を返す。テストでは、決めた時刻を返すものに差し替える
	config Config
}

// NewLimiter は、pool に回数を残す Limiter を返す。now には、ふだんは time.Now を渡す。
func NewLimiter(pool *pgxpool.Pool, now func() time.Time, config Config) *Limiter {
	return &Limiter{
		pool:   pool,
		now:    now,
		config: config,
	}
}

// Check は、userID の利用者が、今 LLM を呼べるかを確かめる。回数は数えない。
// 呼べるなら nil、上限に達していたら ErrDailyLimit か ErrMonthlyLimit を返す。
//
// 記事を取りに行く前に、断ると分かっている人を断るために使う。
// 確かめたあとに、別の登録が先に残りを使うことがあるので、LLM を呼ぶ直前には Take を使う。
func (l *Limiter) Check(ctx context.Context, userID string) error {
	var user pgtype.UUID
	if err := user.Scan(userID); err != nil {
		return fmt.Errorf("check quota: %w", err)
	}

	return l.check(ctx, db.New(l.pool), user, l.now())
}

// Take は、userID の利用者が LLM を1回呼ぶことを、DB に残す。LLM を呼ぶ直前に使う。
// 上限に達していたら、何も残さずに ErrDailyLimit か ErrMonthlyLimit を返す。
//
// nil 以外が返ったときは、LLM を呼ばない。DB の失敗で残せなかったときも、数えられないまま呼ぶことになるため。
// 残した1回は、そのあと問いを作れなくても、取り消さない。
func (l *Limiter) Take(ctx context.Context, userID string) error {
	var user pgtype.UUID
	if err := user.Scan(userID); err != nil {
		return fmt.Errorf("take quota: %w", err)
	}

	tx, err := l.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("take quota: %w", err)
	}
	defer tx.Rollback(ctx) // Commit したあとは、何もしない

	// 数えてから入れるまでを、1人ずつ順番に通す。LLM を呼ぶのは外に出てからなので、待つのは一瞬で済む
	q := db.New(tx)
	if err := q.LockLLMCalls(ctx); err != nil {
		return fmt.Errorf("take quota: %w", err)
	}

	now := l.now() // 数える時刻と残す時刻がずれないように、1回だけ取る
	if err := l.check(ctx, q, user, now); err != nil {
		return err
	}

	param := db.InsertLLMCallParams{
		UserID:   user,
		CalledAt: pgtype.Timestamptz{Time: now, Valid: true},
	}
	if err := q.InsertLLMCall(ctx, param); err != nil {
		return fmt.Errorf("take quota: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("take quota: %w", err)
	}
	return nil
}

// check は、now の時点で user が LLM を呼べるかを、q で数えて確かめる。
func (l *Limiter) check(ctx context.Context, q *db.Queries, user pgtype.UUID, now time.Time) error {
	dayStart, monthStart := periodStarts(now)

	count, err := q.CountLLMCalls(ctx, db.CountLLMCallsParams{
		UserID:     user,
		DayStart:   pgtype.Timestamptz{Time: dayStart, Valid: true},
		MonthStart: pgtype.Timestamptz{Time: monthStart, Valid: true},
	})
	if err != nil {
		return fmt.Errorf("count llm calls: %w", err)
	}

	// 月の上限を先に見る。両方に達した人に、明日また登録できると伝えないため
	if count.EveryoneThisMonth >= l.config.MonthlyLimit {
		return ErrMonthlyLimit
	}
	if count.UserToday < dailyLimit {
		return nil
	}

	admin, err := l.isAdmin(ctx, q, user)
	if err != nil {
		return err
	}
	if !admin {
		return ErrDailyLimit
	}
	return nil
}

// isAdmin は、user が運営者かを返す。
// GitHub のユーザー名ではなく ID で見分けるのは、名前は変えられ、空いた名前を別の人が取れるため。
func (l *Limiter) isAdmin(ctx context.Context, q *db.Queries, user pgtype.UUID) (bool, error) {
	if l.config.AdminGitHubID == 0 {
		return false, nil
	}

	githubID, err := q.GetUserGitHubID(ctx, user)
	if err != nil {
		return false, fmt.Errorf("get github id: %w", err)
	}
	return githubID == l.config.AdminGitHubID, nil
}

// periodStarts は、now が入る日と月の始まりを、日本時間で返す。
func periodStarts(now time.Time) (day, month time.Time) {
	y, m, d := now.In(jst).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, jst), time.Date(y, m, 1, 0, 0, 0, 0, jst)
}
