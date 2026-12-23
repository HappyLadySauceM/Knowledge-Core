import { zipSync, strToU8 } from "fflate";
import { api, assetBytes } from "./api/client";
import type { Article, Asset, Term } from "./api/types";
import {
  assetIDs,
  checkPath,
  draft,
  parseNote,
  serializeNote,
  supported,
  unpack,
  uploadNoteAsset,
} from "./notebook";
import {
  inspectNote,
  headingID,
  replaceRefs,
  resourceLink,
  wikiTarget,
} from "./headings";

type Origin = {
  path: string;
  assets: Record<string, string>;
  links: [string, string][];
};
export function originOf(post: Article): Origin | undefined {
  return JSON.parse(post.properties || "{}").__kcVault;
}
const max = 100 * 1024 * 1024;
const markdown = /\.md$/i;
function resolvePath(
  from: string,
  raw: string,
  files: Map<string, Uint8Array>,
  names: Map<string, string | null>,
) {
  if (!raw || /^(?:[a-z][\w+.-]*:|#|\/\/)/i.test(raw)) return;
  let key = raw.split("#")[0];
  try {
    key = decodeURIComponent(key);
  } catch {
    return;
  }
  key = key.normalize("NFC");
  const dirs = key.startsWith("/") ? [] : from.split("/").slice(0, -1);
  for (const part of key.split("/")) {
    if (!part || part === ".") continue;
    if (part === "..") {
      if (!dirs.length) return;
      dirs.pop();
    } else dirs.push(part);
  }
  for (const path of [dirs.join("/"), key.replace(/^\//, "")]) {
    if (files.has(path)) return path;
    if (files.has(path + ".md")) return path + ".md";
  }
  return names.get(key) ?? undefined;
}
export function planVault(files: Map<string, Uint8Array>, posts: Article[]) {
  const names = new Map<string, string | null>(),
    notes = new Map<string, ReturnType<typeof parseNote>>(),
    slugs = new Map<string, string>(),
    missing = new Set<string>();
  const used = new Set(posts.map((p) => p.slug));
  function add(key: string, path: string) {
    names.set(key, names.has(key) && names.get(key) !== path ? null : path);
  }
  for (const [path, data] of files) {
    checkPath(path);
    const name = path.split("/").pop()!;
    add(name, path);
    const parts = path.split("/");
    for (let i = 1; i < parts.length - 1; i++) {
      const suffix = parts.slice(i).join("/");
      add(suffix, path);
      if (markdown.test(path)) add(suffix.replace(markdown, ""), path);
    }
    if (!markdown.test(path)) continue;
    if (data.length > 600 * 1024) throw Error(path + " 文件过大");
    const parsed = parseNote(
      new TextDecoder("utf8", { fatal: true }).decode(data),
      path,
    );
    const { note } = parsed;
    add(name.replace(markdown, ""), path);
    add(note.title, path);
    const aliases = JSON.parse(note.properties).aliases;
    for (const alias of Array.isArray(aliases) ? aliases : [aliases])
      if (typeof alias === "string") add(alias, path);
    if (used.has(note.slug) || !/^[a-z0-9][a-z0-9-]{0,99}$/.test(note.slug))
      note.slug = "post-" + crypto.randomUUID();
    used.add(note.slug);
    slugs.set(path, note.slug);
    notes.set(path, parsed);
  }
  if (!notes.size) throw Error("未找到 Markdown 笔记");
  const resolve = (path: string, url: string) =>
    resolvePath(path, url, files, names);
  for (const [path, { refs, note }] of notes)
    for (const url of [note.cover, ...refs.map((r) => r.url)]) {
      if (
        url &&
        !/^(?:[a-z][\w+.-]*:|#|\/posts\/|\/\/)/i.test(url) &&
        !resolve(path, url)
      )
        missing.add(path + " → " + url);
    }
  return { notes, files, slugs, resolve, missing: [...missing] };
}
export async function readVault(file: File, posts: Article[]) {
  if (file.size > max || !file.name.toLowerCase().endsWith(".zip"))
    throw Error("请选择 100 MiB 以内的 ZIP");
  return planVault(unpack(new Uint8Array(await file.arrayBuffer())), posts);
}
type Plan = ReturnType<typeof planVault>;
type Progress = (msg: string) => void;
export async function importVault(
  plan: Plan,
  terms: Term[],
  create: (kind: Term["kind"], name: string) => Promise<string>,
  progress: Progress,
) {
  const { notes, files, resolve, slugs } = plan;
  const ids = new Map<string, string>(),
    unused = new Set<string>();
  const known = [...terms];
  async function term(kind: Term["kind"], name: string) {
    if (!name) return "";
    const found = known.find(
      (t) => t.kind === kind && (t.name === name || t.slug === name),
    );
    if (found) return found.slug;
    const slug = await create(kind, name);
    known.push({ kind, name, slug } as Term);
    return slug;
  }
  for (const [path, data] of files) {
    if (notes.has(path)) continue;
    progress("上传附件 · " + path);
    const asset = await uploadNoteAsset(
      new File([new Uint8Array(data)], path.split("/").pop()!),
    );
    ids.set(path, asset.id);
    unused.add(path);
  }
  const drafts = [];
  for (const [path, { note, refs, labels }] of notes) {
    const origin: Origin = { path, assets: {}, links: [] };
    function asset(target?: string) {
      if (!target) return "";
      const id = ids.get(target);
      if (!id) return "";
      unused.delete(target);
      origin.assets[id] = target;
      return id;
    }
    const cover = asset(resolve(path, note.cover));
    const body = replaceRefs(note.body, refs, (r) => {
      const target = resolve(path, r.url);
      if (!target) return;
      const fragment = r.url.split("#")[1];
      const dest = slugs.has(target)
        ? "/posts/" +
          slugs.get(target) +
          (fragment ? "#" + headingID(fragment) : "")
        : "asset:" + asset(target);
      const original = note.body.slice(r.from, r.to);
      const converted =
        original.startsWith("[") && original.includes("]:") && !r.wiki
          ? original.replace(r.url, dest)
          : resourceLink(
              {
                ...r,
                image: r.image && /\.(png|gif|jpe?g|webp)$/i.test(target),
              },
              dest,
            );
      origin.links.push([converted, original]);
      return converted;
    });
    drafts.push({ note, labels, body, cover, origin });
  }
  const rows = drafts.map(({ note, labels, body, cover, origin }, i) => {
    if (!i) for (const path of unused) origin.assets[ids.get(path)!] = path;
    const properties = JSON.stringify({
      ...JSON.parse(note.properties),
      __kcVault: origin,
    });
    if (strToU8(properties).length > 65536 || strToU8(body).length > 512 * 1024)
      throw Error(origin.path + " 转换后的正文或属性过大");
    return { value: { ...note, body, cover, properties }, labels };
  });
  let done = 0;
  for (const { value, labels } of rows) {
    progress("已导入 " + done + " / " + rows.length + " · " + value.title);
    const category = await term("categories", value.category),
      tags = new Set<string>();
    for (const label of labels) tags.add(await term("tags", label));
    await api("/admin/articles", {
      method: "POST",
      body: { ...value, category, tags: [...tags], expected_revision: 0 },
    });
    done++;
  }
  return done;
}
function relative(from: string, to: string) {
  const base = from.split("/").slice(0, -1),
    parts = to.split("/");
  while (base.length && base[0] === parts[0]) {
    base.shift();
    parts.shift();
  }
  return "../".repeat(base.length) + parts.map(encodeURIComponent).join("/");
}
export async function exportVault(
  posts: Article[],
  terms: Term[],
  progress: Progress,
) {
  const files: Record<string, Uint8Array> = Object.create(null),
    paths = new Map<string, string>(),
    bySlug = new Map<string, string | null>(),
    media = new Map<string, string>(),
    taken = new Set<string>();
  let bytes = 0;
  function allocate(path: string) {
    checkPath(path);
    if (!markdown.test(path) && !supported.test(path))
      throw Error("笔记库路径无效");
    let dest = path,
      n = 1;
    while (taken.has(dest))
      dest = path.replace(
        /(\.[^./]+)$/,
        () => "-" + ++n + path.slice(path.lastIndexOf(".")),
      );
    taken.add(dest);
    return dest;
  }
  function put(path: string, data: Uint8Array) {
    bytes += data.length;
    if (bytes > max || taken.size > 4096)
      throw Error("导出超出 100 MiB 或 4096 个条目的限制");
    files[path] = data;
  }
  for (const p of posts) {
    const origin = originOf(p);
    const fallback =
      (p.title
        .replace(/[\\/:*?"<>|#[\]\p{Cc}]/gu, "-")
        .replace(/^\.+/, "")
        .slice(0, 95) || p.slug) + ".md";
    const filename = allocate(origin?.path || fallback);
    paths.set(p.id, filename);
    bySlug.set(p.slug, bySlug.has(p.slug) ? null : filename);
    for (const [id, path] of Object.entries(origin?.assets || {}))
      if (!media.has(id)) media.set(id, allocate(path));
  }
  for (const p of posts)
    for (const id of assetIDs(draft(p)))
      if (!media.has(id)) {
        const a = await api<Asset>("/admin/files/" + encodeURIComponent(id));
        if (!supported.test(a.name)) throw Error("不支持的附件 " + a.name);
        media.set(id, allocate("assets/" + a.name));
      }
  for (const [id, path] of media) {
    if (!/^[\w-]+$/.test(id) || !supported.test(path))
      throw Error("附件信息无效");
    progress("读取附件 · " + path);
    const data = await assetBytes(
      "/api/v1/admin/files/" + id + "/bytes",
      20 * 1024 * 1024,
      new AbortController().signal,
    );
    put(path, new Uint8Array(await data.arrayBuffer()));
  }
  const unchanged = posts.every(
    (a) => !originOf(a) || originOf(a)?.path === paths.get(a.id),
  );
  for (const p of posts) {
    const path = paths.get(p.id)!,
      origin = originOf(p);
    const links = new Map(origin?.links);
    const body = replaceRefs(p.body, inspectNote(p.body).refs, (r) => {
      const raw = p.body.slice(r.from, r.to);
      const url = r.wiki ? wikiTarget(r.url, posts) : r.url;
      if (!url) return;
      const [href, fragment] = url.split("#");
      const dest = href.startsWith("asset:")
        ? media.get(href.slice(6))
        : href.startsWith("/posts/")
          ? bySlug.get(href.slice(7))
          : undefined;
      if (!dest) return;
      if (
        links.has(raw) &&
        path === origin?.path &&
        unchanged &&
        Object.entries(origin.assets).every(([id, v]) => media.get(id) === v)
      )
        return links.get(raw);
      const target =
        relative(path, dest) +
        (fragment ? "#" + fragment.replace(/^section-/, "") : "");
      return r.wiki ? resourceLink(r, target) : raw.replace(r.url, target);
    });
    const cover = media.get(p.cover);
    put(
      path,
      strToU8(
        serializeNote(
          draft(p),
          terms,
          cover ? relative(path, cover) : "",
          body,
        ),
      ),
    );
  }
  const zip = zipSync(files, { level: 0 });
  if (zip.length > max) throw Error("导出超过 100 MiB");
  const link = document.createElement("a");
  link.href = URL.createObjectURL(
    new Blob([new Uint8Array(zip)], { type: "application/zip" }),
  );
  link.download = "Obsidian.zip";
  link.click();
  setTimeout(() => URL.revokeObjectURL(link.href), 30000);
}

export async function allArticles() {
  const result: Article[] = [];
  for (;;) {
    const rows = await api<Article[]>(
      "/admin/articles?sort=title&limit=100&offset=" + result.length,
    );
    result.push(...rows);
    if (rows.length < 100) return result;
  }
}
