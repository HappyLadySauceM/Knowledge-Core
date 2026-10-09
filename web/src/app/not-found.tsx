import Link from "next/link";
export default function NotFound() {
  return (
    <main className="mx-auto max-w-xl px-6 py-24 text-center">
      <p className="text-sm font-semibold text-primary">404</p>
      <h1 className="my-4 text-2xl font-semibold">这里没有这篇文档</h1>
      <p className="mb-8 text-muted-foreground">
        链接可能有误，或文档尚未发布。
      </p>
      <Link href="/" className="text-primary underline underline-offset-4">
        返回知识库首页
      </Link>
    </main>
  );
}
