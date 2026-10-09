import { DirectoryBrowser } from "@/components/workspace/directory-browser";
import { Suspense } from "react";
export default function Page() {
  return (
    <Suspense fallback={<p role="status">正在加载文件目录…</p>}>
      <DirectoryBrowser />
    </Suspense>
  );
}
