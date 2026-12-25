"use client";
import { usePublicProfile } from "./profile-hover";
import { Avatar, type Reader } from "./profile-card";
import { useData } from "./desk-data";
import { ProfileEditor, Devices } from "./profile-editor";
import { useState, useEffect, type ReactElement } from "react";
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { LogOut, LayoutDashboard } from "lucide-react";
import { api, APIError, message } from "@/lib/api/client";
import { useSession } from "@/lib/api/queries";
import { authPath } from "@/lib/auth-navigation";
import { Brand } from "./brand";
import { Button } from "./ui/button";
import {
  Sheet,
  SheetTrigger,
  SheetContent,
  SheetTitle,
  SheetDescription,
} from "./ui/sheet";
import { useGuard, SafeLink } from "./providers";

function useLogout() {
  const guard = useGuard();
  const [error, setError] = useState("");
  async function logout() {
    if (!guard.canLeave() && !(await guard.confirmLeave())) return;
    try {
      await api("/auth/logout", { method: "POST" });
      window.location.replace("/");
    } catch (e) {
      setError(message(e));
    }
  }
  return { logout, error };
}

export function ReaderMenu({ signedIn }: { signedIn: boolean }) {
  const { data: user, isPending, isFetched } = useSession(signedIn);
  const pathname = usePathname();
  const profile = usePublicProfile(signedIn ? user?.username : undefined).data;
  if (signedIn && isPending && !isFetched) return <span className="size-9" />;
  if (!signedIn || !user)
    return (
      <Button variant="ghost" size="sm" asChild>
        <Link
          href={authPath("/login", pathname)}
          onClick={(e) => {
            if (!e.ctrlKey && !e.metaKey && !e.shiftKey) {
              e.preventDefault();
              window.location.assign(
                authPath(
                  "/login",
                  location.pathname + location.search + location.hash,
                ),
              );
            }
          }}
        >
          登录
        </Link>
      </Button>
    );
  return (
    <AccountDrawer showAdmin={user.is_owner}>
      <Button
        className="account-portrait"
        variant="ghost"
        size="icon"
        aria-label={"个人中心 · " + user.display_name}
      >
        <Avatar src={profile?.avatar} name={user.display_name} size={32} />
      </Button>
    </AccountDrawer>
  );
}

export function AccountDrawer({
  showAdmin,
  children,
}: {
  showAdmin?: boolean;
  children?: ReactElement;
}) {
  const router = useRouter();
  const [open, setOpen] = useState(!children);
  const [dirty, change] = useState(false);
  const { logout, error } = useLogout();
  return (
    <Sheet
      open={open}
      onOpenChange={(next) => {
        if (!next && dirty && !confirm("放弃尚未保存的修改？")) return;
        change(false);
        setOpen(next);
        if (!next && !children) router.replace("/");
      }}
    >
      {children && <SheetTrigger asChild>{children}</SheetTrigger>}
      <SheetContent className="account-drawer workspace-content">
        <header className="flex flex-wrap items-center gap-2 bg-card">
          <SheetTitle className="mr-auto">个人中心</SheetTitle>
          <SheetDescription className="sr-only">
            管理个人资料、账号安全和登录设备
          </SheetDescription>
          {showAdmin && (
            <Button asChild variant="ghost" size="sm">
              <SafeLink href="/admin">
                <LayoutDashboard />
                管理后台
              </SafeLink>
            </Button>
          )}
          <Button variant="ghost" size="sm" onClick={logout}>
            <LogOut />
            退出登录
          </Button>
        </header>
        <div className="sheet-scroll">
          {error && <p role="alert">{error}</p>}
          <AccountCenter dirty={dirty} change={change} />
        </div>
      </SheetContent>
    </Sheet>
  );
}

import {
  authorize,
  providers,
  ProviderName,
  Records,
  Recheck,
  type Provider,
  type Options,
} from "./access";
import {
  ContactRound,
  Link2,
  ShieldCheck,
  PanelsTopLeft,
  MonitorSmartphone,
  History,
} from "lucide-react";

const tabs = [
  ["基本资料", ContactRound],
  ["社交资料", Link2],
  ["账号安全", ShieldCheck],
  ["第三方账号", PanelsTopLeft],
  ["登录设备", MonitorSmartphone],
  ["安全记录", History],
] as const;
const field =
  "mt-2 block w-full rounded-lg border bg-background px-3 py-2.5 text-sm";
const panel = "space-y-4 rounded-2xl border bg-card p-5 sm:p-6";
export function ReaderAccount() {
  const { data: user } = useSession();
  return (
    <main className="auth-shell min-h-dvh p-6">
      <Link href="/">
        <Brand />
      </Link>
      <AccountDrawer showAdmin={user?.is_owner} />
    </main>
  );
}
function AccountCenter({
  dirty,
  change,
}: {
  dirty: boolean;
  change: (value: boolean) => void;
}) {
  const guard = useGuard();
  const session = useSession(),
    user = session.data;
  const profile = useData<Reader>("/users/me/profile", !!user);
  const ids = useData<{
    password: boolean;
    verified: boolean;
    bound: Partial<Record<Provider, boolean>>;
  }>("/users/me/identities", !!user);
  const options = useData<Options>("/auth/options");
  const [tab, select] = useState(0),
    [notice, show] = useState(""),
    [busy, wait] = useState(false),
    [challenge, requireCheck] = useState(false);
  useEffect(() => {
    guard.setDirty(dirty, "account");
    return () => guard.setDirty(false, "account");
  }, [guard, dirty]);
  if (!user)
    return session.isPending ? (
      <p>正在读取账号…</p>
    ) : (
      <Link href="/login?next=%2Faccount">重新登录</Link>
    );
  async function act(fn: () => Promise<unknown>, ok: string | (() => void)) {
    if (busy) return;
    wait(true);
    show("");
    try {
      await fn();
      change(false);
      if (typeof ok === "function") return ok();
      await Promise.all([session.refetch(), ids.refetch()]);
      show(ok);
      requireCheck(false);
    } catch (e) {
      if (e instanceof APIError && e.status === 403) requireCheck(true);
      show(
        e instanceof APIError && e.status === 401
          ? "当前密码不正确或登录已过期。"
          : message(e),
      );
    } finally {
      wait(false);
    }
  }
  const emailAddress =
    user.email === "knowledgecore@knowledge-core.local" ? "" : user.email;
  const data = ids.data,
    hasPassword = data?.password;
  return (
    <div className="space-y-5">
      <header className="flex flex-wrap items-center gap-3 rounded-2xl border bg-card p-3 sm:gap-4 sm:p-5">
        <Avatar src={profile.data?.avatar} name={user.display_name} size={56} />
        <div className="min-w-0 flex-1 basis-32">
          <h2 className="break-all text-lg font-semibold">
            {user.display_name}
          </h2>
          <p className="break-all text-sm text-muted-foreground">
            @{user.username}
          </p>
        </div>
        <button
          className="rounded-full bg-muted px-3 py-1.5 text-xs"
          onClick={() => switchTab(2)}
        >
          {data?.verified
            ? "邮箱已验证"
            : emailAddress
              ? "邮箱待验证"
              : "未绑定邮箱"}
        </button>
      </header>
      <div className="grid min-w-0 gap-5 md:grid-cols-[11rem_minmax(0,1fr)]">
        <nav
          aria-label="个人设置分类"
          className="flex gap-1 overflow-x-auto self-start rounded-xl border bg-card p-1.5 md:sticky md:top-6 md:flex-col"
        >
          {tabs.map(([label, Icon], i) => (
            <button
              key={label}
              aria-pressed={tab === i}
              onClick={() => switchTab(i)}
              className={
                "flex shrink-0 items-center gap-2 rounded-lg px-3 py-2.5 text-sm " +
                (i === tab
                  ? "bg-primary/10 font-semibold text-primary"
                  : "text-muted-foreground hover:bg-muted")
              }
            >
              <Icon size={16} />
              {label}
            </button>
          ))}
        </nav>
        <div className="min-w-0 space-y-4">
          {notice && (
            <p role="status" className="rounded-xl border bg-card p-3 text-sm">
              {notice}
            </p>
          )}
          {challenge && <Recheck password={hasPassword} />}
          {tab < 2 && (
            <ProfileEditor
              name={user.display_name}
              mark={change}
              social={tab === 1}
            />
          )}
          {tab === 0 && (
            <form
              className={panel}
              onChange={() => change(true)}
              onSubmit={(e) => {
                e.preventDefault();
                const f = new FormData(e.currentTarget);
                void act(
                  async () => {
                    await api("/users/me/username", {
                      method: "POST",
                      body: {
                        username: f.get("username"),
                        expected_version: user.security_version,
                      },
                    });
                  },
                  () => {
                    guard.setDirty(false, "account");
                    window.location.replace(authPath("/login", "/account"));
                  },
                );
              }}
            >
              <label className="block">
                用户名
                <input
                  className={field}
                  name="username"
                  required
                  minLength={3}
                  maxLength={64}
                  defaultValue={user.username}
                />
              </label>
              <p className="text-sm text-muted-foreground">
                用户名用于登录和个人主页地址。修改后需要重新登录。
              </p>
              <Button variant="outline" disabled={busy}>
                保存用户名
              </Button>
            </form>
          )}
          {(tab === 2 || tab === 3) && !data && (
            <p>{ids.error ? message(ids.error) : "正在读取登录方式…"}</p>
          )}
          {tab === 2 && data && (
            <>
              <form
                className={panel}
                onSubmit={(e) => {
                  e.preventDefault();
                  const email = new FormData(e.currentTarget).get("email");
                  void act(
                    () =>
                      api("/users/me/email/verify", {
                        method: "POST",
                        body: { email },
                      }),
                    "请在当前浏览器打开邮件中的验证链接。",
                  );
                }}
              >
                <h2 className="font-semibold">登录邮箱</h2>
                <label className="block">
                  邮箱地址
                  <input
                    className={field}
                    required
                    name="email"
                    type="email"
                    defaultValue={emailAddress}
                    readOnly={!!emailAddress || !options.data?.mail}
                    placeholder="尚未绑定"
                  />
                </label>
                {data.verified ? (
                  <p>邮箱已验证</p>
                ) : options.data?.mail ? (
                  <Button disabled={busy}>发送验证邮件</Button>
                ) : (
                  <p className="text-sm text-muted-foreground">
                    站点暂未启用邮件服务。无法登录时请联系站主。
                  </p>
                )}
              </form>
              <form
                className={panel}
                onChange={() => change(true)}
                onSubmit={(e) => {
                  e.preventDefault();
                  const form = e.currentTarget,
                    f = new FormData(form),
                    password = f.get("new_password");
                  if (password !== f.get("confirm")) {
                    show("两次输入的新密码不一致。");
                    return;
                  }
                  void act(async () => {
                    await api(
                      hasPassword
                        ? "/users/me/password"
                        : "/users/me/password/set",
                      {
                        method: "POST",
                        body: hasPassword
                          ? {
                              current_password: f.get("current_password"),
                              new_password: password,
                            }
                          : { password },
                      },
                    );
                    form.reset();
                  }, "密码已更新。");
                }}
              >
                <h2 className="font-semibold">
                  {hasPassword ? "修改密码" : "设置密码"}
                </h2>
                {hasPassword && (
                  <label className="block">
                    当前密码
                    <input
                      required
                      className={field}
                      type="password"
                      name="current_password"
                      autoComplete="current-password"
                    />
                  </label>
                )}
                <label className="block">
                  新密码（8–128 位）
                  <input
                    className={field}
                    required
                    type="password"
                    name="new_password"
                    minLength={8}
                    maxLength={128}
                    autoComplete="new-password"
                  />
                </label>
                <label className="block">
                  确认新密码
                  <input
                    className={field}
                    required
                    type="password"
                    name="confirm"
                    autoComplete="new-password"
                  />
                </label>
                <Button disabled={busy}>
                  {hasPassword ? "更新密码" : "保存密码"}
                </Button>
              </form>
            </>
          )}
          {tab === 3 && data && (
            <section className={panel}>
              <h2 className="font-semibold">第三方账号</h2>
              <p className="text-sm text-muted-foreground">
                保留至少一种可用登录方式。建议设置密码并验证邮箱，方便恢复账号。
              </p>
              {(Object.keys(providers) as Provider[]).map((k) => {
                const bound = data.bound[k],
                  enabled = options.data?.providers.includes(k);
                return (
                  <div
                    key={k}
                    className="flex flex-wrap items-center justify-between gap-2 border-t pt-4"
                  >
                    <ProviderName id={k} />
                    <small>
                      {bound ? "已绑定" : "未绑定"}
                      {!enabled && " · 站点未启用"}
                    </small>
                    <Button
                      variant="outline"
                      disabled={busy || (!bound && !enabled)}
                      onClick={() => {
                        if (bound && !confirm("确认解除该平台的绑定？")) return;
                        void act(
                          () =>
                            bound
                              ? api("/users/me/identities/" + k, {
                                  method: "DELETE",
                                })
                              : authorize(k, "bind"),
                          "绑定状态已更新。",
                        );
                      }}
                    >
                      {bound ? "解绑" : "绑定"}
                    </Button>
                  </div>
                );
              })}
            </section>
          )}
          {tab === 4 && <Devices />}
          {tab === 5 && <Records />}
        </div>
      </div>
    </div>
  );
  function switchTab(i: number) {
    if (i === tab) return;
    if (dirty && !(i < 2 && tab < 2)) {
      if (!confirm("放弃尚未保存的修改？")) return;
      change(false);
    }
    select(i);
    show("");
    requireCheck(false);
  }
}
