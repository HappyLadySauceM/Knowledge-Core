"use client";

import { useEffect, useState } from "react";
import { assetBytes, message } from "@/lib/api/client";
import { projectFiles, projectLimit } from "@/lib/notebook";

const boot = `<!doctype html><meta charset="utf-8"><meta name="referrer" content="no-referrer">
<script src="/project-runtime.js"></script>
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; base-uri 'none'; form-action 'none'; script-src 'unsafe-inline' 'wasm-unsafe-eval' blob:; style-src 'unsafe-inline' blob:; img-src data: blob:; media-src data: blob:; font-src data: blob:; connect-src blob: data:; worker-src blob:">`;

export function ProjectFrame({
  source,
  title,
  height,
  heroInput,
  preview,
}: {
  source: string;
  title: string;
  height: string;
  heroInput: string;
  preview: boolean;
}) {
  const [result, setResult] = useState<Map<string, Uint8Array> | string>();
  useEffect(() => {
    if (!source) return;
    const controller = new AbortController();
    const url =
      "/api/v1/" +
      (preview ? "admin/" : "") +
      "files/" +
      source.slice(6) +
      "/bytes";
    assetBytes(url, projectLimit, controller.signal)
      .then(projectFiles)
      .then((files) => {
        if (!controller.signal.aborted) setResult(files);
      })
      .catch((error) => {
        if (!controller.signal.aborted) setResult(message(error));
      });
    return () => controller.abort();
  }, [source, preview]);
  if (!(result instanceof Map))
    return (
      <div role="status" className="grid place-items-center" style={{ height }}>
        {result || (source ? "正在加载项目…" : "请上传项目 ZIP")}
      </div>
    );
  return (
    <iframe
      sandbox="allow-scripts"
      title={title || "项目预览"}
      referrerPolicy="no-referrer"
      style={{ height }}
      className="block w-full border-0 bg-white"
      srcDoc={
        heroInput
          ? boot +
            `<script type="text/plain" id="hero-input">${heroInput}</script>`
          : boot
      }
      onLoad={(event) => {
        const frame = event.currentTarget;
        if (frame.dataset.started) return;
        frame.dataset.started = "true";
        frame.contentWindow?.postMessage(
          result,
          "*",
          Array.from(result.values(), (file) => file.buffer),
        );
      }}
    />
  );
}
