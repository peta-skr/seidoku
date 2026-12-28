import { isDemo } from "@/lib/demo";
import { ArticleList } from "./article-list";
import { RegisterForm } from "./register-form";

const steps = [
  "読む前に、問いだけを見る",
  "元の記事を読みながら、問いの答えを書く",
  "全部書いたら、要点を確かめて終える",
];

/** トップページ。記事を登録し、登録した記事を選ぶ。デモでは登録できないので、選ぶだけになる。 */
export default function TopPage() {
  return (
    <main className="mx-auto w-full max-w-[860px] px-6 pt-12 pb-14">
      <h1 className="text-[40px] leading-[1.35] font-extrabold">
        {isDemo ? "記事を選ぶ" : "記事を登録する"}
      </h1>
      <p className="mt-3 mb-7 text-muted">
        {isDemo
          ? "技術記事を、先に問いを見てから読みます。気になる記事を選んでください。"
          : "技術記事の URL を入れると、読む前の問いを作ります。"}
      </p>

      {!isDemo && (
        <>
          <RegisterForm />
          <h2 className="mt-9 mb-4 font-semibold">登録した記事</h2>
        </>
      )}
      <ArticleList />

      <h2 className="mt-9 mb-4 font-semibold">
        {isDemo ? "選んだあとの流れ" : "登録したあとの流れ"}
      </h2>
      <ol className="flex flex-wrap gap-x-7 gap-y-[18px]">
        {steps.map((step, index) => (
          <li
            key={step}
            className="flex min-w-0 flex-[1_1_220px] items-center gap-3.5 leading-[1.6]"
          >
            <span
              aria-hidden="true"
              className="flex size-10 shrink-0 items-center justify-center rounded-full bg-accent text-[17px] leading-none font-extrabold text-white"
            >
              {index + 1}
            </span>
            {step}
          </li>
        ))}
      </ol>
    </main>
  );
}
