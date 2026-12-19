package question

// このファイルは仮置き。#25 の1本目の PR（検証を通った問いの型と、形の確認）が master に入ったら消す。
// 保存（#26）を、検証を待たずに書き進めるために置いてある。
// 名前とフィールドは、Issue #25 で決まった形（中身は Question と同じ）に合わせた案で、
// 本人が書く型と違っていたら、save.go と save_test.go のほうを直す。

// VerifiedQuestion は、検証を通った問い1つ（仮置き）。
// 並びが問いの順番を表す。順番の番号は、保存が前から振る。
type VerifiedQuestion struct {
	Body      string
	KeyPoints []string
	Evidence  []Evidence
}

// minQuestions は、記事を登録できたとするのに要る問いの数（仮置き）。
// 検証と保存で、同じ定数を使う。
const minQuestions = 2
