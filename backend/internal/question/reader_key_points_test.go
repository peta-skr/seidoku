package question

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/peta-skr/seidoku/backend/internal/testdb"
)

// keyPointsTestQuestion は、テストで DB に入れる問い1つ。要点と引用は、書いた順に入れる。
type keyPointsTestQuestion struct {
	position  int
	keyPoints []keyPointsTestKeyPoint
	evidence  []keyPointsTestEvidence
}

type keyPointsTestKeyPoint struct {
	position int
	body     string
}

// keyPointsTestEvidence の supports は、引用が支える要点の番号（keyPointsTestKeyPoint の position）。
type keyPointsTestEvidence struct {
	quote    string
	heading  string
	supports []int
}

// ListKeyPointsByArticle が、要点と根拠を、問いごと、要点ごとにまとめて返すことを確かめる。
//
// テストケースの一覧は Issue #28 の12月22日のコメントにある。サブテストの名前の先頭の番号は、その一覧の番号。
// SaveQuestions を使わずに SQL で入れるのは、番号と逆の順に入れるため（SaveQuestions は、番号の順に入れる）。
// 要点と引用の文は自作。
func TestReaderListKeyPointsByArticle(t *testing.T) {
	ctx := t.Context()
	pool := testdb.New(t)

	// どのケースでも、記事を全部入れておく。記事が1つしかないと、
	// WHERE が抜けていてもテストが通ってしまうため。
	articleA := insertReaderTestArticle(t, ctx, pool, "a")
	articleB := insertReaderTestArticle(t, ctx, pool, "b")
	// まだ問いを作っていない記事
	articleEmpty := insertReaderTestArticle(t, ctx, pool, "empty")
	// 問いを作れなかった記事
	articleFailed := insertReaderTestArticle(t, ctx, pool, "failed")
	if err := SaveFailureReason(ctx, pool, articleFailed, saveTestReason); err != nil {
		t.Fatalf("SaveFailureReason: %v", err)
	}

	// A の問いと要点は、番号の順に入れる
	idsA := insertKeyPointsTestQuestions(t, ctx, pool, articleA, []keyPointsTestQuestion{
		{
			// 要点1に、引用が2つ
			position: 1,
			keyPoints: []keyPointsTestKeyPoint{
				{position: 1, body: "読み取りは、書き込みを待たない"},
				{position: 2, body: "書き込みも、読み取りを待たない"},
			},
			evidence: []keyPointsTestEvidence{
				{quote: "引用ア：読み取りは古い版を見るので、待ちません。", heading: "版を分ける", supports: []int{1}},
				{quote: "引用イ：書き込みの途中でも、読み取りは進みます。", heading: "待ちが起きない理由", supports: []int{1}},
				{quote: "引用ウ：読んでいる行にも、新しい版を足せます。", heading: "版を分ける", supports: []int{2}},
			},
		},
		{
			// 引用エが、要点を2つ支える
			position: 2,
			keyPoints: []keyPointsTestKeyPoint{
				{position: 1, body: "更新しても、古い版が残る"},
				{position: 2, body: "使われなくなった版は、あとで片付ける"},
			},
			evidence: []keyPointsTestEvidence{
				{quote: "引用エ：古い版は残り、使われなくなってから片付けられます。", heading: "古い版の片付け", supports: []int{1, 2}},
				{quote: "引用オ：片付けは、裏で定期的に動きます。", heading: "古い版の片付け", supports: []int{2}},
			},
		},
		{
			// 引用カは、見出しがない
			position: 3,
			keyPoints: []keyPointsTestKeyPoint{
				{position: 1, body: "同じ行への書き込みどうしは、待つ"},
			},
			evidence: []keyPointsTestEvidence{
				{quote: "引用カ：同じ行を2つの処理が書き換えるときは、あとの処理が待ちます。", heading: "", supports: []int{1}},
			},
		},
	})

	// B の問いと要点は、番号と逆の順に入れる。番号も、続いていない値にする。
	// 入れた順や ID の順ではなく、番号の順に返ることを見るため
	idsB := insertKeyPointsTestQuestions(t, ctx, pool, articleB, []keyPointsTestQuestion{
		{
			position: 5,
			keyPoints: []keyPointsTestKeyPoint{
				{position: 6, body: "B の問い5の要点6"},
				{position: 3, body: "B の問い5の要点3"},
				{position: 1, body: "B の問い5の要点1"},
			},
			evidence: []keyPointsTestEvidence{
				{quote: "B の問い5の引用", heading: "B の見出し", supports: []int{6, 3, 1}},
			},
		},
		{
			position:  4,
			keyPoints: []keyPointsTestKeyPoint{{position: 1, body: "B の問い4の要点1"}},
			evidence:  []keyPointsTestEvidence{{quote: "B の問い4の引用", heading: "B の見出し", supports: []int{1}}},
		},
		{
			position:  2,
			keyPoints: []keyPointsTestKeyPoint{{position: 1, body: "B の問い2の要点1"}},
			evidence:  []keyPointsTestEvidence{{quote: "B の問い2の引用", heading: "B の見出し", supports: []int{1}}},
		},
	})

	reader := NewReader(pool)

	t.Run("1, 3, 9, 10, 11 問いごとに、要点と引用が、番号の順に返る", func(t *testing.T) {
		got, err := reader.ListKeyPointsByArticle(ctx, articleA)
		if err != nil {
			t.Fatalf("ListKeyPointsByArticle(A): %v", err)
		}

		// 全体を比べるので、もう片方の記事（B）の分が混ざっていないこと（3）も、
		// 同じ要点が2回出ていないことも、ここで分かる
		want := []QuestionKeyPoints{
			{
				QuestionID: idsA[0],
				KeyPoints: []KeyPoint{
					{
						// 9 1つの要点に、引用が2つ
						Body: "読み取りは、書き込みを待たない",
						Evidence: []EvidenceQuote{
							{Quote: "引用ア：読み取りは古い版を見るので、待ちません。", Heading: "版を分ける"},
							{Quote: "引用イ：書き込みの途中でも、読み取りは進みます。", Heading: "待ちが起きない理由"},
						},
					},
					{
						Body: "書き込みも、読み取りを待たない",
						Evidence: []EvidenceQuote{
							{Quote: "引用ウ：読んでいる行にも、新しい版を足せます。", Heading: "版を分ける"},
						},
					},
				},
			},
			{
				QuestionID: idsA[1],
				KeyPoints: []KeyPoint{
					{
						// 10 引用エは、2つの要点の両方に入る
						Body: "更新しても、古い版が残る",
						Evidence: []EvidenceQuote{
							{Quote: "引用エ：古い版は残り、使われなくなってから片付けられます。", Heading: "古い版の片付け"},
						},
					},
					{
						Body: "使われなくなった版は、あとで片付ける",
						Evidence: []EvidenceQuote{
							{Quote: "引用エ：古い版は残り、使われなくなってから片付けられます。", Heading: "古い版の片付け"},
							{Quote: "引用オ：片付けは、裏で定期的に動きます。", Heading: "古い版の片付け"},
						},
					},
				},
			},
			{
				QuestionID: idsA[2],
				KeyPoints: []KeyPoint{
					{
						// 11 見出しのない引用は、見出しが空文字
						Body: "同じ行への書き込みどうしは、待つ",
						Evidence: []EvidenceQuote{
							{Quote: "引用カ：同じ行を2つの処理が書き換えるときは、あとの処理が待ちます。", Heading: ""},
						},
					},
				},
			},
		}
		if sortEvidenceQuotes(got); !reflect.DeepEqual(got, want) {
			t.Errorf("ListKeyPointsByArticle(A):\n got %+v\nwant %+v", got, want)
		}
	})

	t.Run("2, 12 番号と逆の順に入れた問いと要点も、番号の順に返る", func(t *testing.T) {
		got, err := reader.ListKeyPointsByArticle(ctx, articleB)
		if err != nil {
			t.Fatalf("ListKeyPointsByArticle(B): %v", err)
		}

		// 期待する並びは、入れた順の逆
		quote5 := []EvidenceQuote{{Quote: "B の問い5の引用", Heading: "B の見出し"}}
		want := []QuestionKeyPoints{
			{
				QuestionID: idsB[2],
				KeyPoints:  []KeyPoint{{Body: "B の問い2の要点1", Evidence: []EvidenceQuote{{Quote: "B の問い2の引用", Heading: "B の見出し"}}}},
			},
			{
				QuestionID: idsB[1],
				KeyPoints:  []KeyPoint{{Body: "B の問い4の要点1", Evidence: []EvidenceQuote{{Quote: "B の問い4の引用", Heading: "B の見出し"}}}},
			},
			{
				QuestionID: idsB[0],
				KeyPoints: []KeyPoint{
					{Body: "B の問い5の要点1", Evidence: quote5},
					{Body: "B の問い5の要点3", Evidence: quote5},
					{Body: "B の問い5の要点6", Evidence: quote5},
				},
			},
		}
		if sortEvidenceQuotes(got); !reflect.DeepEqual(got, want) {
			t.Errorf("ListKeyPointsByArticle(B):\n got %+v\nwant %+v", got, want)
		}
	})

	// 問いがないときは、エラーにせず、空の配列を返す。nil ではない（ListByArticle と同じ）
	emptyTests := []struct {
		name      string
		articleID string
	}{
		{name: "4 まだ問いを作っていない記事は、空の配列を返す", articleID: articleEmpty},
		{name: "5 問いを作れなかった記事は、空の配列を返す", articleID: articleFailed},
		{name: "6 DB にない記事の ID は、空の配列を返す", articleID: unknownArticleID},
		{name: "7 UUID として読めない ID は、空の配列を返す", articleID: "not-a-uuid"},
	}
	for _, tt := range emptyTests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := reader.ListKeyPointsByArticle(ctx, tt.articleID)
			if err != nil {
				t.Fatalf("ListKeyPointsByArticle(%q): %v", tt.articleID, err)
			}
			if got == nil {
				t.Errorf("ListKeyPointsByArticle(%q) = nil, want 空の配列", tt.articleID)
			}
			if len(got) != 0 {
				t.Errorf("ListKeyPointsByArticle(%q) = %+v, want 空の配列", tt.articleID, got)
			}
		})
	}
}

// sortEvidenceQuotes は、要点ごとに、引用を文の順に並べ替える。
// 引用の並びには意味がなく、ID（乱数）の順に返るので、比べる前にそろえる。
func sortEvidenceQuotes(questions []QuestionKeyPoints) {
	for _, q := range questions {
		for _, kp := range q.KeyPoints {
			slices.SortFunc(kp.Evidence, func(a, b EvidenceQuote) int {
				return strings.Compare(a.Quote, b.Quote)
			})
		}
	}
}

// insertKeyPointsTestQuestions は、articleID の記事に、questions を、要点と引用ごと、渡された順に入れる。
// 入れた問いの ID を、渡された順のまま返す。
func insertKeyPointsTestQuestions(t *testing.T, ctx context.Context, pool *pgxpool.Pool, articleID string, questions []keyPointsTestQuestion) []string {
	t.Helper()

	// 値を1つ返す INSERT を流して、入れた行の ID を返す
	insert := func(sql string, args ...any) string {
		t.Helper()
		var id string
		if err := pool.QueryRow(ctx, sql, args...).Scan(&id); err != nil {
			t.Fatalf("insert: %v\nSQL: %s\n値: %v", err, sql, args)
		}
		return id
	}

	questionIDs := make([]string, 0, len(questions))
	for _, q := range questions {
		questionID := insert(
			"INSERT INTO questions (article_id, position, body) VALUES ($1, $2, '問い') RETURNING id::text",
			articleID, q.position)
		questionIDs = append(questionIDs, questionID)

		keyPointIDs := map[int]string{} // 要点の番号 → ID
		for _, kp := range q.keyPoints {
			keyPointIDs[kp.position] = insert(
				"INSERT INTO key_points (question_id, position, body) VALUES ($1, $2, $3) RETURNING id::text",
				questionID, kp.position, kp.body)
		}

		for _, e := range q.evidence {
			quoteID := insert(
				"INSERT INTO evidence_quotes (question_id, quote, heading) VALUES ($1, $2, $3) RETURNING id::text",
				questionID, e.quote, e.heading)
			for _, n := range e.supports {
				insert(
					`INSERT INTO evidence_key_points (question_id, evidence_quote_id, key_point_id)
					 VALUES ($1, $2, $3) RETURNING key_point_id::text`,
					questionID, quoteID, keyPointIDs[n])
			}
		}
	}
	return questionIDs
}
