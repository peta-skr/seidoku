import { FlowSteps } from "../flow-steps";
import { RegisterForm } from "./register-form";

/** 記事を登録するページ。 */
export default function RegisterPage() {
  return (
    <main className="mx-auto w-full max-w-[948px] px-4 pt-8 pb-14 sm:px-6 sm:pt-12">
      <h1 className="text-[26px] leading-[1.4] font-bold sm:text-[34px]">
        記事を登録する
      </h1>
      <div className="mt-2 mb-7 text-muted">
        <p>技術記事の URL を入れると、読む前の問いを作ります。</p>
        {/* サイトは、backend/internal/article/page.go の articlePages と合わせる */}
        <p>
          今登録できるのは、Zenn と Qiita の記事です。対応するサイトは、これから増えることがあります。
        </p>
        {/* 回数は、backend/internal/quota の dailyLimit と合わせる */}
        <p>
          登録できるのは、1日3回までです。問いを作れなかったときも、1回に数えます。
        </p>
      </div>

      <RegisterForm />

      <FlowSteps heading="登録したあとの流れ" />
    </main>
  );
}
