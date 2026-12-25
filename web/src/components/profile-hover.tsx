"use client";
import { useState, type ReactElement } from "react";
import { HoverCard } from "radix-ui";
import Link from "next/link";
import { ArrowUpRight, Globe } from "lucide-react";
import { useQuery } from "@tanstack/react-query";
import type { Comment } from "@/lib/api/types";
import { api } from "@/lib/api/client";
import { Avatar, type PublicProfile } from "./profile-card";
import { platforms } from "./social";

export function usePublicProfile(username?: string) {
  return useQuery({
    queryKey: ["public-profile", username],
    enabled: !!username,
    queryFn: ({ signal }) =>
      api<PublicProfile>(
        "/blog/users/" + encodeURIComponent(username!) + "?view=public",
        { signal, anonymous: true },
      ),
    staleTime: 15000,
    retry: false,
  });
}

export function Website({ url, label }: { url?: string; label?: string }) {
  if (!url || !/^https:\/\//i.test(url)) return null;
  let host;
  try {
    host = new URL(url).hostname;
  } catch {
    return null;
  }
  return (
    <a
      className="author-site"
      href={url}
      target="_blank"
      rel="ugc nofollow noreferrer"
      aria-label={"访问网站 · " + (label || host)}
    >
      <Globe size={13} />
      <span>{label || host}</span>
      <ArrowUpRight size={12} />
    </a>
  );
}

function Details({
  username,
  profile,
}: {
  username?: string;
  profile?: PublicProfile;
}) {
  const query = usePublicProfile(username);
  const p = profile ?? query.data;
  if (!p)
    return (
      <p className="text-sm text-muted-foreground">
        {query.isError ? "资料暂不可用" : "正在加载公开资料…"}
      </p>
    );
  return (
    <>
      <div className="flex items-center gap-3">
        <Avatar size={46} name={p.display_name} src={p.avatar} />
        <div className="min-w-0">
          <strong className="block truncate text-base">{p.display_name}</strong>
          {username && (
            <Link
              prefetch={false}
              className="flex items-center gap-1 text-sm text-muted-foreground hover:text-primary"
              href={"/u/" + username}
            >
              <span className="truncate">@{username}</span>
              <ArrowUpRight size={14} />
            </Link>
          )}
        </div>
      </div>
      {p.bio && (
        <p className="line-clamp-4 whitespace-pre-wrap text-sm leading-6 text-muted-foreground">
          {p.bio}
        </p>
      )}
      <Website url={p.website} label={p.website_name} />
      {p.links.length > 0 && (
        <div className="flex flex-wrap gap-2 border-t pt-3">
          {p.links.map(({ platform, label, url }, i) => {
            const [, Icon, color] = platforms[platform];
            return (
              <a
                className="flex size-8 items-center justify-center rounded-full bg-muted transition-colors hover:bg-accent"
                aria-label={label}
                key={i}
                href={platform === "email" ? "mailto:" + url : url}
                target="_blank"
                rel="ugc nofollow noreferrer"
              >
                <Icon style={{ color }} />
              </a>
            );
          })}
        </div>
      )}
    </>
  );
}

export function ProfileHover({
  username,
  profile,
  children,
}: {
  username?: string;
  profile?: PublicProfile;
  children: ReactElement;
}) {
  const [open, set] = useState(false);
  if (!username && !profile) return children;
  return (
    <HoverCard.Root
      open={open}
      onOpenChange={set}
      openDelay={200}
      closeDelay={160}
    >
      <HoverCard.Trigger asChild onClick={() => set(false)}>
        {children}
      </HoverCard.Trigger>
      <HoverCard.Portal>
        <HoverCard.Content
          sideOffset={9}
          collisionPadding={12}
          align="start"
          className="public-profile-card"
          onEscapeKeyDown={() => set(false)}
        >
          <Details username={username} profile={profile} />
        </HoverCard.Content>
      </HoverCard.Portal>
    </HoverCard.Root>
  );
}

export function CommentAvatar({ comment: v }: { comment: Comment }) {
  return v.username ? (
    <ProfileHover username={v.username}>
      <Link
        prefetch={false}
        className="comment-avatar"
        aria-label={v.nickname + " 的公开资料"}
        href={"/u/" + v.username}
      >
        <Avatar
          size={36}
          name={v.nickname}
          src={
            v.has_avatar
              ? "/api/v1/blog/users/" + v.username + "/avatar"
              : undefined
          }
        />
      </Link>
    </ProfileHover>
  ) : (
    <Avatar size={36} name={v.nickname} />
  );
}
