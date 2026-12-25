"use client";
import { useState } from "react";
import { SafeLink as Link } from "./providers";
import { ArrowDown, ArrowUp, Trash2, Plus } from "lucide-react";
import { api, message } from "@/lib/api/client";
import { useQueryClient } from "@tanstack/react-query";
import { useData } from "./desk-data";
import {
  Avatar,
  ProfileCard,
  visibility,
  type Visibility,
  type Reader,
  type Contact,
} from "./profile-card";
import { platforms } from "./social";
import { UploadWindow } from "./real/upload-window";
import { Button } from "./ui/button";

const field =
  "min-w-0 w-full rounded-lg border bg-background px-3 py-2 text-sm";
function Privacy({
  label,
  value,
  onChange,
}: {
  label: string;
  value: Visibility;
  onChange: (v: Visibility) => void;
}) {
  return (
    <select
      aria-label={label + "可见范围"}
      className="rounded-lg border bg-background p-2 text-sm"
      value={value}
      onChange={(e) => onChange(e.target.value as Visibility)}
    >
      {Object.entries(visibility).map(([key, text]) => (
        <option key={key} value={key}>
          {text}
        </option>
      ))}
    </select>
  );
}
async function thumbnail(file: File) {
  const bitmap = await createImageBitmap(file);
  try {
    const size = Math.min(bitmap.width, bitmap.height);
    const canvas = document.createElement("canvas");
    canvas.width = canvas.height = 160;
    const ctx = canvas.getContext("2d")!;
    ctx.fillStyle = "#fff";
    ctx.fillRect(0, 0, 160, 160);
    ctx.drawImage(
      bitmap,
      (bitmap.width - size) / 2,
      (bitmap.height - size) / 2,
      size,
      size,
      0,
      0,
      160,
      160,
    );
    return canvas.toDataURL("image/jpeg", 0.9);
  } finally {
    bitmap.close();
  }
}
export function ProfileEditor({
  name,
  social,
  mark,
}: {
  name: string;
  social: boolean;
  mark: (v: boolean) => void;
}) {
  const [nickname, rename] = useState(name);
  const client = useQueryClient();
  const query = useData<Reader>("/users/me/profile");
  const [draft, set] = useState<Pick<Reader, "info" | "version">>(),
    [upload, open] = useState(false),
    [hint, show] = useState(""),
    [busy, wait] = useState(false),
    [member, preview] = useState(false);
  const r = query.data,
    info = draft?.info ?? r?.info;
  if (!r || !info)
    return <p>{query.error ? message(query.error) : "读取资料…"}</p>;
  const patch = (changes: Partial<typeof info>) => {
    mark(true);
    show("");
    set({
      version: draft?.version ?? r.version,
      info: { ...info, ...changes },
    });
  };
  const change = (i: number, v: Partial<Contact>) =>
    patch({ links: info.links.map((l, n) => (n === i ? { ...l, ...v } : l)) });
  const move = (i: number, d: number) => {
    const links = [...info.links];
    links.splice(i + d, 0, ...links.splice(i, 1));
    patch({ links });
  };
  const visible = (v: Visibility) =>
    v === "public" || (member && v === "members");
  const refreshProfile = async () => {
    await Promise.all([
      query.refetch(),
      client.invalidateQueries({ queryKey: ["public-profile", r.username] }),
      client.invalidateQueries({ queryKey: ["comments"] }),
      client.invalidateQueries({ queryKey: ["session"] }),
    ]);
  };
  async function avatar(image: string) {
    await api("/users/me/avatar", {
      method: "POST",
      body: { version: draft?.version ?? r!.version, image },
    });
    await refreshProfile();
    set((old) => (old ? { ...old, version: old.version + 1 } : old));
    show("头像已更新");
  }
  return (
    <section className="space-y-5 rounded-2xl border bg-card p-5 sm:p-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h2 className="font-semibold">{social ? "社交资料" : "个人资料"}</h2>
        <Link href={"/u/" + r.username} className="text-sm text-primary">
          查看我的主页 ↗
        </Link>
      </div>
      <div hidden={social}>
        <div className="flex flex-wrap items-center gap-3">
          <Avatar name={name} src={r.avatar} size={60} />
          <Button variant="outline" onClick={() => open(true)}>
            更换头像
          </Button>
          {r.avatar && (
            <Button
              variant="ghost"
              onClick={() => avatar("").catch((e) => show(message(e)))}
            >
              移除头像
            </Button>
          )}
        </div>
        <p className="text-sm text-muted-foreground">
          头像、昵称和用户名会公开显示。其他资料默认仅自己可见。
        </p>
      </div>
      {upload && (
        <UploadWindow
          single
          kind="image"
          onBusy={wait}
          onClose={() => open(false)}
          onSaved={() => {}}
          uploadSingle={async (f) => avatar(await thumbnail(f))}
        />
      )}
      <form
        className="space-y-5"
        onChange={() => mark(true)}
        onSubmit={async (e) => {
          e.preventDefault();
          wait(true);
          try {
            await api("/users/me/profile", {
              method: "PUT",
              body: {
                info,
                display_name: nickname,
                version: draft?.version ?? r.version,
              },
            });
            await refreshProfile();
            set(undefined);
            mark(false);
            show("个人资料已保存");
          } catch (e) {
            show(message(e));
          } finally {
            wait(false);
          }
        }}
      >
        <div hidden={social} className="space-y-4">
          <label className="block">
            评论昵称
            <input
              value={nickname}
              onChange={(e) => {
                rename(e.target.value);
                patch({});
              }}
              required
              maxLength={32}
              className={field}
            />
          </label>
          <div className="flex items-center justify-between">
            <label htmlFor="bio">个人简介</label>
            <Privacy
              label="简介"
              value={info.bio_visibility}
              onChange={(bio_visibility) => patch({ bio_visibility })}
            />
          </div>
          <textarea
            id="bio"
            className={field}
            rows={3}
            maxLength={500}
            value={info.bio}
            onChange={(e) => patch({ bio: e.target.value })}
          />
          <div className="flex items-center justify-between">
            <b>个人网站</b>
            <Privacy
              label="网站"
              value={info.website_visibility}
              onChange={(website_visibility) => patch({ website_visibility })}
            />
          </div>
          <div className="grid gap-2 sm:grid-cols-2">
            <input
              aria-label="网站名称"
              className={field}
              placeholder="网站名称"
              maxLength={60}
              value={info.website_name}
              onChange={(e) => patch({ website_name: e.target.value })}
            />
            <input
              aria-label="网站地址"
              type="url"
              pattern="https://.+"
              placeholder="https://"
              className={field}
              maxLength={2048}
              value={info.website}
              onChange={(e) => patch({ website: e.target.value })}
            />
          </div>
        </div>
        <div hidden={!social} className="space-y-4">
          <div className="flex items-center justify-between">
            <b>社交媒体</b>
            <Button
              type="button"
              variant="outline"
              disabled={info.links.length >= 20}
              onClick={() =>
                patch({
                  links: [
                    ...info.links,
                    {
                      platform: "github",
                      label: "GitHub",
                      url: "",
                      visibility: "private",
                    },
                  ],
                })
              }
            >
              <Plus />
              添加链接
            </Button>
          </div>
          {info.links.map((l, i) => (
            <div
              key={i}
              className="grid gap-3 rounded-xl border bg-muted/20 p-3"
            >
              <div className="flex flex-wrap items-center gap-2">
                <select
                  aria-label="平台"
                  className="rounded-lg border bg-background p-2 text-sm"
                  value={l.platform}
                  onChange={(e) => {
                    const platform = e.target.value as Contact["platform"];
                    change(i, { platform, label: platforms[platform][0] });
                  }}
                >
                  {Object.entries(platforms).map(([k, [label]]) => (
                    <option value={k} key={k}>
                      {label}
                    </option>
                  ))}
                </select>
                <Privacy
                  label={"链接" + (i + 1)}
                  value={l.visibility}
                  onChange={(visibility) => change(i, { visibility })}
                />
                <div className="ml-auto flex">
                  {[ArrowUp, ArrowDown, Trash2].map((Icon, n) => (
                    <Button
                      key={n}
                      size="icon"
                      type="button"
                      variant="ghost"
                      aria-label={["上移", "下移", "移除"][n]}
                      disabled={
                        n === 0
                          ? i === 0
                          : n === 1 && i === info.links.length - 1
                      }
                      onClick={() =>
                        n === 2
                          ? patch({
                              links: info.links.filter(
                                (_, index) => index !== i,
                              ),
                            })
                          : move(i, n === 0 ? -1 : 1)
                      }
                    >
                      <Icon />
                    </Button>
                  ))}
                </div>
              </div>
              <input
                className={field}
                required
                maxLength={60}
                aria-label="链接名称"
                value={l.label}
                onChange={(e) => change(i, { label: e.target.value })}
              />
              <input
                className={field}
                required
                maxLength={2048}
                aria-label="链接地址"
                type={l.platform === "email" ? "email" : "url"}
                pattern={l.platform === "email" ? undefined : "https://.+"}
                placeholder={l.platform === "email" ? "联系邮箱" : "https://"}
                value={l.url}
                onChange={(e) => change(i, { url: e.target.value })}
              />
            </div>
          ))}
        </div>
        <div className="flex flex-wrap items-center gap-3">
          <Button disabled={busy}>保存个人资料</Button>
          <small role="status">{hint}</small>
        </div>
      </form>
      <div className="flex items-center justify-between border-t pt-4">
        <b>主页预览</b>
        <select
          aria-label="预览身份"
          className="rounded-lg border bg-background p-2 text-sm"
          value={member ? "member" : "guest"}
          onChange={(e) => preview(e.target.value === "member")}
        >
          <option value="guest">游客视角</option>
          <option value="member">登录用户视角</option>
        </select>
      </div>
      <ProfileCard
        preview
        profile={{
          ...r,
          display_name: nickname,
          bio: visible(info.bio_visibility) ? info.bio : "",
          website: visible(info.website_visibility) ? info.website : "",
          website_name: info.website_name,
          links: info.links.filter((l) => visible(l.visibility)),
        }}
      />
    </section>
  );
}

export function Devices() {
  const query = useData<
    {
      id: string;
      current: boolean;
      last_seen_at: number;
      auth_time: number;
      device: string;
      ip: string;
    }[]
  >("/users/me/sessions");
  const [error, set] = useState("");
  return (
    <section className="space-y-3 rounded-2xl border bg-card p-6">
      <h2 className="font-semibold">登录设备</h2>
      {query.data?.map((s) => (
        <div
          key={s.id}
          className="flex flex-wrap items-center justify-between gap-2 border-t pt-3 text-sm"
        >
          <span>
            {s.current ? "当前设备" : "其他设备"} · {s.device} {s.ip}
            <br />
            登录于 {new Date(s.auth_time * 1000).toLocaleString()}
            <br />
            最近活跃 {new Date(s.last_seen_at * 1000).toLocaleString()}
          </span>
          {!s.current && (
            <Button
              variant="outline"
              onClick={async () => {
                try {
                  await api("/users/me/sessions/" + s.id, { method: "DELETE" });
                  await query.refetch();
                } catch (e) {
                  set(message(e));
                }
              }}
            >
              注销设备
            </Button>
          )}
        </div>
      ))}
      {query.data?.some((s) => !s.current) && (
        <Button
          variant="outline"
          onClick={async () => {
            try {
              for (const s of query.data ?? [])
                if (!s.current)
                  await api("/users/me/sessions/" + s.id, { method: "DELETE" });
            } catch (e) {
              set(message(e));
            } finally {
              await query.refetch();
            }
          }}
        >
          退出其他设备
        </Button>
      )}
      <p role="alert">{query.error ? message(query.error) : error}</p>
    </section>
  );
}
