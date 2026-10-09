import type { Metadata } from "next";
import { Providers } from "@/components/providers";
import "./globals.css";

export const metadata: Metadata = {
  title: {
    default: "Knowledge Lab · 设计预览",
    template: "%s · Knowledge Lab",
  },
  description: "Knowledge-Core 知识库与协作工作台的可交互设计预览。",
  robots: { index: false, follow: false },
};
export default function RootLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  return (
    <html lang="zh-CN" suppressHydrationWarning>
      <body className="min-h-screen pb-11 antialiased">
        <Providers>{children}</Providers>
      </body>
    </html>
  );
}
