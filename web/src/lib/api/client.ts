"use client";

type Envelope<T> = {
  code: number;
  message: string;
  data: T;
  request_id?: string;
};
export class APIError extends Error {
  constructor(
    public status: number,
    message: string,
    public requestID?: string,
  ) {
    super(message);
  }
}
let csrf: string | undefined;
let bootstrap: Promise<string> | undefined;
export function clearCredentials() {
  csrf = undefined;
  bootstrap = undefined;
}

async function decode<T>(response: Response): Promise<T> {
  let result: Envelope<T>;
  try {
    result = await response.json();
  } catch {
    throw new APIError(response.status, "服务器未返回可识别的响应");
  }
  if (!response.ok)
    throw new APIError(
      response.status,
      result.message || "请求失败",
      result.request_id,
    );
  return result.data;
}
async function token(): Promise<string> {
  if (csrf) return csrf;
  bootstrap ??= fetch("/api/v1/auth/csrf", {
    credentials: "same-origin",
    cache: "no-store",
  })
    .then(decode<{ token: string }>)
    .then((value) => {
      csrf = value.token;
      return value.token;
    })
    .finally(() => {
      bootstrap = undefined;
    });
  return bootstrap;
}
// Only reads may be repeated by callers. Never replay a business mutation on CSRF, network or revision failure.
// 只有读取可由调用者重新请求；CSRF、网络或版本失败均不自动重放业务写入。
export async function api<T>(
  path: string,
  options: { method?: string; body?: unknown; signal?: AbortSignal } = {},
): Promise<T> {
  if (!path.startsWith("/") || path.startsWith("//"))
    throw new Error("Invalid API path");
  const method = options.method ?? "GET";
  const headers = new Headers({ Accept: "application/json" });
  if (method !== "GET" && method !== "HEAD")
    headers.set("X-CSRF-Token", await token());
  if (options.body !== undefined)
    headers.set("Content-Type", "application/json");
  const result = await decode<T>(
    await fetch("/api/v1" + path, {
      method,
      headers,
      credentials: "same-origin",
      cache: "no-store",
      signal: options.signal,
      body:
        options.body === undefined ? undefined : JSON.stringify(options.body),
    }),
  );
  if (
    result &&
    typeof result === "object" &&
    "csrf_token" in result &&
    typeof result.csrf_token === "string"
  )
    csrf = result.csrf_token;
  return result;
}
export function message(error: unknown): string {
  if (error instanceof APIError)
    return `${error.status === 409 ? `版本冲突：${error.message}。请核对版本、引用及可用额度。` : error.message}${error.requestID ? `（请求 ${error.requestID}）` : ""}`;
  return error instanceof Error ? error.message : "请求失败，请检查网络后重试";
}
// Transfer raw bytes once, with observable progress and no replay after an ambiguous failure.
// 原始字节仅传输一次，提供进度，不在结果不明的失败后重放。
export async function uploadBytes<T>(
  path: string,
  body: Blob,
  signal: AbortSignal,
  progress: (percent: number) => void,
): Promise<T> {
  if (!path.startsWith("/") || path.startsWith("//"))
    throw new Error("Invalid API path");
  const csrfToken = await token();
  signal.throwIfAborted();
  return new Promise<T>((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    const abort = () => xhr.abort();
    const cleanup = () => signal.removeEventListener("abort", abort);
    xhr.open("PUT", "/api/v1" + path);
    xhr.withCredentials = true;
    xhr.setRequestHeader("X-CSRF-Token", csrfToken);
    xhr.setRequestHeader("Content-Type", "application/octet-stream");
    xhr.upload.onprogress = (e) => {
      if (e.lengthComputable) progress(Math.round((e.loaded / e.total) * 100));
    };
    xhr.onload = () => {
      cleanup();
      void decode<T>(
        new Response(xhr.responseText, { status: xhr.status }),
      ).then(resolve, reject);
    };
    xhr.onerror = () => {
      cleanup();
      reject(new Error("传输失败；请读取服务器状态后决定是否重新上传。"));
    };
    xhr.onabort = () => {
      cleanup();
      reject(new DOMException("已取消传输", "AbortError"));
    };
    signal.addEventListener("abort", abort, { once: true });
    xhr.send(body);
  });
}
// Bound reads before constructing a Blob; advertised lengths are not trusted.
// 构建 Blob 前限制读取字节数，不信任声明的长度。
export async function assetBytes(
  url: string,
  maximum: number,
  signal: AbortSignal,
): Promise<Blob> {
  const response = await fetch(url, {
    credentials: "same-origin",
    cache: "no-store",
    signal,
  });
  if (!response.ok) {
    await decode<never>(response);
    throw new Error("文件不可访问");
  }
  if (!response.body) throw new Error("文件响应缺少正文");
  const reader = response.body.getReader(),
    parts: Uint8Array<ArrayBuffer>[] = [];
  let size = 0;
  try {
    for (;;) {
      const value = await reader.read();
      if (value.done) break;
      size += value.value.byteLength;
      if (size > maximum) throw new Error("文件超过读取限额，请下载查看。");
      parts.push(new Uint8Array(value.value));
    }
  } finally {
    await reader.cancel();
    reader.releaseLock();
  }
  return new Blob(parts, {
    type: response.headers.get("content-type") ?? "application/octet-stream",
  });
}
export const organizationPath = (id: string) =>
  `/organizations/${encodeURIComponent(id)}`;
