export type OfficePreview = {
  html?: string;
  sheets?: { name: string; rows: string[][] }[];
};
let active: AbortController | undefined;
// One visible preview owns the parser lease; switching cancels the previous view.
// 一个可见预览拥有解析租约；切换时取消上一视图。
export function previewLease() {
  active?.abort();
  const controller = new AbortController();
  active = controller;
  return controller;
}
export async function parseOffice(
  file: Blob,
  format: "docx" | "xlsx",
  signal: AbortSignal,
): Promise<OfficePreview> {
  const buffer = await file.arrayBuffer();
  if (signal.aborted) throw new Error("预览已取消。");
  return new Promise((resolve, reject) => {
    const worker = new Worker(
      new URL("./document-preview.worker.ts", import.meta.url),
    );
    const timer = setTimeout(
      () => finish(new Error("文档解析超时，请下载后查看。")),
      20000,
    );
    const abort = () => finish(new Error("预览已取消。"));
    function finish(error?: Error, value?: OfficePreview) {
      clearTimeout(timer);
      signal.removeEventListener("abort", abort);
      worker.terminate();
      if (error) reject(error);
      else resolve(value!);
    }
    signal.addEventListener("abort", abort, { once: true });
    worker.onerror = () => finish(new Error("文档无法解析。"));
    worker.onmessage = (event) =>
      event.data.error
        ? finish(new Error(event.data.error))
        : finish(undefined, event.data);
    worker.postMessage({ buffer, format }, [buffer]);
  });
}
