"use client";
import { useState, type FormEvent } from "react";
import { useRouter } from "next/navigation";
import { useQueryClient } from "@tanstack/react-query";
import { api, message, clearCredentials } from "@/lib/api/client";
import { useSession } from "@/lib/api/queries";
import { SafeLink } from "../providers";
import { Button } from "../ui/button";
import { Brand } from "../brand";
import { ThemeToggle } from "../theme-toggle";
import type { User } from "@/lib/api/types";

export function Login({
  destination = "/workspace/documents",
}: {
  destination?: string;
}) {
  const [email, setEmail] = useState(""),
    [password, setPassword] = useState(""),
    [error, setError] = useState(""),
    [pending, setPending] = useState(false);
  const client = useQueryClient(),
    router = useRouter();
  async function submit(event: FormEvent) {
    event.preventDefault();
    if (pending) return;
    setPending(true);
    setError("");
    try {
      clearCredentials();
      const result = await api<{ user: User; csrf_token: string }>(
        "/auth/login",
        { method: "POST", body: { email, password } },
      );
      await client.cancelQueries();
      client.clear();
      client.setQueryData(["session"], result.user);
      setPassword("");
      router.replace(
        /^\/(?!\/)/.test(destination) &&
          !destination.includes("\\") &&
          !Array.from(destination).some(
            (character) => character.charCodeAt(0) < 32,
          )
          ? destination
          : "/workspace/documents",
      );
      router.refresh();
    } catch (e) {
      setError(message(e));
    } finally {
      setPending(false);
    }
  }
  return (
    <main className="workspace-content flex min-h-dvh flex-col items-center justify-center px-5 py-10 sm:py-16">
      <div className="mb-8 flex w-full max-w-md items-center justify-between">
        <SafeLink href="/">
          <Brand />
        </SafeLink>
        <ThemeToggle />
      </div>
      <section className="w-full max-w-md rounded-2xl border bg-card p-6 sm:p-10">
        <h1 className="text-2xl font-semibold tracking-tight">
          登录 Knowledge Core
        </h1>
        <p className="mb-8 mt-3 text-sm leading-7 text-muted-foreground">
          进入组织工作区，继续整理知识与协作。
        </p>
        <form onSubmit={submit} className="space-y-4">
          <label className="block">
            邮箱
            <input
              className="mt-2 min-h-11 w-full rounded-lg border bg-background px-3 py-2"
              type="email"
              required
              autoComplete="username"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
            />
          </label>
          <label className="block">
            密码
            <input
              className="mt-2 min-h-11 w-full rounded-lg border bg-background px-3 py-2"
              type="password"
              required
              autoComplete="current-password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
            />
          </label>
          {error && (
            <p role="alert" className="text-destructive">
              {error}
            </p>
          )}
          <Button className="min-h-11 w-full" disabled={pending}>
            {pending ? "正在登录…" : "登录"}
          </Button>
        </form>
        <p className="mb-5 mt-6 text-sm leading-7 text-muted-foreground">
          使用已初始化或已验证的账号。邀请不会替你创建或切换身份。
        </p>
        <SafeLink
          href="/"
          className="text-sm text-primary underline underline-offset-4"
        >
          返回公开知识库
        </SafeLink>
      </section>
    </main>
  );
}
export function AcceptInvitation({ initialToken }: { initialToken: string }) {
  const [token, setToken] = useState(initialToken),
    [error, setError] = useState(""),
    [pending, setPending] = useState(false),
    [done, setDone] = useState(false);
  const session = useSession(),
    client = useQueryClient();
  async function submit(event: FormEvent) {
    event.preventDefault();
    if (pending) return;
    setPending(true);
    setError("");
    try {
      await api("/organization-invitations/accept", {
        method: "POST",
        body: { token },
      });
      setToken("");
      setDone(true);
      await client.invalidateQueries({ queryKey: ["organizations"] });
    } catch (e) {
      setError(message(e));
    } finally {
      setPending(false);
    }
  }
  return (
    <main className="workspace-content mx-auto flex min-h-dvh max-w-lg flex-col justify-center px-5 py-12">
      <div className="mb-8 flex items-center justify-between">
        <SafeLink href="/">
          <Brand />
        </SafeLink>
        <ThemeToggle />
      </div>
      <section className="space-y-6 rounded-2xl border bg-card p-6 sm:p-8">
        <div>
          <h1 className="text-2xl font-semibold">接受组织邀请</h1>
          <p className="mt-3 text-sm leading-7 text-muted-foreground">
            请确认正在使用受邀邮箱的账号。接受邀请不会替你创建或切换身份。
          </p>
        </div>
        {session.isPending ? (
          <p role="status">正在读取会话…</p>
        ) : session.error ? (
          <p role="alert">{message(session.error)}</p>
        ) : !session.data ? (
          <SafeLink
            href={`/login?next=${encodeURIComponent(`/invitations/accept?token=${encodeURIComponent(token)}`)}`}
          >
            先登录受邀邮箱的账号
          </SafeLink>
        ) : done ? (
          <p role="status">
            邀请已接受。
            <SafeLink href="/workspace/documents">进入工作区</SafeLink>
          </p>
        ) : (
          <form onSubmit={submit} className="space-y-4">
            <p>当前账号：{session.data.email}</p>
            <label className="block">
              邀请令牌
              <input
                className="mt-2 min-h-11 w-full rounded-lg border bg-background px-3 py-2"
                autoComplete="off"
                required
                maxLength={128}
                value={token}
                onChange={(e) => setToken(e.target.value)}
              />
            </label>
            <Button className="min-h-11 w-full" disabled={pending}>
              {pending ? "正在接受邀请…" : "确认接受邀请"}
            </Button>
          </form>
        )}
        {error && <p role="alert">{error}</p>}
      </section>
      <SafeLink
        href="/"
        className="mt-6 text-center text-sm text-muted-foreground underline underline-offset-4"
      >
        返回公开知识库
      </SafeLink>
    </main>
  );
}
