"use client";
import { useEffect, useId, useRef, useState, type ReactNode } from "react";
import { Bot, UserRound, X } from "lucide-react";
import { useDemo } from "../providers";
import { WorkspaceShell } from "../workspace-shell";
import { EmptyState, ScenarioState } from "../shared";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogDescription,
} from "../ui/dialog";
import { Button } from "../ui/button";
import type { Member } from "@/lib/demo/types";

export function useAction() {
  const [message, setMessage] = useState(""),
    [busy, setBusy] = useState(false);
  const mounted = useRef(true),
    running = useRef(false);
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);
  async function run(
    action: () => void | Promise<unknown>,
    success = "操作已完成。",
  ) {
    if (running.current) return false;
    running.current = true;
    setBusy(true);
    setMessage("");
    try {
      await action();
      if (mounted.current) setMessage(success);
      return true;
    } catch (error) {
      if (mounted.current)
        setMessage(
          error instanceof Error ? error.message : "操作失败，输入仍保留。",
        );
      return false;
    } finally {
      running.current = false;
      if (mounted.current) setBusy(false);
    }
  }
  return { message, busy, run, setMessage };
}
export function ModulePage({
  title,
  description,
  actions,
  children,
  message,
  keepFailure = false,
  viewport = false,
}: {
  title: string;
  description: string;
  actions?: ReactNode;
  children: ReactNode;
  message?: string;
  keepFailure?: boolean;
  viewport?: boolean;
}) {
  const { state, store } = useDemo();
  return (
    <WorkspaceShell viewport={viewport}>
      <main
        className={`workspace-page mx-auto w-full max-w-[1500px] p-4 sm:p-7 ${viewport ? "min-h-0 flex-1 flex flex-col gap-4 overflow-hidden" : "space-y-6"}`}
      >
        <div className="flex shrink-0 flex-wrap items-start justify-between gap-4">
          <div>
            <p className="mb-2 text-[10px] font-semibold tracking-[.16em] text-primary">
              KNOWLEDGE LAB / WORKSPACE
            </p>
            <h1 className="text-2xl font-semibold tracking-tight">{title}</h1>
            <p className="mt-2 max-w-2xl text-sm leading-6 text-muted-foreground">
              {description}
            </p>
          </div>
          <div className="flex flex-wrap gap-2">{actions}</div>
        </div>
        {message && (
          <div
            role="status"
            className="rounded-lg border bg-accent px-4 py-3 text-sm text-accent-foreground"
          >
            {message}
          </div>
        )}
        {["loading", "forbidden"].includes(state.scenario) ||
        (state.scenario === "failure" && !keepFailure) ? (
          <ScenarioState
            scenario={state.scenario}
            onReset={() => store.setScenario("normal")}
          />
        ) : (
          children
        )}
      </main>
    </WorkspaceShell>
  );
}
export function Modal({
  title,
  description = "合成演示数据；修改仅在本次浏览器会话中生效。",
  open,
  onClose,
  children,
  wide = false,
}: {
  title: string;
  description?: string;
  open: boolean;
  onClose: () => void;
  children: ReactNode;
  wide?: boolean;
}) {
  return (
    <Dialog
      open={open}
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
    >
      <DialogContent
        className={`max-h-[85dvh] overflow-y-auto ${wide ? "sm:max-w-5xl" : "sm:max-w-xl"}`}
      >
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
          <DialogDescription>{description}</DialogDescription>
        </DialogHeader>
        {children}
      </DialogContent>
    </Dialog>
  );
}
export function Field({
  label,
  children,
}: {
  label: string;
  children: ReactNode;
}) {
  return (
    <label className="grid gap-2 text-xs font-medium">
      {label}
      {children}
    </label>
  );
}
export function Selection({
  label,
  value,
  onChange,
  options,
  disabled,
}: {
  label: string;
  value: string;
  onChange: (value: string) => void;
  options: { value: string; label: string }[];
  disabled?: boolean;
}) {
  const id = useId();
  return (
    <div className="grid gap-2 text-xs font-medium">
      <label htmlFor={id}>{label}</label>
      <select
        id={id}
        className="workspace-select"
        disabled={disabled}
        value={value}
        onChange={(e) => onChange(e.target.value)}
      >
        {options.map((o) => (
          <option value={o.value} key={o.value}>
            {o.label}
          </option>
        ))}
      </select>
    </div>
  );
}
export function Checks({
  label,
  values,
  options,
  onChange,
}: {
  label: string;
  values: string[];
  options: { id: string; name: string }[];
  onChange: (values: string[]) => void;
}) {
  return (
    <fieldset className="min-w-0 rounded-lg border p-3">
      <legend className="px-1 text-xs font-medium">{label}</legend>
      <div className="max-h-40 space-y-2 overflow-auto">
        {options.map((o) => (
          <label
            key={o.id}
            className="flex items-start gap-2 text-xs leading-5"
          >
            <input
              type="checkbox"
              checked={values.includes(o.id)}
              onChange={(e) =>
                onChange(
                  e.target.checked
                    ? [...values, o.id]
                    : values.filter((id) => id !== o.id),
                )
              }
              className="mt-1 shrink-0"
            />
            <span className="min-w-0 break-words">{o.name}</span>
          </label>
        ))}
        {!options.length && (
          <p className="text-xs text-muted-foreground">没有可选内容</p>
        )}
      </div>
    </fieldset>
  );
}
export function Avatar({ member }: { member?: Member }) {
  return (
    <span
      className={`flex size-9 shrink-0 items-center justify-center rounded-xl ${member?.kind === "agent" ? "bg-accent text-accent-foreground" : "bg-secondary text-secondary-foreground"}`}
    >
      {member?.kind === "agent" ? (
        <Bot className="size-4" />
      ) : (
        <UserRound className="size-4" />
      )}
    </span>
  );
}
export const roleNames = { owner: "所有者", admin: "管理员", member: "成员" };
export const memberStates = {
  active: "正常",
  suspended: "已停用",
  removed: "已移除",
};
export function Panel({
  title,
  onClose,
  children,
}: {
  title: string;
  onClose?: () => void;
  children: ReactNode;
}) {
  return (
    <section className="min-w-0 rounded-xl border bg-card p-5">
      <div className="mb-5 flex items-center justify-between gap-2">
        <h2 className="text-sm font-semibold">{title}</h2>
        {onClose && (
          <Button
            size="icon-sm"
            variant="ghost"
            aria-label="关闭详情"
            onClick={onClose}
          >
            <X className="size-4" />
          </Button>
        )}
      </div>
      {children}
    </section>
  );
}
export function ModuleEmpty({ title = "这里还没有内容" }: { title?: string }) {
  return (
    <EmptyState
      title={title}
      description="使用页面上的创建入口开始，或切换回正常演示场景。"
    />
  );
}
export function ListPager({
  total,
  page,
  onChange,
}: {
  total: number;
  page: number;
  onChange: (value: number) => void;
}) {
  return (
    <nav
      aria-label="列表分页"
      className="flex items-center justify-between gap-2 text-xs text-muted-foreground"
    >
      <span>
        共 {total} 项 · 第 {page} / {Math.max(1, Math.ceil(total / 8))} 页
      </span>
      <div className="flex gap-2">
        <Button
          size="sm"
          variant="outline"
          disabled={page <= 1}
          onClick={() => onChange(page - 1)}
        >
          上一页
        </Button>
        <Button
          size="sm"
          variant="outline"
          disabled={page * 8 >= total}
          onClick={() => onChange(page + 1)}
        >
          下一页
        </Button>
      </div>
    </nav>
  );
}
