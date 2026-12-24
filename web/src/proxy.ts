import { NextRequest, NextResponse } from "next/server";
import { backendOrigin } from "@/lib/api/upstream";
import { afterLogin, authPath, destination } from "@/lib/auth-navigation";
import { claudeCrawlers } from "@/lib/discovery";

export const config = {
  matcher: [
    "/register",
    "/account",
    "/admin/:path*",
    "/login",
    "/force-password-change",
    // Keep ordinary uploads out of the proxy's request body buffer.
    // 普通上传不经过代理层的请求体缓冲。
    {
      source: "/:path*",
      has: [
        {
          type: "header",
          key: "user-agent",
          value: ".*[Cc][Ll][Aa][Uu][Dd][Ee].*",
        },
      ],
    },
  ],
};

const claudeAgent = new RegExp(
  `(?:^|[^\\w-])(?:${claudeCrawlers.join("|")})(?![\\w-])`,
  "i",
);

const headers = {
  "Cache-Control": "private, no-store",
  "Referrer-Policy": "no-referrer",
};

export async function proxy(request: NextRequest) {
  const { pathname, search, searchParams } = request.nextUrl;
  if (pathname === "/robots.txt") return NextResponse.next();
  if (claudeAgent.test(request.headers.get("user-agent") ?? ""))
    return new NextResponse("Forbidden", { status: 403, headers });
  const login = pathname === "/login" || pathname === "/register";
  const change = pathname === "/force-password-change";
  if (
    !login &&
    !change &&
    pathname !== "/account" &&
    pathname !== "/admin" &&
    !pathname.startsWith("/admin/")
  )
    return NextResponse.next();

  const redirect = (location: string) =>
    NextResponse.redirect(new URL(location, request.url), { headers });
  const target = destination(
    login || change ? searchParams.get("next") : pathname + search,
  );
  const anonymous = () =>
    login ? NextResponse.next() : redirect(authPath("/login", target));
  const session = request.cookies.get("__Host-kc_session");
  if (!session?.value) return anonymous();
  try {
    const response = await fetch(backendOrigin() + "/api/v1/users/me", {
      headers: {
        Cookie: session.name + "=" + encodeURIComponent(session.value),
      },
      cache: "no-store",
      redirect: "manual",
      signal: AbortSignal.timeout(5000),
    });
    if (response.status === 401) return anonymous();
    if (response.status === 403)
      return new NextResponse("当前账号无权访问，请联系站主。", {
        status: 403,
        headers,
      });
    if (response.ok) {
      const { data } = await response.json();
      if (data?.id && typeof data.must_change_password === "boolean") {
        if (data.must_change_password)
          return change
            ? NextResponse.next()
            : redirect(authPath("/force-password-change", target));
        if (login || change) return redirect(afterLogin(target, data.is_owner));
        if (pathname.startsWith("/admin") && !data.is_owner)
          return redirect("/account");
        return NextResponse.next();
      }
    }
  } catch {
    // Do not treat an unavailable identity service as an expired session.
    // 身份服务不可用时保留当前会话。
  }
  return new NextResponse("暂时无法验证登录状态，请稍后刷新重试。", {
    status: 503,
    headers,
  });
}
