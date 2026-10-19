import type { Metadata } from "next";
import { AcceptInvitation } from "@/components/real/auth";
export const metadata: Metadata = {
  title: "接受邀请",
  robots: { index: false, follow: false },
  referrer: "no-referrer",
};
export default async function Page({
  searchParams,
}: {
  searchParams: Promise<{ token?: string }>;
}) {
  const params = await searchParams;
  return <AcceptInvitation initialToken={params.token || ""} />;
}
