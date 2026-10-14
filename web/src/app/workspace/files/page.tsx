import { FilesPage } from "@/components/workspace/files";
import { Suspense } from "react";
export default function Page() {
  return (
    <Suspense fallback={<p role="status">正在加载附件库…</p>}>
      <FilesPage />
    </Suspense>
  );
}
