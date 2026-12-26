"use client";
import { useSelectedLayoutSegment } from "next/navigation";
export function SidebarScope({
  exclude,
  children,
}: {
  exclude: string[];
  children: React.ReactNode;
}) {
  const page = useSelectedLayoutSegment() ?? "home";
  return exclude.includes(page) ? null : children;
}
