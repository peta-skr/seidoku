"use client";

import Link from "next/link";
import { useState } from "react";
import { ApiError, logout } from "@/lib/api";
import { useLogin } from "@/lib/login";
import { LineIcon } from "./line-icon";
import { LoginLink } from "./login-link";

const primaryClassName =
  "flex h-11 shrink-0 items-center gap-1 whitespace-nowrap rounded-lg bg-accent px-2.5 text-sm font-bold text-on-accent hover:brightness-108 sm:gap-2.5 sm:px-[22px] sm:text-[15px]";

/**
 * 上の帯の右に出すボタン。ログインしていれば、ログアウトと記事の登録。していなければ、ログイン。
 * ログインしているかが分からないあいだは、何も出さない。違うボタンが一瞬見えるのを防ぐため。
 */
export function HeaderActions() {
  const { login, onLoggedOut } = useLogin();
  const [busy, setBusy] = useState(false);
  const [errorMessage, setErrorMessage] = useState("");

  async function handleLogout() {
    setBusy(true);
    setErrorMessage("");
    try {
      await logout();
      onLoggedOut();
    } catch (error) {
      if (!(error instanceof ApiError)) throw error;
      setErrorMessage(error.message);
    } finally {
      setBusy(false);
    }
  }

  if (login.status !== "ready") return null;

  if (login.userId === null) {
    return <LoginLink className={primaryClassName}>ログイン</LoginLink>;
  }

  return (
    <>
      <button
        type="button"
        onClick={handleLogout}
        disabled={busy}
        className="h-11 shrink-0 cursor-pointer whitespace-nowrap rounded-lg px-1 text-sm font-medium text-muted enabled:hover:bg-soft enabled:hover:text-ink disabled:cursor-default sm:px-3"
      >
        ログアウト
      </button>
      <Link href="/register" className={primaryClassName}>
        <LineIcon name="add" />
        {/* 狭い画面では、ほかのボタンと並ぶように短くする。読み上げは、いつも「記事を登録」になる */}
        <span className="max-[359px]:sr-only">
          <span className="max-sm:sr-only">記事を</span>登録
        </span>
      </Link>
      {errorMessage !== "" && (
        <p
          role="alert"
          className="fixed inset-x-4 top-[84px] z-10 mx-auto max-w-[560px] rounded-lg border border-line bg-panel px-4 py-3 font-semibold text-danger"
        >
          ログアウトできませんでした。{errorMessage}
        </p>
      )}
    </>
  );
}
