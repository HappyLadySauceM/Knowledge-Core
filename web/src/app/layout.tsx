import type { Metadata } from "next";
import { Providers } from "@/components/providers";
import "./globals.css";
import "./journal.css";
import "./desk.css";
import "./notebook.css";

export const metadata: Metadata = {
  title: {
    default: "Knowledge Core",
    template: "%s · Knowledge Core",
  },
  description: "个人博客。",
  robots: { index: false, follow: false },
};
export default function RootLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  return (
    <html lang="zh-CN" suppressHydrationWarning>
      <body className="min-h-screen antialiased">
        <Providers>{children}</Providers>
      </body>
    </html>
  );
}
