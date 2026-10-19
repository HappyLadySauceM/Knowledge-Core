"use client";
import { useState, type FormEvent } from "react";
import { useRouter } from "next/navigation";
import { useQueryClient } from "@tanstack/react-query";
import { api, message, clearCredentials } from "@/lib/api/client";
import { useSession } from "@/lib/api/queries";
import { SafeLink } from "../providers";
import { Button } from "../ui/button";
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
    <main className="mx-auto max-w-md p-8">
      <h1 className="mb-6 text-2xl font-semibold">登录 Knowledge Core</h1>
      <form onSubmit={submit} className="space-y-4">
        <label className="block">
          邮箱
          <input
            className="mt-1 w-full rounded border p-2"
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
            className="mt-1 w-full rounded border p-2"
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
        <Button disabled={pending}>{pending ? "正在登录…" : "登录"}</Button>
      </form>
      <p className="mt-6 text-sm">
        使用已初始化或已验证的账号。邀请不会替你创建或切换身份。
      </p>
      <SafeLink href="/">返回公开知识库</SafeLink>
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
    <main className="mx-auto max-w-lg space-y-5 p-8">
      <h1 className="text-2xl">接受组织邀请</h1>
      {session.isPending ? (
        <p>正在读取会话…</p>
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
              className="w-full rounded border p-2"
              required
              maxLength={128}
              value={token}
              onChange={(e) => setToken(e.target.value)}
            />
          </label>
          <Button disabled={pending}>确认接受邀请</Button>
        </form>
      )}
      {error && <p role="alert">{error}</p>}
    </main>
  );
}
