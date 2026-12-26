import type { ComponentProps } from "react";
import { cn } from "@/lib/utils";

// Slot structure adapted from the pinned Shadcn Dashboard Card; see THIRD_PARTY_NOTICES.
// 分槽结构适配固定版本的 Shadcn Dashboard Card；许可见 THIRD_PARTY_NOTICES。
function Card({ className, ...props }: ComponentProps<"div">) {
  return (
    <div
      data-slot="card"
      className={cn(
        "min-w-0 rounded-lg border bg-card text-card-foreground",
        className,
      )}
      {...props}
    />
  );
}
function CardContent({ className, ...props }: ComponentProps<"div">) {
  return (
    <div
      data-slot="card-content"
      className={cn("min-w-0 p-5 sm:p-6", className)}
      {...props}
    />
  );
}

export { Card, CardContent };
