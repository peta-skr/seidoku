"use client";

import { ActionBar } from "./action-bar";
import { ArticleHeader } from "./article-header";
import { dummyArticle, dummyQuestions, dummyStep } from "./dummy-data";
import { QuestionCard } from "./question-card";

/** 問いを見て、読みながら答える画面。今は仮のデータを並べるだけで、入力欄とボタンは動かない。 */
export function AnswerView() {
  return (
    <>
      <main className="mx-auto w-full max-w-[860px] flex-1 px-6 pt-10 pb-6">
        <ArticleHeader
          title={dummyArticle.title}
          sourceUrl={dummyArticle.sourceUrl}
        />
        <ol>
          {dummyQuestions.map((question, index) => (
            <QuestionCard
              key={question.id}
              number={index + 1}
              body={question.body}
              answer={question.answer}
              filled={question.filled}
              gaveUp={question.gaveUp}
              locked={question.locked}
              keyPoints={question.keyPoints}
              onAnswerChange={() => {}}
              onGiveUp={() => {}}
            />
          ))}
        </ol>
      </main>
      <ActionBar
        step={dummyStep}
        answeredCount={dummyQuestions.filter((q) => q.filled).length}
        totalCount={dummyQuestions.length}
        canReveal={false}
        busy={false}
        errorMessage=""
        onReveal={() => {}}
        onFinish={() => {}}
      />
    </>
  );
}
