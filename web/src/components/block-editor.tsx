"use client";
import { Popover } from "radix-ui";
import { Check, ChevronDown, Search } from "lucide-react";
import { CopyCode } from "./markdown";
import { blockColors, emptyParagraphs } from "@/lib/headings";
import { defaultUrlTransform } from "react-markdown";
import { useState, useImperativeHandle, type Ref } from "react";
import hljs from "highlight.js/lib/common";
import { common, createLowlight } from "lowlight";
import { createHighlightPlugin } from "prosemirror-highlight";
import { createParser } from "prosemirror-highlight/lowlight";
import {
  BlockNoteEditor,
  BlockNoteSchema,
  defaultBlockSpecs,
  createCodeBlockSpec,
  createExtension,
  type Block,
} from "@blocknote/core";
import {
  useExtensionState,
  useExtension,
  useBlockNoteEditor,
  createReactBlockSpec,
  SideMenuController,
  FormattingToolbarController,
  FormattingToolbar,
  BasicTextStyleButton,
  BlockTypeSelect,
  CreateLinkButton,
  FileDeleteButton,
  FileReplaceButton,
  FileDownloadButton,
  NestBlockButton,
  UnnestBlockButton,
} from "@blocknote/react";
import { zh } from "@blocknote/core/locales";
import { BlockNoteView } from "@blocknote/shadcn";
import { useTheme } from "next-themes";
import { fromMarkdown } from "mdast-util-from-markdown";
import { FilePanelExtension } from "@blocknote/core/extensions";
import { UploadWindow, type UploadKind } from "./real/upload-window";
import { Button } from "./ui/button";
import type { Asset } from "@/lib/api/types";
import "@blocknote/shadcn/style.css";

export type BlockHandle = {
  jump: (offset: number) => void;
  insert: (asset: Asset) => void;
  insertMany: (assets: Asset[], files: File[]) => void;
};
type Props = {
  initial: string;
  editorRef: Ref<BlockHandle>;
  onChange: (s: string) => void;
  onSave: () => void;
  onUpload: (delta: number) => void;
  onFiles: (files: FileList) => void;
};
const lowlight = createLowlight(common);
const highlight = createParser(lowlight);
const languages = hljs.listLanguages().map((id) => {
  const lang = hljs.getLanguage(id)!;
  return {
    id,
    name: lang.name || id,
    keys: [id, lang.name || id, ...(lang.aliases || [])].map((s) =>
      s.toLowerCase(),
    ),
  };
});
function CodeLanguage({
  language,
  change,
}: {
  language: string;
  change: (id: string) => void;
}) {
  const [open, toggle] = useState(false);
  const [term, search] = useState("");
  const selected = languages.find((l) =>
    l.keys.includes(language.toLowerCase()),
  );
  const matches = languages.filter((l) =>
    l.keys.some((k) => k.includes(term.trim().toLowerCase())),
  );
  function choose(id: string) {
    toggle(false);
    change(id);
  }
  return (
    <Popover.Root
      open={open}
      onOpenChange={(next) => {
        toggle(next);
        search("");
      }}
    >
      <Popover.Trigger aria-label="代码语言">
        {selected?.name || language}
        <ChevronDown />
      </Popover.Trigger>
      <Popover.Portal>
        <Popover.Content
          className="code-languages"
          sideOffset={6}
          align="start"
          collisionPadding={10}
          aria-label="选择代码语言"
          onKeyDown={(e) => {
            if (e.key === "ArrowDown" || e.key === "ArrowUp") {
              e.preventDefault();
              const entries = Array.from(
                e.currentTarget.querySelectorAll<HTMLElement>("input,button"),
              );
              const i = entries.indexOf(e.target as HTMLElement);
              entries[
                (i + entries.length + (e.key === "ArrowDown" ? 1 : -1)) %
                  entries.length
              ]?.focus();
            }
          }}
        >
          <label>
            <Search size={15} />
            <input
              aria-label="搜索语言"
              placeholder="搜索语言或别名"
              value={term}
              onChange={(e) => search(e.target.value)}
              onKeyDown={(e) => {
                if (
                  e.key === "Enter" &&
                  !e.nativeEvent.isComposing &&
                  matches.length
                ) {
                  e.preventDefault();
                  choose(
                    (
                      matches.find((l) =>
                        l.keys.includes(term.trim().toLowerCase()),
                      ) || matches[0]
                    ).id,
                  );
                }
              }}
            />
          </label>
          <div>
            {matches.map((l) => (
              <button
                key={l.id}
                type="button"
                aria-pressed={selected === l}
                onClick={() => choose(l.id)}
              >
                {l.name}
                {selected === l && <Check size={15} />}
              </button>
            ))}
            {!matches.length && <p role="status">未找到匹配的语言</p>}
          </div>
        </Popover.Content>
      </Popover.Portal>
    </Popover.Root>
  );
}
const baseCode = createCodeBlockSpec();
const codeView = createReactBlockSpec(baseCode.config, {
  meta: baseCode.implementation.meta,
  render: ({ block, editor, contentRef }) => (
    <>
      <div contentEditable={false} className="codebar">
        <CodeLanguage
          language={block.props.language}
          change={(language) =>
            editor.updateBlock(block.id, { props: { language } })
          }
        />
        <CopyCode
          read={() =>
            editor
              .getBlock(block.id)!
              .content.map((t) => t.text)
              .join("")
          }
        />
      </div>
      <pre>
        <code ref={contentRef} />
      </pre>
    </>
  ),
})();
const schema = BlockNoteSchema.create({
  blockSpecs: {
    ...defaultBlockSpecs,
    codeBlock: {
      ...baseCode,
      implementation: {
        ...baseCode.implementation,
        render: codeView.implementation.render,
      },
    },
  },
});
const assetURL = /^asset:([\w-]+)$/;
const resolve = (s: string) =>
  s.replace(assetURL, "/api/v1/admin/files/$1/bytes");
function fingerprint(block: Block) {
  return JSON.stringify(block);
}
function markdown(editor: BlockNoteEditor, blocks: Block[]) {
  const first = blocks[0];
  if (first.type === "audio" || first.type === "video")
    return editor
      .blocksToMarkdownLossy([
        {
          type: "file",
          props: { url: first.props.url, name: first.props.name || first.type },
        },
      ])
      .trimEnd();
  let result = editor.blocksToMarkdownLossy(blocks).replace(/\n$/, "");
  if (first.type === "paragraph" && !first.children.length) {
    const start = first.content[0],
      end = first.content.at(-1);
    const prefix =
      start?.type === "text" ? start.text.match(/^ +/)?.[0] || "" : "";
    const suffix = end?.type === "text" ? end.text.match(/ +$/)?.[0] || "" : "";
    // Markdown ignores edge spaces and interprets indentation as code.
    // 用字符实体保存段落边缘空格，避免缩进被解析成代码。
    if (prefix || suffix) {
      result = result.trim();
      result =
        "&#32;".repeat(prefix.length) +
        result +
        (result ? "&#32;".repeat(suffix.length) : "");
    }
  }
  if (blocks[0].type === "codeBlock") return result;
  return result
    .replace(/\\\[\\\[([^\n]+?)\\\]\\\]/g, "[[$1]]")
    .replace(/^(> *)\\\[!(\w+)\\\]/gm, "$1[!$2]");
}

// Keep source slices for unchanged blocks, including Obsidian syntax and list markers.
// 未改动的块沿用原文，保留 Obsidian 语法及列表标记。
function createDocument({ initial }: Props) {
  const editor = BlockNoteEditor.create({
    dictionary: zh,
    schema,
    extensions: [
      createExtension({
        key: "codeHighlight",
        prosemirrorPlugins: [
          createHighlightPlugin({
            nodeTypes: ["codeBlock"],
            parser: (options) =>
              options.language && lowlight.registered(options.language)
                ? highlight(options)
                : [],
          }),
        ],
      }),
    ],
    links: {
      isValidLink: (href) =>
        assetURL.test(href) || defaultUrlTransform(href) !== "",
    },
    resolveFileUrl: async (url): Promise<string> => {
      if (!assetURL.test(url)) return url;
      let image = false;
      editor.forEachBlock((block) => {
        image = block.type === "image" && block.props.url === url;
        return !image;
      });
      return resolve(url) + (image ? "?thumb=1600" : "");
    },
  });
  const groups = new Map<
    string,
    { raw: string; keys: string[]; gap: string }
  >();
  const source = fromMarkdown(initial).children;
  const chunks: Block[][] = [];
  let last = 0;
  const pending: { raw: string; gap: string; count: number }[] = [];
  let marker: number | undefined;
  let colors: string[][] | undefined;
  function splitGap(to: number, trailing = false) {
    const gap = initial.slice(last, to);
    const breaks = Array.from(
      gap.matchAll(/\r\n?|\n/g),
      (m) => m.index + m[0].length,
    );
    const leading = !chunks.length;
    const count = emptyParagraphs(breaks.length, leading, trailing);
    if (!count) return gap;
    const blank = editor.tryParseMarkdownToBlocks("text")[0];
    let start = 0;
    for (let n = 0; n < count; n++) {
      const end =
        leading && n === 0 ? 0 : breaks[(n + (leading ? 0 : 1)) * 2 - 1];
      chunks.push([
        { ...blank, id: crypto.randomUUID(), content: [] } as Block,
      ]);
      pending.push({ raw: "", gap: gap.slice(start, end), count: 1 });
      start = end;
    }
    return gap.slice(start);
  }
  for (const [i, node] of source.entries()) {
    const from = node.position!.start.offset!,
      to = node.position!.end.offset!;
    const raw = initial.slice(from, to);
    if (
      node.type === "html" &&
      source[i + 1] &&
      source[i + 1].type !== "html" &&
      (colors = blockColors(raw))
    ) {
      marker = from;
      continue;
    }
    let blocks = editor.tryParseMarkdownToBlocks(raw);
    if (!blocks.length || ["html", "definition"].includes(node.type)) {
      blocks = editor.tryParseMarkdownToBlocks("text");
      blocks[0].content = [{ type: "text", text: raw, styles: {} }];
    }
    if (node.type === "paragraph" && blocks[0].type === "paragraph") {
      const content = blocks[0].content;
      const first = content[0],
        end = content.at(-1);
      if (first?.type === "text" && raw.startsWith("&#32;"))
        first.text = first.text.replace(/^(?:&#32;)+/, (m) =>
          " ".repeat(m.length / 5),
        );
      if (end?.type === "text" && raw.endsWith("&#32;"))
        end.text = end.text.replace(/(?:&#32;)+$/, (m) =>
          " ".repeat(m.length / 5),
        );
    }
    if (colors) {
      let n = 0;
      function apply(items: Block[]) {
        for (const block of items) {
          const pair = colors?.[n++];
          if (pair) {
            if ("textColor" in block.props)
              Object.assign(block.props, { textColor: pair[0] });
            if ("backgroundColor" in block.props)
              Object.assign(block.props, { backgroundColor: pair[1] });
          }
          apply(block.children);
        }
      }
      apply(blocks);
    }

    pending.push({
      raw: initial.slice(marker ?? from, to),
      gap: splitGap(marker ?? from),
      count: blocks.length,
    });
    chunks.push(blocks);
    marker = undefined;
    colors = undefined;
    last = to;
  }
  const suffix = splitGap(initial.length, true);
  if (chunks.length)
    editor.transact((tr) => {
      tr.setMeta("addToHistory", false);
      editor.replaceBlocks(editor.document, chunks.flat());
    });
  const original = editor.document;
  let index = 0;
  for (const { raw, gap, count } of pending) {
    const blocks = original.slice(index, index + count);
    groups.set(blocks[0].id, { raw, gap, keys: blocks.map(fingerprint) });
    index += count;
  }
  let offsets = new Map<string, number>();
  function serialize() {
    const blocks = editor.document;
    const positions = new Map<string, number>();
    let body = "";
    for (let i = 0; i < blocks.length;) {
      const block = blocks[i],
        group = groups.get(block.id);
      const unchanged = group?.keys.every(
        (key, j) => blocks[i + j] && fingerprint(blocks[i + j]) === key,
      );
      let end = i + 1,
        part: string;
      if (unchanged && group) {
        end = i + group.keys.length;
        part = group.raw;
      } else {
        if (block.type.endsWith("ListItem"))
          while (end < blocks.length && blocks[end].type === block.type) end++;
        const changed = blocks.slice(i, end);
        part = markdown(editor, changed);
        const palette: string[] = [];
        function collect(items: Block[]) {
          for (const { props, children } of items) {
            palette.push(
              ("textColor" in props ? props.textColor : "default") +
                ":" +
                ("backgroundColor" in props
                  ? props.backgroundColor
                  : "default"),
            );
            collect(children);
          }
        }
        collect(changed);
        if (part && palette.some((v) => v !== "default:default"))
          part = "<!--kc-color:" + palette.join(",") + "-->\n" + part;
      }
      if (
        i > 0 &&
        (part ||
          group ||
          i < blocks.length - 1 ||
          blocks[i - 1].type === "paragraph")
      )
        body += group?.gap || "\n\n";
      if (i === 0 && group && block.id === original[0]?.id) body += group.gap;
      for (let j = i; j < end; j++) positions.set(blocks[j].id, body.length);
      body += part;
      i = end;
    }
    offsets = positions;
    return body + suffix;
  }
  serialize();
  return { editor, serialize, offsets: () => offsets };
}
// Only expose formatting that survives Markdown persistence.
// 浮动工具栏只提供 Markdown 可保存的格式。
function MarkdownToolbar() {
  return (
    <FormattingToolbar>
      <BlockTypeSelect />
      <FileReplaceButton />
      <FileDownloadButton />
      <FileDeleteButton />
      {(["bold", "italic", "strike", "code"] as const).map((style) => (
        <BasicTextStyleButton key={style} basicTextStyle={style} />
      ))}
      <CreateLinkButton />
      <NestBlockButton />
      <UnnestBlockButton />
    </FormattingToolbar>
  );
}
function insertReference(
  editor: BlockNoteEditor,
  name: string,
  url: string,
  image: boolean,
) {
  if (image) {
    const current = editor.getTextCursorPosition().block;
    const picture = { type: "image" as const, props: { url, name } };
    if (
      current.type === "paragraph" &&
      !current.content.length &&
      !current.children.length
    ) {
      const { insertedBlocks } = editor.replaceBlocks(
        [current],
        [picture, { type: "paragraph" }],
      );
      editor.setTextCursorPosition(insertedBlocks[1], "start");
    } else editor.insertBlocks([picture], current, "after");
  } else
    editor.insertInlineContent([{ type: "link", href: url, content: name }]);
  editor.focus();
}

function mediaBlock(asset: Asset, type: UploadKind) {
  return { type, props: { name: asset.name, url: "asset:" + asset.id } };
}
function BlockUpload({ onUpload }: Pick<Props, "onUpload">) {
  const editor = useBlockNoteEditor();
  const panel = useExtension(FilePanelExtension);
  const id = useExtensionState(FilePanelExtension);
  const block = id && editor.getBlock(id);
  if (!id || !block || !("url" in block.props)) return null;
  const type = block.type;
  if (
    type !== "audio" &&
    type !== "image" &&
    type !== "video" &&
    type !== "file"
  )
    return null;
  return (
    <UploadWindow
      key={id}
      kind={type}
      single={!!block.props.url}
      onBusy={(busy) => onUpload(busy ? 1 : -1)}
      onClose={() => panel.closeMenu()}
      onSaved={(assets) => {
        if (!editor.getBlock(id)) return;
        editor.updateBlock(id, mediaBlock(assets[0], type));
        if (assets.length > 1)
          editor.insertBlocks(
            assets.slice(1).map((a) => mediaBlock(a, type)),
            id,
            "after",
          );
      }}
    >
      <form
        className="flex gap-2 border-t pt-4"
        onSubmit={(e) => {
          e.preventDefault();
          const url = new URL(String(new FormData(e.currentTarget).get("url")));
          if (
            !["https:", "http:"].includes(url.protocol) ||
            !editor.getBlock(id)
          )
            return;
          editor.updateBlock(id, {
            props: {
              url: url.href,
              name: url.pathname.split("/").pop() || url.hostname,
            },
          });
          panel.closeMenu();
        }}
      >
        <input
          name="url"
          type="url"
          required
          pattern="https?://.+"
          aria-label="嵌入链接"
          placeholder="https://"
          className="min-w-0 flex-1 rounded-lg border px-3 text-sm"
        />
        <Button variant="outline" type="submit">
          嵌入链接
        </Button>
      </form>
    </UploadWindow>
  );
}
export default function BlockEditor(props: Props) {
  const { resolvedTheme } = useTheme();
  const [doc] = useState(() => {
    try {
      return createDocument(props);
    } catch {
      return null;
    }
  });
  const editor = doc?.editor;
  useImperativeHandle(
    props.editorRef,
    () => ({
      jump(offset) {
        if (!doc || !editor) return;
        const id = Array.from(doc.offsets())
          .filter(([, n]) => n <= offset)
          .at(-1)?.[0];
        if (!id) return;
        editor.setTextCursorPosition(id, "start");
        editor.domElement
          ?.querySelector('[data-id="' + id + '"]')
          ?.scrollIntoView({ block: "center" });
      },
      insertMany(assets, files) {
        if (!editor) return;
        const current = editor.getTextCursorPosition().block;
        const items = assets.map((a, index) => {
          const mime = files[index].type || a.mime;
          return mediaBlock(
            a,
            a.kind === "image"
              ? "image"
              : mime.startsWith("audio/")
                ? "audio"
                : mime.startsWith("video/")
                  ? "video"
                  : "file",
          );
        });
        if (
          current.type === "paragraph" &&
          !current.content.length &&
          !current.children.length
        )
          editor.replaceBlocks([current], [...items, { type: "paragraph" }]);
        else editor.insertBlocks(items, current, "after");
      },
      insert(asset) {
        if (!editor) return;
        insertReference(
          editor,
          asset.name,
          "asset:" + asset.id,
          asset.kind === "image",
        );
      },
    }),
    [doc, editor],
  );
  if (!doc || !editor)
    return (
      <p role="alert">
        这篇文章无法转换为块，请切换到 Markdown 源码继续编辑。原文已保留。
      </p>
    );
  return (
    <div
      className="block-paper"
      onDropCapture={(e) => {
        if (
          !e.dataTransfer.files.length ||
          !(e.target instanceof Element && e.target.closest(".bn-editor"))
        )
          return;
        e.preventDefault();
        e.stopPropagation();
        props.onFiles(e.dataTransfer.files);
      }}
      onPasteCapture={(e) => {
        if (!(e.target instanceof Element && e.target.closest(".bn-editor")))
          return;
        if (e.clipboardData.files.length) {
          e.preventDefault();
          e.stopPropagation();
          props.onFiles(e.clipboardData.files);
          return;
        }
        const match = /^(!?)\[([^\]\r\n]*)\]\((asset:[\w-]+)\)$/.exec(
          e.clipboardData.getData("text/plain").trim(),
        );
        if (!match || editor.getTextCursorPosition().block.type === "codeBlock")
          return;
        e.preventDefault();
        e.stopPropagation();
        insertReference(editor, match[2] || "附件", match[3], !!match[1]);
      }}
      onKeyDownCapture={(e) => {
        if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "s") {
          e.preventDefault();
          props.onSave();
        }
      }}
    >
      <BlockNoteView
        editor={editor}
        theme={resolvedTheme === "dark" ? "dark" : "light"}
        filePanel={false}
        sideMenu={false}
        formattingToolbar={false}
        onChange={() => props.onChange(doc.serialize())}
      >
        <BlockUpload onUpload={props.onUpload} />
        <SideMenuController
          floatingUIOptions={{
            useFloatingOptions: {
              middleware: [
                {
                  name: "firstLine",
                  fn({ elements, rects, y, x }) {
                    const el = elements.reference;
                    const root = el instanceof Element ? el : el.contextElement;
                    const body = root?.matches(".bn-block-content")
                      ? root
                      : root?.querySelector(".bn-block-content");
                    if (!body) return {};
                    // Align controls to the first text line or the visible non-text control.
                    // 文本块对齐首行，媒体、表格和分隔线对齐实际控件。
                    const target =
                      body.querySelector(
                        ".bn-add-file-button, .bn-file-name-with-icon, audio, tr, .bn-inline-content, pre, hr",
                      ) ?? body;
                    const box = target.getBoundingClientRect();
                    const style = getComputedStyle(target);
                    const line = parseFloat(style.lineHeight);
                    const text =
                      target.matches(".bn-inline-content,pre") && line;
                    const center = text
                      ? parseFloat(style.paddingTop) +
                        parseFloat(style.borderTopWidth) +
                        line / 2
                      : Math.min(box.height / 2, 32);
                    return {
                      x: x - 5,
                      y:
                        y +
                        box.top -
                        el.getBoundingClientRect().top +
                        center -
                        rects.floating.height / 2,
                    };
                  },
                },
              ],
            },
          }}
        />
        <FormattingToolbarController formattingToolbar={MarkdownToolbar} />
      </BlockNoteView>
    </div>
  );
}
