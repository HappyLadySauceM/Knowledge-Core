"use client";
import { MediaImage } from "@/components/media-image";
import { Globe, Copy, Share2 } from "lucide-react";
import { useState } from "react";
import { platforms } from "./social";
import { Button } from "./ui/button";

export type Visibility = "private" | "members" | "public";
export type Contact = {
  platform: keyof typeof platforms;
  label: string;
  url: string;
  visibility: Visibility;
};
export type Info = {
  bio: string;
  bio_visibility: Visibility;
  website: string;
  website_name: string;
  website_visibility: Visibility;
  links: Contact[];
};
export type Reader = {
  id: string;
  username: string;
  display_name: string;
  email: string;
  avatar: string;
  created_at: string;
  last_login: string | null;
  status: "active" | "disabled";
  version: number;
  info: Info;
};
export type PublicProfile = Pick<
  Reader,
  "username" | "avatar" | "display_name"
> &
  Pick<Info, "bio" | "website" | "website_name" | "links">;
export const visibility = {
  private: "仅自己",
  members: "仅登录用户",
  public: "公开",
};
export function Avatar({
  src,
  name,
  size = 40,
}: {
  src?: string;
  name: string;
  size?: number;
}) {
  return src ? (
    <MediaImage
      alt=""
      src={src}
      width={size}
      height={size}
      className="shrink-0 rounded-full object-cover"
      style={{ width: size, height: size }}
    />
  ) : (
    <span
      style={{ width: size, height: size }}
      className="inline-grid shrink-0 place-items-center rounded-full bg-primary/10 font-semibold text-primary"
    >
      {Array.from(name)[0]}
    </span>
  );
}
export function ProfileCard({
  profile: p,
  preview = false,
}: {
  profile: PublicProfile;
  preview?: boolean;
}) {
  const [hint, set] = useState("");
  async function share(copy: boolean) {
    try {
      if (!copy && navigator.share) {
        await navigator.share({ title: p.display_name, url: location.href });
        return;
      }
      await navigator.clipboard.writeText(location.href);
      set("主页链接已复制");
    } catch (e) {
      if (!(e instanceof DOMException && e.name === "AbortError"))
        set("请复制浏览器地址栏中的链接");
    }
  }
  const safe = (url: string) => /^https:\/\//i.test(url);
  return (
    <article className="overflow-hidden rounded-2xl border bg-card text-center shadow-sm">
      <div className="h-24 bg-gradient-to-br from-primary/25 via-primary/10 to-sky-400/20" />
      <div className="relative mx-auto -mt-11 flex w-fit rounded-full bg-card p-1">
        <Avatar name={p.display_name} src={p.avatar} size={80} />
      </div>
      <div className="space-y-4 px-5 pt-2 pb-7 [overflow-wrap:anywhere]">
        <div>
          <h1 className="text-xl font-bold">{p.display_name}</h1>
          <p className="text-sm text-muted-foreground">@{p.username}</p>
        </div>
        {p.bio && (
          <p className="whitespace-pre-line text-sm leading-7">{p.bio}</p>
        )}
        {safe(p.website) && (
          <a
            className="inline-flex max-w-full items-center gap-2 text-sm text-primary"
            href={p.website}
            target="_blank"
            rel="ugc noreferrer nofollow"
          >
            <Globe size={16} />
            {p.website_name || p.website}
          </a>
        )}
        <div className="flex flex-wrap justify-center gap-2">
          {p.links.map(({ platform, label, url }, i) => {
            const [, Icon, color] = platforms[platform];
            if (platform !== "email" && !safe(url)) return null;
            return (
              <a
                className="inline-flex items-center gap-2 rounded-full border px-3 py-2 text-sm hover:bg-muted"
                key={i}
                href={platform === "email" ? "mailto:" + url : url}
                rel="ugc noreferrer nofollow"
                target="_blank"
              >
                <Icon style={{ color }} />
                {label}
              </a>
            );
          })}
        </div>
        {!preview && (
          <div className="flex justify-center gap-2 border-t pt-5">
            <Button variant="outline" onClick={() => share(true)}>
              <Copy />
              复制链接
            </Button>
            <Button onClick={() => share(false)}>
              <Share2 />
              分享主页
            </Button>
          </div>
        )}
        {hint && <p role="status">{hint}</p>}
      </div>
    </article>
  );
}
