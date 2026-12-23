"use client";
import { useState } from "react";
import { useInfiniteQuery } from "@tanstack/react-query";
import { api, message } from "@/lib/api/client";
import type { Comment } from "@/lib/api/types";
export function Discussion({
  slug,
  closed,
}: {
  slug: string;
  closed: boolean;
}) {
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
      <h2>评论</h2>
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
            <i className="monogram">访</i>
            <input
              placeholder="你的昵称"
              aria-label="昵称"
              name="nickname"
              maxLength={32}
              required
            />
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
            <button className="solid" disabled={pending}>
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
          <i className="monogram">{v.nickname.slice(0, 1)}</i>
          <b>{v.nickname}</b> <small>{v.created_at.slice(0, 10)}</small>
          <p>{v.body}</p>
          {v.reply && (
            <blockquote>
              <b>
                <i className="monogram">主</i>站主回复
              </b>
              <p>{v.reply}</p>
            </blockquote>
          )}
        </article>
      ))}
      {list.hasNextPage && (
        <button onClick={() => list.fetchNextPage()}>更多评论</button>
      )}
    </section>
  );
}
