"use client";
import { useState } from "react";
import {
  Users,
  UserCheck,
  UserX,
  ChevronRight,
  Copy,
  KeyRound,
  LogOut,
} from "lucide-react";
import { api, message } from "@/lib/api/client";
import { useQueryClient } from "@tanstack/react-query";
import { useData, readerListPath, LoadingRows } from "./desk-data";
import { Modal } from "./ui/modal";
import { Button } from "./ui/button";
import { Sheet, SheetContent, SheetTitle, SheetDescription } from "./ui/sheet";
import { ProfileHover } from "./profile-hover";
import { Avatar, visibility, type Reader } from "./profile-card";

type Results = {
  rows: Reader[];
  total: number;
  registered: number;
  disabled: number;
};
const field = "rounded-lg border bg-background px-3 py-2 text-sm";
const date = (s: string | null) =>
  s ? new Date(s).toLocaleString("zh-CN") : "暂无记录";
type Action = keyof typeof promptText;
const promptText = {
  edit: "确认修改账号和移除勾选的资料？修改用户名或邮箱会注销现有会话。",
  disable: "禁用后该用户将立即退出，个人主页也将隐藏。",
  enable: "确认恢复登录和个人主页？",
  "logout-all": "确认让该用户的所有设备退出登录？",
  "reset-password": "之前的重置链接会失效。请仅将新链接私下发送给用户本人。",
};
export function ReaderAdmin() {
  const [q, search] = useState(""),
    [status, filter] = useState(""),
    [sort, order] = useState("newest"),
    [offset, page] = useState(0),
    [id, select] = useState("");
  const client = useQueryClient();
  const list = useData<Results>(readerListPath(q, status, sort, offset));
  const data = list.data;
  return (
    <div className="space-y-5">
      <h1 className="text-2xl font-bold">用户管理</h1>
      <div className="grid grid-cols-3 gap-2 sm:gap-4">
        {[Users, UserCheck, UserX].map((Icon, i) => (
          <div key={i} className="rounded-xl border bg-card p-3 sm:p-5">
            <div className="flex items-center justify-between gap-1 text-sm text-muted-foreground">
              {["注册用户", "正常账号", "禁用账号"][i]}
              <Icon
                size={18}
                className={
                  ["text-blue-500", "text-teal-500", "text-amber-500"][i]
                }
              />
            </div>
            <strong className="mt-3 block text-2xl">
              {data
                ? [
                    data.registered,
                    data.registered - data.disabled,
                    data.disabled,
                  ][i]
                : "—"}
            </strong>
          </div>
        ))}
      </div>
      <div className="flex flex-wrap gap-3">
        <input
          className={field + " min-w-0 grow"}
          aria-label="搜索用户"
          placeholder="搜索用户名、昵称或邮箱"
          value={q}
          onChange={(e) => {
            search(e.target.value);
            page(0);
          }}
        />
        <select
          className={field}
          aria-label="账号状态"
          value={status}
          onChange={(e) => {
            filter(e.target.value);
            page(0);
          }}
        >
          <option value="">全部状态</option>
          <option value="active">正常</option>
          <option value="disabled">已禁用</option>
        </select>
        <select
          className={field}
          aria-label="注册时间排序"
          value={sort}
          onChange={(e) => {
            order(e.target.value);
            page(0);
          }}
        >
          <option value="newest">最新注册</option>
          <option value="oldest">最早注册</option>
        </select>
      </div>
      <section className="divide-y overflow-hidden rounded-xl border bg-card">
        {data?.rows.map((r) => (
          <button
            key={r.id}
            className="grid w-full grid-cols-[auto_1fr_auto_auto] items-center gap-3 p-4 text-left hover:bg-muted/60 lg:grid-cols-[auto_1fr_1fr_1fr_auto_auto]"
            onClick={() => select(r.id)}
          >
            <ProfileHover
              username={r.status === "active" ? r.username : undefined}
            >
              <span className="inline-flex">
                <Avatar name={r.display_name} src={r.avatar} />
              </span>
            </ProfileHover>
            <span className="min-w-0">
              <b className="block truncate">
                {r.display_name} · @{r.username}
              </b>
              <small className="block truncate text-muted-foreground">
                {r.email}
              </small>
            </span>
            <span className="hidden lg:block">
              <small className="block text-muted-foreground">注册时间</small>
              {date(r.created_at)}
            </span>
            <span className="hidden lg:block">
              <small className="block text-muted-foreground">最近登录</small>
              {date(r.last_login)}
            </span>
            <span
              className={
                "rounded-full px-2.5 py-1 text-xs " +
                (r.status === "active"
                  ? "bg-teal-500/10 text-primary"
                  : "bg-amber-500/10 text-amber-600")
              }
            >
              {r.status === "active" ? "正常" : "已禁用"}
            </span>
            <ChevronRight size={16} />
          </button>
        ))}
        {list.isPending ? (
          <LoadingRows label="正在读取用户…" />
        ) : (
          !data?.rows.length && (
            <p className="p-10 text-center text-muted-foreground">
              {list.error ? message(list.error) : "暂无匹配的用户"}
            </p>
          )
        )}
      </section>
      <div className="flex items-center justify-end gap-3 text-sm">
        <span>
          共 {data?.total ?? 0} 人 · 第 {offset / 20 + 1} 页
        </span>
        <Button
          variant="outline"
          disabled={!offset}
          onClick={() => page(offset - 20)}
        >
          上一页
        </Button>
        <Button
          variant="outline"
          disabled={offset + 20 >= (data?.total ?? 0)}
          onClick={() => page(offset + 20)}
        >
          下一页
        </Button>
      </div>
      {id && (
        <Detail
          id={id}
          close={() => select("")}
          refresh={() =>
            void client.invalidateQueries({
              predicate: ({ queryKey }) =>
                String(queryKey[0]).startsWith("/admin/users?"),
            })
          }
        />
      )}
    </div>
  );
}

function Detail({
  id,
  close,
  refresh,
}: {
  id: string;
  close: () => void;
  refresh: () => void;
}) {
  const path = "/admin/users/" + id;
  const query = useData<Reader>(path);
  const r = query.data;
  const [busy, wait] = useState(false),
    [hint, set] = useState(""),
    [link, show] = useState("");
  const [pending, confirm] = useState<{
    action: Action;
    data?: FormData;
    version: number;
  }>();
  function apply(action: Action, data?: FormData) {
    if (r && !busy) confirm({ action, data, version: r.version });
  }
  async function execute() {
    if (!pending || !r || busy) return;
    const { action, data, version } = pending;
    confirm(undefined);
    if (r.version !== version) {
      set("资料已更新，请核对后重试。");
      return;
    }
    wait(true);
    set("");
    show("");
    try {
      const res = await api<{ link: string }>(
        path + (action === "edit" ? "" : "/" + action),
        {
          method: action === "edit" ? "PATCH" : "POST",
          body: data
            ? {
                username: data.get("username"),
                email: data.get("email"),
                display_name: data.get("display_name"),
                version: r.version,
                remove_avatar: data.has("avatar"),
                remove_bio: data.has("bio"),
                remove_website: data.has("website"),
                remove_links: data.getAll("remove").map(Number),
              }
            : undefined,
        },
      );
      if (res.link) show(new URL(res.link, location.origin).href);
      else set("操作成功");
      await query.refetch();
      refresh();
    } catch (e) {
      set(message(e));
    } finally {
      wait(false);
    }
  }
  return (
    <Sheet
      open
      onOpenChange={(open) => {
        if (!open && !busy) close();
      }}
    >
      <SheetContent
        style={{ width: "min(100vw, 640px)" }}
        className="overflow-y-auto p-6"
      >
        <SheetTitle>用户详情</SheetTitle>
        <SheetDescription>
          仅展示公开和登录用户可见的扩展资料，隐私范围由用户自己设置。
        </SheetDescription>
        {query.error && <p>{message(query.error)}</p>}
        {r && (
          <>
            <div className="flex items-center gap-4">
              <ProfileHover
                username={r.status === "active" ? r.username : undefined}
              >
                <span className="inline-flex">
                  <Avatar name={r.display_name} src={r.avatar} size={56} />
                </span>
              </ProfileHover>
              <div>
                <b>
                  {r.display_name} · {r.status === "active" ? "正常" : "已禁用"}
                </b>
                <p className="text-xs text-muted-foreground">
                  注册于 {date(r.created_at)} · 最近登录 {date(r.last_login)}
                </p>
              </div>
            </div>
            <form
              key={r.version}
              className="space-y-4 rounded-xl border p-4"
              onSubmit={(e) => {
                e.preventDefault();
                void apply("edit", new FormData(e.currentTarget));
              }}
            >
              {(["username", "email", "display_name"] as const).map(
                (name, i) => (
                  <label className="grid gap-2 text-sm" key={name}>
                    {["用户名", "登录邮箱", "昵称"][i]}
                    <input
                      className={field}
                      required={i !== 1 || !!r.email}
                      type={i === 1 ? "email" : "text"}
                      name={name}
                      maxLength={[64, 254, 32][i]}
                      defaultValue={r[name]}
                    />
                  </label>
                ),
              )}
              <h3 className="border-t pt-4 font-semibold">资料审核</h3>
              <p className="text-xs text-muted-foreground">
                勾选需要移除的内容，保存时生效。
              </p>
              {r.avatar && (
                <label className="block">
                  <input type="checkbox" name="avatar" /> 移除头像
                </label>
              )}
              {r.info.bio && (
                <label className="block break-all">
                  <input type="checkbox" name="bio" /> 简介 ·{" "}
                  {visibility[r.info.bio_visibility]} · {r.info.bio}
                </label>
              )}
              {r.info.website && (
                <label className="block break-all">
                  <input type="checkbox" name="website" /> 网站 ·{" "}
                  {visibility[r.info.website_visibility]} ·{" "}
                  {r.info.website_name} {r.info.website}
                </label>
              )}
              {r.info.links.map((l, i) => (
                <label key={i} className="block break-all">
                  <input type="checkbox" name="remove" value={i} /> {l.label} ·{" "}
                  {visibility[l.visibility]} · {l.url}
                </label>
              ))}
              <Button disabled={busy}>保存修改</Button>
            </form>
            <div className="space-y-3 rounded-xl border p-4">
              <h3 className="font-semibold">账号安全</h3>
              <div className="flex flex-wrap gap-2">
                <Button
                  variant="outline"
                  disabled={busy}
                  onClick={() =>
                    apply(r.status === "active" ? "disable" : "enable")
                  }
                >
                  {r.status === "active" ? <UserX /> : <UserCheck />}
                  {r.status === "active" ? "禁用账号" : "启用账号"}
                </Button>
                {r.status === "active" && (
                  <>
                    <Button
                      variant="outline"
                      disabled={busy}
                      onClick={() => apply("logout-all")}
                    >
                      <LogOut />
                      强制退出
                    </Button>
                    <Button
                      variant="outline"
                      disabled={busy}
                      onClick={() => apply("reset-password")}
                    >
                      <KeyRound />
                      重置密码
                    </Button>
                  </>
                )}
              </div>
              {link && (
                <div className="space-y-2">
                  <p>仅显示本次，30 分钟内有效，仅可使用一次。</p>
                  <input
                    aria-label="一次性重置链接"
                    className={field + " w-full"}
                    readOnly
                    value={link}
                    onFocus={(e) => e.target.select()}
                  />
                  <Button
                    onClick={async () => {
                      try {
                        await navigator.clipboard.writeText(link);
                        set("已复制");
                      } catch {
                        set("请手动复制链接");
                      }
                    }}
                  >
                    <Copy />
                    复制链接
                  </Button>
                </div>
              )}
            </div>
            {hint && (
              <p
                role="status"
                className="sticky bottom-0 rounded-lg bg-muted p-3"
              >
                {hint}
              </p>
            )}
          </>
        )}
        {pending && (
          <Modal
            open
            title={"确认操作 · @" + r?.username}
            description={promptText[pending.action]}
            onClose={() => confirm(undefined)}
          >
            <div className="flex justify-end gap-2">
              <Button variant="outline" onClick={() => confirm(undefined)}>
                取消
              </Button>
              <Button onClick={execute}>确认</Button>
            </div>
          </Modal>
        )}
      </SheetContent>
    </Sheet>
  );
}
