import { cookies } from "next/headers";
import { notFound } from "next/navigation";
import Link from "next/link";
import { Brand } from "@/components/brand";
import { ThemeToggle } from "@/components/theme-toggle";
import { ProfileCard } from "@/components/profile-card";
import { backendOrigin } from "@/lib/api/upstream";

export const metadata = {
  title: "个人主页",
  robots: { index: false, follow: false },
};
export default async function UserPage({
  params,
}: {
  params: Promise<{ username: string }>;
}) {
  const { username } = await params;
  if (!/^[a-z0-9][a-z0-9._-]{2,63}$/i.test(username)) notFound();
  const cookie = (await cookies()).get("__Host-kc_session");
  const response = await fetch(
    backendOrigin() + "/api/v1/blog/users/" + encodeURIComponent(username),
    {
      cache: "no-store",
      redirect: "error",
      headers: cookie
        ? { cookie: cookie.name + "=" + encodeURIComponent(cookie.value) }
        : {},
    },
  );
  if (response.status === 404) notFound();
  if (!response.ok) throw new Error("个人主页暂时不可用");
  return (
    <main className="mx-auto max-w-xl px-5 py-10">
      <div className="mb-8 flex items-center justify-between">
        <Link href="/">
          <Brand />
        </Link>
        <ThemeToggle />
      </div>
      <ProfileCard profile={(await response.json()).data} />
    </main>
  );
}
