import type { Metadata } from "next";
import { Login } from "@/components/real/auth";
export const metadata: Metadata = {
  title: "注册",
  robots: { index: false, follow: false },
};
export default async function Page({
  searchParams,
}: {
  searchParams: Promise<{ next?: string }>;
}) {
  const params = await searchParams;
  return <Login register destination={params.next} />;
}
