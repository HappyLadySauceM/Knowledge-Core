import { BookOpen } from "lucide-react";
export function Brand({ compact = false }: { compact?: boolean }) {
  return (
    <span className="inline-flex items-center gap-2.5 font-semibold tracking-tight">
      <span className="flex size-8 items-center justify-center rounded-lg bg-primary text-primary-foreground">
        <BookOpen className="size-4" strokeWidth={2.2} />
      </span>
      {!compact && (
        <span>
          Knowledge
          <span className="font-normal text-muted-foreground"> / </span>Core
        </span>
      )}
    </span>
  );
}
