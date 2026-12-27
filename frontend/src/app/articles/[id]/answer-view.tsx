"use client";

import { useParams } from "next/navigation";
import { ActionBar, type Step } from "./action-bar";
import { ArticleHeader } from "./article-header";
import { PageMessage } from "./page-message";
import { QuestionCard } from "./question-card";
import { useEffect, useState } from "react";
import {
  ApiError,
  finishArticle,
  getAnswers,
  getArticle,
  getKeyPoints,
  type AnswerRecord,
  type Article,
  type ArticleKeyPoints,
} from "@/lib/api";
import { loadDraft, removeDraft, saveDraft } from "@/lib/draft";

/** 問いを見て、読みながら答え、要点を確かめて終えるまでの画面。 */
export function AnswerView() {
  const params = useParams<{ id: string }>();
  const [article, setArticle] = useState<Article | null>(null);
  const [errorMessage, setErrorMessage] = useState<string>("");
  const [answers, setAnswers] = useState<Record<string, string>>({});
  const [gaveUp, setGaveUp] = useState<Record<string, boolean>>({});
  const [step, setStep] = useState<Step>("answering");
  const [keyPoints, setKeyPoints] = useState<ArticleKeyPoints | null>(null);
  const [actionError, setActionError] = useState<string>("");
  const [busy, setBusy] = useState<boolean>(false);

  useEffect(() => {
    async function load() {
      try {
        // 両方がそろってから出す。読み終えた記事に、空の入力欄が一瞬出るのを防ぐため
        const [article, record] = await Promise.all([
          getArticle(params.id),
          getAnswers(params.id),
        ]);

        const restored = restore(params.id, record);

        // 要点は保存していないので、出す問いが1つでもあれば、取り直す
        if (
          restored.step !== "answering" ||
          Object.values(restored.gaveUp).includes(true)
        ) {
          setKeyPoints(await getKeyPoints(params.id));
        }

        setAnswers(restored.answers);
        setGaveUp(restored.gaveUp);
        setStep(restored.step);
        setArticle(article);
      } catch (error) {
        if (!(error instanceof ApiError)) throw error;
        setErrorMessage(error.message);
      }
    }

    load();
  }, [params.id]);

  // 答えが変わるたびに保存し、読み終えたら消す
  useEffect(() => {
    // 読み込む前に保存すると、前に書いた答えを空で上書きしてしまう
    if (article === null) return;

    if (step === "finished") {
      removeDraft(params.id);
      return;
    }
    saveDraft(params.id, { answers, gaveUp, revealed: step === "checking" });
  }, [params.id, article, answers, gaveUp, step]);

  if (errorMessage !== "") {
    return <PageMessage>{errorMessage}</PageMessage>;
  }

  if (article === null) {
    return <PageMessage>読み込んでいます。</PageMessage>;
  }

  // 登録の画面からは移ってこない。URL をじかに開いたときだけ、ここに来る
  if (article.questions.length === 0) {
    return (
      <main className="mx-auto w-full max-w-[860px] flex-1 px-6 pt-10 pb-6">
        <ArticleHeader
          title={article.title}
          sourceUrl={article.source_url}
          lead="この記事には、問いがありません。"
        />
      </main>
    );
  }

  // 空白だけの答えは、埋まっていないとみなす。サーバーも、空白だけの答えを断る
  function isFilled(questionId: string): boolean {
    return (
      (gaveUp[questionId] ?? false) || (answers[questionId] ?? "").trim() !== ""
    );
  }

  async function handleReveal() {
    setBusy(true);
    setActionError("");
    try {
      const res = await getKeyPoints(params.id);
      setKeyPoints(res);
      setStep("checking");
    } catch (error) {
      if (!(error instanceof ApiError)) throw error;
      setActionError(error.message);
    } finally {
      setBusy(false);
    }
  }

  async function handleGiveUp(questionId: string) {
    setBusy(true);
    setActionError("");
    try {
      const res = await getKeyPoints(params.id);
      setKeyPoints(res);
      // 待つあいだに別の問いでも押されることがあるので、最新の値をもとにする
      setGaveUp((prev) => ({ ...prev, [questionId]: true }));
    } catch (error) {
      if (!(error instanceof ApiError)) throw error;
      setActionError(error.message);
    } finally {
      setBusy(false);
    }
  }

  async function handleFinish() {
    if (article === null) return;

    setBusy(true);
    setActionError("");
    try {
      const list = article.questions.map((question) => ({
        question_id: question.id,
        answer: answers[question.id] ?? "",
        gave_up: gaveUp[question.id] ?? false,
      }));
      await finishArticle(params.id, list);
      setStep("finished");
    } catch (error) {
      if (!(error instanceof ApiError)) throw error;
      setActionError(error.message);
    } finally {
      setBusy(false);
    }
  }

  let answeredCount = 0;

  for (const question of article.questions) {
    if (isFilled(question.id)) {
      answeredCount++;
    }
  }

  return (
    <>
      <main className="mx-auto w-full max-w-[860px] flex-1 px-6 pt-10 pb-6">
        <ArticleHeader
          title={article.title}
          sourceUrl={article.source_url}
          lead="先に問いを読んでから、記事を開きます。読みながら、答えを書きます。"
        />
        <ol>
          {article.questions.map((question, index) => (
            <QuestionCard
              key={question.id}
              number={index + 1}
              body={question.body}
              answer={answers[question.id] ?? ""}
              filled={isFilled(question.id)}
              gaveUp={gaveUp[question.id] ?? false}
              locked={step !== "answering"}
              keyPoints={
                step !== "answering" || gaveUp[question.id]
                  ? (keyPoints?.questions.find((q) => q.id === question.id)
                      ?.key_points ?? null)
                  : null
              }
              onAnswerChange={(text) => {
                setAnswers({ ...answers, [question.id]: text });
              }}
              onGiveUp={() => handleGiveUp(question.id)}
            />
          ))}
        </ol>
      </main>
      <ActionBar
        step={step}
        answeredCount={answeredCount}
        totalCount={article.questions.length}
        canReveal={answeredCount === article.questions.length}
        busy={busy}
        errorMessage={actionError}
        onReveal={handleReveal}
        onFinish={handleFinish}
      />
    </>
  );
}

/**
 * 画面を開いたときの、答えと段階を決める。
 * 読み終えた記事なら、サーバーの記録から戻す。まだなら、ブラウザに保存した書きかけから戻す。どちらもなければ、空で始める。
 */
function restore(
  articleId: string,
  record: AnswerRecord,
): {
  answers: Record<string, string>;
  gaveUp: Record<string, boolean>;
  step: Step;
} {
  if (record.finished_at !== null) {
    const answers: Record<string, string> = {};
    const gaveUp: Record<string, boolean> = {};
    for (const answer of record.answers) {
      answers[answer.question_id] = answer.answer;
      gaveUp[answer.question_id] = answer.gave_up;
    }
    return { answers, gaveUp, step: "finished" };
  }

  const draft = loadDraft(articleId);
  if (draft === null) {
    return { answers: {}, gaveUp: {}, step: "answering" };
  }
  return {
    answers: draft.answers,
    gaveUp: draft.gaveUp,
    step: draft.revealed ? "checking" : "answering",
  };
}
