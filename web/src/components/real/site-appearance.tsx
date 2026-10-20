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
    if (query.data?.brand_color) {
      document.documentElement.style.setProperty(
        "--primary",
        query.data.brand_color,
      );
      document.documentElement.style.setProperty(
        "--primary-foreground",
        brandForeground(query.data.brand_color),
      );
    }
    if (query.data?.theme && query.data.theme !== "system")
      setTheme(query.data.theme);
  }, [query.data?.brand_color, query.data?.theme, setTheme]);
  return null;
}
