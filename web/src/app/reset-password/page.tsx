"use client";
import { useState, type FormEvent } from "react";
import Link from "next/link";
import { api, APIError, message, clearCredentials } from "@/lib/api/client";
import { Button } from "@/components/ui/button";
import { Brand } from "@/components/brand";
export default function ResetPassword() {
  const [done, setDone] = useState(false),
    [error, set] = useState(""),
    [busy, wait] = useState(false);
  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const data = new FormData(e.currentTarget);
    const token =
      new URLSearchParams(location.hash.slice(1)).get("token") ||
      new URLSearchParams(location.search).get("token");
    if (!token) {
      set("重置链接不完整，请联系站主。");
      return;
    }
    if (data.get("password") !== data.get("confirm")) {
      set("两次输入的密码不一致。");
      return;
    }
    wait(true);
    try {
      await api("/auth/password/reset", {
        method: "POST",
        body: { token, new_password: data.get("password") },
      });
      clearCredentials();
      history.replaceState(null, "", "/reset-password");
      setDone(true);
    } catch (e) {
      set(
        e instanceof APIError && e.status === 401
          ? "重置链接已失效，请向站主索取新链接。"
          : message(e),
      );
    } finally {
      wait(false);
    }
  }
  return (
    <main className="mx-auto max-w-md space-y-6 px-5 py-16">
      <Brand />
      <section className="space-y-5 rounded-2xl border bg-card p-6">
        <h1 className="text-xl font-semibold">重置密码</h1>
        {done ? (
          <Link href="/login" className="text-primary">
            已更新密码，重新登录
          </Link>
        ) : (
          <form className="space-y-4" onSubmit={submit}>
            {["password", "confirm"].map((name, i) => (
              <label key={name} className="block">
                {i ? "确认新密码" : "新密码（8–128 位）"}
                <input
                  className="mt-2 block w-full rounded-lg border bg-background p-3"
                  type="password"
                  autoComplete="new-password"
                  required
                  minLength={8}
                  maxLength={128}
                  name={name}
                />
              </label>
            ))}
            {error && <p role="alert">{error}</p>}
            <Button disabled={busy}>保存新密码</Button>
          </form>
        )}
      </section>
    </main>
  );
}
