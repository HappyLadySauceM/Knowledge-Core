"use client";
import { useState } from "react";
import { api, clearCredentials } from "@/lib/api/client";
import { Button } from "@/components/ui/button";
import Link from "next/link";
export default function Verify() {
  const [note, set] = useState(""),
    [done, finish] = useState(false),
    [busy, wait] = useState(false);
  return (
    <main className="mx-auto max-w-md px-5 py-24">
      <form
        className="space-y-5 rounded-2xl border bg-card p-6"
        onSubmit={async (e) => {
          e.preventDefault();
          wait(true);
          try {
            await api("/auth/email/confirm", {
              method: "POST",
              body: {
                token: new URLSearchParams(location.search).get("token"),
                password: new FormData(e.currentTarget).get("password"),
              },
            });
            clearCredentials();
            history.replaceState(null, "", "/verify-email");
            finish(true);
            set("验证成功，请重新登录。");
          } catch {
            set(
              "链接已失效或身份不匹配。注册时请填写原密码，绑定邮箱请先登录原账号。",
            );
          } finally {
            wait(false);
          }
        }}
      >
        <h1 className="text-xl font-semibold">验证邮箱</h1>
        {!done && (
          <>
            <label className="block">
              注册时设置的密码
              <input
                type="password"
                name="password"
                className="mt-2 w-full rounded-lg border bg-background p-3"
                autoComplete="current-password"
              />
            </label>
            <p className="text-sm text-muted-foreground">
              已登录账号补充邮箱时请留空。若非本人操作，请直接关闭页面。
            </p>
            <Button disabled={busy}>确认验证</Button>
          </>
        )}
        <p role="status">{note}</p>
        <Link className="text-primary" href="/login">
          前往登录
        </Link>
      </form>
    </main>
  );
}
