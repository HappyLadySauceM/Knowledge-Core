import "server-only";

// A deployment-owned origin, never a user-supplied URL; paths are appended separately.
// 仅使用部署配置的源地址，不接受用户 URL；路径单独追加。
export function backendOrigin(): string {
  const url = new URL(
    process.env.KNOWLEDGE_CORE_API_ORIGIN || "http://127.0.0.1:8081",
  );
  if (
    !["http:", "https:"].includes(url.protocol) ||
    url.username ||
    url.password ||
    url.search ||
    url.hash ||
    url.pathname !== "/"
  )
    throw new Error("KNOWLEDGE_CORE_API_ORIGIN must be an HTTP(S) origin");
  return url.origin;
}
