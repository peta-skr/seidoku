"use client";

import { usePathname } from "next/navigation";

type LoginLinkProps = {
  className?: string;
  children: React.ReactNode;
};

/**
 * GitHub でログインするリンク。終わると、今開いているページに戻ってくる。
 * next/link を使わないのは、押す前に先読みされるのを防ぐため。開くだけで、ログインの手続きが始まってしまう。
 */
export function LoginLink({ className, children }: LoginLinkProps) {
  const pathname = usePathname();

  return (
    <a
      href={`/api/login?return_to=${encodeURIComponent(pathname)}`}
      className={className}
    >
      {children}
    </a>
  );
}
