import { afterEach, expect, it, vi } from "vitest";
import { api, APIError, clearCredentials, message } from "./client";
const response = (data: unknown, status = 200) =>
  new Response(
    JSON.stringify({
      code: status,
      data,
      message: "denied",
      request_id: "request-1",
    }),
    { status },
  );
afterEach(() => {
  clearCredentials();
  vi.unstubAllGlobals();
});
it("distinguishes an origin mismatch from missing account permissions", () => {
  expect(
    message(new APIError(403, "request origin is not allowed", "")),
  ).toContain("访问地址");
  expect(message(new APIError(403, "denied", ""))).toContain("权限");
});
it("preserves cancellation while reading a response body and still reports malformed JSON", async () => {
  const aborted = new DOMException("Read aborted", "AbortError");
  const interrupted = new Response();
  vi.spyOn(interrupted, "json").mockRejectedValueOnce(aborted);
  vi.stubGlobal(
    "fetch",
    vi
      .fn()
      .mockResolvedValueOnce(interrupted)
      .mockResolvedValueOnce(new Response("invalid JSON")),
  );
  await expect(api("/users/me")).rejects.toBe(aborted);
  await expect(api("/users/me")).rejects.toMatchObject({
    status: 200,
    message: "服务器未返回可识别的响应",
  });
});
it("shares CSRF bootstrap, rotates after login and never replays a failed mutation", async () => {
  const fetcher = vi
    .fn()
    .mockResolvedValueOnce(response({ token: "before-login" }))
    .mockResolvedValueOnce(response({ csrf_token: "session-token" }))
    .mockResolvedValueOnce(response(null, 409));
  vi.stubGlobal("fetch", fetcher);
  await api("/auth/login", {
    method: "POST",
    body: { email: "actor@example.com", password: "secret" },
  });
  await expect(
    api("/admin/articles", {
      method: "POST",
      body: { title: "draft" },
    }),
  ).rejects.toBeInstanceOf(APIError);
  expect(fetcher).toHaveBeenCalledTimes(3);
  expect(fetcher.mock.calls[1][1].headers.get("X-CSRF-Token")).toBe(
    "before-login",
  );
  expect(fetcher.mock.calls[2][1].headers.get("X-CSRF-Token")).toBe(
    "session-token",
  );
});
it("private reads are uncached and abortable, logout clears the old credential", async () => {
  const fetcher = vi
    .fn()
    .mockResolvedValueOnce(response({ id: "actor" }))
    .mockResolvedValueOnce(response({ token: "new-token" }))
    .mockResolvedValueOnce(response(null));
  vi.stubGlobal("fetch", fetcher);
  const controller = new AbortController();
  await api("/users/me", { signal: controller.signal });
  expect(fetcher.mock.calls[0][1]).toMatchObject({
    credentials: "same-origin",
    cache: "no-store",
    signal: controller.signal,
  });
  clearCredentials();
  await api("/auth/logout", { method: "POST" });
  expect(fetcher.mock.calls[1][0]).toBe("/api/v1/auth/csrf");
  expect(fetcher.mock.calls[2][1].headers.get("X-CSRF-Token")).toBe(
    "new-token",
  );
});
