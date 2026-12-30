/** 問いを出せないときに、ページの中身の代わりに出す文。読み込んでいるときや、記事が見つからないときに使う。 */
export function PageMessage({ children }: { children: React.ReactNode }) {
  return (
    <main className="mx-auto w-full max-w-[948px] px-4 pt-12 pb-14 sm:px-6">
      <p role="status" className="text-muted">
        {children}
      </p>
    </main>
  );
}
