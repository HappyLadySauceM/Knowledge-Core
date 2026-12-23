import type { Metadata } from "next";
import { ForcePasswordChange } from "@/components/real/auth";
export const metadata: Metadata = {
  title: "修改账号密码",
  robots: { index: false, follow: false },
};
export default async function Page({
  searchParams,
}: {
  searchParams: Promise<{ next?: string }>;
}) {
  return <ForcePasswordChange destination={(await searchParams).next} />;
}
