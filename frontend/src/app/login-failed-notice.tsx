"use client";

import { usePathname, useSearchParams } from "next/navigation";
import { useEffect, useState } from "react";

/**
 * ログインに失敗して戻ってきたときに、文を出す。サーバーは、戻す URL に login=failed を付けて知らせてくる。
 * 読み込み直したときにもう一度出ないように、URL からは消す。ほかのページへ移ると、文も消える。
 */
export function LoginFailedNotice() {
  const pathname = usePathname();
  const searchParams = useSearchParams();
  // URL から消したあとも文を出しておくため、失敗したページを覚えておく
  const [failedPath] = useState(() =>
    searchParams.get("login") === "failed" ? pathname : null,
  );

  useEffect(() => {
    const url = new URL(window.location.href);
    if (url.searchParams.get("login") !== "failed") return;

    url.searchParams.delete("login");
    window.history.replaceState(null, "", url);
  }, []);

  if (failedPath !== pathname) return null;

  return (
    <p
      role="alert"
      className="border-b border-line bg-panel px-4 py-3 text-center font-semibold text-danger"
    >
      ログインできませんでした。もう一度試してください。続けて失敗するときは、時間をおいてください。
    </p>
  );
}
