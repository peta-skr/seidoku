import Link from "next/link";
import { LineIcon } from "@/app/line-icon";

type ArticleHeaderProps = {
  /** 記事の題 */
  title: string;
  /** 元の記事を開くための URL */
  sourceUrl: string;
  /** 問いの前に出す文 */
  lead: string;
};

/** 一覧に戻るリンク、記事の題、元の記事へのリンク。本文は画面に出さないので、利用者は元の記事のリンクから読む。 */
export function ArticleHeader({ title, sourceUrl, lead }: ArticleHeaderProps) {
  return (
    <div className="wrap-anywhere">
      <Link
        href="/"
        className="mb-2 inline-flex min-h-11 items-center gap-2 text-[15px] font-medium text-muted hover:text-accent sm:mb-4"
      >
        <LineIcon name="back" />
        記事一覧に戻る
      </Link>
      <div className="border-b-2 border-ink pb-4 sm:pb-5">
        <p className="text-sm text-muted">{new URL(sourceUrl).hostname}</p>
        <h1 className="mt-1 mb-2 text-[23px] leading-[1.5] font-bold sm:text-[32px]">
          {title}
        </h1>
        {/* 別のタブで開く。この画面を残したまま、記事と並べて読めるようにするため */}
        <a
          href={sourceUrl}
          target="_blank"
          rel="noreferrer"
          className="inline-flex min-h-11 items-center gap-2 text-[15px] font-bold text-accent underline-offset-4 hover:underline"
        >
          元の記事を開く
          <LineIcon name="external" className="size-[17px]" />
        </a>
      </div>
      <p className="my-6 break-phrase text-[15px] text-muted">{lead}</p>
    </div>
  );
}
