import Link from "next/link";
export default function NotFound() {
  return (
    <main className="mx-auto max-w-xl px-6 py-16 my-24 text-center bg-card border rounded-2xl shadow-sm">
      <p className="text-6xl font-bold text-primary">404</p>
      <h1 className="my-4 text-2xl font-semibold">这里没有这篇文章</h1>
      <p className="mb-8 text-muted-foreground">
        链接可能有误，或文章尚未发布。
      </p>
      <Link href="/" className="text-primary underline underline-offset-4">
        返回博客首页
      </Link>
    </main>
  );
}
