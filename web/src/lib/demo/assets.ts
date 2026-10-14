import type { Asset } from "./types";
export function assetReferences(body: string) {
  return [...body.matchAll(/asset:([\w-]+)/g)].map((m) => ({ id: m[1] }));
}
// Attachment references resolve the latest file; documents retain their own history.
// 附件引用读取最新文件；文档保留自身历史。
export function validateAssets(body: string, assets: Asset[]) {
  for (const { id } of assetReferences(body))
    if (!assets.some((a) => a.id === id && a.status === "ready"))
      throw new Error("引用了不存在或尚未就绪的附件。");
  return body;
}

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
