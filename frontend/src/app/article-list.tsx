"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { ApiError, listArticles, type ArticleListItem } from "@/lib/api";

/** 登録してある記事の一覧。押すと、その記事のページへ移る。 */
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
    <ul className="border-t border-line">
      {articles.map((article) => (
        <li key={article.id} className="border-b border-line">
          {/* 題だけでなく、行のどこを押しても移れるように、行の全部をリンクにする */}
          <Link
            href={`/articles/${article.id}`}
            className="group block py-4 wrap-anywhere"
          >
            <span className="block text-lg leading-[1.6] font-semibold text-accent underline-offset-4 group-hover:underline">
              {article.title}
            </span>
            <span className="mt-1 block text-[15px] text-muted">
              {new URL(article.source_url).hostname}・問い
              {article.question_count}つ
            </span>
          </Link>
        </li>
      ))}
    </ul>
  );
}
