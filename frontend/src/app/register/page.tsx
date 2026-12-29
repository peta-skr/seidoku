import { notFound } from "next/navigation";
import { isDemo } from "@/lib/demo";
import { FlowSteps } from "../flow-steps";
import { RegisterForm } from "./register-form";

/** 記事を登録するページ。デモでは登録できないので、URL をじかに開かれても、ページがないものとして返す。 */
export default function RegisterPage() {
  if (isDemo) notFound();

  return (
    <main className="mx-auto w-full max-w-[860px] px-6 pt-12 pb-14">
      <h1 className="text-[40px] leading-[1.35] font-extrabold">
        記事を登録する
      </h1>
      <p className="mt-3 mb-7 text-muted">
        技術記事の URL を入れると、読む前の問いを作ります。
      </p>

      <RegisterForm />

      <FlowSteps heading="登録したあとの流れ" />
    </main>
  );
}
