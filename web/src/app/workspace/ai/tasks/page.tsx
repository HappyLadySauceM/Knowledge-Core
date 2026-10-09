import { TasksPage } from "@/components/workspace/tasks";
import { Suspense } from "react";
export default function Page() {
  return (
    <Suspense fallback={<p role="status">正在加载任务…</p>}>
      <TasksPage />
    </Suspense>
  );
}
