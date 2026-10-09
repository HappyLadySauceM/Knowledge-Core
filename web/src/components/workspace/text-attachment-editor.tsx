"use client";
import dynamic from "next/dynamic";
import { useEffect, useRef, useState } from "react";
import { useDemo, useGuard } from "../providers";
import { Button } from "../ui/button";
import { Input } from "../ui/input";
import { Field, Modal } from "./common";
import type { EditorHandle } from "../markdown-editor";

const Editor = dynamic(() => import("../markdown-editor"), { ssr: false });

// The editing buffer outlives failed writes; successful writes only acknowledge the submitted snapshot.
// 编辑缓冲在写入失败后保留；成功保存仅确认已提交快照，不覆盖随后输入。
export function TextAttachmentEditor({
  entry,
  onClose,
  onCreated,
}: {
  entry: { id?: string; name: string; folder: string; revision: number };
  onClose: () => void;
  onCreated: (id: string, folder: string) => void;
}) {
  const { store, state } = useDemo(),
    guard = useGuard();
  const [id, setId] = useState(entry.id);
  const [name, setName] = useState(entry.name),
    [text, setText] = useState("");
  const [saved, setSaved] = useState(""),
    [base, setBase] = useState(entry.revision),
    [loading, setLoading] = useState(Boolean(entry.id)),
    [busy, setBusy] = useState(false),
    [error, setError] = useState("");
  const mounted = useRef(false),
    pending = useRef(false),
    editor = useRef<EditorHandle>(null);
  const dirty = text !== saved || (!id && name !== entry.name);
  const readable =
    !id || state.assets.some((a) => a.id === id && store.canReadAsset(a));
  useEffect(() => {
    guard.setDirty(dirty);
    return () => guard.setDirty(false);
  }, [dirty, guard]);
  useEffect(() => {
    mounted.current = true;
    if (entry.id)
      void store
        .readTextFile(entry.id, entry.revision)
        .then((value) => {
          if (mounted.current) {
            setText(value);
            setSaved(value);
            setLoading(false);
          }
        })
        .catch((err) => {
          if (mounted.current) {
            setError(err.message);
          }
        });
    return () => {
      mounted.current = false;
    };
  }, [store, entry.id, entry.revision]);
  async function save() {
    if (pending.current || loading || !readable) return;
    pending.current = true;
    setBusy(true);
    setError("");
    const submitted = text;
    try {
      if (id) {
        const revision = await store.saveTextFile(id, submitted, base);
        if (mounted.current) {
          setBase(revision);
          setSaved(submitted);
        }
      } else {
        const id = await store.createTextFile(name, entry.folder, submitted);
        if (mounted.current) {
          setId(id);
          setBase(1);
          setSaved(submitted);
          onCreated(id, entry.folder || "documents");
        }
      }
    } catch (err) {
      if (mounted.current)
        setError(err instanceof Error ? err.message : "保存失败。");
    } finally {
      pending.current = false;
      if (mounted.current) setBusy(false);
    }
  }
  return (
    <Modal
      open
      title={id ? "编辑文本附件" : "新建文本附件"}
      onClose={() => {
        if (guard.canLeave()) onClose();
      }}
      description="仅 UTF-8 .txt / .md，最多 1 MiB；保存创建附件版本，不创建知识库文档。"
    >
      <div className="space-y-4">
        <Field label="文本文件名称">
          <Input
            disabled={Boolean(id)}
            value={name}
            onChange={(e) => setName(e.target.value)}
          />
        </Field>
        <p className="break-all text-xs text-muted-foreground">
          {store.directoryPath(
            entry.id ? entry.folder : entry.folder || "documents",
          )}
          {name} · {id ? `基础版本 v${base}` : "新文件"}
        </p>
        {!readable ? (
          <p role="alert">附件权限已撤销，编辑内容已隐藏。</p>
        ) : loading ? (
          <p role="status">正在读取文本附件…</p>
        ) : (
          <div className="h-72 overflow-hidden rounded-lg border">
            <Editor
              value={text}
              onChange={setText}
              onSave={() => void save()}
              editorRef={editor}
            />
          </div>
        )}
        {error && (
          <p role="alert" className="text-sm">
            {error}
          </p>
        )}
        <p className="text-xs text-muted-foreground">
          {dirty ? "有未保存修改" : id ? `已保存 v${base}` : "尚未创建"}
        </p>
        <Button
          disabled={busy || loading || !readable}
          onClick={() => void save()}
        >
          {busy ? "正在保存…" : id ? "保存文本版本" : "创建文本文件"}
        </Button>
      </div>
    </Modal>
  );
}
