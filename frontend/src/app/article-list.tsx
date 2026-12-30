"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { ApiError, listArticles, type ArticleListItem } from "@/lib/api";
import { searchArticles } from "@/lib/search-articles";
import { GenrePicture } from "./genre-picture";
import { LineIcon } from "./line-icon";

/** 記事を並べる順。新しいか古いかは、記事を登録した日時で決まる。 */
type Order = "newest" | "oldest";

/** 登録してある記事の一覧。検索と並び替えができる。カードを押すと、その記事のページへ移る。 */
export function ArticleList() {
  // null は、まだ読み込んでいないこと。記事が1本もないとき（空の配列）と分ける
  const [articles, setArticles] = useState<ArticleListItem[] | null>(null);
  const [errorMessage, setErrorMessage] = useState("");
  const [query, setQuery] = useState("");
  const [order, setOrder] = useState<Order>("newest");

  useEffect(() => {
    async function load() {
      try {
        setArticles(await listArticles());
      } catch (error) {
        // ApiError 以外は、このコードの間違い。隠さずに投げ直す
        if (!(error instanceof ApiError)) throw error;
        setErrorMessage(error.message);
      }
    }

    load();
  }, []);

  if (errorMessage !== "") {
    return (
      <p role="alert" className="font-semibold text-danger">
        {errorMessage}
      </p>
    );
  }

  if (articles === null) {
    return (
      <p role="status" className="text-muted">
        読み込んでいます。
      </p>
    );
  }

  if (articles.length === 0) {
    return <p className="text-muted">まだ記事がありません。</p>;
  }

  const found = searchArticles(articles, query);
  // API は新しい順で返すので、古い順は、それを逆にする
  const shown = order === "newest" ? found : found.toReversed();

  return (
    <>
      <div className="mb-4 flex justify-between gap-2.5 sm:mb-6">
        <div className="relative min-w-0 grow sm:max-w-[360px]">
          <LineIcon
            name="search"
            className="pointer-events-none absolute top-1/2 left-3.5 size-[18px] -translate-y-1/2 text-muted"
          />
          {/* 日本語を変換している途中の文字では絞らない。「ぶんさん」と打ったところで、一覧が空にならないようにするため */}
          <input
            type="search"
            aria-label="記事を検索"
            placeholder="題、ジャンル、サイト名"
            autoComplete="off"
            onChange={(event) => {
              const { isComposing } = event.nativeEvent as InputEvent;
              if (!isComposing) setQuery(event.target.value);
            }}
            onCompositionEnd={(event) => setQuery(event.currentTarget.value)}
            className="h-11 w-full rounded-lg border border-edge bg-field pr-2.5 pl-10 placeholder:text-sm placeholder:text-muted"
          />
        </div>
        <select
          aria-label="記事の並び"
          value={order}
          onChange={(event) => setOrder(event.target.value as Order)}
          className="h-11 shrink-0 cursor-pointer rounded-lg border border-edge bg-field px-2.5 text-base"
        >
          <option value="newest">新しい順</option>
          <option value="oldest">古い順</option>
        </select>
      </div>

      {/* 文が出たことを読み上げるには、枠が先にないといけないので、枠はいつも置いておく */}
      <p role="status" className="text-muted">
        {shown.length === 0 && "見つかりませんでした。"}
      </p>

      <ul className="grid gap-3.5 sm:grid-cols-2 sm:gap-6 lg:grid-cols-3">
        {shown.map((article) => (
          <li key={article.id}>
            {/* 題だけでなく、カードのどこを押しても移れるように、カードの全部をリンクにする */}
            <Link
              href={`/articles/${article.id}`}
              className="group flex h-full overflow-hidden rounded-[14px] border border-line bg-panel wrap-anywhere transition hover:border-accent motion-safe:hover:-translate-y-1 sm:flex-col sm:rounded-2xl"
            >
              <GenrePicture genre={article.genre} />
              <div className="flex grow flex-col px-3.5 py-[13px] sm:px-5 sm:pt-[17px] sm:pb-4">
                <span className="text-sm leading-[1.6] text-muted">
                  {new URL(article.source_url).hostname}・全
                  {article.question_count}問
                </span>
                <h2 className="mt-1 mb-2.5 text-base leading-[1.55] font-bold sm:mb-4 sm:text-lg sm:leading-[1.6]">
                  {article.title}
                </h2>
                <span className="mt-auto flex items-center justify-between text-sm font-bold text-accent sm:text-[15px]">
                  問いを見る
                  <span className="rounded-full border border-line p-1.5 text-ink transition group-hover:border-accent group-hover:bg-accent group-hover:text-on-accent sm:p-[7px]">
                    <LineIcon name="next" className="size-[18px]" />
                  </span>
                </span>
              </div>
            </Link>
          </li>
        ))}
      </ul>
    </>
  );
}
