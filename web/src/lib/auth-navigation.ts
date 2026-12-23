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
  if (
    url.pathname.startsWith("//") ||
    /^\/(api|login|register|force-password-change|_next)(\/|$)/i.test(
      url.pathname,
    )
  )
    return workspaceHome;
  url.searchParams.delete("_rsc");
  return url.pathname + url.search + url.hash;
}

export function authPath(
  page: "/register" | "/login" | "/force-password-change",
  target: string,
) {
  const next = destination(target);
  return next === workspaceHome
    ? page
    : page + "?next=" + encodeURIComponent(next);
}

export function afterLogin(value: unknown, owner: boolean) {
  const target = destination(value);
  return !owner && /^\/admin(?:[/?#]|$)/.test(target) ? "/" : target;
}
