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
import { ThemeProvider, useTheme } from "next-themes";
import { usePathname } from "next/navigation";
import Link from "next/link";
import { DemoStore } from "@/lib/demo/store";
import type { Scenario } from "@/lib/demo/types";
import { ADMIN_ID, MEMBER_ID } from "@/lib/demo/workspace-fixtures";
import { OWNER_ID } from "@/lib/demo/fixtures";
import { primaryForeground, readableBrand } from "@/lib/demo/workspace-store";

const DemoContext = createContext<DemoStore | null>(null);
const GuardContext = createContext<{
  setDirty: (dirty: boolean) => void;
  canLeave: () => boolean;
} | null>(null);

export function Providers({ children }: { children: ReactNode }) {
  const [store] = useState(() => new DemoStore());
  const dirty = useRef(false);
  useEffect(() => {
    const dispose = (event: PageTransitionEvent) => {
      if (!event.persisted) store.dispose();
    };
    window.addEventListener("pagehide", dispose);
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
      window.removeEventListener("pagehide", dispose);
      store.dispose();
    };
  }, [store]);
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
          <SiteAppearance />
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
  const { state, store } = useDemo(),
    guard = useGuard();
  return (
    <div className="fixed inset-x-0 bottom-0 z-40 flex h-11 items-center justify-between gap-2 border-t bg-card/95 px-4 text-xs backdrop-blur-sm sm:px-6">
      <div className="flex items-center gap-2">
        <span className="h-1.5 w-1.5 rounded-full bg-primary" />
        <strong>设计预览</strong>
        <span className="hidden text-muted-foreground sm:inline">
          合成数据 · 刷新重置 · 未接入业务 API
        </span>
      </div>
      <div className="flex items-center gap-2">
        <label className="flex items-center gap-1 text-muted-foreground">
          <span className="hidden lg:inline">演示身份</span>
          <select
            aria-label="演示身份"
            className="h-7 max-w-24 rounded border bg-card px-1 text-foreground"
            value={state.actorId}
            onChange={(e) => {
              if (guard.canLeave()) store.setActor(e.target.value);
            }}
          >
            {[
              [OWNER_ID, "所有者"],
              [ADMIN_ID, "管理员"],
              [MEMBER_ID, "成员"],
            ]
              .filter(([id]) =>
                state.members.some((m) => m.id === id && m.status === "active"),
              )
              .map(([id, name]) => (
                <option key={id} value={id}>
                  {name}
                </option>
              ))}
          </select>
        </label>
        <label className="flex items-center gap-2 text-muted-foreground">
          <span className="hidden sm:inline">演示场景</span>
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
    </div>
  );
}

function SiteAppearance() {
  const { state } = useDemo();
  const { theme, setTheme } = useTheme();
  const path = usePathname();
  useEffect(() => {
    if (path !== "/" && !path.startsWith("/posts/")) return;
    // Apply the organization's default only when there is no saved visitor choice; keep defaults out of preference storage.
    // 没有已保存的访客选择时才应用组织默认值；默认值不写入偏好存储。
    try {
      if (!localStorage.getItem("theme") && theme !== state.site.theme) {
        setTheme(state.site.theme);
        localStorage.removeItem("theme");
      }
    } catch {
      /* In-memory rendering remains usable when preference storage is unavailable. */
      /* 偏好存储不可用时仍可使用内存中的主题渲染。 */
    }
  }, [path, setTheme, state.site.theme, theme]);
  useEffect(() => {
    const root = document.documentElement;
    root.style.setProperty("--site-brand", state.site.color);
    root.style.setProperty(
      "--site-brand-foreground",
      primaryForeground(state.site.color),
    );
    root.style.setProperty(
      "--site-text-light",
      readableBrand(state.site.color, false),
    );
    root.style.setProperty(
      "--site-text-dark",
      readableBrand(state.site.color, true),
    );
  }, [state.site.color]);
  return null;
}
