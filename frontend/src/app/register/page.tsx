import { notFound } from "next/navigation";
import { isDemo } from "@/lib/demo";
import { FlowSteps } from "../flow-steps";
import { RegisterForm } from "./register-form";

/** 記事を登録するページ。デモでは登録できないので、URL をじかに開かれても、ページがないものとして返す。 */
export default function RegisterPage() {
  if (isDemo) notFound();

  return (
    <main className="mx-auto w-full max-w-[948px] px-4 pt-8 pb-14 sm:px-6 sm:pt-12">
      <h1 className="text-[26px] leading-[1.4] font-bold sm:text-[34px]">
        記事を登録する
      </h1>
      <p className="mt-2 mb-7 text-muted">
        技術記事の URL を入れると、読む前の問いを作ります。
      </p>

      <RegisterForm />

      <FlowSteps heading="登録したあとの流れ" />
    </main>
  );
}
