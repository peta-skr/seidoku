package question

import (
	"reflect"
	"slices"
	"testing"
)

// 検証のテストで使うデータ。テストケースの一覧は Issue #25 にある。
// 31〜45 は、URL とメールアドレスの検査の分で、Issue #20 の一覧の 1〜15 にあたる。
// verifyCountInputs には、入力と期待値がある。verifyBrokenQuestions には、入力と、捨てる理由の種類がある。

// verifyTestContent は、検証に渡す記事の本文。
// 下の問いの引用と見出しは、どれもこの本文に、一字一句同じ形である。
// 「値の渡し方」は、# の行ではない見出し（元の記事では太字の1行）。
// 「値の渡し方」の終わりの2文は、特定のテストで使う。URL の文は、引用にだけ URL がある問い（37）で、
// 全角のかっこの文は、引用のかっこが半角に変わった問い（46、51）で使う。
// 「片付け（まとめ）」の部分は、全角と半角の違いのテスト（48〜50、52）で使う。
const verifyTestContent = "# Go の context\n\n" +
	"## 止める合図\n\n" +
	"context は、止める合図を関数の呼び出しをまたいで伝えます。" +
	"goroutine は外から止められないので、合図を受けた側が自分で処理を終えます。\n\n" +
	"## 期限\n\n" +
	"期限より前に処理が終わってもタイマーは残るので、cancel を呼んで片付けます。" +
	"作った直後に defer cancel() と書いておけば、呼び忘れません。\n\n" +
	"値の渡し方\n\n" +
	"context に入れるのは、リクエストごとに決まる値だけにします。" +
	"関数の動きを変える値は、引数で渡します。" +
	"詳しくは https://go.dev/blog/context にあります。" +
	"取り消した理由は、context.Cause（Go 1.20 から）で取り出せます。\n\n" +
	"## 片付け（まとめ）\n\n" +
	"困ったときは？まずプランＡ：期限を１～２秒にします！" +
	"合図　期限　値の順に、1つずつ確かめます。" +
	"使わなくなった値（古い設定など）は、早めに消します。\n"

// verifyTestLLMReason は、LLM が返した「作れなかった理由」。
const verifyTestLLMReason = "記事が短く、問いにできる題材が1つしかありませんでした。"

// 形が正しく、引用が本文にある問い。A、B、C の順に、本文に出てくる。
var (
	// verifyQuestionA は、要点が2個。引用1つが、要点を1つずつ支える。
	verifyQuestionA = Question{
		Body: "goroutine を止める合図を、context で伝えるのはなぜか。",
		KeyPoints: []string{
			"止める合図を、関数の呼び出しをまたいで伝えられる",
			"合図を受けた側が、自分で処理を終える",
		},
		Evidence: []Evidence{
			{
				Quote:    "context は、止める合図を関数の呼び出しをまたいで伝えます。",
				Heading:  "止める合図",
				Supports: []int{1},
			},
			{
				Quote:    "goroutine は外から止められないので、合図を受けた側が自分で処理を終えます。",
				Heading:  "止める合図",
				Supports: []int{2},
			},
		},
	}

	// verifyQuestionB は、要点が3個。1つ目の引用が、要点を2つ支える。
	verifyQuestionB = Question{
		Body: "期限のある context を作ったら、cancel を必ず呼ぶのはなぜか。",
		KeyPoints: []string{
			"期限が来る前に処理が終わっても、タイマーが残る",
			"cancel を呼ぶと、タイマーをすぐに片付けられる",
			"defer で呼ぶと、呼び忘れない",
		},
		Evidence: []Evidence{
			{
				Quote:    "期限より前に処理が終わってもタイマーは残るので、cancel を呼んで片付けます。",
				Heading:  "期限",
				Supports: []int{1, 2},
			},
			{
				Quote:    "作った直後に defer cancel() と書いておけば、呼び忘れません。",
				Heading:  "期限",
				Supports: []int{3},
			},
		},
	}

	// verifyQuestionC は、要点が2個。見出しが # の行ではない。
	verifyQuestionC = Question{
		Body: "context に値を入れるのは、どんなときに限るか。",
		KeyPoints: []string{
			"リクエストごとに決まる値に限る",
			"関数の動きを変える値は、引数で渡す",
		},
		Evidence: []Evidence{
			{
				Quote:    "context に入れるのは、リクエストごとに決まる値だけにします。",
				Heading:  "値の渡し方",
				Supports: []int{1},
			},
			{
				Quote:    "関数の動きを変える値は、引数で渡します。",
				Heading:  "値の渡し方",
				Supports: []int{2},
			},
		},
	}
)

// verifyBrokenQuestions は、形の確認で捨てるはずの問い（一覧の 11〜14、21〜26、31〜36、42〜44）。
// どれも、verifyQuestionA の1か所だけを、形から外したもの。引用は本文にあるままなので、
// 捨てられたなら、理由は形にある（空にした引用だけは別）。
//
// 空文字と空白だけの2通りがあるケース（21〜23）は、行を2つに分けてある。
// want は、Issue #25 の「理由の種類」の表の写し。31 からあとの理由は、Issue #20 で決めたもの。
var verifyBrokenQuestions = []struct {
	name     string
	want     DiscardReason // 捨てる理由の種類
	question Question
}{
	{
		name: "11 要点が1個",
		want: DiscardKeyPointCount,
		question: changedQuestion(verifyQuestionA, func(q *Question) {
			q.KeyPoints = q.KeyPoints[:1]
			q.Evidence = q.Evidence[:1] // 残すのは、要点1を支える引用だけ
		}),
	},
	{
		name: "12 要点が4個",
		want: DiscardKeyPointCount,
		question: changedQuestion(verifyQuestionA, func(q *Question) {
			q.KeyPoints = append(q.KeyPoints, "3つ目の要点", "4つ目の要点")
			q.Evidence[1].Supports = []int{2, 3, 4} // 足した要点にも、支える引用を付ける
		}),
	},
	{
		name: "13 supports が要点の数を超えている",
		want: DiscardSupportsOutOfRange,
		question: changedQuestion(verifyQuestionA, func(q *Question) {
			q.Evidence[1].Supports = []int{2, 3} // 要点は2個
		}),
	},
	{
		name: "14 どの引用にも支えられていない要点がある",
		want: DiscardKeyPointUnsupported,
		question: changedQuestion(verifyQuestionA, func(q *Question) {
			q.Evidence[1].Supports = []int{1} // 要点2を支える引用がなくなる
		}),
	},
	{
		name: "21 引用が空文字",
		want: DiscardBlankText,
		question: changedQuestion(verifyQuestionA, func(q *Question) {
			q.Evidence[0].Quote = ""
		}),
	},
	{
		name: "21 引用が空白だけ",
		want: DiscardBlankText,
		question: changedQuestion(verifyQuestionA, func(q *Question) {
			q.Evidence[0].Quote = " \n\t　"
		}),
	},
	{
		name: "22 問いの文が空文字",
		want: DiscardBlankText,
		question: changedQuestion(verifyQuestionA, func(q *Question) {
			q.Body = ""
		}),
	},
	{
		name: "22 問いの文が空白だけ",
		want: DiscardBlankText,
		question: changedQuestion(verifyQuestionA, func(q *Question) {
			q.Body = " \n\t　"
		}),
	},
	{
		name: "23 要点の1つが空文字",
		want: DiscardBlankText,
		question: changedQuestion(verifyQuestionA, func(q *Question) {
			q.KeyPoints[1] = ""
		}),
	},
	{
		name: "23 要点の1つが空白だけ",
		want: DiscardBlankText,
		question: changedQuestion(verifyQuestionA, func(q *Question) {
			q.KeyPoints[1] = " \n\t　"
		}),
	},
	{
		name: "24 supports に 0 が入っている",
		want: DiscardSupportsOutOfRange,
		question: changedQuestion(verifyQuestionA, func(q *Question) {
			q.Evidence[0].Supports = []int{0, 1}
		}),
	},
	{
		name: "25 supports に負の数が入っている",
		want: DiscardSupportsOutOfRange,
		question: changedQuestion(verifyQuestionA, func(q *Question) {
			q.Evidence[0].Supports = []int{-1, 1}
		}),
	},
	{
		name: "26 supports に同じ番号が2回入っている",
		want: DiscardSupportsDuplicated,
		question: changedQuestion(verifyQuestionA, func(q *Question) {
			q.Evidence[0].Supports = []int{1, 1}
		}),
	},
	{
		name: "31 問いの文に https://example.com/gift がある",
		want: DiscardURLFound,
		question: changedQuestion(verifyQuestionA, func(q *Question) {
			q.Body = "問いの文に https://example.com/gift がある"
		}),
	},
	{
		name: "32 要点の1つに http://example.com がある",
		want: DiscardURLFound,
		question: changedQuestion(verifyQuestionA, func(q *Question) {
			q.KeyPoints[1] = "要点に http://example.com がある"
		}),
	},
	{
		name: "33 www.example.com がある",
		want: DiscardURLFound,
		question: changedQuestion(verifyQuestionA, func(q *Question) {
			q.Body = "問いの文に www.example.com がある"
		}),
	},
	{
		name: "34 大文字の HTTPS://EXAMPLE.COM がある",
		want: DiscardURLFound,
		question: changedQuestion(verifyQuestionA, func(q *Question) {
			q.Body = "問いの文に HTTPS://EXAMPLE.COM がある"
		}),
	},
	{
		name: "35 URL の前後に空白がない",
		want: DiscardURLFound,
		question: changedQuestion(verifyQuestionA, func(q *Question) {
			q.Body = "詳しくはhttps://example.comへ"
		}),
	},
	{
		name: "36 win@example.com がある",
		want: DiscardEmailFound,
		question: changedQuestion(verifyQuestionA, func(q *Question) {
			q.Body = "問いの文に win@example.com がある"
		}),
	},
	{
		name: "42 要点の1つに win@example.com がある",
		want: DiscardEmailFound,
		question: changedQuestion(verifyQuestionA, func(q *Question) {
			q.KeyPoints[1] = "要点に win@example.com がある"
		}),
	},
	{
		name: "43 http://localhost:8080 がある（ドットのない名前）",
		want: DiscardURLFound,
		question: changedQuestion(verifyQuestionA, func(q *Question) {
			q.Body = "問いの文に http://localhost:8080 がある"
		}),
	},
	{
		name: "44 http://192.0.2.1/gift がある（IP アドレス）",
		want: DiscardURLFound,
		question: changedQuestion(verifyQuestionA, func(q *Question) {
			q.Body = "問いの文に http://192.0.2.1/gift がある"
		}),
	},
}

// verifyKeptQuestions は、URL やメールアドレスに似たものがあっても、残すはずの問い（一覧の 37〜41、45）。
// どれも、verifyQuestionA の1か所だけを変えたもの。
var verifyKeptQuestions = []struct {
	name     string
	question Question
}{
	{
		// 引用は、本文と一字一句同じでなければならないので、URL があっても調べない
		name: "37 引用にだけ URL がある",
		question: changedQuestion(verifyQuestionA, func(q *Question) {
			q.Evidence = append(q.Evidence, Evidence{
				Quote:    "詳しくは https://go.dev/blog/context にあります。",
				Heading:  "値の渡し方",
				Supports: []int{1},
			})
		}),
	},
	{
		name: "38 http:// と https:// に続きがない",
		question: changedQuestion(verifyQuestionA, func(q *Question) {
			q.Body = "http:// と https:// の違いは何か"
		}),
	},
	{
		name: "39 ASP.NET や example.com がある（名前だけ）",
		question: changedQuestion(verifyQuestionA, func(q *Question) {
			q.Body = "ASP.NET のアプリを example.com で動かすのはなぜか"
		}),
	},
	{
		name: "40 HTML のタグがある",
		question: changedQuestion(verifyQuestionA, func(q *Question) {
			q.Body = "<button> を使うのはなぜか"
		}),
	},
	{
		name: "41 @Override がある（@ だけ）",
		question: changedQuestion(verifyQuestionA, func(q *Question) {
			q.Body = "@Override を付けるのはなぜか"
		}),
	},
	{
		// 「://」のすぐあとが空白でなくても、日本語なら、続きがあるとはみなさない
		name: "45 http:// と https:// に、空白なしで日本語が続く",
		question: changedQuestion(verifyQuestionA, func(q *Question) {
			q.Body = "http://とhttps://の違いは何か"
		}),
	},
}

// verifyCountInputs は、通る場面と、2問に届くかの場面の、入力と期待値（一覧の 1、15〜20）。
// 捨てる問いには、verifyBrokenQuestions の先頭（11 要点が1個）を使っている。
//
// 行ごとのコメントは、Issue の一覧にある「こうなるはず」の写し。
// want で書いていないフィールドは nil か空文字で、「ない」を表す。
var verifyCountInputs = []struct {
	name  string
	input LLMResult
	want  VerifyResult
}{
	{
		// → 2つ残る。捨てた記録も理由もない
		name:  "1 問いが2つ、どちらも正しい",
		input: LLMResult{Questions: []Question{verifyQuestionA, verifyQuestionB}},
		want: VerifyResult{Questions: []VerifiedQuestion{
			VerifiedQuestion(verifyQuestionA),
			VerifiedQuestion(verifyQuestionB),
		}},
	},
	{
		// → アプリの決まった文。問いは返さない。捨てた記録は2件
		name: "15 3つ来て2つ捨て、1つ残る。理由は空",
		input: LLMResult{Questions: []Question{
			verifyBrokenQuestions[0].question,
			verifyQuestionB,
			verifyBrokenQuestions[0].question,
		}},
		want: VerifyResult{
			// 捨てたのは、0番目と2番目。問いの文は、もとにした verifyQuestionA と同じ
			Discarded: []DiscardedQuestion{
				{Index: 0, Body: verifyQuestionA.Body, Reason: DiscardKeyPointCount},
				{Index: 2, Body: verifyQuestionA.Body, Reason: DiscardKeyPointCount},
			},
			FailureReason: defaultFailureReason,
		},
	},
	{
		// → LLM の理由
		name: "16 1つ来て通る。LLM の理由あり",
		input: LLMResult{
			Questions:          []Question{verifyQuestionA},
			NotGeneratedReason: verifyTestLLMReason,
		},
		want: VerifyResult{FailureReason: verifyTestLLMReason},
	},
	{
		// → アプリの決まった文
		name:  "17 1つ来て通る。理由は空",
		input: LLMResult{Questions: []Question{verifyQuestionA}},
		want:  VerifyResult{FailureReason: defaultFailureReason},
	},
	{
		// → アプリの決まった文。空白だけの理由は、空と同じに扱う
		name: "27 1つ来て通る。LLM の理由は空白だけ",
		input: LLMResult{
			Questions:          []Question{verifyQuestionA},
			NotGeneratedReason: " \n\t　",
		},
		want: VerifyResult{FailureReason: defaultFailureReason},
	},
	{
		// → LLM の理由
		name: "18 0問。LLM の理由あり",
		input: LLMResult{
			Questions:          []Question{},
			NotGeneratedReason: verifyTestLLMReason,
		},
		want: VerifyResult{FailureReason: verifyTestLLMReason},
	},
	{
		// → アプリの決まった文
		name:  "19 0問。理由は空",
		input: LLMResult{Questions: []Question{}},
		want:  VerifyResult{FailureReason: defaultFailureReason},
	},
	{
		// → 問いが3つ残る。理由は空で返る
		name: "20 3つとも通り、LLM の理由あり",
		input: LLMResult{
			Questions:          []Question{verifyQuestionA, verifyQuestionB, verifyQuestionC},
			NotGeneratedReason: verifyTestLLMReason,
		},
		want: VerifyResult{Questions: []VerifiedQuestion{
			VerifiedQuestion(verifyQuestionA),
			VerifiedQuestion(verifyQuestionB),
			VerifiedQuestion(verifyQuestionC),
		}},
	},
}

// changedQuestion は、base の写しを作り、change で1か所を変えて返す。
// 写しにするのは、スライスの中身が base とつながったままだと、
// 1つのケースの書き換えが、ほかのケースにも出てしまうため。
func changedQuestion(base Question, change func(q *Question)) Question {
	q := base
	q.KeyPoints = slices.Clone(base.KeyPoints)
	q.Evidence = slices.Clone(base.Evidence)
	for i := range q.Evidence {
		q.Evidence[i].Supports = slices.Clone(base.Evidence[i].Supports)
	}

	change(&q)
	return q
}

func TestVerify(t *testing.T) {

	for _, tt := range verifyCountInputs {
		t.Run(tt.name, func(t *testing.T) {
			got := Verify(tt.input, verifyTestContent)

			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Verify: %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestVerifyBrokenQuestions(t *testing.T) {

	for _, tt := range verifyBrokenQuestions {
		t.Run(tt.name, func(t *testing.T) {

			input := LLMResult{Questions: []Question{verifyQuestionA, tt.question, verifyQuestionB}}
			want := VerifyResult{
				Questions: []VerifiedQuestion{VerifiedQuestion(verifyQuestionA), VerifiedQuestion(verifyQuestionB)},
				Discarded: []DiscardedQuestion{
					{Index: 1, Body: tt.question.Body, Reason: tt.want},
				},
			}

			got := Verify(input, verifyTestContent)

			if !reflect.DeepEqual(got, want) {
				t.Errorf("Verify: %+v, want %+v", got, want)
			}
		})
	}
}

// TestVerifyKeptQuestions は、残すはずの問いが、中身を変えずに残ることを確かめる。
func TestVerifyKeptQuestions(t *testing.T) {
	for _, tt := range verifyKeptQuestions {
		t.Run(tt.name, func(t *testing.T) {
			input := LLMResult{Questions: []Question{tt.question, verifyQuestionB}}
			want := VerifyResult{
				Questions: []VerifiedQuestion{VerifiedQuestion(tt.question), VerifiedQuestion(verifyQuestionB)},
			}

			got := Verify(input, verifyTestContent)

			if !reflect.DeepEqual(got, want) {
				t.Errorf("Verify: %+v, want %+v", got, want)
			}
		})
	}
}
