"use client";
import Link from "next/link";
export default function BlogError({ reset }: { reset: () => void }) {
  return (
    <main className="mx-auto max-w-lg rounded-2xl border bg-card my-24 p-10 text-center">
      <h1 className="text-xl font-bold">暂时无法加载文章</h1>
      <p className="my-5 text-muted-foreground">请检查网络连接，稍后重试。</p>
      <button className="solid mr-4" onClick={reset}>
        重新加载
      </button>
      <Link href="/">返回首页</Link>
    </main>
  );
}
