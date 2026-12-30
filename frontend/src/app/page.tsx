import { ArticleList } from "./article-list";
import { FlowSteps } from "./flow-steps";
import { Wave } from "./wave";

/** トップページ。登録した記事から、読む記事を選ぶ。 */
export default function TopPage() {
  return (
    <main className="mx-auto w-full max-w-[1148px] px-4 pt-4 pb-14 sm:px-6 sm:pt-8">
      <div className="relative isolate mb-6 flex items-center overflow-hidden rounded-[18px] border border-line bg-linear-[110deg,light-dark(#e9e4ff,#25233a),light-dark(#e6e6fc,#1e2034)_60%,light-dark(#dcecfa,#1b2337)] px-[18px] py-5 sm:mb-8 sm:min-h-[156px] sm:px-11">
        <Wave />
        <div>
          <h1 className="text-[22px] leading-[1.4] font-bold sm:text-[38px]">
            今日は何を読む？
          </h1>
          {/* スマホでは、波と重ならない所で折り返す */}
          <p className="mt-1 break-phrase text-sm font-medium text-[light-dark(#4b4a68,#c0bbdf)] max-sm:max-w-[14em] max-sm:leading-[1.6] sm:text-base">
            問いをヒントに、技術記事を読んでみよう。
          </p>
        </div>
      </div>

      <ArticleList />

      <FlowSteps heading="選んだあとの流れ" />
    </main>
  );
}
