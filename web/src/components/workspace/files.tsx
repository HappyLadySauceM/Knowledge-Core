"use client";
import { useState } from "react";
import Image from "next/image";
import { Archive, File, FileText, ImageIcon } from "lucide-react";
import { useDemo } from "../providers";
import { Input } from "../ui/input";
import { assetKinds } from "@/lib/demo/workspace-store";
import type { Asset } from "@/lib/demo/types";
import { assetVersion } from "@/lib/demo/assets";
import { Field, Modal, ModuleEmpty, Selection } from "./common";

export function AssetPreview({
  asset,
  compact = false,
  revision,
}: {
  asset: Asset;
  compact?: boolean;
  revision?: number;
}) {
  const version = assetVersion(asset, revision);
  const Icon = {
    image: ImageIcon,
    document: FileText,
    archive: Archive,
    other: File,
  }[asset.kind];
  return version?.kind === "image" && version.preview ? (
    <Image
      unoptimized
      src={version.preview}
      alt={version.name}
      width={800}
      height={500}
      className={`${compact ? "size-10 rounded-md" : "h-40 w-full rounded-lg"} object-cover`}
    />
  ) : (
    <div
      className={`flex items-center justify-center rounded-lg ${compact ? "size-10" : "h-40 w-full"} ${asset.kind === "archive" ? "bg-secondary text-secondary-foreground" : "bg-accent text-accent-foreground"}`}
    >
      <Icon className={compact ? "size-5" : "size-10"} />
    </div>
  );
}
export function AssetPicker({
  open,
  onClose,
  onSelect,
  imageOnly = false,
  publicOnly = false,
}: {
  open: boolean;
  onClose: () => void;
  onSelect: (asset: Asset) => void;
  imageOnly?: boolean;
  publicOnly?: boolean;
}) {
  const { store, state } = useDemo();
  const [query, setQuery] = useState("");
  const [folder, setFolder] = useState("all");
  const files = state.assets.filter(
    (a) =>
      a.status === "ready" &&
      store.canReadAsset(a) &&
      (folder === "all" || a.folder === folder) &&
      (!imageOnly || a.kind === "image") &&
      (!publicOnly || a.visibility === "public") &&
      a.name.includes(query),
  );
  return (
    <Modal
      open={open}
      onClose={onClose}
      title="选择素材"
      description={
        publicOnly
          ? "仅显示可公开的图片；私有素材须先在文件管理中明确公开。"
          : "仅显示当前演示身份可访问的就绪文件。"
      }
    >
      <Field label="搜索素材">
        <Input value={query} onChange={(e) => setQuery(e.target.value)} />
      </Field>
      <Selection
        label="素材目录"
        value={folder}
        onChange={setFolder}
        options={[
          { value: "all", label: "全部获授权目录" },
          ...state.folders
            .filter(
              (f) =>
                store.canViewFolder(f.id) &&
                f.kind !== "run" &&
                f.kind !== "agent" &&
                f.id !== "sandbox",
            )
            .map((f) => ({ value: f.id, label: store.directoryPath(f.id) })),
        ]}
      />
      <div className="grid max-h-[50vh] grid-cols-2 gap-3 overflow-y-auto">
        {files.map((a) => (
          <button
            key={a.id}
            onClick={() => {
              onSelect(a);
              onClose();
            }}
            className="min-w-0 rounded-lg border p-2 text-left hover:border-primary"
          >
            <AssetPreview asset={a} />
            <p className="mt-2 truncate text-xs font-medium">{a.name}</p>
            <p
              className="mt-1 truncate text-[10px] text-muted-foreground"
              title={store.directoryPath(a.folder)}
            >
              {store.directoryPath(a.folder)}
            </p>
            <p className="mt-1 text-[10px] text-muted-foreground">
              {assetKinds[a.kind]} ·{" "}
              {a.visibility === "public" ? "公开" : "私有"}
            </p>
          </button>
        ))}
      </div>
      {!files.length && <ModuleEmpty title="没有可用素材" />}
    </Modal>
  );
}
