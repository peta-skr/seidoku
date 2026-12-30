"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { ApiError, listArticles, type ArticleListItem } from "@/lib/api";
import { GenrePicture } from "./genre-picture";
import { LineIcon } from "./line-icon";

/** 登録してある記事の一覧。カードを押すと、その記事のページへ移る。 */
export function ArticleList() {
  // null は、まだ読み込んでいないこと。記事が1本もないとき（空の配列）と分ける
  const [articles, setArticles] = useState<ArticleListItem[] | null>(null);
  const [errorMessage, setErrorMessage] = useState("");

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

  return (
    <ul className="grid gap-3.5 sm:grid-cols-2 sm:gap-6 lg:grid-cols-3">
      {articles.map((article) => (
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
  );
}
