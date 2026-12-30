"use client";

import { useServerInsertedHTML } from "next/navigation";
import { useRef } from "react";
import { themeStorageKey } from "@/lib/theme";

const script = `try{const t=localStorage.getItem("${themeStorageKey}");if(t==="light"||t==="dark")document.documentElement.dataset.theme=t}catch{}`;

/**
 * ボタンで選んだ色を、画面を描く前に付けるスクリプト。描いたあとに付けると、開くたびに一瞬だけ違う色が見えるため。
 * useServerInsertedHTML を使うのは、サーバーが返す HTML にだけ入れるため。部品の中にじかに書くと、React が警告を出す。
 */
export function ThemeScript() {
  // HTML を少しずつ返すあいだに何度も呼ばれるので、1回だけ入れる
  const inserted = useRef(false);

  useServerInsertedHTML(() => {
    if (inserted.current) return null;
    inserted.current = true;
    return <script dangerouslySetInnerHTML={{ __html: script }} />;
  });

  return null;
}
