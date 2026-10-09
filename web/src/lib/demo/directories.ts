import type { DemoState, Folder } from "./types";

export const defaultFolders: Folder[] = [
  { id: "images", name: "images", parent: "", kind: "system" },
  { id: "documents", name: "documents", parent: "", kind: "system" },
  { id: "attachment", name: "attachment", parent: "", kind: "system" },
  { id: "sandbox", name: "sandbox", parent: "", kind: "system" },
];
export function validEntryName(value: string) {
  const name = value.trim();
  if (
    !name ||
    name.length > 200 ||
    /[\\/]/.test(name) ||
    [...name].some((c) => c.charCodeAt(0) < 32) ||
    [".", ".."].includes(name)
  )
    throw new Error(
      "名称须为 1–200 字符，不能包含路径分隔符、控制字符或 .、..。",
    );
  return name;
}
export function folderPath(folders: Folder[], id: string) {
  const names: string[] = [],
    seen = new Set<string>();
  while (id) {
    if (seen.has(id)) throw new Error("目录层级存在环路。");
    seen.add(id);
    const folder = folders.find((f) => f.id === id);
    if (!folder) throw new Error("目录不存在。");
    names.unshift(folder.name);
    id = folder.parent;
  }
  return `/${names.join("/")}${names.length ? "/" : ""}`;
}
export function managedDirectory(folders: Folder[], id: string) {
  const seen = new Set<string>();
  while (id) {
    if (seen.has(id)) throw new Error("目录层级存在环路。");
    seen.add(id);
    const folder = folders.find((f) => f.id === id);
    if (!folder) throw new Error("目录不存在。");
    if (
      folder.id === "sandbox" ||
      folder.kind === "agent" ||
      folder.kind === "run"
    )
      return true;
    id = folder.parent;
  }
  return false;
}
// Validate against the proposed complete state, so batch moves never leave a partial directory mutation.
// 校验拟提交的完整状态，确保批量移动不会留下部分目录变更。
export function assertNamespace(state: Pick<DemoState, "folders" | "assets">) {
  const entries = new Set<string>();
  for (const entry of [
    ...state.folders.map((f) => ({ name: f.name, parent: f.parent })),
    ...state.assets.map((a) => ({ name: a.name, parent: a.folder })),
  ]) {
    const name = validEntryName(entry.name);
    const key = `${entry.parent}\0${name.toLocaleLowerCase("en-US")}`;
    if (entries.has(key)) throw new Error("目标目录已有同名文件或文件夹。");
    entries.add(key);
  }
}
