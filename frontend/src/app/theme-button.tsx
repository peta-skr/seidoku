"use client";

import { themeStorageKey } from "@/lib/theme";
import { LineIcon } from "./line-icon";

/**
 * 明るい画面と暗い画面を切り替えるボタン。一度も押していなければ、OS の設定に従う。
 * 今の色はサーバーでは分からないので、状態は持たない。2つの文を両方出しておき、CSS で片方だけを見せる。
 */
export function ThemeButton() {
  function handleClick() {
    const root = document.documentElement;
    const isDark =
      root.dataset.theme === undefined
        ? matchMedia("(prefers-color-scheme: dark)").matches
        : root.dataset.theme === "dark";
    const next = isDark ? "light" : "dark";

    root.dataset.theme = next;
    try {
      localStorage.setItem(themeStorageKey, next);
    } catch {
      // 保存できなくても、開いているあいだは切り替わるので、止めない
    }
  }

  return (
    <button
      type="button"
      onClick={handleClick}
      className="flex h-11 min-w-11 cursor-pointer items-center justify-center rounded-lg text-sm font-medium text-muted hover:bg-soft hover:text-ink sm:px-3"
    >
      <span className="flex items-center gap-2 dark:hidden">
        <LineIcon name="moon" />
        <span className="max-sm:sr-only">ダークモード</span>
      </span>
      <span className="hidden items-center gap-2 dark:flex">
        <LineIcon name="sun" />
        <span className="max-sm:sr-only">ライトモード</span>
      </span>
    </button>
  );
}
