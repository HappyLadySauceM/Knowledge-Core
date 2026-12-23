"use client";
import { useQueryClient } from "@tanstack/react-query";
import { ProfileHover, Website, usePublicProfile } from "./profile-hover";
import { Avatar, type Reader } from "./profile-card";
import { useData } from "./desk-data";
import { ProfileEditor, Devices } from "./profile-editor";
import { useState, type FormEvent } from "react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { UserRound, LogOut, LayoutDashboard } from "lucide-react";
import { api, APIError, message } from "@/lib/api/client";
import { useSession } from "@/lib/api/queries";
import { authPath } from "@/lib/auth-navigation";
import { Brand } from "./brand";
import { ThemeToggle } from "./theme-toggle";
import { Button } from "./ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "./ui/dropdown-menu";

function useLogout() {
  const [error, setError] = useState("");
  async function logout() {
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
  const { data: user, isPending } = useSession(signedIn);
  const pathname = usePathname();
  const profile = usePublicProfile(signedIn ? user?.username : undefined).data;
  const { logout, error } = useLogout();
  if (signedIn && isPending) return <span className="size-9" />;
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
    <>
      <DropdownMenu>
        <ProfileHover username={user.username}>
          <DropdownMenuTrigger asChild>
            <Button
              className="account-portrait"
              variant="ghost"
              size="icon"
              aria-label={"个人菜单 · " + user.display_name}
            >
              <Avatar
                src={profile?.avatar}
                name={user.display_name}
                size={32}
              />
            </Button>
          </DropdownMenuTrigger>
        </ProfileHover>
        <DropdownMenuContent align="end">
          <DropdownMenuItem asChild>
            <Link href="/account">
              <UserRound />
              个人中心
            </Link>
          </DropdownMenuItem>
          {user.is_owner && (
            <DropdownMenuItem asChild>
              <Link href="/admin">
                <LayoutDashboard />
                管理后台
              </Link>
            </DropdownMenuItem>
          )}
          <DropdownMenuItem onSelect={logout}>
            <LogOut />
            退出登录
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
      {error && <span role="alert">{error}</span>}
    </>
  );
}

const field = "mt-2 block w-full rounded-lg border bg-background px-3 py-2.5";
export function ReaderAccount() {
  const client = useQueryClient();
  const profile = useData<Reader>("/users/me/profile");
  const session = useSession(),
    user = session.data;
  const { logout, error } = useLogout();
  const [busy, setBusy] = useState(false),
    [notice, setNotice] = useState("");
  async function save(e: FormEvent<HTMLFormElement>, password: boolean) {
    e.preventDefault();
    const form = e.currentTarget,
      data = new FormData(form);
    if (password && data.get("new_password") !== data.get("confirm")) {
      setNotice("两次输入的新密码不一致。");
      return;
    }
    setBusy(true);
    setNotice("");
    try {
      if (password) {
        await api("/users/me/password", {
          method: "POST",
          body: {
            current_password: data.get("current_password"),
            new_password: data.get("new_password"),
          },
        });
        form.reset();
      } else
        await api("/users/me", {
          method: "PATCH",
          body: { display_name: data.get("display_name") },
        });
      await session.refetch();
      if (!password)
        await client.invalidateQueries({ queryKey: ["public-profile"] });
      setNotice(password ? "密码已更新。" : "昵称已保存。");
    } catch (err) {
      setNotice(
        password && err instanceof APIError && err.status === 401
          ? "当前密码不正确或登录已过期。"
          : message(err),
      );
    } finally {
      setBusy(false);
    }
  }
  return (
    <main className="auth-shell workspace-content mx-auto min-h-dvh max-w-3xl space-y-6 px-5 py-10">
      <div className="flex items-center justify-between">
        <Link href="/">
          <Brand />
        </Link>
        <ThemeToggle />
      </div>
      <div className="flex items-center justify-between">
        <h1 className="text-2xl font-semibold">个人中心</h1>
        {user && (
          <Button variant="ghost" onClick={logout}>
            <LogOut />
            退出登录
          </Button>
        )}
      </div>
      {session.isPending ? (
        <p>正在读取账号…</p>
      ) : !user ? (
        <Link href="/login?next=%2Faccount">重新登录</Link>
      ) : (
        <>
          <form
            className="space-y-5 rounded-2xl border bg-card p-6"
            onSubmit={(e) => save(e, false)}
          >
            <div className="flex items-center gap-4">
              <ProfileHover username={user.username}>
                <span className="inline-flex">
                  <Avatar
                    name={user.display_name}
                    src={profile.data?.avatar}
                    size={48}
                  />
                </span>
              </ProfileHover>
              <div className="min-w-0">
                <div className="flex flex-wrap items-center gap-2">
                  <strong>{user.username || user.display_name}</strong>
                  {profile.data?.info.website_visibility === "public" && (
                    <Website
                      url={profile.data.info.website}
                      label={profile.data.info.website_name}
                    />
                  )}
                </div>
                <p className="break-all text-sm text-muted-foreground">
                  {user.email}
                </p>
              </div>
            </div>
            <label className="block">
              评论昵称
              <input
                className={field}
                name="display_name"
                defaultValue={user.display_name}
                required
                maxLength={32}
              />
            </label>
            <Button disabled={busy}>保存昵称</Button>
          </form>
          <ProfileEditor name={user.display_name} />
          <form
            className="space-y-4 rounded-2xl border bg-card p-6"
            onSubmit={(e) => save(e, true)}
          >
            <h2 className="font-semibold">修改密码</h2>
            {Object.entries({
              current_password: "当前密码",
              new_password: "新密码（8–128 位）",
              confirm: "确认新密码",
            }).map(([name, label]) => (
              <label key={name} className="block">
                {label}
                <input
                  className={field}
                  name={name}
                  type="password"
                  autoComplete={
                    name === "current_password"
                      ? "current-password"
                      : "new-password"
                  }
                  required
                  minLength={name === "current_password" ? undefined : 8}
                  maxLength={128}
                />
              </label>
            ))}
            <Button disabled={busy}>更新密码</Button>
          </form>
          <Devices key={user.security_version} />
        </>
      )}
      {(notice || error) && (
        <p
          role="status"
          className="fixed bottom-6 right-6 max-w-xs rounded-xl border bg-card p-4 shadow-lg"
        >
          {error || notice}
        </p>
      )}
    </main>
  );
}
