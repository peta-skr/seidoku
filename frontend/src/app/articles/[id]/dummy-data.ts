// 見た目を確かめるための仮のデータ。API につないだら、このファイルは消す
import type { Step } from "./action-bar";
import type { KeyPoint } from "./question-card";

/** ここを checking や finished に変えると、その段階の見た目になる。 */
// 型を「: Step」で書くと、TypeScript が値を "answering" だけに絞り、下の比べる所が、変えたときにエラーになる
export const dummyStep = "answering" as Step;

export const dummyArticle = {
  title: "PostgreSQL の MVCC を、タプルの中身から理解する",
  sourceUrl: "https://example.com/articles/postgres-mvcc",
};

type DummyQuestion = {
  id: string;
  body: string;
  answer: string;
  gaveUp: boolean;
  keyPoints: KeyPoint[];
};

const questions: DummyQuestion[] = [
  {
    id: "1",
    body: "PostgreSQL は行を更新するとき、元のデータを上書きせずに新しいタプルを足す。この方式で得られるものと、代わりに生じる負担は何か。",
    answer:
      "古いタプルを残したまま新しいタプルを足すので、読む側は自分の時点に合う版を読める。書き込みを待たなくてよい。",
    gaveUp: false,
    keyPoints: [
      {
        body: "読む側は自分の時点に合う版を読むので、書き込みを待たずに読める。",
        evidence: [
          {
            quote: "更新のたびに、古い版のタプルはそのまま残ります。",
            heading: "追記型の仕組み",
          },
          {
            quote:
              "読み取りは書き込みを止めず、書き込みも読み取りを止めません。",
            heading: "MVCC とは",
          },
        ],
      },
      {
        body: "要らなくなった版は、VACUUM であとから片付ける必要がある。",
        evidence: [
          {
            quote:
              "不要になったタプルは、VACUUM が回収するまで領域を使い続けます。",
            heading: "",
          },
        ],
      },
    ],
  },
  {
    id: "2",
    body: "Read Committed と Repeatable Read で、同じクエリを2回流したときに結果が変わるかどうかが違うのはなぜか。",
    answer: "",
    gaveUp: true,
    keyPoints: [
      {
        body: "Read Committed は、文ごとにスナップショットを取り直す。",
        evidence: [
          {
            quote:
              "Read Committed では、文を実行するたびに新しいスナップショットを取ります。",
            heading: "分離レベルとスナップショット",
          },
        ],
      },
      {
        body: "Repeatable Read は、最初に取ったスナップショットを、トランザクションの終わりまで使う。",
        evidence: [
          {
            quote:
              "Repeatable Read では、最初に取ったスナップショットを最後まで使い続けます。",
            heading: "分離レベルとスナップショット",
          },
        ],
      },
    ],
  },
  {
    id: "3",
    body: "インデックスには、タプルが見えるかどうかの情報がない。そのため、インデックスで行を見つけたあとに何が必要になるか。",
    answer: dummyStep === "answering" ? "" : "タプルを読みに行って、見えるかを確かめる。",
    gaveUp: false,
    keyPoints: [
      {
        body: "インデックスが指すタプルを実際に読みに行き、見えるかどうかを確かめる。",
        evidence: [
          {
            quote:
              "インデックスのエントリだけでは、そのタプルが見えるかどうかは分かりません。",
            heading: "インデックスと可視性",
          },
        ],
      },
    ],
  },
];

export const dummyQuestions = questions.map((question) => {
  const locked = dummyStep !== "answering";
  return {
    ...question,
    filled: question.gaveUp || question.answer !== "",
    locked,
    keyPoints: locked || question.gaveUp ? question.keyPoints : null,
  };
});
