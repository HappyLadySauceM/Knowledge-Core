import type { Metadata } from "next";
import { Login } from "@/components/real/auth";
export const metadata: Metadata = {
  title: "登录",
  robots: { index: false, follow: false },
};
export default async function Page({
  searchParams,
}: {
  searchParams: Promise<{ next?: string }>;
}) {
  const params = await searchParams;
  return <Login destination={params.next} />;
}
