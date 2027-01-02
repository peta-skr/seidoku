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
  notLoggedInCode,
  type Answer,
  type AnswerRecord,
  type Article,
  type ArticleKeyPoints,
} from "@/lib/api";
import {
  loadDraft,
  removeDraft,
  saveDraft,
  takeOverGuestDraft,
} from "@/lib/draft";
import { useLogin } from "@/lib/login";

/** 問いを見て、読みながら答え、要点を確かめて終えるまでの画面。だれの答えを出すかが分かってから、中身を出す。 */
export function AnswerView() {
  const { login } = useLogin();

  if (login.status === "loading") {
    return <PageMessage>読み込んでいます。</PageMessage>;
  }
  if (login.status === "failed") {
    return <PageMessage>{login.message}</PageMessage>;
  }
  // key を変えると、中の状態が最初からになる。ログアウトしたあとに、前の人の答えが画面に残らないようにするため
  return <UserAnswerView key={login.userId ?? "guest"} userId={login.userId} />;
}

/** userId の利用者の答えを出す画面。ログインしていなければ userId は null で、答えはブラウザにだけ残す。 */
function UserAnswerView({ userId }: { userId: string | null }) {
  const params = useParams<{ id: string }>();
  const [article, setArticle] = useState<Article | null>(null);
  const [errorMessage, setErrorMessage] = useState<string>("");
  const [answers, setAnswers] = useState<Record<string, string>>({});
  const [gaveUp, setGaveUp] = useState<Record<string, boolean>>({});
  const [step, setStep] = useState<Step>("answering");
  const [keyPoints, setKeyPoints] = useState<ArticleKeyPoints | null>(null);
  const [actionError, setActionError] = useState<string>("");
  const [needsLogin, setNeedsLogin] = useState<boolean>(false);
  const [finishedElsewhere, setFinishedElsewhere] = useState<boolean>(false);
  const [busy, setBusy] = useState<boolean>(false);

  useEffect(() => {
    async function load() {
      try {
        // 両方がそろってから出す。読み終えた記事に、空の入力欄が一瞬出るのを防ぐため。
        // ログインしていなければ、サーバーに記録はない
        const [article, record] = await Promise.all([
          getArticle(params.id),
          userId === null ? null : getAnswers(params.id),
        ]);

        const restored = restore(userId, params.id, record);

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
  }, [params.id, userId]);

  // 答えが変わるたびに保存する。読み終えたら、サーバーに記録があるので消す。
  // ログインしていなければ、サーバーに記録がないので、読み終えたあとも残す
  useEffect(() => {
    // 読み込む前に保存すると、前に書いた答えを空で上書きしてしまう
    if (article === null) return;

    if (step === "finished" && userId !== null) {
      removeDraft(userId, params.id);
      return;
    }
    saveDraft(userId, params.id, {
      answers,
      gaveUp,
      revealed: step !== "answering",
      finished: step === "finished",
    });
  }, [params.id, userId, article, answers, gaveUp, step]);

  if (errorMessage !== "") {
    return <PageMessage>{errorMessage}</PageMessage>;
  }

  if (article === null) {
    return <PageMessage>読み込んでいます。</PageMessage>;
  }

  // 登録の画面からは移ってこない。URL をじかに開いたときだけ、ここに来る
  if (article.questions.length === 0) {
    return (
      <main className="mx-auto w-full max-w-[948px] flex-1 px-4 pt-2 pb-6 sm:px-6 sm:pt-5">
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
    setNeedsLogin(false);
    try {
      const list = article.questions.map((question) => ({
        question_id: question.id,
        answer: answers[question.id] ?? "",
        gave_up: gaveUp[question.id] ?? false,
      }));
      if (userId !== null) {
        await finishArticle(params.id, list);

        // 別の端末で先に終えていると、今送った答えは残らない。画面に出すものを、残っている記録に合わせる
        const record = await getAnswers(params.id);
        const saved = fromRecord(record);
        setAnswers(saved.answers);
        setGaveUp(saved.gaveUp);
        setFinishedElsewhere(!isSameAnswers(list, record.answers));
      }
      setStep("finished");
    } catch (error) {
      if (!(error instanceof ApiError)) throw error;
      setActionError(error.message);
      setNeedsLogin(error.code === notLoggedInCode);
    } finally {
      setBusy(false);
    }
  }

  let finishedMessage = "読み終えました。書いた答えは記録してあります。";
  if (userId === null) {
    finishedMessage = "読み終えました。書いた答えは、このブラウザに残ります。";
  } else if (finishedElsewhere) {
    finishedMessage =
      "別の端末で、もう終えています。先に書いた答えを表示しています。";
  }

  let answeredCount = 0;

  for (const question of article.questions) {
    if (isFilled(question.id)) {
      answeredCount++;
    }
  }

  return (
    <>
      <main className="mx-auto w-full max-w-[948px] flex-1 px-4 pt-2 pb-6 sm:px-6 sm:pt-5">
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
        needsLogin={needsLogin}
        finishedMessage={finishedMessage}
        onReveal={handleReveal}
        onFinish={handleFinish}
      />
    </>
  );
}

/**
 * 画面を開いたときの、答えと段階を決める。
 * 読み終えた記事なら、サーバーの記録から戻す。まだなら、ブラウザに置いた答えから戻す。どちらもなければ、空で始める。
 * ログインしていなければ、record は null。読み終えたかどうかも、ブラウザに置いたもので決める。
 */
function restore(
  userId: string | null,
  articleId: string,
  record: AnswerRecord | null,
): {
  answers: Record<string, string>;
  gaveUp: Record<string, boolean>;
  step: Step;
} {
  if (record !== null && record.finished_at !== null) {
    return { ...fromRecord(record), step: "finished" };
  }

  // ログインしないで書いた答えがあれば、続きから始められるようにする
  if (userId !== null) {
    takeOverGuestDraft(userId, articleId);
  }

  const draft = loadDraft(userId, articleId);
  if (draft === null) {
    return { answers: {}, gaveUp: {}, step: "answering" };
  }

  let step: Step = "answering";
  // ログインしないで終えた答えは、ログインしたあとに「終える」をもう一度押すと、サーバーに残る
  if (userId === null && draft.finished) {
    step = "finished";
  } else if (draft.revealed) {
    step = "checking";
  }
  return { answers: draft.answers, gaveUp: draft.gaveUp, step };
}

/** サーバーの記録を、画面で持つ形に直す。 */
function fromRecord(record: AnswerRecord): {
  answers: Record<string, string>;
  gaveUp: Record<string, boolean>;
} {
  const answers: Record<string, string> = {};
  const gaveUp: Record<string, boolean> = {};
  for (const answer of record.answers) {
    answers[answer.question_id] = answer.answer;
    gaveUp[answer.question_id] = answer.gave_up;
  }
  return { answers, gaveUp };
}

/** 送った答え sent が、残っている答え saved と同じか。違えば、別の端末で先に終えていたことになる。 */
function isSameAnswers(sent: Answer[], saved: Answer[]): boolean {
  return sent.every((a) =>
    saved.some(
      (b) =>
        a.question_id === b.question_id &&
        a.answer === b.answer &&
        a.gave_up === b.gave_up,
    ),
  );
}
