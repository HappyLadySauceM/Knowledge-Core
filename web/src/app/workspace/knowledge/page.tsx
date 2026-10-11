import { Suspense } from "react";
import { KnowledgePage } from "@/components/workspace/knowledge";
export default function Page() {
  return (
    <Suspense fallback={<p role="status">正在加载知识记忆…</p>}>
      <KnowledgePage />
    </Suspense>
  );
}
