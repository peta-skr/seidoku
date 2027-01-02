import { LineIcon } from "@/app/line-icon";
import { LoginLink } from "@/app/login-link";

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
  /** ログインが切れて失敗したか。true なら、失敗の文の隣に、ログインのリンクを出す */
  needsLogin: boolean;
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
  needsLogin,
  finishedMessage,
  onReveal,
  onFinish,
}: ActionBarProps) {
  return (
    <div className="sticky bottom-0 border-t border-line bg-panel">
      <div className="mx-auto flex max-w-[948px] flex-wrap items-center justify-between gap-x-6 gap-y-2.5 px-4 py-3.5 sm:px-6">
        <div className="flex flex-wrap items-center gap-x-4 font-semibold">
          <p>
            答えた問い {answeredCount} / {totalCount}
          </p>
          {/* 上の数を、棒の長さでも見せる。読み上げは、上の数だけで足りる */}
          <span
            aria-hidden="true"
            className="h-1.5 w-[120px] overflow-hidden rounded-full bg-line max-sm:w-16"
          >
            <span
              className="block h-full rounded-full bg-accent transition-[width]"
              style={{ width: `${(answeredCount / totalCount) * 100}%` }}
            />
          </span>
        </div>

        <div className="flex min-h-12 flex-wrap items-center gap-x-[18px] gap-y-2 max-sm:w-full max-sm:justify-between">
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
            <p role="status" className="flex items-center gap-2 font-semibold">
              <LineIcon name="check" className="size-5 text-done" />
              {finishedMessage}
            </p>
          )}
        </div>

        {errorMessage !== "" && (
          <p role="alert" className="w-full font-semibold text-danger">
            {errorMessage}
            {needsLogin && (
              <LoginLink className="ml-2 text-accent underline underline-offset-4">
                ログインする
              </LoginLink>
            )}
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
      className="h-12 cursor-pointer rounded-lg bg-accent px-7 font-bold text-on-accent enabled:hover:brightness-108 disabled:cursor-default disabled:bg-line disabled:text-muted"
      {...props}
    />
  );
}
