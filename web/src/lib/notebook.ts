import { checkZipDirectory } from "./preview-security";
import { parse, stringify } from "yaml";
import { Unzip, UnzipInflate, zipSync, strToU8 } from "fflate";
import {
  inspectNote,
  replaceRefs,
  wikiTarget,
  type Reference,
} from "./headings";
import { api, assetBytes, uploadBytes } from "./api/client";
import type { Article, Term, Asset, Upload } from "./api/types";
export const blank = {
  title: "",
  body: "",
  category: "",
  tags: [] as string[],
  cover: "",
  summary: "",
  seo_title: "",
  seo_description: "",
  no_index: false,
  slug: "",
  featured: 0,
  closed: false,
  cover_position: "",
  properties: "",
};
export type Note = typeof blank;
export const draft = (a: Article): Note => ({
  title: a.title,
  body: a.body,
  category: a.category,
  tags: a.tags || [],
  cover: a.cover,
  summary: a.summary,
  seo_title: a.seo_title || "",
  seo_description: a.seo_description || "",
  no_index: !!a.no_index,
  slug: a.slug,
  featured: a.featured,
  closed: a.closed,
  cover_position: a.cover_position,
  properties: a.properties || "",
});
const MiB = 1024 * 1024;
const limit = 100 * MiB;
export const supported =
  /\.(png|jpg|jpeg|webp|gif|pdf|txt|docx|xlsx|pptx|csv|mp3|mp4|wav)$/i;
export function checkPath(path: string) {
  if (
    !path ||
    path.length > 512 ||
    /[:\\\p{Cc}]/u.test(path) ||
    path.startsWith("/") ||
    path.split("/").includes("..")
  )
    throw Error("不安全的文件路径 " + path);
}
export function unpack(
  bytes: Uint8Array,
  include = (path: string) => /\.md$/i.test(path) || supported.test(path),
) {
  const files = new Map<string, Uint8Array<ArrayBuffer>>(),
    paths = new Set<string>();
  let total = 0;
  const zip = new Unzip((entry) => {
    const path = entry.name.normalize("NFC").replace(/^(?:\.\/)+/, "");
    if (!path && entry.name === "./") return;
    checkPath(path);
    if (paths.has(path) || paths.size >= 4096)
      throw Error("压缩包有重复文件或超过 4096 个条目");
    paths.add(path);
    if (
      path.endsWith("/") ||
      path.startsWith("__MACOSX/") ||
      path.split("/").some((c) => c.startsWith(".")) ||
      !include(path)
    )
      return;
    let size = 0;
    const blocks: Uint8Array[] = [];
    entry.ondata = (err, chunk, done) => {
      if (err) throw err;
      size += chunk.length;
      total += chunk.length;
      if (size > 20 * MiB || total > limit)
        throw Error("解压文件过大，单文件上限 20 MiB，合计 100 MiB");
      blocks.push(chunk);
      if (done) {
        const file = new Uint8Array(size);
        let pos = 0;
        for (const b of blocks) {
          file.set(b, pos);
          pos += b.length;
        }
        files.set(path, file);
      }
    };
    entry.start();
  });
  zip.register(UnzipInflate);
  for (let i = 0; i < bytes.length; i += 8192)
    zip.push(bytes.subarray(i, i + 8192), i + 8192 >= bytes.length);
  return files;
}
export function parseNote(text: string, filename: string) {
  const raw = text.replace(/^\uFEFF/, "").replace(/\r\n?/g, "\n");
  const head = /^---[ \t]*\n/.test(raw)
    ? /^---[ \t]*\n([\s\S]*?)^---[ \t]*(?:\n|$)/m.exec(raw)
    : null;
  if (raw.startsWith("---\n") && (!head || head.index))
    throw Error("笔记属性缺少结束分隔线");
  const yaml = head?.index === 0 ? head[1] : "";
  if (yaml.length > 65536) throw Error("笔记属性过长");
  const parsed = parse(yaml, { maxAliasCount: 0, intAsBigInt: false }) ?? {};
  if (typeof parsed !== "object" || Array.isArray(parsed))
    throw Error("笔记属性应为键值映射");
  const meta: Record<string, unknown> = { ...parsed };
  const body = raw.slice(head?.index === 0 ? head[0].length : 0);
  const { refs, tags, outline } = inspectNote(body);
  const field = (key: string) => String(meta[key] ?? "");
  const title =
    field("title") ||
    outline.find((h) => h.level === 1)?.text ||
    filename.split("/").pop()!.replace(/\.md$/i, "");
  const cover = field("cover").replace(/^!?\[\[|\]\]$/g, "");
  const category = field("category");
  const labels = [
    ...new Set(
      [
        ...(Array.isArray(meta.tags)
          ? meta.tags.map(String)
          : field("tags").split(/[,， ]/)),
        ...tags,
      ]
        .map((t) => t.replace(/^#/, ""))
        .filter(Boolean),
    ),
  ];
  const note = {
    ...blank,
    title,
    body,
    slug: field("slug"),
    category,
    summary: field("summary") || field("description"),
    cover,
    cover_position: ["top", "bottom"].includes(field("cover_position"))
      ? field("cover_position")
      : "",
    featured: [1, 2, 3].includes(+field("featured")) ? +field("featured") : 0,
    closed: meta.closed === true,
    seo_title: field("seo_title"),
    seo_description: field("seo_description"),
    no_index: meta.no_index === true,
  };
  for (const k of [
    "title",
    "category",
    "tags",
    "summary",
    "cover",
    "slug",
    "cover_position",
    "featured",
    "closed",
    "seo_title",
    "seo_description",
    "no_index",
  ])
    delete meta[k];
  delete meta.__kcVault;
  note.properties = JSON.stringify(meta);
  if (
    strToU8(body).length > 512 * 1024 ||
    strToU8(note.properties).length > 65536 ||
    title.length > 200 ||
    note.summary.length > 500 ||
    labels.length > 20
  )
    throw Error("文章超过限制，请检查正文、标题、摘要、属性和标签数量");
  return { note, refs, labels };
}
export async function readBundle(file: File) {
  if (file.size > limit || !/\.(md|zip)$/i.test(file.name))
    throw Error("请选择 100 MiB 以内的 Markdown 或 ZIP");
  const bytes = new Uint8Array(await file.arrayBuffer());
  const files = /\.zip$/i.test(file.name)
    ? unpack(bytes)
    : new Map([[file.name, bytes]]);
  const notes = [...files.keys()].filter((k) => /\.md$/i.test(k));
  if (notes.length !== 1) throw Error("请提供恰好一篇 Markdown 笔记及其附件");
  const path = notes[0];
  if (files.get(path)!.length > 600 * 1024) throw Error("笔记文件过大");
  const parsed = parseNote(
    new TextDecoder("utf8", { fatal: true }).decode(files.get(path)),
    path,
  );
  files.delete(path);
  const local = new Map<string, string>();
  for (const url of [parsed.note.cover, ...parsed.refs.map((r) => r.url)]) {
    if (!url || /^(?:[a-z]+:|\/|#)/i.test(url)) continue;
    const name = decodeURIComponent(url).normalize("NFC").replace(/^\.\//, "");
    const relative = path.slice(0, path.lastIndexOf("/") + 1) + name;
    const matches = [...files.keys()].filter((p) => p.endsWith("/" + name));
    const target = files.has(relative)
      ? relative
      : files.has(name)
        ? name
        : matches.length === 1
          ? matches[0]
          : null;
    if (target) local.set(url, target);
  }
  return { ...parsed, files, local };
}
export async function uploadNoteAsset(file: File) {
  const up = await api<Upload>("/admin/uploads", {
    method: "POST",
    body: { name: file.name, size: file.size },
  });
  try {
    return await uploadBytes<Asset>(
      "/admin/uploads/" + up.id + "/bytes",
      file,
      new AbortController().signal,
      () => {},
    );
  } catch (e) {
    await api("/admin/uploads/" + up.id, { method: "DELETE" }).catch(() => {});
    throw e;
  }
}
export function assetIDs(note: Note) {
  return [
    ...new Set(
      [
        note.cover,
        ...inspectNote(note.body)
          .refs.filter((r) => /^asset:[\w-]+$/.test(r.url))
          .map((r) => r.url.slice(6)),
      ].filter(Boolean),
    ),
  ];
}
export async function publishAssets(
  note: Note,
  confirm: (text: string) => Promise<boolean>,
) {
  const assets = await Promise.all(
    assetIDs(note).map((id) => api<Asset>("/admin/files/" + id)),
  );
  const pending = assets.filter((a) => a.visibility === "private");
  if (
    pending.length &&
    !(await confirm(
      "发布会公开以下附件，任何拥有链接的人均可访问。即使撤回文章，附件仍为公开状态。\n" +
        pending.map((a) => a.name).join("、"),
    ))
  )
    return false;
  for (const a of pending)
    await api("/admin/files/" + a.id, {
      method: "PATCH",
      body: { visibility: "public", expected_generation: a.generation },
    });
  return true;
}
export function internal(r: Reference, posts: Article[]) {
  if (
    !r.image &&
    (r.wiki || /\.md(?:#|$)/i.test(r.url)) &&
    !/^[a-z]+:/i.test(r.url)
  )
    return wikiTarget(r.url.replace(/^\.\//, ""), posts);
}
export function userProperties(raw: string) {
  const fields = JSON.parse(raw || "{}");
  delete fields.__kcVault;
  return fields;
}
export function serializeNote(
  note: Note,
  terms: Term[],
  cover: string,
  body: string,
) {
  const name = (kind: string, slug: string) =>
    terms.find((t) => t.kind === kind && t.slug === slug)?.name || slug;
  const meta = {
    ...userProperties(note.properties),
    title: note.title,
    slug: note.slug,
    category: name("categories", note.category),
    tags: note.tags.map((t) => name("tags", t)),
    summary: note.summary,
    cover: cover,
    cover_position: note.cover_position,
    featured: note.featured,
    closed: note.closed,
    seo_title: note.seo_title,
    seo_description: note.seo_description,
    no_index: note.no_index,
  };
  return "---\n" + stringify(meta) + "---\n" + body;
}
export async function exportNote(note: Note, terms: Term[], bundle: boolean) {
  const files: Record<string, Uint8Array> = Object.create(null),
    paths = new Map<string, string>();
  let size = 0;
  for (const id of assetIDs(note)) {
    const a = await api<Asset>("/admin/files/" + id);
    if (!bundle) {
      if (a.visibility !== "public")
        throw Error("包含私有文件，请使用 ZIP 导出");
      paths.set(id, location.origin + "/api/v1/files/" + id + "/bytes");
      continue;
    }
    if (!supported.test(a.name))
      throw Error("暂不支持导出该附件类型 " + a.name);
    size += a.size;
    if (size > limit || paths.size >= 120) throw Error("附件超过打包限制");
    const filename =
      "assets/" +
      (paths.size + 1) +
      "-" +
      a.name.replace(/[^\p{L}\p{N}._-]/gu, "_");
    const blob = await assetBytes(
      "/api/v1/admin/files/" + id + "/bytes",
      20 * MiB,
      new AbortController().signal,
    );
    files[filename] = new Uint8Array(await blob.arrayBuffer());
    paths.set(id, filename);
  }
  const body = replaceRefs(note.body, inspectNote(note.body).refs, (r) => {
    if (!r.url.startsWith("asset:")) return;
    const target = paths.get(r.url.slice(6));
    if (!target) throw Error("附件引用无效");
    return note.body.slice(r.from, r.to).replace(r.url, target);
  });
  const md = serializeNote(note, terms, paths.get(note.cover) || "", body);
  const base = (note.title || "未命名")
    .replace(/[\\/:*?"<>|#[\]]/g, "-")
    .slice(0, 95);
  files[base + ".md"] = strToU8(md);
  const blob = new Blob(
    [bundle ? new Uint8Array(zipSync(files, { level: 0 })) : md],
    { type: bundle ? "application/zip" : "text/markdown" },
  );
  const link = document.createElement("a");
  link.href = URL.createObjectURL(blob);
  link.download = base + (bundle ? ".zip" : ".md");
  link.click();
  setTimeout(() => URL.revokeObjectURL(link.href), 30000);
}

export const projectLimit = 20 * MiB;
export async function projectFiles(file: Blob) {
  if (file.size > projectLimit) throw Error("项目 ZIP 不能超过 20 MiB");
  const buffer = await file.arrayBuffer();
  checkZipDirectory(buffer);
  const files = unpack(new Uint8Array(buffer), () => true);
  const entries = [...files.keys()].filter((path) =>
    path.endsWith("/index.html"),
  );
  const entry = files.has("index.html")
    ? "index.html"
    : entries.sort((a, b) => a.length - b.length)[0];
  if (!entry || !files.get(entry)?.length)
    throw Error("项目中缺少 index.html，请压缩构建输出目录");
  const root = entry.slice(0, -"index.html".length);
  const project = new Map<string, Uint8Array>();
  for (const [path, bytes] of files) {
    if (!path.startsWith(root) || path.includes("//"))
      throw Error("请仅打包 index.html 所在目录的内容");
    if (/\.wasm$/i.test(path) && !WebAssembly.validate(bytes))
      throw Error("无效的 WASM 文件 " + path);
    project.set(path.slice(root.length), bytes);
  }
  return project;
}
