"use client";
import dynamic from "next/dynamic";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { useSession } from "@/lib/api/queries";
import { authPath } from "@/lib/auth-navigation";
import { usePublicProfile } from "./profile-hover";
import { Avatar } from "./profile-card";
import { Button } from "./ui/button";

const AccountDrawer = dynamic(
  () => import("./reader").then((m) => m.AccountDrawer),
  {
    loading: () => <span className="size-9" />,
  },
);

export function ReaderMenu({ signedIn }: { signedIn: boolean }) {
  const { data: user, isPending, isFetched } = useSession(signedIn);
  const pathname = usePathname();
  const profile = usePublicProfile(signedIn ? user?.username : undefined).data;
  if (signedIn && isPending && !isFetched) return <span className="size-9" />;
  if (!signedIn || !user)
    return (
      <Button variant="ghost" size="sm" asChild>
        <Link
          prefetch={false}
          href={authPath("/login", pathname)}
          onClick={(e) => {
            if (!e.ctrlKey && !e.metaKey && !e.shiftKey) {
              e.preventDefault();
              window.location.assign(
                authPath(
                  "/login",
                  location.pathname + location.search + location.hash,
                ),
              );
            }
          }}
        >
          登录
        </Link>
      </Button>
    );
  return (
    <AccountDrawer showAdmin={user.is_owner}>
      <Button
        className="account-portrait"
        variant="ghost"
        size="icon"
        aria-label={"个人中心 · " + user.display_name}
      >
        <Avatar src={profile?.avatar} name={user.display_name} size={32} />
      </Button>
    </AccountDrawer>
  );
}
