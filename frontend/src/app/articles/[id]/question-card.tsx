/** 要点1つと、その根拠になった記事の文。GET /articles/{id}/key-points の key_points の1つと同じ形。 */
export type KeyPoint = {
  body: string;
  /** heading は、文がある所の見出し。見出しがなければ空文字 */
  evidence: { quote: string; heading: string }[];
};

type QuestionCardProps = {
  /** 何問目か。1から数える */
  number: number;
  /** 問いの文 */
  body: string;
  /** 書いた答え。まだなら空文字 */
  answer: string;
  /** 埋まっているか。true にすると、番号の丸が塗られ、「書いた」と出る */
  filled: boolean;
  /** 「要点を見て終える」を押した問いか。true にすると、入力欄が消える */
  gaveUp: boolean;
  /** 答えを直せないか。true にすると、入力欄の代わりに、書いた答えを文で出す */
  locked: boolean;
  /** 渡すと、要点と根拠を出す。まだ見せないときは null */
  keyPoints: KeyPoint[] | null;
  /** 入力欄の中身が変わるたびに、新しい中身で呼ばれる */
  onAnswerChange: (answer: string) => void;
  /** 「要点を見て終える」を押すと呼ばれる */
  onGiveUp: () => void;
};

/** 問い1つ分の表示。状態は持たない。何を出すかは、渡された値だけで決まる。 */
export function QuestionCard({
  number,
  body,
  answer,
  filled,
  gaveUp,
  locked,
  keyPoints,
  onAnswerChange,
  onGiveUp,
}: QuestionCardProps) {
  const editable = !locked && !gaveUp;

  return (
    <li className="group flex gap-3 sm:gap-5">
      <div aria-hidden="true" className="flex shrink-0 flex-col items-center">
        <span
          className={`flex size-10 shrink-0 items-center justify-center rounded-full border-2 border-accent text-[17px] leading-none font-extrabold ${
            filled ? "bg-accent text-white" : "bg-white text-accent"
          }`}
        >
          {number}
        </span>
        {/* 次の問いの番号までつなぐ線。最後の問いには出さない */}
        <span className="w-px flex-1 bg-line group-last:hidden" />
      </div>

      <div className="min-w-0 flex-1 pt-[3px] pb-13 wrap-anywhere">
        <h2 className="text-xl leading-[1.75] font-semibold">
          <span className="sr-only">問{number} </span>
          {body}
        </h2>

        {editable && (
          <div className="mt-4">
            <textarea
              aria-label={`問${number}の答え`}
              rows={4}
              value={answer}
              onChange={(event) => onAnswerChange(event.target.value)}
              placeholder="読みながら、答えを書く"
              className="block w-full rounded-lg border border-field px-4 py-3.5"
            />
            <div className="mt-1.5 flex flex-wrap items-center justify-between gap-x-4">
              <span className="text-sm text-muted">
                {filled ? "書いた" : "まだ書いていない"}
              </span>
              <button
                type="button"
                onClick={onGiveUp}
                className="min-h-11 cursor-pointer text-[15px] text-accent underline underline-offset-4"
              >
                要点を見て終える
              </button>
            </div>
          </div>
        )}

        {gaveUp && (
          <p className="mt-4 text-[15px] text-muted">
            {answer.trim() === ""
              ? "答えを書かずに、要点を見て終えました。"
              : "書いている途中で、要点を見て終えました。"}
          </p>
        )}

        {/* 幅があれば左右に並び、狭ければ縦に並ぶ */}
        <div className="flex flex-wrap gap-x-8 gap-y-6">
          {!editable && answer.trim() !== "" && (
            <section className="mt-4 min-w-0 flex-[1_1_260px]">
              <h3 className="text-sm font-semibold text-muted">書いた答え</h3>
              <p className="mt-2 whitespace-pre-wrap">{answer}</p>
            </section>
          )}
          {keyPoints !== null && (
            <section className="mt-4 min-w-0 flex-[1.4_1_320px]">
              <h3 className="text-sm font-semibold text-muted">要点</h3>
              <ul className="mt-2 flex flex-col gap-5">
                {keyPoints.map((keyPoint) => (
                  <li key={keyPoint.body}>
                    <p className="font-semibold">{keyPoint.body}</p>
                    {keyPoint.evidence.map((evidence) => (
                      <Evidence key={evidence.quote} {...evidence} />
                    ))}
                  </li>
                ))}
              </ul>
            </section>
          )}
        </div>
      </div>
    </li>
  );
}

/** 根拠になった記事の文1つ。蛍光ペンを引いて見せる。 */
function Evidence({ quote, heading }: KeyPoint["evidence"][number]) {
  return (
    <div className="mt-1.5">
      <p className="text-[15px]">
        {/* box-decoration-clone は、折り返した行のそれぞれに、蛍光ペンを引くため */}
        <span className="box-decoration-clone bg-marker py-0.5">
          「{quote}」
        </span>
      </p>
      {heading !== "" && (
        <p className="mt-1.5 text-sm text-muted">見出し：{heading}</p>
      )}
    </div>
  );
}
