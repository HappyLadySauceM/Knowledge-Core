"use client";

import {
  createContext,
  useContext,
  useEffect,
  useRef,
  useState,
  useSyncExternalStore,
  type ReactNode,
} from "react";
import { ThemeProvider } from "next-themes";
import Link from "next/link";
import { DemoStore } from "@/lib/demo/store";
import type { Scenario } from "@/lib/demo/types";

const DemoContext = createContext<DemoStore | null>(null);
const GuardContext = createContext<{
  setDirty: (dirty: boolean) => void;
  canLeave: () => boolean;
} | null>(null);

export function Providers({ children }: { children: ReactNode }) {
  const [store] = useState(() => new DemoStore());
  const dirty = useRef(false);
  useEffect(() => {
    const unload = (event: BeforeUnloadEvent) => {
      if (dirty.current) {
        event.preventDefault();
        event.returnValue = "";
      }
    };
    window.addEventListener("beforeunload", unload);
    // Browser back/forward bypass Next Link's onNavigate; cancel same-document traversals before the editor unmounts.
    // 浏览器前进后退绕过 Next Link 的 onNavigate；在编辑器卸载前取消同文档历史切换。
    const navigation = (window as Window & { navigation?: EventTarget })
      .navigation;
    const traverse = (event: Event) => {
      const type = (event as Event & { navigationType: string }).navigationType;
      if (
        type === "traverse" &&
        event.cancelable &&
        dirty.current &&
        !window.confirm("有未保存的修改，确定离开并放弃这些修改吗？")
      )
        event.preventDefault();
    };
    navigation?.addEventListener("navigate", traverse);
    return () => {
      window.removeEventListener("beforeunload", unload);
      navigation?.removeEventListener("navigate", traverse);
    };
  }, []);
  return (
    <ThemeProvider
      attribute="class"
      defaultTheme="system"
      enableSystem
      disableTransitionOnChange
    >
      <DemoContext.Provider value={store}>
        <GuardContext.Provider
          value={{
            setDirty: (value) => {
              dirty.current = value;
            },
            canLeave: () =>
              !dirty.current ||
              window.confirm("有未保存的修改，确定离开并放弃这些修改吗？"),
          }}
        >
          {children}
          <PreviewControls />
        </GuardContext.Provider>
      </DemoContext.Provider>
    </ThemeProvider>
  );
}
export function useDemo() {
  const store = useContext(DemoContext);
  if (!store) throw new Error("Demo provider is required");
  const state = useSyncExternalStore(
    store.subscribe,
    store.getSnapshot,
    store.getSnapshot,
  );
  return { store, state };
}
export function useGuard() {
  const value = useContext(GuardContext);
  if (!value) throw new Error("Navigation guard is required");
  return value;
}
export function SafeLink(props: React.ComponentProps<typeof Link>) {
  const guard = useGuard();
  return (
    <Link
      {...props}
      onNavigate={(event) => {
        if (!guard.canLeave()) event.preventDefault();
        else props.onNavigate?.(event);
      }}
    />
  );
}
export const scenarioNames: Record<Scenario, string> = {
  normal: "正常",
  empty: "空列表",
  loading: "加载中",
  forbidden: "无权限",
  conflict: "版本冲突",
  failure: "请求失败",
};
function PreviewControls() {
  const { state, store } = useDemo();
  return (
    <div className="fixed inset-x-0 bottom-0 z-40 flex h-11 items-center justify-between gap-2 border-t bg-card/95 px-4 text-xs backdrop-blur-sm sm:px-6">
      <div className="flex items-center gap-2">
        <span className="h-1.5 w-1.5 rounded-full bg-primary" />
        <strong>设计预览</strong>
        <span className="hidden text-muted-foreground sm:inline">
          合成数据 · 刷新重置 · 未接入业务 API
        </span>
      </div>
      <label className="flex items-center gap-2 text-muted-foreground">
        演示场景
        <select
          aria-label="演示场景"
          value={state.scenario}
          onChange={(event) =>
            store.setScenario(event.target.value as Scenario)
          }
          className="h-7 rounded border bg-card px-2 text-foreground"
        >
          {Object.entries(scenarioNames).map(([value, label]) => (
            <option value={value} key={value}>
              {label}
            </option>
          ))}
        </select>
      </label>
    </div>
  );
}
