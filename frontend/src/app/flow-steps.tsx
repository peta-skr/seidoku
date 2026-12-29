const steps = [
  "読む前に、問いだけを見る",
  "元の記事を読みながら、問いの答えを書く",
  "全部書いたら、要点を確かめて終える",
];

/** 記事を開いてから終えるまでの流れ。トップページと、記事を登録するページの下に出す。 */
export function FlowSteps({ heading }: { heading: string }) {
  return (
    <>
      <h2 className="mt-9 mb-4 font-semibold">{heading}</h2>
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
    </>
  );
}
