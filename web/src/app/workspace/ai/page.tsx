import { Suspense } from "react";
import { AIPage } from "@/components/workspace/ai";
export default function Page() {
  return (
    <Suspense fallback={<p role="status">正在加载组织群聊…</p>}>
      <AIPage />
    </Suspense>
  );
}
