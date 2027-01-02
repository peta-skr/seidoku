package login

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"golang.org/x/oauth2"
)

const (
	githubUserURL   = "https://api.github.com/user"
	githubUserAgent = "seidoku/0.1 (+https://github.com/peta-skr/seidoku)"
)

// githubUser は、GitHub の返事のうち、seidoku が使う項目。ほかの項目は、読むときに捨てる。
type githubUser struct {
	ID    int64  `json:"id"`
	Login string `json:"login"`
}

// fetchGithubUser は、accessToken の持ち主がだれかを GitHub に聞いて、GitHub の ID とユーザー名を返す。
//
// ID が分からないときは、必ずエラーを返す。分からないまま返すと、そうなった人が全員、同じ利用者になってしまう。
func (s *Service) fetchGithubUser(ctx context.Context, accessToken string) (int64, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.githubURL, nil)
	if err != nil {
		return 0, "", fmt.Errorf("fetch github user: %w", err)
	}

	req.Header.Set("User-Agent", githubUserAgent)
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2026-03-10")

	resp, err := s.client.Do(req)
	if err != nil {
		return 0, "", fmt.Errorf("fetch github user: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return 0, "", fmt.Errorf("fetch github user: status = %d, want 200", resp.StatusCode)
	}

	var user githubUser
	if err := json.NewDecoder(resp.Body).Decode(&user); err != nil {
		return 0, "", fmt.Errorf("fetch github user: decode response: %w", err)
	}

	// 返事に id がなくても、Decode はエラーにせず、0 のままにする
	if user.ID == 0 {
		return 0, "", errors.New("fetch github user: response has no id")
	}

	return user.ID, user.Login, nil
}

// exchangeCode は、GitHub が戻る URL に付けた code を、アクセストークンと引き換える。
//
// verifier は、ログインのボタンを押したときに作った PKCE の文字列。GitHub は、そのとき渡したハッシュと合うかを確かめ、
// 合わなければ断る。ほかの人の code を混ぜられても、ここで止まる。
func (s *Service) exchangeCode(ctx context.Context, code, verifier string) (string, error) {
	// 渡さないと、ライブラリは時間切れのない http.Client を使う
	ctx = context.WithValue(ctx, oauth2.HTTPClient, s.client)
	token, err := s.oauth.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		// このエラーの文には、GitHub の返事の本文が丸ごと入ることがある。
		// アクセストークンがログに残らないように、元のエラーは包まず、ステータスとエラーの種類だけを伝える
		var retrieveErr *oauth2.RetrieveError
		if errors.As(err, &retrieveErr) {
			return "", fmt.Errorf("exchange code: status = %d, error = %q", retrieveErr.Response.StatusCode, retrieveErr.ErrorCode)
		}
		return "", fmt.Errorf("exchange code: %w", err)
	}

	return token.AccessToken, nil
}
