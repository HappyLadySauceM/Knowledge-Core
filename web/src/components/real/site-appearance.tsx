"use client";
import { useEffect } from "react";
import { useTheme } from "next-themes";
import { useQuery } from "@tanstack/react-query";
import { api } from "@/lib/api/client";
import type { Site } from "@/lib/api/types";
import { brandForeground } from "@/lib/brand";
export function SiteAppearance() {
  const query = useQuery({
      queryKey: ["site"],
      queryFn: ({ signal }) => api<Site>("/blog/site", { signal }),
    }),
    { setTheme } = useTheme();
  useEffect(() => {
    // Only well-formed hex colors reach the CSS variables; malformed values keep the default theme.
    // 只有合法的十六进制颜色进入 CSS 变量；非法值保持默认主题。
    const brandColor = query.data?.brand_color ?? "";
    if (/^#[\da-fA-F]{6}$/.test(brandColor)) {
      document.documentElement.style.setProperty("--primary", brandColor);
      document.documentElement.style.setProperty(
        "--primary-foreground",
        brandForeground(brandColor),
      );
    }
    if (query.data?.theme && query.data.theme !== "system")
      setTheme(query.data.theme);
  }, [query.data?.brand_color, query.data?.theme, setTheme]);
  return null;
}
