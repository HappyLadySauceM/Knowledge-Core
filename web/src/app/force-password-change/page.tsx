import type { Metadata } from "next";
import { ForcePasswordChange } from "@/components/real/auth";
export const metadata: Metadata = {
  title: "修改账号密码",
  robots: { index: false, follow: false },
};
export default function Page() {
  return <ForcePasswordChange />;
}
