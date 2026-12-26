package httpapi

import "net/http"

// phase1UserID は、フェーズ1のただ1人の利用者の ID。
// 同じ ID の行を、マイグレーション（00004_create_question_answers.sql）が users に入れている。
const phase1UserID = "00000000-0000-4000-8000-000000000001"

// currentUserID は、r を送ってきた利用者の ID を返す。
// 今はログインがないので、いつも同じ利用者になる。ログインを足すときは、ここだけを差し替える。
func currentUserID(r *http.Request) string {
	return phase1UserID
}
