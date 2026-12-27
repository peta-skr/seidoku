"use client";

import { useParams } from "next/navigation";
import { ActionBar } from "./action-bar";
import { ArticleHeader } from "./article-header";
import { PageMessage } from "./page-message";
import { QuestionCard } from "./question-card";
import { useEffect, useState } from "react";
import { ApiError, getArticle, type Article } from "@/lib/api";

/** 問いを見て、読みながら答える画面。今は記事と問いを出すだけで、入力欄とボタンは動かない。 */
export function AnswerView() {
  const params = useParams<{ id: string }>();
  const [article, setArticle] = useState<Article | null>(null);
  const [errorMessage, setErrorMessage] = useState<string>("");

  useEffect(() => {
    async function load() {
      try {
        const res = await getArticle(params.id);
        setArticle(res);
      } catch (error) {
        if (!(error instanceof ApiError)) throw error;
        setErrorMessage(error.message);
      }
    }

    load();
  }, [params.id]);

  if (errorMessage !== "") {
    return <PageMessage>{errorMessage}</PageMessage>;
  }

  if (article === null) {
    return <PageMessage>読み込んでいます。</PageMessage>;
  }

  return (
    <>
      <main className="mx-auto w-full max-w-[860px] flex-1 px-6 pt-10 pb-6">
        <ArticleHeader title={article.title} sourceUrl={article.source_url} />
        <ol>
          {article.questions.map((question, index) => (
            <QuestionCard
              key={question.id}
              number={index + 1}
              body={question.body}
              answer={""}
              filled={false}
              gaveUp={false}
              locked={false}
              keyPoints={null}
              onAnswerChange={() => {}}
              onGiveUp={() => {}}
            />
          ))}
        </ol>
      </main>
      <ActionBar
        step="answering"
        answeredCount={0}
        totalCount={article.questions.length}
        canReveal={false}
        busy={false}
        errorMessage=""
        onReveal={() => {}}
        onFinish={() => {}}
      />
    </>
  );
}
