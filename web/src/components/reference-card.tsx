import { ArrowUpRight, FileText, Globe } from "lucide-react";
import type { ReactNode } from "react";
import { SafeLink } from "./providers";

export function ReferenceCard({
  articleId,
  title,
  children,
}: {
  articleId?: string;
  title: string;
  children?: ReactNode;
}) {
  const Icon = articleId ? FileText : Globe;
  const content = (
    <>
      <Icon size={19} />
      <span>
        <strong>{title || "无标题"}</strong>
        {children && (
          <span className="mt-1.5 flex flex-wrap items-center gap-1.5">
            {children}
          </span>
        )}
      </span>
      {articleId && <ArrowUpRight size={16} />}
    </>
  );
  return articleId ? (
    <SafeLink className="reference-card" href={"/admin/posts/" + articleId}>
      {content}
    </SafeLink>
  ) : (
    <div className="reference-card">{content}</div>
  );
}
