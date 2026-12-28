import Link from "next/link";
import { isDemo } from "@/lib/demo";
import { ArticleList } from "./article-list";
import { FlowSteps } from "./flow-steps";

/** トップページ。登録した記事から、読む記事を選ぶ。デモでは登録できないので、登録のページへ移るボタンを出さない。 */
export default function TopPage() {
  return (
    <main className="mx-auto w-full max-w-[860px] px-6 pt-12 pb-14">
      <h1 className="text-[40px] leading-[1.35] font-extrabold">記事を選ぶ</h1>
      <p className="mt-3 mb-7 text-muted">
        技術記事を、先に問いを見てから読みます。気になる記事を選んでください。
      </p>

      {!isDemo && (
        <Link
          href="/register"
          className="mb-7 inline-flex h-[52px] items-center rounded-lg bg-accent px-[30px] font-semibold text-white"
        >
          記事を登録する
        </Link>
      )}
      <ArticleList />

      <FlowSteps heading="選んだあとの流れ" />
    </main>
  );
}
