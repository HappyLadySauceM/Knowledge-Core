"use client";
import { useEffect, useState } from "react";
import Image from "next/image";
import { SafeLink } from "../providers";
import { useDemo } from "../prototype-context";
import { Button } from "../ui/button";
import { Badge } from "../ui/badge";
import { Markdown } from "../markdown";
import { Modal } from "./common";
import dynamic from "next/dynamic";
const FileViewer = dynamic(
  () => import("./file-viewer").then((m) => m.FileViewer),
  { ssr: false },
);
import type { Message, ResourceReference } from "@/lib/demo/types";

function Media({ reference }: { reference: ResourceReference }) {
  const { store, state } = useDemo(),
    [preview, setPreview] = useState<{ url: string; mime: string } | null>(
      null,
    ),
    [error, setError] = useState("");
  const token = store.editToken(reference.id);
  useEffect(() => {
    let live = true,
      url = "";
    void store
      .mediaPreview(reference.id)
      .then((value) => {
        url = value.url;
        if (live) setPreview(value);
        else store.releaseMediaPreview(url);
      })
      .catch((err) => {
        if (live) setError(err.message);
      });
    return () => {
      live = false;
      if (url) store.releaseMediaPreview(url);
    };
  }, [store, reference.id, token, state.actorId]);
  if (error) return <p className="text-xs text-muted-foreground">{error}</p>;
  if (!preview)
    return (
      <p role="status" className="text-xs">
        正在检查媒体…
      </p>
    );
  return preview.mime.startsWith("video/") ? (
    <video
      className="max-h-72 w-full rounded-lg"
      controls
      preload="metadata"
      src={preview.url}
    />
  ) : (
    <audio
      className="w-full max-w-full"
      controls
      preload="metadata"
      src={preview.url}
    />
  );
}
export function MessageResources({
  references = [],
  citations = [],
  links = [],
}: {
  references?: ResourceReference[];
  citations?: Message["citations"];
  links?: Message["links"];
}) {
  const { store, state } = useDemo(),
    [selected, setSelected] = useState<ResourceReference | null>(null);
  const chosen = selected && store.canReadReference(selected) ? selected : null;
  const document =
    chosen?.kind === "document"
      ? state.revisions[chosen.id]?.find((d) => d.revision === chosen.version)
      : undefined;

  return (
    <div className="space-y-2">
      {links.map((link) =>
        link.internal ? (
          <p key={link.url} className="rounded-lg border p-3 text-xs">
            站点资源不存在或不可访问，未授予额外权限。
          </p>
        ) : (
          <a
            key={link.url}
            href={link.url}
            target="_blank"
            rel="noopener noreferrer"
            className="block rounded-lg border bg-muted/30 p-3 text-sm break-all"
          >
            <strong>{new URL(link.url).hostname}</strong>
            <p className="mt-1 text-xs text-muted-foreground">{link.url}</p>
            <p className="mt-1 text-[10px] text-muted-foreground">
              外部网站 · 链接信息预览，未抓取网页标题
            </p>
          </a>
        ),
      )}
      {references.map((r, i) => {
        if (r.kind === "file" && !store.canReadReference(r)) {
          const uploading = state.assets.find(
            (a) => a.id === r.id && store.canReadAsset(a),
          );
          if (uploading && uploading.status !== "ready")
            return (
              <p
                key={i}
                role="status"
                className="rounded-lg border p-2 text-xs"
              >
                {uploading.name} ·{" "}
                {uploading.status === "uploading"
                  ? `添加中 ${uploading.progress}%`
                  : "尚未就绪，请在附件库中重试"}
              </p>
            );
        }
        if (!store.canReadReference(r))
          return (
            <p key={i} className="rounded-lg border p-2 text-xs">
              私有引用不可访问，未授予额外权限。
            </p>
          );
        const a =
            r.kind === "file"
              ? state.assets.find((a) => a.id === r.id)
              : undefined,
          v = a?.status === "ready" ? a : undefined,
          d =
            r.kind === "document"
              ? state.revisions[r.id]?.find((d) => d.revision === r.version)
              : undefined;
        return (
          <div
            key={i}
            className="min-w-0 rounded-lg border bg-card p-3 space-y-2"
          >
            <Button
              size="sm"
              variant="ghost"
              className="h-auto w-full justify-start whitespace-normal break-all text-left"
              onClick={() => setSelected(r)}
            >
              {d?.title ?? v?.name}
              {r.kind === "document" ? " · v" + r.version : ""}
            </Button>
            {v?.kind === "image" && v.preview && (
              <button
                className="block"
                aria-label={`放大 ${v.name}`}
                onClick={() => setSelected(r)}
              >
                <Image
                  unoptimized
                  src={v.preview}
                  width={360}
                  height={200}
                  alt={v.name}
                  className="max-h-48 w-auto max-w-full rounded-lg object-contain"
                />
              </button>
            )}
            {v && /^(audio|video)\//.test(v.mime) && (
              <Media
                key={state.actorId + ":" + r.id + ":" + store.editToken(r.id)}
                reference={r}
              />
            )}
            {a && (
              <SafeLink
                href={`/workspace/files?file=${a.id}`}
                className="text-xs text-primary underline"
              >
                打开文件
              </SafeLink>
            )}
            {d && (
              <p className="text-xs text-muted-foreground">
                文档版本引用 · 点击查看只读内容
              </p>
            )}
          </div>
        );
      })}
      {citations.map((c, i) => {
        const allowed =
          c.kind === "knowledge"
            ? store.canViewKnowledge(c.id, undefined, c.version)
            : store.canViewSkill(c.id, undefined, c.version);
        if (!allowed)
          return (
            <p key={i} className="text-xs text-muted-foreground">
              知识引用当前不可访问。
            </p>
          );
        const name =
          c.kind === "knowledge"
            ? state.knowledge.find((k) => k.id === c.id)?.title
            : state.skills.find((s) => s.id === c.id)?.name;
        return (
          <SafeLink
            key={i}
            href={`/workspace/knowledge?${c.kind}=${c.id}&version=${c.version}`}
            className="inline-flex mr-2 text-xs text-primary underline"
          >
            <Badge variant="secondary">
              {c.kind === "skill" ? "Skill" : "知识"}：{name} · v{c.version}
            </Badge>
          </SafeLink>
        );
      })}
      <Modal
        open={Boolean(document)}
        title={document?.title ?? "引用版本"}
        onClose={() => setSelected(null)}
        description="固定版本的只读引用；权限根据当前身份重新检查。"
      >
        {document && (
          <>
            <Markdown source={document.body} />
            <SafeLink
              href={`/workspace/documents/${document.id}`}
              className="text-sm text-primary underline"
            >
              打开当前文档工作区
            </SafeLink>
          </>
        )}
      </Modal>
      {chosen?.kind === "file" && (
        <FileViewer id={chosen.id} onClose={() => setSelected(null)} />
      )}
    </div>
  );
}
