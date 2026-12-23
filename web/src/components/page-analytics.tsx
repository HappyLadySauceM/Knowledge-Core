"use client";
import { usePathname, useSearchParams } from "next/navigation";
import { useEffect } from "react";

// Isolate the tag from private SPA routes, query strings and document history.
// 隔离统计脚本，避免访问单页应用内的私有路由、查询参数和浏览历史。
export function PageAnalytics({ id }: { id: string }) {
  const path = usePathname();
  const page = useSearchParams().get("page");
  useEffect(() => {
    if (
      !/^G-[A-Z0-9]{4,24}$/.test(id) ||
      !/^\/(?:posts\/[^/]+|pages\/[^/]+|(?:categories|tags)(?:\/[^/]+)?|archives|links|about)?$/.test(
        path,
      )
    )
      return;
    const url =
      location.origin +
      path +
      (page && /^\d{1,6}$/.test(page) ? "?page=" + page : "");
    const frame = document.createElement("iframe");
    frame.hidden = true;
    frame.title = "访问统计";
    frame.referrerPolicy = "no-referrer";
    const config = JSON.stringify({
      page_location: url,
      page_referrer: "",
      page_title: document.title,
      allow_google_signals: false,
      allow_ad_personalization_signals: false,
    }).replaceAll("<", "\\u003c");
    frame.srcdoc =
      '<script async src="https://www.googletagmanager.com/gtag/js?id=' +
      id +
      '"></script><script>window.dataLayer=[];function gtag(){dataLayer.push(arguments)}gtag("js",new Date());gtag("config","' +
      id +
      '",' +
      config +
      ");</script>";
    document.body.append(frame);
    return () => frame.remove();
  }, [id, path, page]);
  return null;
}
