"use client";

import { useRouter } from "next/navigation";
import { useState, type SubmitEvent } from "react";
import { ApiError, notLoggedInCode, registerArticle } from "@/lib/api";
import { useLogin } from "@/lib/login";
import { LoginLink } from "../login-link";

/**
 * 記事の URL を受け取って登録する欄。登録できたら、その記事のページへ移る。
 * 登録できるのはログインした人だけなので、していなければ、欄の代わりにログインのリンクを出す。
 */
export function RegisterForm() {
  const router = useRouter();
  const { login } = useLogin();
  const [url, setUrl] = useState("");
  const [working, setWorking] = useState(false);
  const [errorMessage, setErrorMessage] = useState("");
  const [needsLogin, setNeedsLogin] = useState(false);

  async function handleSubmit(event: SubmitEvent<HTMLFormElement>) {
    // ブラウザがもともと持っている送信（ページの読み込み直し）を止める
    event.preventDefault();
    setWorking(true);
    setErrorMessage("");
    setNeedsLogin(false);

    try {
      const article = await registerArticle(url);

      if (article.questions_failure_reason === null) {
        // 移り終わるまでボタンを止めておくので、working は true のままにする
        router.push(`/articles/${article.id}`);
        return;
      }
      setErrorMessage(article.questions_failure_reason);
    } catch (error) {
      // ApiError 以外は、このコードの間違い。隠さずに投げ直す
      if (!(error instanceof ApiError)) throw error;
      setErrorMessage(error.message);
      setNeedsLogin(error.code === notLoggedInCode);
    }
    setWorking(false);
  }

  if (login.status === "ready" && login.userId === null) {
    return (
      <p className="mb-10">
        記事を登録するには、ログインが要ります。
        <LoginLink className="ml-2 font-bold text-accent underline underline-offset-4">
          ログインする
        </LoginLink>
      </p>
    );
  }

  return (
    // noValidate は、ブラウザが出す確認の文を止める。URL の正しさは API が決め、同じ場所に文を出す
    <form onSubmit={handleSubmit} noValidate className="flex flex-col gap-2">
      <label htmlFor="article-url" className="text-[15px] font-semibold">
        記事の URL
      </label>
      <div className="flex flex-wrap gap-3">
        <input
          id="article-url"
          type="url"
          value={url}
          onChange={(event) => setUrl(event.target.value)}
          readOnly={working}
          className="h-[52px] min-w-0 flex-[1_1_300px] rounded-lg border border-edge bg-field px-4"
        />
        <button
          type="submit"
          disabled={working}
          className="h-[52px] cursor-pointer rounded-lg bg-accent px-[30px] font-bold text-on-accent enabled:hover:brightness-108 disabled:cursor-default disabled:bg-line disabled:text-muted"
        >
          登録する
        </button>
      </div>

      {/* 文が出ても下の部品が動かないように、2行分の高さを空けておく */}
      <div className="min-h-[62px] pt-1.5">
        {working && (
          <div role="status" className="flex items-center gap-3.5">
            <span
              aria-hidden="true"
              className="size-[26px] shrink-0 animate-spin rounded-full border-3 border-line border-t-accent motion-reduce:animate-none"
            />
            <p className="leading-[1.7]">
              問いを作っています。1分ほどかかります。
              <br />
              このページを閉じずにお待ちください。
            </p>
          </div>
        )}
        {errorMessage && (
          <p role="alert" className="font-semibold text-danger">
            {errorMessage}
            {needsLogin && (
              <LoginLink className="ml-2 text-accent underline underline-offset-4">
                ログインする
              </LoginLink>
            )}
          </p>
        )}
      </div>
    </form>
  );
}
