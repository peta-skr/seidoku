// Package login は、GitHub でログインした人が、seidoku のどの利用者かを決める。
//
// ログインしたあとの状態（ブラウザに渡す印）は、internal/session が扱う。
package login

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/peta-skr/seidoku/backend/internal/db"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/github"
)

// githubTimeout は、GitHub に1回聞くときの時間切れ。
const githubTimeout = 10 * time.Second

// Service は、ログインについての処理をまとめる。
type Service struct {
	pool *pgxpool.Pool
	// githubURL は、ログインした人がだれかを聞く先。テストでは、偽のサーバーにする
	githubURL string
	// oauth は、コードをアクセストークンと引き換えるための設定
	oauth *oauth2.Config
	// client は、GitHub に聞くときに使う。時間切れが付いている
	client *http.Client
}

// NewService は、pool を使う Service を返す。
// clientID と clientSecret は、GitHub に seidoku を登録したときにもらうもの。
// redirectURL は、GitHub の画面が終わったあとに戻ってくる URL。GitHub に登録したものと同じにする。
func NewService(pool *pgxpool.Pool, clientID, clientSecret, redirectURL string) *Service {
	// GitHub は、clientID と clientSecret を本文で受け取る。
	// 教えておかないと、ライブラリは送り方を探るために、失敗したときにもう一度送る
	endpoint := github.Endpoint
	endpoint.AuthStyle = oauth2.AuthStyleInParams

	return &Service{
		pool:      pool,
		githubURL: githubUserURL,
		// Scopes は入れない。入れなければ、GitHub に何の許可も求めない
		oauth: &oauth2.Config{
			ClientID:     clientID,
			ClientSecret: clientSecret,
			Endpoint:     endpoint,
			// 入れておくと、GitHub の画面へ送るときと、コードを引き換えるときの両方に付く
			RedirectURL: redirectURL,
		},
		client: &http.Client{
			Timeout: githubTimeout,
		},
	}
}

// findOrCreateUser は、GitHub の ID が githubID の利用者の ID を返す。いなければ、新しく作る。
//
// 前に来た人かは、githubID だけで見分ける。userName は GitHub のユーザー名で、あとから変わることがある。
// 前に来た人のユーザー名が変わっていたら、新しいものに書き換える。
func (s *Service) findOrCreateUser(ctx context.Context, githubID int64, userName string) (string, error) {

	q := db.New(s.pool)

	param := db.UpsertUserParams{
		GithubID:    githubID,
		GithubLogin: userName,
	}
	id, err := q.UpsertUser(ctx, param)
	if err != nil {
		return "", fmt.Errorf("find or create user: %w", err)
	}

	return id.String(), nil
}

// Login は、GitHub から戻ってきた人が、seidoku のどの利用者かを決めて、その ID を返す。
// 初めての人なら、利用者を新しく作る。
//
// code は、GitHub が戻る URL に付けたもの。verifier は、ログインのボタンを押したときに作った PKCE の文字列。
// 合言葉が合うかは、呼ぶ前に確かめておく。アクセストークンは、ここで使い終わり、どこにも保存しない。
func (s *Service) Login(ctx context.Context, code, verifier string) (string, error) {
	accessToken, err := s.exchangeCode(ctx, code, verifier)
	if err != nil {
		return "", err
	}

	githubID, githubName, err := s.fetchGithubUser(ctx, accessToken)
	if err != nil {
		return "", err
	}

	id, err := s.findOrCreateUser(ctx, githubID, githubName)
	if err != nil {
		return "", err
	}

	return id, nil
}

// AuthURL は、ログインのボタンを押した人を送る、GitHub の画面の URL を返す。
//
// state は合言葉で、GitHub が戻る URL にそのまま付けて返す。verifier は PKCE の文字列で、URL にはハッシュだけを入れる。
func (s *Service) AuthURL(state, verifier string) string {
	return s.oauth.AuthCodeURL(state, oauth2.S256ChallengeOption(verifier))
}
