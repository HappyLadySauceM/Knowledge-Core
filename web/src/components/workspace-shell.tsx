"use client";
import { useEffect, useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { usePathname, useRouter } from "next/navigation";
import {
  ArrowUpRight,
  BookOpen,
  Bot,
  Files,
  FolderOpen,
  Menu,
  MessageSquare,
  Settings,
  Users,
  Workflow,
} from "lucide-react";
import { SafeLink, useGuard } from "./providers";
import { ThemeToggle } from "./theme-toggle";
import { Brand } from "./brand";
import { Button } from "./ui/button";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
  SheetTrigger,
} from "./ui/sheet";
import { api, APIError, clearCredentials, message } from "@/lib/api/client";
import { useOrganization } from "@/lib/api/queries";
import { cn } from "@/lib/utils";

const links = [
  {
    href: "/workspace/documents",
    name: "文档工作区",
    icon: FolderOpen,
    group: "内容与协作",
  },
  {
    href: "/workspace/ai",
    name: "组织群聊",
    icon: MessageSquare,
    group: "内容与协作",
  },
  {
    href: "/workspace/ai/tasks",
    name: "任务管理",
    icon: Workflow,
    group: "内容与协作",
  },
  {
    href: "/workspace/knowledge",
    name: "知识记忆",
    icon: BookOpen,
    group: "内容与协作",
  },
  {
    href: "/workspace/files",
    name: "附件库",
    icon: Files,
    group: "内容与协作",
  },
  {
    href: "/workspace/ai/agents",
    name: "Agent 管理",
    icon: Bot,
    group: "管理与设置",
  },
  {
    href: "/workspace/organization",
    name: "组织管理",
    icon: Users,
    group: "管理与设置",
  },
  {
    href: "/workspace/settings/site",
    name: "站点设置",
    icon: Settings,
    group: "管理与设置",
  },
];
function WorkspaceNavigation({
  active,
  onNavigate,
}: {
  active: string;
  onNavigate?: () => void;
}) {
  return (
    <nav aria-label="工作台导航" className="space-y-7">
      {["内容与协作", "管理与设置"].map((group) => (
        <div key={group}>
          <p className="mb-2 px-3 text-xs font-medium tracking-wide text-muted-foreground">
            {group}
          </p>
          <div className="space-y-1">
            {links
              .filter((link) => link.group === group)
              .map(({ href, name, icon: Icon }) => (
                <SafeLink
                  key={href}
                  href={href}
                  aria-current={active === href ? "page" : undefined}
                  onNavigate={onNavigate}
                  className={cn(
                    "flex min-h-11 items-center gap-3 rounded-md border border-transparent px-3 py-2.5 text-sm transition-colors",
                    active === href
                      ? "border-border bg-accent font-semibold text-accent-foreground"
                      : "text-muted-foreground hover:bg-muted hover:text-foreground",
                  )}
                >
                  <Icon className="size-[18px] shrink-0" aria-hidden="true" />
                  {name}
                </SafeLink>
              ))}
          </div>
        </div>
      ))}
    </nav>
  );
}
export function WorkspaceShell({
  children,
  viewport,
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
    [leaving, setLeaving] = useState(false),
    [mobileOpen, setMobileOpen] = useState(false);
  const active = [...links]
    .sort((a, b) => b.href.length - a.href.length)
    .find((link) => path === link.href || path.startsWith(link.href + "/"));
  const bounded =
    viewport ??
    (path === "/workspace/ai" || path.startsWith("/workspace/documents/"));
  useEffect(() => {
    const desktop = window.matchMedia("(min-width: 768px)");
    const closeOnDesktop = (event: MediaQueryListEvent) => {
      if (event.matches) setMobileOpen(false);
    };
    desktop.addEventListener("change", closeOnDesktop);
    return () => desktop.removeEventListener("change", closeOnDesktop);
  }, []);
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
  const mustChangePassword = user.data?.must_change_password === true;
  useEffect(() => {
    if (mustChangePassword) router.replace("/force-password-change");
  }, [mustChangePassword, router]);
  const role =
    organization &&
    ({ owner: "组织所有者", admin: "管理员", member: "成员" }[
      organization.role
    ] ||
      organization.role);
  const publicLink = (onNavigate?: () => void) => (
    <SafeLink
      href="/"
      onNavigate={onNavigate}
      className="flex min-h-11 items-center justify-between gap-2 rounded-lg px-3 py-2 text-sm text-muted-foreground hover:bg-muted hover:text-foreground"
    >
      查看公开知识库
      <ArrowUpRight className="size-4" aria-hidden="true" />
    </SafeLink>
  );
  return (
    <div
      className={cn(
        "workspace-layout bg-sidebar md:grid md:grid-cols-[240px_minmax(0,1fr)] md:gap-2 md:p-2",
        bounded ? "h-dvh overflow-hidden" : "min-h-dvh",
      )}
    >
      <a
        href="#workspace-main"
        className="sr-only z-[60] rounded-lg bg-card p-3 focus:not-sr-only focus:fixed focus:left-4 focus:top-4"
      >
        跳到主要内容
      </a>
      <aside className="sticky top-2 hidden h-[calc(100dvh-1rem)] flex-col rounded-lg border bg-card px-3 py-5 md:flex">
        <SafeLink href="/" className="px-2">
          <Brand />
        </SafeLink>
        <p
          className="mb-7 mt-4 truncate px-3 text-sm text-muted-foreground"
          title={organization?.name}
        >
          {organization?.name || "组织工作区"}
        </p>
        <div className="min-h-0 flex-1 overflow-y-auto">
          <WorkspaceNavigation active={active?.href || ""} />
        </div>
        <div className="mt-6 border-t pt-3">{publicLink()}</div>
      </aside>
      <div
        className={cn(
          "flex min-w-0 flex-col bg-card md:rounded-lg md:border",
          bounded && "h-full min-h-0",
        )}
      >
        <header className="sticky top-0 z-30 flex min-h-16 shrink-0 items-center justify-between gap-3 border-b bg-card/95 px-4 backdrop-blur-sm sm:px-6">
          <div className="flex min-w-0 items-center gap-3">
            <Sheet open={mobileOpen} onOpenChange={setMobileOpen}>
              <SheetTrigger asChild>
                <Button
                  variant="outline"
                  size="icon"
                  aria-label="打开工作台导航"
                  className="size-11 shrink-0 md:hidden"
                >
                  <Menu aria-hidden="true" />
                </Button>
              </SheetTrigger>
              <SheetContent side="left" className="w-[min(88vw,320px)] gap-0">
                <SheetHeader className="px-6 pb-6 pt-8">
                  <SheetTitle>工作台导航</SheetTitle>
                  <SheetDescription className="break-words">
                    {organization?.name || "组织工作区"}
                  </SheetDescription>
                </SheetHeader>
                <div className="min-h-0 flex-1 overflow-y-auto px-4 pb-6">
                  <WorkspaceNavigation
                    active={active?.href || ""}
                    onNavigate={() => setMobileOpen(false)}
                  />
                </div>
                <div className="space-y-3 border-t p-4">
                  <div className="px-3 text-sm">
                    <p className="break-words">
                      {user.data?.display_name || user.data?.email || "未登录"}
                    </p>
                    {role && (
                      <p className="mt-1 text-xs text-muted-foreground">
                        {role}
                      </p>
                    )}
                  </div>
                  {publicLink(() => setMobileOpen(false))}
                </div>
              </SheetContent>
            </Sheet>
            <span className="hidden border-r pr-3 text-sm text-muted-foreground sm:block">
              工作台
            </span>
            <span className="truncate text-sm font-medium">
              {active?.name || "工作区"}
            </span>
          </div>
          <div className="flex shrink-0 items-center gap-2 sm:gap-4">
            <div className="hidden max-w-56 text-right text-sm sm:block">
              <p
                className="truncate"
                title={user.data?.display_name || user.data?.email}
              >
                {user.data?.display_name || user.data?.email || "未登录"}
              </p>
              {role && (
                <p className="mt-0.5 text-xs text-muted-foreground">{role}</p>
              )}
            </div>
            <ThemeToggle />
            {user.data && (
              <Button
                variant="outline"
                className="min-h-11"
                disabled={leaving}
                onClick={logout}
              >
                {leaving ? "正在退出…" : "退出登录"}
              </Button>
            )}
          </div>
        </header>
        {error && (
          <p
            role="alert"
            className="border-b border-destructive/20 bg-destructive/5 px-6 py-3 text-sm text-destructive"
          >
            {error}
          </p>
        )}
        <main
          id="workspace-main"
          tabIndex={-1}
          className={cn(
            "workspace-content min-w-0 w-full px-4 py-6 sm:px-6 sm:py-7",
            bounded
              ? "flex min-h-0 flex-1 flex-col overflow-y-auto"
              : "mx-auto max-w-[1600px] flex-1",
          )}
        >
          {user.isPending ? (
            <p role="status">正在读取会话…</p>
          ) : signedOut ? (
            <section className="mx-auto my-12 max-w-md space-y-4 rounded-xl border bg-card p-8">
              <h1 className="text-2xl font-semibold">请先登录</h1>
              <p className="text-muted-foreground">
                登录后继续访问组织工作区。
              </p>
              <SafeLink
                href="/login"
                className="text-primary underline underline-offset-4"
              >
                登录后进入工作区
              </SafeLink>
            </section>
          ) : user.error ? (
            <p role="alert">{message(user.error)}</p>
          ) : mustChangePassword ? (
            <section className="mx-auto my-12 max-w-md space-y-4 rounded-xl border bg-card p-8">
              <h1 className="text-2xl font-semibold">请先修改账号密码</h1>
              <p className="text-muted-foreground">
                首次登录需要设置新密码后才能继续使用工作区。
              </p>
              <SafeLink
                href="/force-password-change"
                className="text-primary underline underline-offset-4"
              >
                立即修改密码
              </SafeLink>
            </section>
          ) : organizations.isPending ? (
            <p role="status">正在读取组织…</p>
          ) : organizations.error ? (
            <p role="alert">{message(organizations.error)}</p>
          ) : !organization ? (
            <section className="mx-auto my-12 max-w-md space-y-4 rounded-xl border bg-card p-8">
              <h1 className="text-2xl font-semibold">尚未加入组织</h1>
              <SafeLink
                href="/invitations/accept"
                className="text-primary underline underline-offset-4"
              >
                接受邀请
              </SafeLink>
            </section>
          ) : (
            children
          )}
        </main>
      </div>
    </div>
  );
}
