"use client";
import { useState } from "react";
import { MediaImage } from "@/components/media-image";
import { ArrowUpRight, Copy, Plus, Link2 } from "lucide-react";
import { api, APIError, message } from "@/lib/api/client";
import type { Site, Friend } from "@/lib/api/types";
import { Modal } from "./ui/modal";
import { Button } from "./ui/button";
import { file } from "./blog-home";
import { ask, useAction, useData, LoadingRows } from "./desk-data";

function FriendFields({
  item,
  admin = false,
}: {
  item?: Friend;
  admin?: boolean;
}) {
  return (
    <>
      <label>
        站点名称
        <input name="name" maxLength={60} defaultValue={item?.name} required />
      </label>
      <label>
        站点地址
        <input
          name="url"
          type="url"
          pattern="https://.+"
          placeholder="https://"
          maxLength={1000}
          defaultValue={item?.url}
          required
        />
      </label>
      <label>
        头像地址（选填）
        <input
          name="avatar"
          type="url"
          pattern="https://.+"
          placeholder="https://"
          maxLength={1000}
          defaultValue={item?.avatar}
        />
      </label>
      <label>
        站点简介（选填）
        <textarea
          className="w-full"
          name="description"
          maxLength={240}
          defaultValue={item?.description}
        />
      </label>
      {admin && (
        <div className="grid grid-cols-2 gap-3">
          <label>
            分组
            <input
              name="category"
              placeholder="未分组"
              maxLength={30}
              defaultValue={item?.category}
            />
          </label>
          <label>
            优先级（高值优先）
            <input
              type="number"
              min={0}
              max={9999}
              name="priority"
              required
              defaultValue={item?.priority ?? 0}
            />
          </label>
        </div>
      )}
    </>
  );
}

function Portrait({ item }: { item: Friend }) {
  const [failed, set] = useState("");
  return item.avatar && failed !== item.avatar ? (
    <MediaImage
      src={item.avatar}
      width={48}
      height={48}
      referrerPolicy="no-referrer"
      alt=""
      className="size-12 shrink-0 rounded-full object-cover"
      onError={() => set(item.avatar!)}
    />
  ) : (
    <span className="grid size-12 shrink-0 place-items-center rounded-full bg-primary/10 text-lg font-bold text-primary">
      {item.name.slice(0, 1)}
    </span>
  );
}

export function FriendPage({
  site,
  friends,
  origin,
  embedded = false,
}: {
  site: Site;
  friends: Friend[];
  origin: string;
  embedded?: boolean;
}) {
  const [open, show] = useState(false),
    [busy, wait] = useState(false),
    [error, set] = useState(""),
    [notice, notify] = useState("");
  const groups = new Map<string, Friend[]>();
  for (const friend of friends) {
    const key = friend.category || "朋友们";
    if (!groups.has(key)) groups.set(key, []);
    groups.get(key)!.push(friend);
  }
  const icon = site.avatar || site.logo_asset_id;
  const identity = [
    "站点名称 " + site.title,
    "站点地址 " + origin,
    icon && "头像地址 " + new URL(file(icon), origin).href,
    site.description && "站点简介 " + site.description,
  ]
    .filter(Boolean)
    .join("\n");
  return (
    <section className="friend-page">
      <div className="flex flex-wrap items-center justify-between gap-5">
        {!embedded && (
          <div>
            <h1 className="text-3xl font-bold">友链</h1>
            <p className="mt-2 text-muted-foreground">
              欢迎来串门，也欢迎把你的网站介绍给我。
            </p>
          </div>
        )}
        <div className="flex flex-wrap gap-2">
          <Button
            variant="outline"
            onClick={async () => {
              try {
                await navigator.clipboard.writeText(identity);
                notify("本站信息已复制");
              } catch {
                notify(identity);
              }
            }}
          >
            <Copy />
            复制本站信息
          </Button>
          <Button
            onClick={() => {
              show(true);
              set("");
              notify("");
            }}
          >
            <Plus />
            申请友链
          </Button>
        </div>
      </div>
      {notice && (
        <p
          role="status"
          className="mt-4 whitespace-pre-wrap break-all text-primary"
        >
          {notice}
        </p>
      )}
      {!friends.length && (
        <p className="my-16 text-center text-muted-foreground">
          还没有公开的友链，欢迎提交第一份申请。
        </p>
      )}
      {Array.from(groups, ([name, items]) => (
        <section key={name} className="mt-10">
          <h2 className="mb-4 text-xl font-bold">{name}</h2>
          <div className="friend-grid">
            {items.map((item) => (
              <a
                key={item.id}
                href={item.url}
                target="_blank"
                rel="noopener noreferrer ugc"
              >
                <Portrait item={item} />
                <div className="min-w-0 flex-1">
                  <strong>{item.name}</strong>
                  <p className="mt-1 line-clamp-2 text-sm text-muted-foreground">
                    {item.description || item.url}
                  </p>
                </div>
                <ArrowUpRight size={17} />
              </a>
            ))}
          </div>
        </section>
      ))}
      <Modal
        title="申请友链"
        description="请填写 HTTPS 地址。审核通过后，以下资料将公开展示。"
        open={open}
        onClose={() => {
          if (!busy) show(false);
        }}
      >
        <form
          className="fields"
          onSubmit={async (e) => {
            e.preventDefault();
            wait(true);
            set("");
            try {
              await api("/blog/links/applications", {
                method: "POST",
                body: Object.fromEntries(new FormData(e.currentTarget)),
              });
              show(false);
              notify("申请已提交，等待站主审核。");
            } catch (err) {
              set(
                err instanceof APIError && err.status === 409
                  ? "此地址已提交，请勿重复申请。"
                  : message(err),
              );
            } finally {
              wait(false);
            }
          }}
        >
          <FriendFields />
          {error && <p role="alert">{error}</p>}
          <Button disabled={busy}>提交申请</Button>
        </form>
      </Modal>
    </section>
  );
}

const states = {
  pending: "待审核",
  approved: "已公开",
  rejected: "已拒绝",
  paused: "已暂停",
};
export function FriendAdmin() {
  const query = useData<Friend[]>("/admin/links");
  const { busy, notice, run } = useAction();
  const [editing, edit] = useState<Friend | null>(),
    [q, search] = useState(""),
    [status, filter] = useState(""),
    [category, group] = useState("");
  const rows = query.data ?? [];
  const list = rows.filter(
    (v) =>
      (!status || status === v.status) &&
      (!category || category === (v.category || "未分组")) &&
      (v.name + " " + v.url).toLowerCase().includes(q.trim().toLowerCase()),
  );
  return (
    <>
      <div className="row">
        <h1>友链管理</h1>
        <Button onClick={() => edit(null)}>
          <Plus />
          新增友链
        </Button>
      </div>
      <div className="bar">
        <input
          placeholder="搜索站点名称或地址"
          value={q}
          onChange={(e) => search(e.target.value)}
        />
        <select
          aria-label="审核状态"
          value={status}
          onChange={(e) => filter(e.target.value)}
        >
          <option value="">全部状态</option>
          {Object.entries(states).map(([key, label]) => (
            <option key={key} value={key}>
              {label} · {rows.filter((v) => v.status === key).length}
            </option>
          ))}
        </select>
        <select
          aria-label="友链分组"
          value={category}
          onChange={(e) => group(e.target.value)}
        >
          <option value="">全部分组</option>
          {Array.from(
            new Set(rows.map((v) => v.category || "未分组")),
            (name) => (
              <option key={name}>{name}</option>
            ),
          )}
        </select>
        <a href="/links" target="_blank" rel="noopener noreferrer">
          查看友链页 ↗
        </a>
      </div>
      {editing === undefined && notice}
      {query.error ? (
        message(query.error)
      ) : query.isLoading ? (
        <LoadingRows label="正在读取友链…" />
      ) : !list.length ? (
        <p className="empty">暂无符合条件的友链</p>
      ) : (
        <div className="panel divide-y">
          {list.map((item) => {
            const path = "/admin/links/" + item.id;
            const change = (status: Friend["status"]) =>
              run(() =>
                api(path, {
                  method: "PATCH",
                  body: { version: item.version, status },
                }),
              );
            return (
              <div
                className="flex flex-wrap items-center gap-4 py-4"
                key={item.id}
              >
                <Link2 size={20} className="text-primary" />
                <div className="min-w-0 flex-1 basis-56 [overflow-wrap:anywhere]">
                  <a
                    className="font-semibold"
                    href={item.url}
                    target="_blank"
                    rel="noopener noreferrer ugc"
                  >
                    {item.name} ↗
                  </a>
                  <p className="text-sm text-muted-foreground">{item.url}</p>
                  {item.description && (
                    <p className="my-1">{item.description}</p>
                  )}
                  <small>
                    {states[item.status]} · {item.category || "未分组"} · 优先级{" "}
                    {item.priority} · {item.created_at.slice(0, 10)}
                  </small>
                </div>
                <div className="flex flex-wrap gap-2">
                  {item.status === "approved" ? (
                    <Button
                      disabled={busy}
                      variant="outline"
                      onClick={() => change("paused")}
                    >
                      暂停
                    </Button>
                  ) : (
                    <Button disabled={busy} onClick={() => change("approved")}>
                      {item.status === "paused" ? "恢复" : "通过"}
                    </Button>
                  )}
                  {item.status === "pending" && (
                    <Button
                      disabled={busy}
                      variant="outline"
                      onClick={() => change("rejected")}
                    >
                      拒绝
                    </Button>
                  )}
                  <Button
                    variant="outline"
                    disabled={busy}
                    onClick={() => edit(item)}
                  >
                    编辑
                  </Button>
                  <Button
                    variant="ghost"
                    className="text-destructive"
                    disabled={busy}
                    onClick={async () => {
                      if (await ask("永久删除友链「" + item.name + "」？"))
                        run(() =>
                          api(path, {
                            method: "DELETE",
                            body: { version: item.version },
                          }),
                        );
                    }}
                  >
                    删除
                  </Button>
                </div>
              </div>
            );
          })}
        </div>
      )}
      <Modal
        open={editing !== undefined}
        title={editing ? "编辑友链" : "新增友链"}
        description={
          editing ? "保存资料不会改变审核状态。" : "站主添加的友链会直接公开。"
        }
        onClose={() => {
          if (!busy) edit(undefined);
        }}
      >
        <form
          className="fields"
          onSubmit={(e) => {
            e.preventDefault();
            const data = Object.fromEntries(new FormData(e.currentTarget));
            run(async () => {
              await api("/admin/links" + (editing ? "/" + editing.id : ""), {
                method: editing ? "PATCH" : "POST",
                body: {
                  ...data,
                  priority: Number(data.priority),
                  version: editing?.version,
                },
              });
              edit(undefined);
            });
          }}
        >
          <FriendFields admin item={editing ?? undefined} />
          {notice}
          <Button disabled={busy}>{editing ? "保存修改" : "添加并公开"}</Button>
        </form>
      </Modal>
    </>
  );
}
