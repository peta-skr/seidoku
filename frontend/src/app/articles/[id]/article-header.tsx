type ArticleHeaderProps = {
  /** 記事の題 */
  title: string;
  /** 元の記事を開くための URL */
  sourceUrl: string;
};

/** 記事の題と、元の記事へのリンク。本文は画面に出さないので、利用者はこのリンクから読む。 */
export function ArticleHeader({ title, sourceUrl }: ArticleHeaderProps) {
  return (
    <div className="pb-11 wrap-anywhere">
      <h1 className="text-[32px] leading-[1.45] font-extrabold">{title}</h1>
      <p className="mt-3 text-muted">
        先に問いを読んでから、記事を開きます。読みながら、答えを書きます。
      </p>
      {/* 別のタブで開く。この画面を残したまま、記事と並べて読めるようにするため */}
      <a
        href={sourceUrl}
        target="_blank"
        rel="noreferrer"
        className="mt-3 inline-flex min-h-11 items-center gap-2 font-semibold text-accent underline underline-offset-4"
      >
        元の記事を開く
        <svg
          aria-hidden="true"
          viewBox="0 0 16 16"
          className="size-3.5 fill-none stroke-current stroke-2"
        >
          <path d="M5 3h8v8M13 3L3 13" />
        </svg>
      </a>
    </div>
  );
}
