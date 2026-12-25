import { backendOrigin } from "@/lib/api/upstream";

export const runtime = "nodejs";
const hopHeaders = [
  "connection",
  "keep-alive",
  "proxy-authenticate",
  "proxy-authorization",
  "te",
  "trailer",
  "transfer-encoding",
  "upgrade",
];

async function proxy(
  request: Request,
  context: { params: Promise<{ path: string[] }> },
): Promise<Response> {
  const { path } = await context.params;
  if (
    path.some(
      (segment) =>
        !segment ||
        /[\\/]/.test(segment) ||
        Array.from(segment).some((character) => character.charCodeAt(0) < 32) ||
        segment === "." ||
        segment === "..",
    )
  )
    return new Response("Invalid API path", {
      status: 400,
      headers: { "Cache-Control": "private, no-store" },
    });
  const target = new URL(
    "/api/v1/" + path.map(encodeURIComponent).join("/"),
    backendOrigin(),
  );
  target.search = new URL(request.url).search;
  const headers = new Headers(request.headers);
  for (const name of [
    ...hopHeaders,
    "forwarded",
    "x-forwarded-for",
    "x-real-ip",
    "x-forwarded-host",
    "x-forwarded-proto",
    "accept-encoding",
  ])
    headers.delete(name);
  headers.set("accept-encoding", "identity");
  // Preserve the browser's Host and Origin for Go's exact same-origin CSRF comparison; never rewrite cookies.
  // 保持浏览器 Host/Origin 供 Go 严格同源 CSRF 检查；不改写安全 Cookie。
  const init: RequestInit & { duplex?: "half" } = {
    method: request.method,
    headers,
    redirect: "manual",
    cache: "no-store",
    signal: request.signal,
  };
  if (request.method !== "GET" && request.method !== "HEAD") {
    init.body = request.body;
    init.duplex = "half";
  }
  try {
    const upstream = await fetch(target, init);
    const outgoing = new Headers(upstream.headers);
    for (const name of [
      ...hopHeaders,
      "set-cookie",
      "content-encoding",
      "content-length",
    ])
      outgoing.delete(name);
    for (const cookie of upstream.headers.getSetCookie())
      outgoing.append("set-cookie", cookie);
    const imageVariant =
      path.length === 4 &&
      path[0] === "admin" &&
      path[1] === "files" &&
      path[3] === "bytes" &&
      target.searchParams.has("thumb");
    const cacheableFile =
      (request.method === "GET" || request.method === "HEAD") &&
      (imageVariant ||
        (path.length === 3 && path[0] === "files" && path[2] === "bytes")) &&
      (upstream.status === 200 || upstream.status === 304);
    if (!cacheableFile || !outgoing.has("Cache-Control"))
      outgoing.set("Cache-Control", "private, no-store");
    const body = upstream.body;
    return new Response(body, {
      status: upstream.status,
      headers: outgoing,
    });
  } catch {
    return Response.json(
      { code: 503, message: "后端暂时不可用", data: null },
      { status: 503, headers: { "Cache-Control": "no-store" } },
    );
  }
}
export {
  proxy as GET,
  proxy as POST,
  proxy as PUT,
  proxy as PATCH,
  proxy as DELETE,
  proxy as HEAD,
  proxy as OPTIONS,
};
