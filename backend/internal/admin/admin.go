// Package admin は、利用者が運営者かどうかを見分ける。
package admin

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/peta-skr/seidoku/backend/internal/db"
)

// Checker は、利用者が運営者かどうかを見分ける。何も入れない Checker{} では、だれも運営者にならない。
//
// GitHub のユーザー名ではなく ID で見分けるのは、名前は変えられ、空いた名前を別の人が取れるため。
type Checker struct {
	githubID int64
}

// NewChecker は、GitHub の ID が githubID の利用者を、運営者とみなす Checker を返す。0 なら、だれも運営者にならない。
func NewChecker(githubID int64) Checker {
	return Checker{githubID: githubID}
}

// IsAdmin は、userID の利用者が運営者なら true を返す。
// userID の利用者が DB にいないときは、エラーを返す。
//
// q を受け取るのは、トランザクションの中からも使えるようにするため。
// 中で別の接続を取りに行くと、接続が足りないときに、互いを待って止まってしまう。
func (c Checker) IsAdmin(ctx context.Context, q *db.Queries, userID pgtype.UUID) (bool, error) {
	if c.githubID == 0 {
		return false, nil
	}

	githubID, err := q.GetUserGitHubID(ctx, userID)
	if err != nil {
		return false, fmt.Errorf("get github id: %w", err)
	}
	return githubID == c.githubID, nil
}
