// Package session は、ログインの状態を DB に持ち、ブラウザから来た印がだれのものかを確かめる。
//
// 印は、推測できない長い文字列で、ブラウザが Cookie で持つ。
// DB には、印のハッシュだけを置く。DB の中身がもれても、なりすませないようにするため。
package session

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/peta-skr/seidoku/backend/internal/db"
)

// ErrSessionNotFound は、渡された印で使えるログインの状態がない。errors.Is で見分ける。
//
// 期限切れ、ログアウト済み、でたらめな文字の、どれでもこれになる。
// 理由を分けて返すと、その印が前は本物だったことを教えてしまうため。
var ErrSessionNotFound = errors.New("session: not found")

// Service は、ログインの状態についての処理をまとめる。
type Service struct {
	pool *pgxpool.Pool
	now  func() time.Time // 今の時刻を返す。テストでは、決めた時刻を返すものに差し替える
}

// NewService は、pool を使う Service を返す。now には、ふだんは time.Now を渡す。
func NewService(pool *pgxpool.Pool, now func() time.Time) *Service {
	return &Service{
		pool: pool,
		now:  now,
	}
}

const (
	day      = 24 * time.Hour
	lifetime = 30 * day // 最後に使ってから、ログインが続く長さ
)

// Create は、userID の利用者のログインの状態を作り、ブラウザに渡す印を返す。
//
// DB にはハッシュしか残らないので、印をあとから取り出すことはできない。
// 同じ利用者で何回呼んでも、前の印は使えるまま残る。端末ごとにログインできるようにするため。
func (s *Service) Create(ctx context.Context, userID string) (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("create session: %w", err)
	}

	// Cookie に入れられる文字に直す。元に戻せるので、これが印そのもの
	token := base64.RawURLEncoding.EncodeToString(b)

	var user pgtype.UUID
	if err := user.Scan(userID); err != nil {
		return "", fmt.Errorf("create session: %w", err)
	}

	param := db.InsertSessionParams{
		TokenHash: hashToken(token),
		UserID:    user,
		ExpiresAt: pgtype.Timestamptz{Time: s.now().Add(lifetime), Valid: true},
	}
	if err := db.New(s.pool).InsertSession(ctx, param); err != nil {
		return "", fmt.Errorf("create session: %w", err)
	}

	return token, nil
}

// Authenticate は、token の印でログインしている利用者の ID を返す。
//
// 最後に期限を延ばしてから1日以上たっていれば、期限を今から30日後に延ばす。
// 確かめるだけの名前だが、DB に書き込むことがある。
//
// 使える印でなければ、ErrSessionNotFound を返す。DB の失敗は、それとは別のエラーで返す。
func (s *Service) Authenticate(ctx context.Context, token string) (string, error) {
	tokenHash := hashToken(token)
	now := s.now() // 比べる時刻と延ばす時刻がずれないように、1回だけ取る

	param := db.GetSessionParams{
		TokenHash: tokenHash,
		Now:       pgtype.Timestamptz{Time: now, Valid: true},
	}

	q := db.New(s.pool)
	session, err := q.GetSession(ctx, param)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrSessionNotFound
		}
		return "", fmt.Errorf("authenticate session: %w", err)
	}

	// 期限は、最後に延ばした時刻の30日後に決めている。逆に30日を引くと、その時刻が分かる
	lastExtended := session.ExpiresAt.Time.Add(-lifetime)
	if !now.Before(lastExtended.Add(day)) {
		extendParam := db.ExtendSessionParams{
			TokenHash: tokenHash,
			ExpiresAt: pgtype.Timestamptz{Time: now.Add(lifetime), Valid: true},
		}
		extended, err := q.ExtendSession(ctx, extendParam)
		if err != nil {
			return "", fmt.Errorf("authenticate session: %w", err)
		}
		// GetSession で見つけてから、ここまでの間にログアウトされた
		if extended == 0 {
			return "", ErrSessionNotFound
		}
	}

	return session.UserID.String(), nil
}

// Delete は、token の印を使えなくする。同じ利用者の、ほかの端末のログインは残る。
//
// もう無効な印や、でたらめな文字でも、nil を返す。どの場合も、ログアウトした状態になっているため。
// エラーを返すのは、DB の失敗だけ。
func (s *Service) Delete(ctx context.Context, token string) error {
	tokenHash := hashToken(token)

	q := db.New(s.pool)
	err := q.DeleteSession(ctx, tokenHash)
	if err != nil {
		return fmt.Errorf("delete session: %w", err)
	}

	return nil
}

// hashToken は、DB に置く形にした印を返す。
// 印は長い乱数で、総当たりでは見つからないので、パスワードのように遅いハッシュを使わなくてよい。
func hashToken(token string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(token)))
}
