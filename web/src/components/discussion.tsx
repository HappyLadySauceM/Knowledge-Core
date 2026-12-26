"use client";
import { useSession } from "@/lib/api/queries";
import Link from "next/link";
import {
  CommentAvatar,
  ProfileHover,
  Website,
  usePublicProfile,
} from "./profile-hover";
import { BadgeCheck, MessageSquare, Send } from "lucide-react";
import { Avatar, type PublicProfile } from "./profile-card";
import { useState } from "react";
import { useInfiniteQuery } from "@tanstack/react-query";
import { api, message } from "@/lib/api/client";
import type { Comment } from "@/lib/api/types";
export function Discussion({
  signedIn,
  owner,
  slug,
  closed,
}: {
  signedIn: boolean;
  owner: PublicProfile;
  slug: string;
  closed: boolean;
}) {
  const session = useSession(signedIn);
  const user = signedIn ? session.data : undefined;
  const profile = usePublicProfile(user?.username).data;
  const url = "/blog/articles/" + encodeURIComponent(slug) + "/comments";
  const [length, count] = useState(0);
  const [hint, setHint] = useState(""),
    [pending, setPending] = useState(false);
  const list = useInfiniteQuery({
    queryKey: ["comments", slug],
    initialPageParam: 0,
    queryFn: ({ pageParam }) => api<Comment[]>(url + "?offset=" + pageParam),
    getNextPageParam: (last, all) =>
      last.length === 50 ? all.length * 50 : undefined,
  });
  return (
    <section className="discussion">
      <h2 className="flex items-center gap-2">
        <MessageSquare size={21} />
        评论
      </h2>
      {closed ? (
        <p>评论已关闭</p>
      ) : (
        <form
          onSubmit={async (e) => {
            e.preventDefault();
            const f = e.currentTarget;
            setPending(true);
            try {
              await api(url, {
                method: "POST",
                body: Object.fromEntries(new FormData(f)),
              });
              f.reset();
              count(0);
              setHint("已提交，站主审核通过后公开显示。");
            } catch (err) {
              setHint(message(err));
            } finally {
              setPending(false);
            }
          }}
        >
          <div className="comment-identity">
            {user ? (
              <>
                <ProfileHover username={user.username}>
                  <Link
                    className="comment-avatar"
                    href={"/u/" + user.username}
                    aria-label="我的公开资料"
                  >
                    <Avatar
                      name={user.display_name}
                      src={profile?.avatar}
                      size={32}
                    />
                  </Link>
                </ProfileHover>
                <b>{user.display_name}</b>
                <Website url={profile?.website} label={profile?.website_name} />
              </>
            ) : (
              <input
                placeholder="你的昵称"
                aria-label="昵称"
                name="nickname"
                maxLength={32}
                required
              />
            )}
            <small>审核通过后公开显示</small>
          </div>
          <textarea
            onChange={(e) => count(e.target.value.length)}
            placeholder="分享你的想法…"
            aria-label="评论正文"
            name="body"
            required
            maxLength={2000}
          />
          <div className="row">
            <small>{length} / 2000</small>
            <button
              className="solid inline-flex! items-center gap-2 whitespace-nowrap"
              disabled={pending}
            >
              <Send size={15} />
              {pending ? "提交中…" : "提交评论"}
            </button>
          </div>
          <span role="status">{hint}</span>
        </form>
      )}
      {list.isLoading && <p>正在加载评论…</p>}
      {list.data && !list.data.pages.flat().length && !closed && (
        <p className="text-sm text-muted-foreground">
          还没有留言，欢迎分享你的想法。
        </p>
      )}
      {list.error && <p>评论加载失败</p>}
      {list.data?.pages.flat().map((v) => (
        <article key={v.id}>
          <CommentAvatar comment={v} />
          <div>
            <div className="comment-meta">
              <b>
                {v.username ? (
                  <Link href={"/u/" + v.username}>{v.nickname}</Link>
                ) : (
                  v.nickname
                )}
              </b>
              <Website url={v.website} label={v.website_name} />
              <time dateTime={v.created_at}>{v.created_at.slice(0, 10)}</time>
            </div>
            <p>{v.body}</p>
            {v.reply && (
              <div className="owner-reply">
                <ProfileHover profile={owner}>
                  <Link
                    className="comment-avatar"
                    href="/"
                    aria-label="站主主页"
                  >
                    <Avatar
                      size={28}
                      name={owner.display_name}
                      src={owner.avatar}
                    />
                  </Link>
                </ProfileHover>
                <div>
                  <div className="comment-meta">
                    <b>{owner.display_name}</b>
                    <span className="owner-badge">
                      <BadgeCheck size={13} />
                      站主
                    </span>
                    <Website url={owner.website} label={owner.website_name} />
                  </div>
                  <p>{v.reply}</p>
                </div>
              </div>
            )}
          </div>
        </article>
      ))}
      {list.hasNextPage && (
        <button onClick={() => list.fetchNextPage()}>更多评论</button>
      )}
    </section>
  );
}
