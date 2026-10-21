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
function CardHeader({ className, ...props }: ComponentProps<"div">) {
  return (
    <div
      data-slot="card-header"
      className={cn(
        "flex flex-wrap items-start justify-between gap-4 border-b px-5 py-5 sm:px-6",
        className,
      )}
      {...props}
    />
  );
}
function CardTitle({ className, ...props }: ComponentProps<"h2">) {
  return (
    <h2
      data-slot="card-title"
      className={cn("text-base font-semibold leading-relaxed", className)}
      {...props}
    />
  );
}
function CardDescription({ className, ...props }: ComponentProps<"p">) {
  return (
    <p
      data-slot="card-description"
      className={cn(
        "mt-1 text-sm leading-relaxed text-muted-foreground",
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
function CardFooter({ className, ...props }: ComponentProps<"div">) {
  return (
    <div
      data-slot="card-footer"
      className={cn(
        "flex flex-wrap items-center gap-3 border-t bg-muted/30 px-5 py-4 sm:px-6",
        className,
      )}
      {...props}
    />
  );
}
export {
  Card,
  CardHeader,
  CardTitle,
  CardDescription,
  CardContent,
  CardFooter,
};
