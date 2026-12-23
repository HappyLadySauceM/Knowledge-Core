"use client";
import { useState, type FormEvent } from "react";
import {
  authPath,
  destination as safeDestination,
} from "@/lib/auth-navigation";
import { useQueryClient } from "@tanstack/react-query";
import { api, APIError, message, clearCredentials } from "@/lib/api/client";
import { useSession } from "@/lib/api/queries";
import { SafeLink } from "../providers";
import { Button } from "../ui/button";
import { Brand } from "../brand";
import { ThemeToggle } from "../theme-toggle";
import type { User } from "@/lib/api/types";

export function Login({ destination = "/admin" }: { destination?: string }) {
  const [visible, reveal] = useState(false);
  const [email, setEmail] = useState(""),
    [password, setPassword] = useState(""),
    [error, setError] = useState(""),
    [pending, setPending] = useState(false);
  const client = useQueryClient();
  async function submit(event: FormEvent) {
    event.preventDefault();
    if (pending) return;
    setPending(true);
    setError("");
    try {
      clearCredentials();
      const result = await api<{ user: User; csrf_token: string }>(
        "/auth/login",
        // The trimmed identifier matches the backend normalization for username and email lookups.
        // 裁剪后的标识与后端用户名和邮箱查找的归一化保持一致。
        { method: "POST", body: { identifier: email.trim(), password } },
      );
      await client.cancelQueries();
      client.clear();
      client.setQueryData(["session"], result.user);
      setPassword("");
      const target = safeDestination(destination);
      window.location.replace(
        result.user.must_change_password
          ? authPath("/force-password-change", target)
          : target,
      );
    } catch (e) {
      setError(
        e instanceof APIError && e.status === 401
          ? "用户名或邮箱与密码不匹配，请重新输入。"
          : message(e),
      );
    } finally {
      setPending(false);
    }
  }
  return (
    <main className="auth-shell workspace-content bg-[radial-gradient(ellipse_at_top,var(--muted),transparent_70%)] flex min-h-dvh flex-col items-center justify-center px-5 py-10 sm:py-16">
      <div className="mb-8 flex w-full max-w-md items-center justify-between">
        <SafeLink href="/">
          <Brand />
        </SafeLink>
        <ThemeToggle />
      </div>
      <section className="w-full max-w-md rounded-2xl border bg-card p-6 shadow-lg shadow-black/5 sm:p-10">
        <h1 className="text-2xl font-semibold tracking-tight">登录管理后台</h1>
        <p className="mb-8 mt-3 text-sm leading-7 text-muted-foreground">
          使用站主账号继续。
        </p>
        <form onSubmit={submit} className="space-y-4">
          <label className="block">
            用户名或邮箱
            <input
              className="mt-2 min-h-11 w-full rounded-lg border bg-background px-3 py-2"
              type="text"
              required
              maxLength={254}
              autoComplete="username"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
            />
          </label>
          <label className="block">
            密码
            <input
              className="mt-2 min-h-11 w-full rounded-lg border bg-background px-3 py-2"
              type={visible ? "text" : "password"}
              required
              autoComplete="current-password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
            />
          </label>
          <button
            type="button"
            className="text-xs text-muted-foreground"
            aria-pressed={visible}
            onClick={() => reveal(!visible)}
          >
            {visible ? "隐藏密码" : "显示密码"}
          </button>
          {error && (
            <p role="alert" className="text-destructive">
              {error}
            </p>
          )}
          <Button className="min-h-11 w-full" disabled={pending}>
            {pending ? "正在登录…" : "登录"}
          </Button>
        </form>

        <SafeLink
          href="/"
          className="text-sm text-primary underline underline-offset-4"
        >
          返回博客首页
        </SafeLink>
      </section>
    </main>
  );
}
export function ForcePasswordChange({ destination }: { destination?: string }) {
  const [current, setCurrent] = useState(""),
    [next, setNext] = useState(""),
    [confirm, setConfirm] = useState(""),
    [error, setError] = useState(""),
    [pending, setPending] = useState(false);
  const session = useSession(),
    client = useQueryClient();
  async function submit(event: FormEvent) {
    event.preventDefault();
    if (pending) return;
    if (next !== confirm) {
      setError("两次输入的新密码不一致。");
      return;
    }
    setPending(true);
    setError("");
    try {
      await api("/users/me/password", {
        method: "POST",
        body: { current_password: current, new_password: next },
      });
      setCurrent("");
      setNext("");
      setConfirm("");
      await client.invalidateQueries({ queryKey: ["session"] });
      window.location.replace(safeDestination(destination));
    } catch (e) {
      setError(message(e));
    } finally {
      setPending(false);
    }
  }
  return (
    <main className="auth-shell workspace-content mx-auto flex min-h-dvh max-w-lg flex-col justify-center px-5 py-12">
      <div className="mb-8 flex items-center justify-between">
        <SafeLink href="/">
          <Brand />
        </SafeLink>
        <ThemeToggle />
      </div>
      <section className="space-y-6 rounded-lg border bg-card p-6 sm:p-8">
        <div>
          <h1 className="text-2xl font-semibold">修改账号密码</h1>
          <p className="mt-3 text-sm leading-7 text-muted-foreground">
            首次登录需要设置新的密码，新密码为 8–128
            个字符。修改后请牢记新密码。
          </p>
        </div>
        {session.isPending ? (
          <p role="status">正在读取会话…</p>
        ) : session.error ? (
          <p role="alert">{message(session.error)}</p>
        ) : !session.data ? (
          <SafeLink href="/login?next=%2Fforce-password-change">
            先登录需要修改密码的账号
          </SafeLink>
        ) : !session.data.must_change_password ? (
          <p role="status">
            当前账号无需修改密码。
            <SafeLink href="/admin">进入后台</SafeLink>
          </p>
        ) : (
          <form onSubmit={submit} className="space-y-4">
            <label className="block">
              当前密码
              <input
                className="mt-2 min-h-11 w-full rounded-lg border bg-background px-3 py-2"
                type="password"
                required
                autoComplete="current-password"
                value={current}
                onChange={(e) => setCurrent(e.target.value)}
              />
            </label>
            <label className="block">
              新密码
              <input
                className="mt-2 min-h-11 w-full rounded-lg border bg-background px-3 py-2"
                type="password"
                required
                minLength={8}
                maxLength={128}
                autoComplete="new-password"
                value={next}
                onChange={(e) => setNext(e.target.value)}
              />
            </label>
            <label className="block">
              确认新密码
              <input
                className="mt-2 min-h-11 w-full rounded-lg border bg-background px-3 py-2"
                type="password"
                required
                autoComplete="new-password"
                value={confirm}
                onChange={(e) => setConfirm(e.target.value)}
              />
            </label>
            {error && (
              <p role="alert" className="text-destructive">
                {error}
              </p>
            )}
            <Button className="min-h-11 w-full" disabled={pending}>
              {pending ? "正在保存…" : "保存新密码"}
            </Button>
          </form>
        )}
      </section>
    </main>
  );
}
