import Link from "next/link";
import Image from "next/image";
import { ArrowLeft, ArrowUpRight, BookOpen } from "lucide-react";
import { ThemeToggle } from "./theme-toggle";
import { Button } from "./ui/button";

export function PublicHeader({
  title,
  logo,
  reading = false,
}: {
  title: string;
  logo?: string;
  reading?: boolean;
}) {
  return (
    <header className="border-b bg-card/80">
      <div className="mx-auto flex min-h-20 max-w-6xl items-center justify-between gap-4 px-5 sm:px-8">
        <Link
          href="/"
          className="flex min-w-0 items-center gap-3 font-semibold"
        >
          {logo ? (
            <Image
              unoptimized
              src={`/api/v1/files/${encodeURIComponent(logo)}/bytes`}
              alt="站点 Logo"
              width={36}
              height={36}
              className="size-9 shrink-0 object-contain"
            />
          ) : (
            <BookOpen
              className="size-6 shrink-0 text-primary"
              aria-hidden="true"
            />
          )}
          <span className="truncate">{title}</span>
        </Link>
        <div className="flex shrink-0 items-center gap-2 sm:gap-4">
          {reading && (
            <Link
              href="/"
              className="hidden items-center gap-2 text-sm text-muted-foreground hover:text-foreground sm:flex"
            >
              <ArrowLeft className="size-4" aria-hidden="true" />
              知识库
            </Link>
          )}
          <ThemeToggle />
          <Button asChild variant="outline" className="min-h-11">
            <Link href="/workspace/documents">
              进入工作区
              <ArrowUpRight aria-hidden="true" />
            </Link>
          </Button>
        </div>
      </div>
    </header>
  );
}
