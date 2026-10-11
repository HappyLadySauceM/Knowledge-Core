"use client";
import { useEffect, useRef, useState } from "react";
import { ChevronDown, ChevronRight, FolderOpen } from "lucide-react";
import { Button } from "../ui/button";
import { useDemo } from "../providers";
import type { Folder } from "@/lib/demo/types";
import type { DragEvent } from "react";

export const entryDragType = "application/x-knowledge-core-entries";
export function DirectoryTree({
  folders,
  current,
  onNavigate,
  onDrag,
  onDrop,
  canDrop,
}: {
  folders: Folder[];
  current: string;
  onNavigate: (id: string) => void;
  onDrag: (id: string, e: DragEvent) => void;
  onDrop: (id: string, e: DragEvent) => void;
  canDrop: (id: string) => boolean;
}) {
  const { store, state } = useDemo();
  const open = state.directoryUI?.open ?? ["images", "documents", "attachment"],
    closed = state.directoryUI?.closed ?? [];
  const setOpen = (fn: (values: string[]) => string[]) =>
    store.setDirectoryExpansion(
      fn(
        store.getSnapshot().directoryUI?.open ?? [
          "images",
          "documents",
          "attachment",
        ],
      ),
      store.getSnapshot().directoryUI?.closed ?? [],
    );
  const setClosed = (fn: (values: string[]) => string[]) =>
    store.setDirectoryExpansion(
      store.getSnapshot().directoryUI?.open ?? [
        "images",
        "documents",
        "attachment",
      ],
      fn(store.getSnapshot().directoryUI?.closed ?? []),
    );
  const [hover, setHover] = useState("");
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);
  useEffect(
    () => () => {
      if (timer.current) clearTimeout(timer.current);
    },
    [],
  );
  const expanded = (id: string) =>
    !closed.includes(id) &&
    (open.includes(id) ||
      (current &&
        store.directoryPath(current).startsWith(store.directoryPath(id))));
  const visible = [...folders]
    .sort((a, b) =>
      store.directoryPath(a.id).localeCompare(store.directoryPath(b.id)),
    )
    .filter((f) => {
      let parent = f.parent;
      while (parent) {
        if (!expanded(parent)) return false;
        parent = folders.find((f) => f.id === parent)?.parent ?? "";
      }
      return true;
    });
  function toggle(id: string) {
    if (expanded(id)) setClosed((v) => [...v, id]);
    else {
      setClosed((v) => v.filter((x) => x !== id));
      setOpen((v) => [...new Set([...v, id])]);
    }
  }
  function browse(id: string) {
    setClosed((v) =>
      v.filter(
        (x) => !store.directoryPath(id).startsWith(store.directoryPath(x)),
      ),
    );
    onNavigate(id);
  }
  function enter(id: string) {
    setHover(id);
    if (timer.current) clearTimeout(timer.current);
    if (canDrop(id))
      timer.current = setTimeout(() => {
        setClosed((v) => v.filter((x) => x !== id));
        setOpen((v) => [...new Set([...v, id])]);
      }, 600);
  }
  return (
    <nav
      aria-label="文件目录树"
      className="max-h-[55vh] overflow-auto space-y-1"
      onDragLeave={() => {
        setHover("");
        if (timer.current) clearTimeout(timer.current);
      }}
    >
      <Button
        size="sm"
        variant={!current ? "secondary" : "ghost"}
        className="w-full justify-start"
        onClick={() => browse("")}
        onDragOver={(e) => {
          e.preventDefault();
          e.dataTransfer.dropEffect = canDrop("") ? "move" : "none";
        }}
        onDrop={(e) => onDrop("", e)}
      >
        根目录 /
      </Button>
      {visible.map((f) => {
        const children = folders.some((v) => v.parent === f.id);
        return (
          <div
            key={f.id}
            style={{
              paddingLeft:
                Math.min(4, store.directoryPath(f.id).split("/").length - 3) *
                12,
            }}
            className={`flex min-w-0 items-center rounded-md ${hover === f.id ? (canDrop(f.id) ? "ring-2 ring-primary" : "ring-2 ring-destructive") : ""}`}
            onDragEnter={() => enter(f.id)}
            onDragOver={(e) => {
              e.preventDefault();
              e.dataTransfer.dropEffect = canDrop(f.id) ? "move" : "none";
            }}
            onDrop={(e) => {
              setHover("");
              if (timer.current) clearTimeout(timer.current);
              onDrop(f.id, e);
            }}
          >
            {children ? (
              <Button
                variant="ghost"
                size="icon-xs"
                aria-label={`${expanded(f.id) ? "折叠" : "展开"} ${f.name}`}
                aria-expanded={Boolean(expanded(f.id))}
                onClick={() => toggle(f.id)}
              >
                {expanded(f.id) ? <ChevronDown /> : <ChevronRight />}
              </Button>
            ) : (
              <span className="w-6 shrink-0" />
            )}
            <Button
              size="sm"
              variant={current === f.id ? "secondary" : "ghost"}
              className="flex-1 min-w-0 justify-start"
              title={store.directoryPath(f.id)}
              draggable={!f.kind}
              onDragStart={(e) => onDrag(f.id, e)}
              onClick={() => browse(f.id)}
              onKeyDown={(e) => {
                if (e.key === "ArrowRight" && children) {
                  e.preventDefault();
                  setClosed((v) => v.filter((x) => x !== f.id));
                  setOpen((v) => [...v, f.id]);
                }
                if (e.key === "ArrowLeft") {
                  e.preventDefault();
                  if (expanded(f.id)) toggle(f.id);
                  else browse(f.parent);
                }
                if (e.key === "ArrowDown" || e.key === "ArrowUp") {
                  e.preventDefault();
                  const buttons = Array.from(
                    e.currentTarget
                      .closest("nav")!
                      .querySelectorAll<HTMLButtonElement>("button[draggable]"),
                  );
                  const i = buttons.indexOf(e.currentTarget);
                  buttons[i + (e.key === "ArrowDown" ? 1 : -1)]?.focus();
                }
              }}
            >
              <FolderOpen className="size-4" />
              <span className="truncate">{f.name}</span>
            </Button>
          </div>
        );
      })}
    </nav>
  );
}
