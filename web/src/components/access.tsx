"use client";
import { FaGithub, FaGoogle, FaQq, FaWeixin } from "react-icons/fa6";
import { useState } from "react";
import { api, APIError, message } from "@/lib/api/client";
import { useData } from "./desk-data";
import { Button } from "./ui/button";

export const providers = {
  github: ["GitHub", FaGithub, "currentColor"],
  google: ["Google", FaGoogle, "#4285f4"],
  qq: ["QQ", FaQq, "#1296db"],
  wechat: ["微信", FaWeixin, "#07b95d"],
} as const;
export type Provider = keyof typeof providers;
export type Options = {
  providers: Provider[];
  mail: boolean;
  verify: boolean;
  recovery: boolean;
};
export function ProviderName({ id }: { id: Provider }) {
  const [name, Icon, color] = providers[id];
  return (
    <span className="inline-flex items-center gap-2">
      <Icon size={18} color={color} />
      {name}
    </span>
  );
}
export async function authorize(
  id: Provider,
  action: "login" | "bind" | "reauthenticate",
) {
  const { url } = await api<{ url: string }>(
    action === "login"
      ? "/auth/oauth/" + id + "/start"
      : "/users/me/identities/" + id + "/" + action,
    { method: "POST" },
  );
  window.location.assign(url);
}
export function LoginWays({
  options,
  register,
}: {
  options?: Options;
  register: boolean;
}) {
  const [note, set] = useState(""),
    [forgot, open] = useState(false),
    [busy, wait] = useState(false);
  return (
    <div className="space-y-3 text-sm">
      {options?.recovery && !register && (
        <button className="mt-4 text-primary" onClick={() => open(!forgot)}>
          忘记密码？
        </button>
      )}
      {forgot && (
        <form
          className="space-y-3 rounded-xl bg-muted p-4"
          onSubmit={async (e) => {
            e.preventDefault();
            wait(true);
            try {
              await api("/auth/password/forgot", {
                method: "POST",
                body: { email: new FormData(e.currentTarget).get("email") },
              });
              set("如果该邮箱已验证，我们将发送密码重置链接。");
            } catch (e) {
              set(message(e));
            } finally {
              wait(false);
            }
          }}
        >
          <label>
            已验证的邮箱
            <input
              name="email"
              type="email"
              required
              className="mt-2 block w-full rounded-lg border bg-background p-2"
            />
          </label>
          <Button disabled={busy}>发送重置链接</Button>
        </form>
      )}
      {!!options?.providers.length && (
        <>
          <p className="mt-5 border-t pt-4 text-center text-muted-foreground">
            其他登录方式
          </p>
          <div className="grid grid-cols-2 gap-2">
            {options.providers.map((id) => (
              <Button
                key={id}
                variant="outline"
                onClick={() =>
                  authorize(id, "login").catch((e) => set(message(e)))
                }
              >
                <ProviderName id={id} />
              </Button>
            ))}
          </div>
        </>
      )}
      {note && <p role="status">{note}</p>}
    </div>
  );
}
export type SecurityEvent = {
  ID: string;
  UserID: string;
  Kind: string;
  Level: "normal" | "low" | "medium" | "high";
  Device: string;
  IP: string;
  Created: number;
  UntilAt: number;
  Detail: string;
  Actor: string;
};
export const kinds: Record<string, string> = {
  login: "登录成功",
  failed: "密码验证失败",
  password: "密码已修改",
  reauth: "密码验证成功",
  external_reauth: "第三方身份验证",
  bind: "绑定账号",
  unbind: "解绑账号",
  pair: "登录来源受限",
  source: "来源 IP 受限",
  account: "密码登录受限",
  manual: "手动封禁",
  unlock: "解除限制",
  limited: "请求限流",
  invalid_callback: "异常授权回调",
  configuration: "更新配置",
};
export function Records({
  admin = false,
  active = false,
  release,
}: {
  admin?: boolean;
  active?: boolean;
  release?: (path: string, method: string) => void;
}) {
  const [q, set] = useState(""),
    [kind, filter] = useState(""),
    [offset, page] = useState(0);
  const data = useData<SecurityEvent[]>(
    admin
      ? "/admin/security/" +
          (active ? "restrictions" : "events") +
          "?" +
          new URLSearchParams({ q, kind, offset: String(offset) })
      : "/users/me/security-events",
  );
  return (
    <section className="space-y-4 rounded-2xl border bg-card p-5 text-sm">
      <h2 className="font-semibold">{active ? "当前限制" : "安全记录"}</h2>
      {admin && (
        <div className="flex flex-wrap gap-2">
          <input
            aria-label="搜索安全事件"
            placeholder="用户名、用户 ID 或 IP"
            value={q}
            onChange={(e) => {
              set(e.target.value);
              page(0);
            }}
            className="rounded-lg border bg-background p-2"
          />
          <select
            aria-label="事件类型"
            value={kind}
            onChange={(e) => {
              filter(e.target.value);
              page(0);
            }}
            className="rounded-lg border bg-background p-2"
          >
            <option value="">全部类型</option>
            {Object.entries(kinds).map(([k, label]) => (
              <option key={k} value={k}>
                {label}
              </option>
            ))}
          </select>
        </div>
      )}
      {data.error
        ? message(data.error)
        : data.isPending
          ? "正在读取…"
          : !data.data?.length
            ? "暂无记录"
            : data.data.map((r) => (
                <div
                  key={r.ID}
                  className="flex flex-wrap items-center justify-between gap-2 border-t pt-3"
                >
                  <div className="min-w-0 space-y-1 break-all">
                    <b className={r.Level === "high" ? "text-destructive" : ""}>
                      {kinds[r.Kind] ?? r.Kind}
                    </b>{" "}
                    · {new Date(r.Created * 1000).toLocaleString()}
                    <p className="text-muted-foreground">
                      {r.Device} {r.IP} {admin && r.Detail}
                    </p>
                    {admin && (
                      <small>
                        {r.UserID && "用户 " + r.UserID}{" "}
                        {r.Actor && "操作人 " + r.Actor} ·{" "}
                        {
                          {
                            normal: "正常",
                            low: "低风险",
                            medium: "中风险",
                            high: "高风险",
                          }[r.Level]
                        }
                      </small>
                    )}
                    {!!r.UntilAt && (
                      <p>
                        解除时间 {new Date(r.UntilAt * 1000).toLocaleString()}
                      </p>
                    )}
                  </div>
                  {active && (
                    <Button
                      variant="outline"
                      onClick={() =>
                        release?.(
                          "/admin/security/restrictions/" + r.ID,
                          "DELETE",
                        )
                      }
                    >
                      解除限制
                    </Button>
                  )}
                  {active && r.UserID.length === 36 && (
                    <Button
                      variant="outline"
                      onClick={() =>
                        release?.(
                          "/admin/security/users/" + r.UserID + "/unlock",
                          "POST",
                        )
                      }
                    >
                      解锁账号
                    </Button>
                  )}
                </div>
              ))}
      {admin && (
        <div className="flex gap-3">
          <Button
            variant="outline"
            disabled={!offset}
            onClick={() => page(offset - 50)}
          >
            上一页
          </Button>
          <Button
            variant="outline"
            disabled={data.data?.length !== 50}
            onClick={() => page(offset + 50)}
          >
            下一页
          </Button>
        </div>
      )}
    </section>
  );
}
export function Recheck({ password = true }: { password?: boolean }) {
  const [note, set] = useState("");
  const ids = useData<{ bound: Partial<Record<Provider, boolean>> }>(
    "/users/me/identities",
    !password,
  );
  return password ? (
    <form
      className="flex flex-wrap items-end gap-2 rounded-xl border bg-card p-4"
      onSubmit={async (e) => {
        e.preventDefault();
        const f = e.currentTarget;
        try {
          await api("/auth/reauthenticate", {
            method: "POST",
            body: { password: new FormData(f).get("password") },
          });
          f.reset();
          set("身份已验证，请继续操作。");
        } catch (e) {
          set(
            e instanceof APIError && e.status === 401
              ? "密码不正确。"
              : message(e),
          );
        }
      }}
    >
      <label className="min-w-0 flex-1 text-sm">
        敏感操作需要近期密码验证
        <input
          className="mt-2 block w-full rounded-lg border bg-background p-2"
          type="password"
          name="password"
          autoComplete="current-password"
          required
        />
      </label>
      <Button variant="outline">验证身份</Button>
      {note && (
        <p className="w-full text-sm" role="status">
          {note}
        </p>
      )}
    </form>
  ) : (
    <div className="space-y-2">
      <p>请使用已绑定的平台重新验证身份。</p>
      {(Object.keys(ids.data?.bound ?? {}) as Provider[]).map((k) => (
        <Button
          key={k}
          variant="outline"
          onClick={() =>
            authorize(k, "reauthenticate").catch((e) => set(message(e)))
          }
        >
          <ProviderName id={k} />
        </Button>
      ))}
      {note}
    </div>
  );
}
