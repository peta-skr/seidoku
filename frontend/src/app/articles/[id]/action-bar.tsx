/**
 * 画面の段階。
 * - answering：読みながら答えている
 * - checking：「答えを見る」を押して、要点を確かめている
 * - finished：「終える」を押した。読み終えた記事を開き直したときも、これになる
 */
export type Step = "answering" | "checking" | "finished";

type ActionBarProps = {
  step: Step;
  /** 埋まっている問いの数 */
  answeredCount: number;
  /** 問いの数 */
  totalCount: number;
  /** 「答えを見る」を押せるか */
  canReveal: boolean;
  /** API の返事を待っているか。true のあいだは、ボタンを押せない */
  busy: boolean;
  /** 失敗したときに見せる文。なければ空文字 */
  errorMessage: string;
  /** 読み終えたあとに見せる文 */
  finishedMessage: string;
  /** 「答えを見る」を押すと呼ばれる */
  onReveal: () => void;
  /** 「終える」を押すと呼ばれる */
  onFinish: () => void;
};

/** いつも画面の下に見えている帯。進み具合と、次に押すボタンを出す。状態は持たない。 */
export function ActionBar({
  step,
  answeredCount,
  totalCount,
  canReveal,
  busy,
  errorMessage,
  finishedMessage,
  onReveal,
  onFinish,
}: ActionBarProps) {
  return (
    <div className="sticky bottom-0 border-t border-line bg-white">
      <div className="mx-auto flex max-w-[860px] flex-wrap items-center justify-between gap-x-6 gap-y-2.5 px-6 py-3.5">
        <p className="font-semibold">
          答えた問い {answeredCount} / {totalCount}
        </p>

        <div className="flex min-h-12 flex-wrap items-center gap-x-[18px] gap-y-2">
          {step === "answering" && (
            <>
              <Note>
                {canReveal
                  ? "押したあとは、答えを直せません。"
                  : `あと${totalCount - answeredCount}問`}
              </Note>
              <PrimaryButton disabled={!canReveal || busy} onClick={onReveal}>
                答えを見る
              </PrimaryButton>
            </>
          )}
          {step === "checking" && (
            <>
              <Note>要点を確かめたら、終えます。</Note>
              <PrimaryButton disabled={busy} onClick={onFinish}>
                終える
              </PrimaryButton>
            </>
          )}
          {step === "finished" && (
            <p role="status" className="font-semibold">
              {finishedMessage}
            </p>
          )}
        </div>

        {errorMessage !== "" && (
          <p role="alert" className="w-full font-semibold text-danger">
            {errorMessage}
          </p>
        )}
      </div>
    </div>
  );
}

function Note({ children }: { children: React.ReactNode }) {
  return <span className="text-[15px] text-muted">{children}</span>;
}

function PrimaryButton(props: React.ComponentProps<"button">) {
  return (
    <button
      type="button"
      className="h-12 cursor-pointer rounded-lg bg-accent px-7 font-semibold text-white disabled:cursor-default disabled:bg-disabled disabled:text-muted"
      {...props}
    />
  );
}
