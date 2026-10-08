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
} from "lucide-react";
import { Brand } from "./brand";
import { SafeLink } from "./providers";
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

export function WorkspaceShell({ children }: { children: React.ReactNode }) {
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
        <SafeLink
          href="/workspace/articles"
          onNavigate={() => setMobile(false)}
          className="flex h-10 items-center gap-3 rounded-lg bg-accent px-3 text-sm font-medium text-accent-foreground"
        >
          <FileText className="size-4" />
          文章工作区
        </SafeLink>
        <button
          className="flex h-10 w-full items-center gap-3 rounded-lg px-3 text-sm text-muted-foreground hover:bg-muted"
          onClick={() => setFuture("组织管理")}
        >
          <Users className="size-4" />
          组织管理<span className="ml-auto text-[10px]">后续</span>
        </button>
        <button
          className="flex h-10 w-full items-center gap-3 rounded-lg px-3 text-sm text-muted-foreground hover:bg-muted"
          onClick={() => setFuture("站点设置")}
        >
          <Settings className="size-4" />
          站点设置<span className="ml-auto text-[10px]">后续</span>
        </button>
      </nav>
      <div className="mt-auto px-4 pb-5">
        <SafeLink
          href="/"
          className="mb-5 flex items-center justify-between rounded-lg border px-3 py-2.5 text-xs text-muted-foreground hover:bg-muted"
        >
          查看公开博客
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
            <span className="block text-xs font-medium">演示所有者</span>
            <span className="text-[11px] text-muted-foreground">
              Owner · 合成身份
            </span>
          </span>
          <ChevronDown className="size-3 text-muted-foreground" />
        </button>
      </div>
    </>
  );
  return (
    <div className="min-h-[calc(100vh-44px)] md:grid md:grid-cols-[224px_minmax(0,1fr)]">
      <aside className="sticky top-0 hidden h-[calc(100vh-44px)] flex-col border-r bg-[var(--sidebar)] md:flex">
        {navigation}
      </aside>
      <div className="min-w-0">
        <header className="sticky top-0 z-20 flex h-14 items-center justify-between border-b bg-card/95 px-4 backdrop-blur-sm sm:px-7">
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
                  文章、组织与账号入口
                </SheetDescription>
                {navigation}
              </SheetContent>
            </Sheet>
            <PanelLeft className="hidden size-4 text-muted-foreground md:block" />
            <span className="text-xs text-muted-foreground">工作空间</span>
            <span className="text-muted-foreground/50">/</span>
            <span className="truncate text-xs font-medium">文章</span>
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
              这个页面将在内容模块接入真实 API
              后逐项实施。当前设计预览只包含博客和文章工作区，不会修改组织或账号。
            </DialogDescription>
          </DialogHeader>
        </DialogContent>
      </Dialog>
    </div>
  );
}
