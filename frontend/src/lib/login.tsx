"use client";

import { createContext, useContext, useEffect, useState } from "react";
import { ApiError, getMe } from "./api";

/**
 * ログインしているか。
 * - loading：まだ分からない
 * - ready：分かった。userId は、ログインしていなければ null
 * - failed：確かめられなかった。ログインしていないのとは分ける。同じにすると、サーバーが止まっただけで、ログアウトしたように見えるため
 */
export type Login =
  | { status: "loading" }
  | { status: "ready"; userId: string | null }
  | { status: "failed"; message: string };

type LoginContextValue = {
  login: Login;
  /** ログアウトしたあとに呼ぶ。画面を、ログインしていない表示に変える */
  onLoggedOut: () => void;
};

const LoginContext = createContext<LoginContextValue | null>(null);

/** ページを開いたときに1回だけ、ログインしているかをサーバーに聞いて、中の部品に伝える。 */
export function LoginProvider({ children }: { children: React.ReactNode }) {
  const [login, setLogin] = useState<Login>({ status: "loading" });

  useEffect(() => {
    async function load() {
      try {
        setLogin({ status: "ready", userId: await getMe() });
      } catch (error) {
        if (!(error instanceof ApiError)) throw error;
        setLogin({ status: "failed", message: error.message });
      }
    }

    load();
  }, []);

  return (
    <LoginContext
      value={{
        login,
        onLoggedOut: () => setLogin({ status: "ready", userId: null }),
      }}
    >
      {children}
    </LoginContext>
  );
}

/** ログインしているかを返す。LoginProvider の中の部品で使う。 */
export function useLogin(): LoginContextValue {
  const value = useContext(LoginContext);
  if (value === null) {
    throw new Error("useLogin は、LoginProvider の中で使う");
  }
  return value;
}
