"use client";
import { useState } from "react";
import {
  ArrowUpRight,
  ChevronDown,
  FileText,
  Menu,
  Settings,
  Users,
  PanelLeft,
  LockKeyhole,
  Bot,
  FolderOpen,
  ListTodo,
} from "lucide-react";
import { Brand } from "./brand";
import { SafeLink, useDemo } from "./providers";
import { usePathname } from "next/navigation";
import { ThemeToggle } from "./theme-toggle";
import { Button } from "./ui/button";
import {
  Sheet,
  SheetContent,
  SheetTitle,
  SheetDescription,
  SheetTrigger,
} from "./ui/sheet";
import {
  Dialog,
  DialogContent,
  DialogTitle,
  DialogDescription,
  DialogHeader,
} from "./ui/dialog";

export function WorkspaceShell({
  children,
  viewport = false,
}: {
  children: React.ReactNode;
  viewport?: boolean;
}) {
  const pathname = usePathname(),
    { store } = useDemo(),
    actor = store.actor();
  const links = [
    { href: "/workspace/documents", label: "文档工作区", icon: FileText },
    { href: "/workspace/ai", label: "组织群聊", icon: Bot },
    { href: "/workspace/ai/tasks", label: "任务管理", icon: ListTodo },
    { href: "/workspace/ai/agents", label: "Agent 管理", icon: Users },
    { href: "/workspace/knowledge", label: "知识记忆", icon: FileText },
    { href: "/workspace/files", label: "文件管理", icon: FolderOpen },
    { href: "/workspace/organization", label: "组织管理", icon: Users },
    { href: "/workspace/settings/site", label: "站点设置", icon: Settings },
  ];
  const current = [...links]
    .sort((a, b) => b.href.length - a.href.length)
    .find((l) => pathname.startsWith(l.href));
  const [mobile, setMobile] = useState(false),
    [future, setFuture] = useState("");
  const navigation = (
    <>
      <div className="flex h-16 items-center px-5">
        <SafeLink href="/" className="text-sm">
          <Brand />
        </SafeLink>
      </div>
      <div className="mx-4 mb-7 mt-3 flex items-center gap-3 rounded-lg border bg-background p-3">
        <div className="flex size-8 items-center justify-center rounded-lg bg-accent text-xs font-bold text-primary">
          KL
        </div>
        <div className="min-w-0 flex-1">
          <p className="text-sm font-semibold">Knowledge Lab</p>
          <p className="mt-0.5 text-[11px] text-muted-foreground">
            组织创作空间
          </p>
        </div>
        <LockKeyhole className="size-3.5 text-muted-foreground" />
      </div>
      <p className="px-6 text-[11px] font-medium tracking-wider text-muted-foreground">
        工作空间
      </p>
      <nav aria-label="工作台导航" className="mt-3 space-y-1 px-3">
        {links.map(({ href, label, icon: Icon }) => (
          <SafeLink
            key={href}
            href={href}
            onNavigate={() => setMobile(false)}
            aria-current={current?.href === href ? "page" : undefined}
            className={`flex h-10 items-center gap-3 rounded-lg px-3 text-sm ${current?.href === href ? "bg-accent font-medium text-accent-foreground" : "text-muted-foreground hover:bg-muted"}`}
          >
            <Icon className="size-4" />
            {label}
          </SafeLink>
        ))}
      </nav>
      <div className="mt-auto px-4 pb-5">
        <SafeLink
          href="/"
          className="mb-5 flex items-center justify-between rounded-lg border px-3 py-2.5 text-xs text-muted-foreground hover:bg-muted"
        >
          查看公开知识库
          <ArrowUpRight className="size-3.5" />
        </SafeLink>
        <button
          className="flex w-full items-center gap-3 rounded-lg px-1 py-2 text-left"
          onClick={() => setFuture("账号安全")}
        >
          <span className="flex size-8 items-center justify-center rounded-full bg-secondary text-xs font-semibold">
            演
          </span>
          <span className="flex-1">
            <span className="block text-xs font-medium">{actor.name}</span>
            <span className="text-[11px] text-muted-foreground">
              {actor.role} · 合成身份
            </span>
          </span>
          <ChevronDown className="size-3 text-muted-foreground" />
        </button>
      </div>
    </>
  );
  return (
    <div
      className={`${viewport ? "h-[calc(100dvh-44px)] overflow-hidden" : "min-h-[calc(100vh-44px)]"} md:grid md:grid-cols-[224px_minmax(0,1fr)]`}
    >
      <aside className="sticky top-0 hidden h-[calc(100vh-44px)] flex-col border-r bg-[var(--sidebar)] md:flex">
        {navigation}
      </aside>
      <div
        className={
          viewport
            ? "min-w-0 min-h-0 h-full flex flex-col overflow-hidden"
            : "min-w-0"
        }
      >
        <header className="sticky top-0 z-20 flex h-14 shrink-0 items-center justify-between border-b bg-card/95 px-4 backdrop-blur-sm sm:px-7">
          <div className="flex min-w-0 items-center gap-3">
            <Sheet open={mobile} onOpenChange={setMobile}>
              <SheetTrigger asChild>
                <Button
                  variant="ghost"
                  size="icon"
                  className="md:hidden"
                  aria-label="打开导航"
                >
                  <Menu className="size-4" />
                </Button>
              </SheetTrigger>
              <SheetContent
                side="left"
                className="flex w-[280px] flex-col gap-0 p-0"
              >
                <SheetTitle className="sr-only">工作台导航</SheetTitle>
                <SheetDescription className="sr-only">
                  文档、组织与账号入口
                </SheetDescription>
                {navigation}
              </SheetContent>
            </Sheet>
            <PanelLeft className="hidden size-4 text-muted-foreground md:block" />
            <span className="text-xs text-muted-foreground">工作空间</span>
            <span className="text-muted-foreground/50">/</span>
            <span className="truncate text-xs font-medium">
              {current?.label ?? "工作台"}
            </span>
          </div>
          <div className="flex items-center gap-2">
            <span className="rounded-md bg-accent px-2 py-1 text-[10px] font-medium text-accent-foreground">
              设计预览
            </span>
            <ThemeToggle />
          </div>
        </header>
        {children}
      </div>
      <Dialog
        open={Boolean(future)}
        onOpenChange={(open) => {
          if (!open) setFuture("");
        }}
      >
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{future}</DialogTitle>
            <DialogDescription>
              账号安全将在接入真实身份接口后实施。当前为浏览器内存中的设计预览。
            </DialogDescription>
          </DialogHeader>
        </DialogContent>
      </Dialog>
    </div>
  );
}
