"use client";
import {
  createContext,
  useContext,
  useEffect,
  useRef,
  useState,
  type ReactNode,
} from "react";
import { ThemeProvider } from "next-themes";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import Link from "next/link";
import { SiteAppearance } from "./real/site-appearance";
const GuardContext = createContext<{
  setDirty: (dirty: boolean, source?: string) => void;
  canLeave: () => boolean;
} | null>(null);
export function Providers({ children }: { children: ReactNode }) {
  const [client] = useState(
    () =>
      new QueryClient({
        defaultOptions: {
          queries: { retry: false, staleTime: 0 },
          mutations: { retry: false },
        },
      }),
  );
  const dirty = useRef(false);
  const dirtySources = useRef(new Set<string>());
  useEffect(() => {
    const unload = (event: BeforeUnloadEvent) => {
      if (dirty.current) {
        event.preventDefault();
        event.returnValue = "";
      }
    };
    const traverse = (event: Event) => {
      if (
        (event as Event & { navigationType: string }).navigationType ===
          "traverse" &&
        event.cancelable &&
        dirty.current &&
        !window.confirm("有未保存的修改，确定离开并放弃这些修改吗？")
      )
        event.preventDefault();
    };
    const navigation = (window as Window & { navigation?: EventTarget })
      .navigation;
    window.addEventListener("beforeunload", unload);
    navigation?.addEventListener("navigate", traverse);
    return () => {
      window.removeEventListener("beforeunload", unload);
      navigation?.removeEventListener("navigate", traverse);
      client.clear();
    };
  }, [client]);
  return (
    <ThemeProvider
      attribute="class"
      defaultTheme="system"
      enableSystem
      disableTransitionOnChange
    >
      <QueryClientProvider client={client}>
        <SiteAppearance />
        <GuardContext.Provider
          value={{
            setDirty: (value, source = "page") => {
              if (value) dirtySources.current.add(source);
              else dirtySources.current.delete(source);
              dirty.current = dirtySources.current.size > 0;
            },
            canLeave: () =>
              !dirty.current ||
              window.confirm("有未保存的修改，确定离开并放弃这些修改吗？"),
          }}
        >
          {children}
        </GuardContext.Provider>
      </QueryClientProvider>
    </ThemeProvider>
  );
}
export function useGuard() {
  const guard = useContext(GuardContext);
  if (!guard) throw new Error("Navigation guard is required");
  return guard;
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
