export const workspaceHome = "/admin";

export function destination(value: unknown) {
  if (
    typeof value !== "string" ||
    !value.startsWith("/") ||
    value.startsWith("//") ||
    value.includes("\\") ||
    Array.from(value).some((c) => c.charCodeAt(0) < 32)
  )
    return workspaceHome;
  const url = new URL(value, "https://localhost");
  if (!url.pathname.startsWith("/admin/") && url.pathname !== "/admin")
    return workspaceHome;
  url.searchParams.delete("_rsc");
  return url.pathname + url.search + url.hash;
}

export function authPath(
  page: "/login" | "/force-password-change",
  target: string,
) {
  const next = destination(target);
  return next === workspaceHome
    ? page
    : page + "?next=" + encodeURIComponent(next);
}
