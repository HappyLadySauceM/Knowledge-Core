import { ReaderAccount } from "@/components/reader";
export const metadata = {
  title: "个人中心",
  robots: { index: false, follow: false },
};
export default function AccountPage() {
  return <ReaderAccount />;
}
