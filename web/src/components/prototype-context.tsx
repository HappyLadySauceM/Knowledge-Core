"use client";

import { createContext, useContext, useSyncExternalStore } from "react";
import type { DemoStore } from "@/lib/demo/store";

// Archived prototype consumers remain outside the production provider graph.
// 归档原型消费者与生产 Provider 图隔离，不提供合成身份或状态。
const DemoContext = createContext<DemoStore | null>(null);

export function useDemo() {
  const store = useContext(DemoContext);
  if (!store)
    throw new Error(
      "Demo-only component is not available in the production workspace",
    );
  const state = useSyncExternalStore(
    store.subscribe,
    store.getSnapshot,
    store.getSnapshot,
  );
  return { store, state };
}
