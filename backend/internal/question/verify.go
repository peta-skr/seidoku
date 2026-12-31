package question

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
)

// VerifiedQuestion は検証に通った問い1つ。
// 中身は Question と同じ。保存は、この型だけを受け取る。
// 順番の番号は持たない。配列の並びが問いの順番を表し、番号は保存が前から振る。
type VerifiedQuestion struct {
	// Body は、問いの文
	Body string
	// KeyPoints は、答えの要点。minKeyPoints〜maxKeyPoints 個ある
	KeyPoints []string
	// Evidence は、根拠の引用。どの要点にも、支える引用が1つ以上ある
	Evidence []Evidence
}

// DiscardReason は、検証で問いを捨てた理由の種類。
// 捨てる決まり1つにつき、種類が1つある。
type DiscardReason int

const (
	DiscardBlankText           DiscardReason = iota + 1 // 問いの文、要点、引用のどれかが、空文字か空白だけ
	DiscardKeyPointCount                                // 要点が2〜3個でない
	DiscardSupportsOutOfRange                           // supports の番号が、1より小さいか、要点の数より大きい
	DiscardSupportsDuplicated                           // supports に同じ番号が2回ある
	DiscardKeyPointUnsupported                          // どの引用にも支えられていない要点がある
	DiscardQuoteNotFound                                // 引用が、本文にない（文字の幅だけの違いは、同じとみなす。foldWidth）
	DiscardURLFound                                     // 問いの文か要点に、URL が入っている
	DiscardEmailFound                                   // 問いの文か要点に、メールアドレスが入っている
)

// DiscardedQuestion は、検証で捨てた問い1つの記録。
// DB には残さない。呼ぶ側が、ログに出すのに使う。
type DiscardedQuestion struct {
	// Index は、LLM が返した問いの並びの、何番目か。0始まりで、LLMResult.Questions の添え字と同じ
	Index int
	// Body は、捨てた問いの文
	Body string
	// Reason は、捨てた理由。2つ以上の決まりに当たった問いでも、最初に当たった1つだけを入れる
	Reason DiscardReason
}

// VerifyResult は、検証の結果。
// 「検証を通った問いが minQuestions 以上ある」か「問いを作れなかった」の、どちらかを表す。
// どちらなのかは、FailureReason が空かどうかで見分ける。
type VerifyResult struct {
	// Questions は、検証を通った問い。問いを作れなかったときは、返さない
	Questions []VerifiedQuestion
	// Discarded は、捨てた問いの記録。問いを作れたときにも、作れなかったときにも入る
	Discarded []DiscardedQuestion
	// FailureReason は、問いを作れなかった理由。記事に残して、登録した人にそのまま見せる。
	// 問いを作れたときは、空文字
	FailureReason string
}

// positionedQuestion は、検証を通った問いと、その問いの本文での位置の組。
// Verify が、問いを本文の順に並べるあいだだけ使う。
// 位置は、並べるのにしか使わないので、VerifiedQuestion には持たせず、この型も Verify の外に出さない。
type positionedQuestion struct {
	// question は、検証を通った問い
	question VerifiedQuestion
	// pos は、問いの引用のうち、本文のいちばん前にあるものの位置。
	// 文字の幅をそろえた本文での、バイトの位置。元の本文での位置とは、ずれることがある。
	// 前後の順は変わらないので、大小を比べて、並べるのにだけ使う
	pos int
}

const (
	// minQuestions は、記事を登録できたとするのに要る、問いの数
	minQuestions = 2
	// minKeyPoints と maxKeyPoints は、問い1つが持つ要点の数の、下と上の限り
	minKeyPoints = 2
	maxKeyPoints = 3
	// defaultFailureReason は、問いが minQuestions に届かず、LLM も理由を返さなかったときに、記事に残す文
	defaultFailureReason = "この記事からは、問いを2つ以上作れませんでした。"
)

// String は、ログに出すための短い名前を返す。
func (r DiscardReason) String() string {
	switch r {
	case DiscardBlankText:
		return "blank text"
	case DiscardKeyPointCount:
		return "key point count"
	case DiscardSupportsOutOfRange:
		return "supports out of range"
	case DiscardSupportsDuplicated:
		return "supports duplicated"
	case DiscardKeyPointUnsupported:
		return "key point unsupported"
	case DiscardQuoteNotFound:
		return "quote not found"
	case DiscardURLFound:
		return "url found"
	case DiscardEmailFound:
		return "email found"
	default:
		return "unknown"
	}
}

// Verify は、LLM が返した問いの候補を確かめ、通った問いだけを、本文（content）に出てくる順に並べて返す。
//
// 形の決まりから外れた問い、URL かメールアドレスが入った問い、引用が本文にない問いは、
// 問いごと捨てて、Discarded に記録する。
// 2つ以上の決まりに当たった問いは、最初に当たった1つだけを記録する。
// 見出しが本文にない引用と、見出しが空白だけの引用は、見出しを空文字にして、問いは残す。
// これは、Discarded には記録しない。
//
// 残った問いの引用と見出しは、LLM が返した文字ではなく、本文のほうの文字にする。
// 残った問いは、問いごとに、本文のいちばん前にある引用の位置で並べる。
// 位置が同じ問いは、LLM が返した順のままにする。
//
// 残った問いが minQuestions に届かなければ、FailureReason に理由を入れ、問いは返さない。
// 理由には、LLM が返した理由があればそれを、なければ defaultFailureReason を使う。
//
// llmResult は書き換えない。ログは出さない。捨てた記録をログに出すのは、呼ぶ側。
func Verify(llmResult LLMResult, content string) VerifyResult {
	var verified []VerifiedQuestion
	var discarded []DiscardedQuestion
	var positioned []positionedQuestion

	for i, q := range llmResult.Questions {
		reason := checkShape(q)
		pos := -1
		if reason == 0 {
			reason, pos, q = checkQuotes(q, content)
		}

		if reason == 0 {
			q = alignHeadings(q, content)
		}

		if reason == 0 {
			positioned = append(positioned, positionedQuestion{question: VerifiedQuestion(q), pos: pos})
		} else {
			discarded = append(discarded, DiscardedQuestion{Index: i, Body: q.Body, Reason: reason})
		}
	}

	// 本文に出てくる順に並べる。
	// 位置が同じ問いは、LLM が返した順のままにするので、元の並びを保つ SortStableFunc を使う
	slices.SortStableFunc(positioned, func(a, b positionedQuestion) int {
		return cmp.Compare(a.pos, b.pos)
	})

	for _, p := range positioned {
		verified = append(verified, p.question)
	}

	// 残った問いが足りなければ、問いは返さず、作れなかった理由を返す
	var failureReason string
	if len(verified) < minQuestions {
		verified = nil
		failureReason = strings.TrimSpace(llmResult.NotGeneratedReason)
		if failureReason == "" {
			failureReason = defaultFailureReason
		}
	}

	return VerifyResult{
		Questions:     verified,
		Discarded:     discarded,
		FailureReason: failureReason,
	}
}

// schemeURLPattern は、http:// か https:// に続きがあるものを見つける。
// 「://」のすぐあとが、半角の英数字かハイフンなら、続きがあるとみなす。
// ドットの付いた名前かどうかは見ないので、localhost や IP アドレスも見つける。
// 空白や日本語が続くもの（「http://とhttps://の違い」など）は、見つけない。
var schemeURLPattern = regexp.MustCompile(
	`(?i)https?://[a-z0-9-]`,
)

// wwwURLPattern は、www. で始まる名前（www.example.com など）を見つける。
// 「example.com」のような名前だけのものは、見つけない。
// 「ASP.NET」のような技術の名前と見分けられず、正当な問いまで捨ててしまうため。
var wwwURLPattern = regexp.MustCompile(
	`(?i)www\.([a-z0-9-]+\.)+[a-z]{2,}\b`,
)

// emailPattern は、メールアドレス（win@example.com など）を見つける。
// @ の前に名前がないもの（「@Override」など）は、見つけない。
// git@github.com のような、接続先の書き方も見つける。
var emailPattern = regexp.MustCompile(
	`(?i)[a-z0-9._%+-]+@([a-z0-9-]+\.)+[a-z]{2,}`,
)

// checkShape は、問い1つが形の決まりを守っているかを確かめる。
// 決まりは上から順に確かめ、最初に当たった決まりの種類を返す。
// どの決まりにも当たらなければ、0 を返す。0 は、どの種類でもない値。
//
// 順番には意味がある。支える引用のない要点を探すところは、supports の番号を添え字に使うので、
// 番号が範囲の中にあることを、先に確かめておく。
func checkShape(q Question) DiscardReason {
	keyPointCount := len(q.KeyPoints)

	// 問いの文が、空文字か空白だけ
	if strings.TrimSpace(q.Body) == "" {
		return DiscardBlankText
	}

	// 問いの文に URL が含まれている
	if containsURL(q.Body) {
		return DiscardURLFound
	}

	// 問いの文にメールアドレスが含まれている
	if emailPattern.MatchString(q.Body) {
		return DiscardEmailFound
	}

	// 要点のどれかが、空文字か空白だけ
	if slices.ContainsFunc(q.KeyPoints, func(keyPoint string) bool {
		return strings.TrimSpace(keyPoint) == ""
	}) {
		return DiscardBlankText
	}

	// 要点のどれかに URL が含まれている
	if slices.ContainsFunc(q.KeyPoints, containsURL) {
		return DiscardURLFound
	}

	// 要点のどれかにメールアドレスが含まれている
	if slices.ContainsFunc(q.KeyPoints, emailPattern.MatchString) {
		return DiscardEmailFound
	}

	// 引用のどれかが、空文字か空白だけ。見出しは空でもよいので、見ない
	if slices.ContainsFunc(q.Evidence, func(e Evidence) bool {
		return strings.TrimSpace(e.Quote) == ""
	}) {
		return DiscardBlankText
	}

	// 要点が minKeyPoints〜maxKeyPoints 個でない
	if keyPointCount < minKeyPoints || keyPointCount > maxKeyPoints {
		return DiscardKeyPointCount
	}

	// supports の番号が、1より小さいか、要点の数より大きい
	for _, e := range q.Evidence {
		for _, n := range e.Supports {
			if n < 1 || n > keyPointCount {
				return DiscardSupportsOutOfRange
			}
		}
	}

	// 1つの引用の supports に、同じ番号が2回ある。
	// 別々の引用が同じ要点を支えるのは、ふつうのことなので、見た番号は引用ごとに覚え直す
	for _, e := range q.Evidence {
		var seen []int
		for _, n := range e.Supports {
			if slices.Contains(seen, n) {
				return DiscardSupportsDuplicated
			}
			seen = append(seen, n)
		}
	}

	// どの引用にも支えられていない要点がある。
	// supported[i] は、i+1 番の要点を支える引用があったか。番号は1始まりなので、1を引いて添え字にする
	supported := make([]bool, keyPointCount)
	for _, e := range q.Evidence {
		for _, n := range e.Supports {
			supported[n-1] = true
		}
	}
	if slices.Contains(supported, false) {
		return DiscardKeyPointUnsupported
	}

	return 0
}

// checkQuotes は、問いの引用が、どれも本文（content）にあるかを確かめ、引用を本文のほうの文字に直した問いを返す。
//
// 引用は、一字一句同じ形で本文にあるものだけを通す。空白の数や改行が違う引用も、本文にないものとして扱う。
// ただし、英数字、記号、空白が全角か半角かだけの違いは、同じとみなす（foldWidth）。
// LLM が、引用を書き写すときに、全角のかっこを半角に変えることがあるため。幅が違っても、文の意味は変わらない。
// 画面に出る引用が記事と違う文字にならないよう、返す問いの引用は、本文から切り出したものにする。
//
// 引用が全部あれば、0 と、本文のいちばん前にある引用の位置と、引用を直した問いを返す。
// 位置は、問いを本文の順に並べるのに使う。
// 本文にない引用が1つでもあれば、DiscardQuoteNotFound と -1 と、受け取ったままの問いを返す。
//
// q の Evidence は書き換えない。写しを作って、写しのほうの引用を直す。
//
// checkShape を通った問いに使う。findInContent は、探す文が空文字だと、
// いつも「先頭にある」として 0 を返す。空の引用は checkShape が先に捨てるので、ここには来ない。
// checkShape より先に呼ぶと、空の引用が通ってしまう。
func checkQuotes(q Question, content string) (DiscardReason, int, Question) {
	evidences := slices.Clone(q.Evidence)

	// 本文の長さは、どの引用の位置よりも大きい。だから、最初の引用の位置で必ず置き換わる。
	// 位置は、文字の幅をそろえた本文でのもの。そろえると、バイトの数は減ることはあっても、増えない
	firstIdx := len(content)

	for i, e := range evidences {
		found, idx := findInContent(content, e.Quote)
		if idx == -1 {
			return DiscardQuoteNotFound, idx, q
		}

		evidences[i].Quote = found
		firstIdx = min(firstIdx, idx)
	}

	q.Evidence = evidences

	return 0, firstIdx, q
}

// alignHeadings は、引用の見出しを、本文（content）のほうの文字に直した問いを返す。
// 見出しが本文になければ、空文字にする。引用と違って、問いは捨てない。
// 見出しは、その文字が本文にあるかだけを見る。# の行かどうかは問わない。
// 全角か半角かだけの違いは、引用と同じく、同じとみなす（foldWidth）。
// 空白だけの見出しも、空文字にする。「見出しがない」を表す値を、空文字の1つだけにするため。
// 半角の空白は本文にもあるので、本文にあるかだけを見ると、空白のまま残ってしまう。
//
// q の Evidence は書き換えない。写しを作って、写しのほうの見出しを直す。
// 写さずに書き換えると、Verify に渡した LLM の返事の見出しまで、変わってしまう。
func alignHeadings(q Question, content string) Question {
	evidences := slices.Clone(q.Evidence)

	for i, e := range evidences {
		found, idx := findInContent(content, e.Heading)

		if strings.TrimSpace(e.Heading) == "" || idx == -1 {
			evidences[i].Heading = ""
		} else {
			evidences[i].Heading = found
		}
	}

	q.Evidence = evidences
	return q
}

// findInContent は、文（text）を本文（content）から探し、本文のほうの文字と、その位置を返す。
// 全角か半角かだけの違いは、同じとみなす（foldWidth）。2か所以上にあれば、いちばん前のものを返す。
// 本文になければ、空文字と -1 を返す。
//
// 位置は、文字の幅をそろえた本文での、バイトの位置。元の本文での位置とは、ずれることがある。
// 前後の順は変わらないので、比べるのには使えるが、元の本文を切り出すのには使えない。
func findInContent(content, text string) (string, int) {
	// 探すのには、文字の幅をそろえた本文を使う。切り出すのには、元の本文を使う
	foldedContent := foldWidth(content)
	foldedText := foldWidth(text)

	idx := strings.Index(foldedContent, foldedText)
	if idx == -1 {
		return "", -1
	}

	// 全角の英数字、記号、空白は3バイト、半角は1バイトなので、idx は元の本文での位置とずれることがある。
	// foldWidth は1文字を必ず1文字に変えるので、何文字目かは、そろえる前とあとで同じ。
	// だから、文字の位置に直してから、元の本文を切り出す
	start := len([]rune(foldedContent[:idx]))
	end := start + len([]rune(foldedText))

	return string([]rune(content)[start:end]), idx
}

// containsURL は、文（text）に URL が入っているかを返す。
// URL とみなすのは、schemeURLPattern か wwwURLPattern で見つかるもの。
func containsURL(text string) bool {
	return schemeURLPattern.MatchString(text) || wwwURLPattern.MatchString(text)
}

// foldWidth は、全角の英数字、記号、空白を半角に変えた文（text）を返す。
// 全角か半角かだけが違う文字を、同じとみなして比べるために使う。画面に出す文字や、保存する文字には使わない。
// 句読点、かぎかっこ、かな、漢字のように、ここに当たらない文字は、変えない。
//
// 1文字は、必ず1文字に変える。だから、何文字目かは、変える前とあとで同じになる。
// findInContent は、これを頼りに、元の本文から文を切り出している。
func foldWidth(text string) string {
	r := []rune(text)

	for i, c := range r {
		switch {
		// 全角の英数字と記号は、「！」から「～」まで、半角の「!」から「~」と同じ順に並んでいる。
		// どの文字も、半角との差は同じ 0xFEE0 になる
		case c >= '！' && c <= '～':
			r[i] = c - 0xFEE0
		// 全角の空白は、上の並びの外にあり、半角との差も違うので、分けて扱う
		case c == '　':
			r[i] = ' '
		}
	}

	return string(r)
}
