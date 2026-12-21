package question

import (
	"reflect"
	"testing"
)

// 検証のテストのうち、引用と見出しの検証、並べ直しの分。
// テストケースの一覧（Issue #25）の 2〜10、28〜30 にあたる。
// 本文と、正しい問い（verifyQuestionA、B、C）は、verify_test.go のものを使う。
//
// どの表にも、入力（input）と期待値（want）がある。
// 行ごとのコメントは、Issue の一覧にある「こうなるはず」の写し。
// want で書いていないフィールドは nil か空文字で、「ない」を表す。
//
// どの行も、残るはずの問いが2つ以上になるようにしてある。
// 1つしか残らないと、「2問に届かない」になり、見たいこと（並び、見出し）が返ってこないため。

// verifyQuestionMixed は、引用が本文の後ろと前にまたがっている問い。
// 1つ目の引用は本文の終わりのほう（値の渡し方）、2つ目はいちばん前（止める合図）にある。
// 並べ直しが、1つ目の引用ではなく、いちばん前の引用の位置を使うことを見るのに使う。
var verifyQuestionMixed = Question{
	Body: "止める合図は context で伝え、関数の動きを変える値は別に渡すのはなぜか。",
	KeyPoints: []string{
		"止める合図は、関数の呼び出しをまたいで伝えるもの",
		"関数の動きを変える値は、引数で渡す",
	},
	Evidence: []Evidence{
		{
			Quote:    "関数の動きを変える値は、引数で渡します。",
			Heading:  "値の渡し方",
			Supports: []int{2},
		},
		{
			Quote:    "context は、止める合図を関数の呼び出しをまたいで伝えます。",
			Heading:  "止める合図",
			Supports: []int{1},
		},
	},
}

// verifyQuestionBSameQuote は、verifyQuestionB と同じ引用を使う、別の問い。違うのは、問いの文だけ。
// いちばん前の引用の位置が、B と同じになる。位置が同じ問いの並びを見るのに使う。
var verifyQuestionBSameQuote = changedQuestion(verifyQuestionB, func(q *Question) {
	q.Body = "期限より前に処理が終わったとき、cancel を呼ばないと何が残るか。"
})

// verifyOrderInputs は、並べ直しの入力と期待値（一覧の 2、3、29）。
//
// 29 は、渡す順を入れ替えた2通りに分けてある。
// 片方だけだと、問いの文の順など、渡した順とは別のもので並べていても、たまたま合うことがあるため。
var verifyOrderInputs = []struct {
	name  string
	input LLMResult
	want  VerifyResult
}{
	{
		// → 本文の順（A、B、C）に並ぶ
		name:  "2 本文と逆の順で返ってきた",
		input: LLMResult{Questions: []Question{verifyQuestionC, verifyQuestionB, verifyQuestionA}},
		want: VerifyResult{Questions: []VerifiedQuestion{
			VerifiedQuestion(verifyQuestionA),
			VerifiedQuestion(verifyQuestionB),
			VerifiedQuestion(verifyQuestionC),
		}},
	},
	{
		// → Mixed、B の順に並ぶ。Mixed のいちばん前の引用は、B の引用より前にある。
		// 1つ目の引用の位置で並べると、B、Mixed のままになる。
		// Mixed の中の引用の並びは、LLM が返したまま（後ろの引用、前の引用の順）
		name:  "3 1つの問いに引用が複数ある",
		input: LLMResult{Questions: []Question{verifyQuestionB, verifyQuestionMixed}},
		want: VerifyResult{Questions: []VerifiedQuestion{
			VerifiedQuestion(verifyQuestionMixed),
			VerifiedQuestion(verifyQuestionB),
		}},
	},
	{
		// → C は後ろに回る。位置が同じ2つは、LLM が返した順（同じ引用の問い、B）のまま
		name: "29 いちばん前の引用の位置が同じ問いがある（同じ引用の問い、B の順）",
		input: LLMResult{Questions: []Question{
			verifyQuestionC, verifyQuestionBSameQuote, verifyQuestionB,
		}},
		want: VerifyResult{Questions: []VerifiedQuestion{
			VerifiedQuestion(verifyQuestionBSameQuote),
			VerifiedQuestion(verifyQuestionB),
			VerifiedQuestion(verifyQuestionC),
		}},
	},
	{
		// → C は後ろに回る。位置が同じ2つは、LLM が返した順（B、同じ引用の問い）のまま
		name: "29 いちばん前の引用の位置が同じ問いがある（B、同じ引用の問いの順）",
		input: LLMResult{Questions: []Question{
			verifyQuestionC, verifyQuestionB, verifyQuestionBSameQuote,
		}},
		want: VerifyResult{Questions: []VerifiedQuestion{
			VerifiedQuestion(verifyQuestionB),
			VerifiedQuestion(verifyQuestionBSameQuote),
			VerifiedQuestion(verifyQuestionC),
		}},
	},
}

// verifyQuoteWant は、verifyQuoteInputs のどの行にも共通の期待値。
// B と C が残る。捨てた記録は1件で、0番目の問い。
// 問いの文は、もとにした verifyQuestionA と同じ。理由は「引用が本文にない」。
var verifyQuoteWant = VerifyResult{
	Questions: []VerifiedQuestion{
		VerifiedQuestion(verifyQuestionB),
		VerifiedQuestion(verifyQuestionC),
	},
	Discarded: []DiscardedQuestion{
		{Index: 0, Body: verifyQuestionA.Body, Reason: DiscardQuoteNotFound},
	},
}

// verifyQuoteInputs は、引用の検証で捨てるはずの問いの入力と期待値（一覧の 4〜6）。
// どの行も、1つ目の問いが捨てられ、B と C が残る。期待値は、どの行も verifyQuoteWant。
//
// 5 は、違い方を3通りに分けてある（途中の空白、途中の改行、終わりの改行）。
var verifyQuoteInputs = []struct {
	name  string
	input LLMResult
	want  VerifyResult
}{
	{
		// 本文は「伝えます。」。引用は「伝える。」
		name: "4 引用が本文にない",
		input: LLMResult{Questions: []Question{
			changedQuestion(verifyQuestionA, func(q *Question) {
				q.Evidence[0].Quote = "context は、止める合図を関数の呼び出しをまたいで伝える。"
			}),
			verifyQuestionB,
			verifyQuestionC,
		}},
		want: verifyQuoteWant,
	},
	{
		// 本文にない空白が、引用の途中に1つ入っている
		name: "5 空白だけが違う（途中に空白が多い）",
		input: LLMResult{Questions: []Question{
			changedQuestion(verifyQuestionA, func(q *Question) {
				q.Evidence[0].Quote = "context は、 止める合図を関数の呼び出しをまたいで伝えます。"
			}),
			verifyQuestionB,
			verifyQuestionC,
		}},
		want: verifyQuoteWant,
	},
	{
		// 本文にない改行が、引用の途中に入っている
		name: "5 改行だけが違う（途中に改行がある）",
		input: LLMResult{Questions: []Question{
			changedQuestion(verifyQuestionA, func(q *Question) {
				q.Evidence[0].Quote = "context は、止める合図を\n関数の呼び出しをまたいで伝えます。"
			}),
			verifyQuestionB,
			verifyQuestionC,
		}},
		want: verifyQuoteWant,
	},
	{
		// 引用の終わりに改行が付いている。本文では、この文のすぐあとに次の文が続くので、改行はない
		name: "5 改行だけが違う（終わりに改行が付いている）",
		input: LLMResult{Questions: []Question{
			changedQuestion(verifyQuestionA, func(q *Question) {
				q.Evidence[0].Quote = "context は、止める合図を関数の呼び出しをまたいで伝えます。\n"
			}),
			verifyQuestionB,
			verifyQuestionC,
		}},
		want: verifyQuoteWant,
	},
	{
		// 引用を1つ足して3つにした。足した引用だけが本文にない。ほかの2つは本文にある
		name: "6 引用が3つで、1つだけ本文にない",
		input: LLMResult{Questions: []Question{
			changedQuestion(verifyQuestionA, func(q *Question) {
				q.Evidence = append(q.Evidence, Evidence{
					Quote:    "context は、Go 1.7 で標準ライブラリに入りました。",
					Heading:  "止める合図",
					Supports: []int{1},
				})
			}),
			verifyQuestionB,
			verifyQuestionC,
		}},
		want: verifyQuoteWant,
	},
}

// verifyQuestionAHeadingEmptied は、verifyQuestionA の1つ目の引用の見出しを、空文字にした問い。
// 見出しの検証の期待値（一覧の 9、10、30）に使う。2つ目の引用の見出しは、そのまま。
var verifyQuestionAHeadingEmptied = changedQuestion(verifyQuestionA, func(q *Question) {
	q.Evidence[0].Heading = ""
})

// verifyHeadingInputs は、見出しの検証の入力と期待値（一覧の 7〜10、30）。
// どの行も、問いは2つとも残る。見るのは、1つ目の問いの見出し。
var verifyHeadingInputs = []struct {
	name  string
	input LLMResult
	want  VerifyResult
}{
	{
		// → そのまま残る（「止める合図」は、本文の ## の行にある）
		name:  "7 見出しが本文にある",
		input: LLMResult{Questions: []Question{verifyQuestionA, verifyQuestionB}},
		want: VerifyResult{Questions: []VerifiedQuestion{
			VerifiedQuestion(verifyQuestionA),
			VerifiedQuestion(verifyQuestionB),
		}},
	},
	{
		// → そのまま残る（「値の渡し方」は、# の行ではないが、本文にある）。
		// C は B より後ろなので、並べ直しのあとは B、C の順になる
		name:  "8 # の行ではないが、文字は本文にある",
		input: LLMResult{Questions: []Question{verifyQuestionC, verifyQuestionB}},
		want: VerifyResult{Questions: []VerifiedQuestion{
			VerifiedQuestion(verifyQuestionB),
			VerifiedQuestion(verifyQuestionC),
		}},
	},
	{
		// → 1つ目の引用の見出しが空になり、問いは残る。2つ目の引用の見出しは、そのまま。
		// 見出しを空にしたことは、捨てた記録には入らない
		name: "9 見出しが本文にない",
		input: LLMResult{Questions: []Question{
			changedQuestion(verifyQuestionA, func(q *Question) {
				q.Evidence[0].Heading = "キャンセルの仕組み"
			}),
			verifyQuestionB,
		}},
		want: VerifyResult{Questions: []VerifiedQuestion{
			VerifiedQuestion(verifyQuestionAHeadingEmptied),
			VerifiedQuestion(verifyQuestionB),
		}},
	},
	{
		// → 空のまま通る
		name: "10 見出しが空で返ってきた",
		input: LLMResult{Questions: []Question{
			changedQuestion(verifyQuestionA, func(q *Question) {
				q.Evidence[0].Heading = ""
			}),
			verifyQuestionB,
		}},
		want: VerifyResult{Questions: []VerifiedQuestion{
			VerifiedQuestion(verifyQuestionAHeadingEmptied),
			VerifiedQuestion(verifyQuestionB),
		}},
	},
	{
		// → 見出しが空文字になり、問いは残る。
		// 半角の空白は本文にもある（「Go の context」など）。本文にあるかだけを見ると、空白のまま残る
		name: "30 見出しが空白だけで返ってきた",
		input: LLMResult{Questions: []Question{
			changedQuestion(verifyQuestionA, func(q *Question) {
				q.Evidence[0].Heading = " "
			}),
			verifyQuestionB,
		}},
		want: VerifyResult{Questions: []VerifiedQuestion{
			VerifiedQuestion(verifyQuestionAHeadingEmptied),
			VerifiedQuestion(verifyQuestionB),
		}},
	},
}

func TestVerifyQuoteInputs(t *testing.T) {
	for _, tt := range verifyQuoteInputs {
		t.Run(tt.name, func(t *testing.T) {
			got := Verify(tt.input, verifyTestContent)

			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Verify: %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestVerifyHeadingInputs(t *testing.T) {
	for _, tt := range verifyHeadingInputs {
		t.Run(tt.name, func(t *testing.T) {
			got := Verify(tt.input, verifyTestContent)

			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Verify: %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestVerifyOrderInputs(t *testing.T) {
	for _, tt := range verifyOrderInputs {
		t.Run(tt.name, func(t *testing.T) {
			got := Verify(tt.input, verifyTestContent)

			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Verify: %+v, want %+v", got, tt.want)
			}
		})
	}
}

// TestVerifyKeepsInput は、Verify が、渡した LLM の返事を書き換えないことを確かめる（一覧の 28）。
//
// 入力には、Verify が手を入れたくなる点を2つ入れてある。
//   - 並びが本文と逆（C、B、A）。返す問いは、A、B、C の順に並べ直される
//   - A の1つ目の引用の見出しが、本文にない。返す問いでは、見出しが空になる
//
// どちらも、変わってよいのは返す問いだけで、渡した入力は元のままのはず。
func TestVerifyKeepsInput(t *testing.T) {
	// 同じ中身の入力を、呼ぶたびに新しく作る。
	// スライスの中身がつながっていると、入力が書き換わったときに、比べる相手も一緒に変わり、
	// 違いが見えなくなる。だから、どの問いも changedQuestion で写しにする
	newInput := func() LLMResult {
		noChange := func(q *Question) {}
		return LLMResult{Questions: []Question{
			changedQuestion(verifyQuestionC, noChange),
			changedQuestion(verifyQuestionB, noChange),
			changedQuestion(verifyQuestionA, func(q *Question) {
				q.Evidence[0].Heading = "キャンセルの仕組み"
			}),
		}}
	}

	input := newInput()
	want := newInput() // Verify を呼ぶ前の入力と同じ中身

	Verify(input, verifyTestContent)

	if !reflect.DeepEqual(input, want) {
		t.Errorf("Verify のあとの入力: %+v, want %+v", input, want)
	}
}
