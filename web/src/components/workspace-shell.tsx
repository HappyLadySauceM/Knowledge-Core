"use client";
import { useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { usePathname, useRouter } from "next/navigation";
import { SafeLink, useGuard } from "./providers";
import { ThemeToggle } from "./theme-toggle";
import { Brand } from "./brand";
import { Button } from "./ui/button";
import { api, APIError, clearCredentials, message } from "@/lib/api/client";
import { useOrganization } from "@/lib/api/queries";

const links = [
  ["/workspace/documents", "文档工作区"],
  ["/workspace/ai", "组织群聊"],
  ["/workspace/ai/tasks", "任务管理"],
  ["/workspace/ai/agents", "Agent 管理"],
  ["/workspace/knowledge", "知识记忆"],
  ["/workspace/files", "附件库"],
  ["/workspace/organization", "组织管理"],
  ["/workspace/settings/site", "站点设置"],
];
export function WorkspaceShell({
  children,
}: {
  children: React.ReactNode;
  viewport?: boolean;
}) {
  const { user, organization, organizations } = useOrganization(),
    path = usePathname(),
    router = useRouter(),
    client = useQueryClient(),
    guard = useGuard();
  const [error, setError] = useState(""),
    [leaving, setLeaving] = useState(false);
  async function logout() {
    if (!guard.canLeave()) return;
    setLeaving(true);
    setError("");
    try {
      await api("/auth/logout", { method: "POST" });
      await client.cancelQueries();
      client.clear();
      clearCredentials();
      client.setQueryData(["session"], null);
      router.replace("/login");
      router.refresh();
    } catch (e) {
      setError(message(e));
    } finally {
      setLeaving(false);
    }
  }
  const signedOut =
    (user.error instanceof APIError && user.error.status === 401) ||
    user.data === null;
  return (
    <div className="min-h-screen md:grid md:grid-cols-[224px_minmax(0,1fr)]">
      <aside className="border-r bg-card p-4 md:sticky md:top-0 md:h-screen">
        <SafeLink href="/">
          <Brand />
        </SafeLink>
        <p className="my-5 text-sm">{organization?.name || "组织工作区"}</p>
        <nav
          aria-label="工作台导航"
          className="flex flex-wrap gap-2 md:flex-col"
        >
          {links.map(([href, name]) => (
            <SafeLink
              key={href}
              href={href}
              aria-current={path === href ? "page" : undefined}
              className={`rounded px-3 py-2 text-sm ${path === href ? "bg-accent font-semibold" : "hover:bg-muted"}`}
            >
              {name}
            </SafeLink>
          ))}
        </nav>
        <SafeLink href="/" className="mt-6 block text-sm">
          查看公开知识库
        </SafeLink>
      </aside>
      <div className="min-w-0">
        <header className="flex flex-wrap items-center justify-between gap-3 border-b p-4">
          <span>
            {user.data?.display_name || user.data?.email || "未登录"}{" "}
            {organization && `· ${organization.role}`}
          </span>
          <div className="flex items-center gap-3">
            <ThemeToggle />
            {user.data && (
              <Button variant="outline" disabled={leaving} onClick={logout}>
                退出登录
              </Button>
            )}
          </div>
        </header>
        {error && (
          <p role="alert" className="p-4 text-destructive">
            {error}
          </p>
        )}
        <main className="p-4 sm:p-7">
          {user.isPending ? (
            <p role="status">正在读取会话…</p>
          ) : signedOut ? (
            <div>
              <h1 className="text-2xl">请先登录</h1>
              <SafeLink href="/login">登录后进入工作区</SafeLink>
            </div>
          ) : user.error ? (
            <p role="alert">{message(user.error)}</p>
          ) : organizations.isPending ? (
            <p role="status">正在读取组织…</p>
          ) : organizations.error ? (
            <p role="alert">{message(organizations.error)}</p>
          ) : !organization ? (
            <div>
              <h1>尚未加入组织</h1>
              <SafeLink href="/invitations/accept">接受邀请</SafeLink>
            </div>
          ) : (
            children
          )}
        </main>
      </div>
    </div>
  );
}
