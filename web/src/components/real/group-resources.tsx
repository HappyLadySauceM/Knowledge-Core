"use client";
import { useEffect, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, message } from "@/lib/api/client";
import type { Article, Asset } from "@/lib/api/types";
import { SafeLink, useGuard } from "../providers";
import { AssetPicker } from "./files";
import { FilePreview } from "./file-preview";
type Reference = { kind: "document" | "file"; id: string; revision: number };
type Group = {
  id: string;
  organization_id: string;
  version: number;
  references: Reference[];
};
const button = "rounded-md border px-3 py-2 text-sm disabled:opacity-40";
export function GroupResources({
  group,
  prefix,
  manage,
}: {
  group: Group;
  prefix: string;
  manage: boolean;
}) {
  const qc = useQueryClient(),
    guard = useGuard(),
    [editing, setEditing] = useState(false),
    [refs, setRefs] = useState<Reference[]>([]),
    [base, setBase] = useState(group.version),
    [search, setSearch] = useState(""),
    [offset, setOffset] = useState(0),
    [picking, setPicking] = useState(false),
    [preview, setPreview] = useState("");
  useEffect(() => {
    guard.setDirty(editing, "group-pins:" + group.id);
    return () => guard.setDirty(false, "group-pins:" + group.id);
  }, [guard, group.id, editing]);
  const docs = useQuery({
    queryKey: ["pin-documents", prefix, search, offset],
    enabled: editing,
    queryFn: ({ signal }) =>
      api<Article[]>(
        `${prefix}/articles?${new URLSearchParams({ q: search, offset: String(offset), limit: "50" })}`,
        { signal },
      ),
  });
  const save = useMutation({
    retry: false,
    mutationFn: () =>
      api<Group>(`${prefix}/groups/${group.id}/resources`, {
        method: "PUT",
        body: { references: refs, expected_version: base },
      }),
    onSuccess: () => {
      setEditing(false);
      void qc.invalidateQueries({ queryKey: ["group", group.id] });
      void qc.invalidateQueries({ queryKey: ["groups"] });
      void qc.invalidateQueries({ queryKey: ["assets"] });
    },
  });
  function load() {
    setRefs(group.references ?? []);
    setBase(group.version);
    save.reset();
  }
  return (
    <section
      className="space-y-3 rounded-xl border p-4"
      aria-label="群置顶资料"
    >
      <h3 className="font-medium">置顶文档与附件</h3>
      <p className="text-xs text-muted-foreground">
        文档固定已保存修订；附件 ID
        指向最新字节。置顶不扩大资料权限，仅显示你当前有权读取的资料。
      </p>
      {(group.references ?? []).map((r) => (
        <div
          key={r.kind + r.id}
          className="flex flex-wrap items-center gap-2 text-sm"
        >
          {r.kind === "document" ? (
            <>
              <span>
                置顶文档 {r.id} · v{r.revision}
              </span>
              <SafeLink href={`/workspace/documents/${r.id}`}>
                打开当前文档
              </SafeLink>
            </>
          ) : (
            <>
              <span>置顶附件 {r.id}</span>
              <button className={button} onClick={() => setPreview(r.id)}>
                预览置顶附件
              </button>
            </>
          )}
        </div>
      ))}
      {!group.references?.length && <p>暂无可读的置顶资料。</p>}
      {manage && !editing && (
        <button
          className={button}
          onClick={() => {
            if (guard.canLeave()) {
              load();
              setEditing(true);
            }
          }}
        >
          管理置顶资料
        </button>
      )}
      {editing && (
        <div className="space-y-3">
          <h4>编辑置顶资料</h4>
          <p>
            最多一个文档与合计十条资料；保存后才生效。并发变化不会覆盖本地选择。
          </p>
          <ul>
            {refs.map((r) => (
              <li key={r.kind + r.id}>
                {r.kind} {r.id} {r.revision ? `v${r.revision}` : ""}{" "}
                <button
                  className={button}
                  onClick={() => setRefs(refs.filter((x) => x !== r))}
                >
                  移除置顶 {r.id}
                </button>
              </li>
            ))}
          </ul>
          <label>
            查找置顶文档
            <input
              className="w-full rounded border bg-background p-2"
              value={search}
              onChange={(e) => {
                setSearch(e.target.value);
                setOffset(0);
              }}
            />
          </label>
          {docs.error ? (
            <p role="alert">{message(docs.error)}</p>
          ) : (
            <ul>
              {docs.data?.map((d) => (
                <li key={d.id}>
                  <button
                    className={button}
                    onClick={() =>
                      setRefs([
                        ...refs.filter((r) => r.kind !== "document"),
                        { kind: "document", id: d.id, revision: d.revision },
                      ])
                    }
                  >
                    置顶 {d.title} · v{d.revision}
                  </button>
                </li>
              ))}
            </ul>
          )}
          <button
            className={button}
            disabled={offset === 0}
            onClick={() => setOffset(Math.max(0, offset - 50))}
          >
            上一页资料
          </button>{" "}
          <button
            className={button}
            disabled={docs.data?.length !== 50}
            onClick={() => setOffset(offset + 50)}
          >
            下一页资料
          </button>{" "}
          <button
            className={button}
            disabled={refs.length >= 10}
            onClick={() => setPicking(true)}
          >
            添加置顶附件
          </button>
          {save.error && <p role="alert">{message(save.error)}</p>}
          <button
            className={button}
            disabled={save.isPending || refs.length > 10}
            onClick={() => save.mutate()}
          >
            保存置顶资料
          </button>{" "}
          <button
            className={button}
            disabled={save.isPending}
            onClick={() => {
              if (guard.canLeave()) load();
            }}
          >
            丢弃选择并重新载入置顶
          </button>{" "}
          <button
            className={button}
            disabled={save.isPending}
            onClick={() => {
              if (guard.canLeave()) setEditing(false);
            }}
          >
            取消置顶编辑
          </button>
        </div>
      )}
      {picking && (
        <AssetPicker
          organization={group.organization_id}
          onClose={() => setPicking(false)}
          onPick={(a) => {
            setRefs((v) =>
              v.some((r) => r.kind === "file" && r.id === a.id)
                ? v
                : [...v, { kind: "file", id: a.id, revision: 0 }],
            );
            setPicking(false);
          }}
        />
      )}
      {preview && (
        <PinnedPreview
          prefix={prefix}
          organization={group.organization_id}
          id={preview}
          close={() => setPreview("")}
        />
      )}
    </section>
  );
}
function PinnedPreview({
  prefix,
  organization,
  id,
  close,
}: {
  prefix: string;
  organization: string;
  id: string;
  close: () => void;
}) {
  const q = useQuery({
    queryKey: ["pinned-preview", organization, id],
    queryFn: ({ signal }) => api<Asset>(`${prefix}/files/${id}`, { signal }),
  });
  if (q.error)
    return (
      <div>
        <p role="alert">{message(q.error)}</p>
        <button onClick={close}>关闭预览</button>
      </div>
    );
  return q.data ? (
    <FilePreview asset={q.data} organization={organization} onClose={close} />
  ) : (
    <p>正在读取附件…</p>
  );
}
