"use client";
import {
  ArrowLeft,
  ArrowRight,
  FileText,
  LoaderCircle,
  ShieldAlert,
  TriangleAlert,
} from "lucide-react";
import { Button } from "@/components/ui/button";
import type { Scenario } from "@/lib/demo/types";

export function EmptyState({
  title = "这里还没有文档",
  description = "从一个想法开始，写下第一篇值得留下的文档。",
  children,
}: {
  title?: string;
  description?: string;
  children?: React.ReactNode;
}) {
  return (
    <div className="flex min-h-64 flex-col items-center justify-center rounded-xl border border-dashed px-5 py-10 text-center">
      <div className="mb-5 flex size-12 items-center justify-center rounded-xl border bg-card">
        <FileText className="size-5 text-muted-foreground" />
      </div>
      <h2 className="text-base font-semibold">{title}</h2>
      <p className="mt-2 max-w-sm text-sm leading-6 text-muted-foreground">
        {description}
      </p>
      {children && <div className="mt-5">{children}</div>}
    </div>
  );
}
export function ScenarioState({
  scenario,
  onReset,
}: {
  scenario: Scenario;
  onReset: () => void;
}) {
  if (scenario === "loading")
    return (
      <div
        role="status"
        aria-label="正在加载"
        className="space-y-4 rounded-xl border bg-card p-8"
      >
        <div className="flex items-center gap-2 text-sm text-muted-foreground">
          <LoaderCircle className="size-4 animate-spin" />
          正在加载内容…
        </div>
        {[1, 2, 3].map((i) => (
          <div className="h-20 animate-pulse rounded-lg bg-muted" key={i} />
        ))}
      </div>
    );
  const forbidden = scenario === "forbidden",
    Icon = forbidden ? ShieldAlert : TriangleAlert;
  return (
    <div
      role="alert"
      className="flex min-h-64 flex-col items-center justify-center rounded-xl border bg-card px-6 text-center"
    >
      <Icon className="mb-4 size-7 text-muted-foreground" />
      <h2 className="font-semibold">
        {forbidden ? "你暂时没有访问权限" : "内容暂时无法加载"}
      </h2>
      <p className="mt-2 text-sm text-muted-foreground">
        {forbidden
          ? "这是无权限场景演示，前端提示不替代服务端授权。"
          : "这是请求失败场景演示，原有内容不会被删除。"}
      </p>
      <Button variant="outline" className="mt-5" onClick={onReset}>
        返回正常场景
      </Button>
    </div>
  );
}
export function Pagination({
  page,
  total,
  onChange,
}: {
  page: number;
  total: number;
  onChange: (page: number) => void;
}) {
  const pages = Math.max(1, Math.ceil(total / 8));
  return (
    <nav
      aria-label="分页"
      className="flex items-center justify-between gap-3 py-5 text-sm"
    >
      <span className="text-muted-foreground">
        共 {total} 篇 · 第 {page} / {pages} 页
      </span>
      <div className="flex gap-2">
        <Button
          variant="outline"
          size="sm"
          aria-label="上一页"
          disabled={page <= 1}
          onClick={() => onChange(page - 1)}
        >
          <ArrowLeft className="size-4" />
          上一页
        </Button>
        <Button
          variant="outline"
          size="sm"
          aria-label="下一页"
          disabled={page >= pages}
          onClick={() => onChange(page + 1)}
        >
          下一页
          <ArrowRight className="size-4" />
        </Button>
      </div>
    </nav>
  );
}
