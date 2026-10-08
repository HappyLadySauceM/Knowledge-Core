"use client";
import { useEffect, useRef, useImperativeHandle, type Ref } from "react";
import { EditorState } from "@codemirror/state";
import {
  EditorView,
  keymap,
  lineNumbers,
  highlightActiveLine,
} from "@codemirror/view";
import { defaultKeymap, history, historyKeymap } from "@codemirror/commands";
import { markdown } from "@codemirror/lang-markdown";
import { HighlightStyle, syntaxHighlighting } from "@codemirror/language";
import { tags } from "@lezer/highlight";

// Keep the CodeMirror instance stable while the React form owns the text; external resets replace only changed content.
// 保持 CodeMirror 实例稳定，由 React 表单拥有文本；外部重置只替换变化内容。
export type EditorHandle = { insert: (before: string, after?: string) => void };
export default function MarkdownEditor({
  value,
  onChange,
  onSave,
  editorRef,
}: {
  value: string;
  onChange: (value: string) => void;
  onSave: () => void;
  editorRef: Ref<EditorHandle>;
}) {
  const host = useRef<HTMLDivElement>(null),
    view = useRef<EditorView | null>(null),
    callbacks = useRef({ onChange, onSave });
  useEffect(() => {
    callbacks.current = { onChange, onSave };
  }, [onChange, onSave]);
  useImperativeHandle(
    editorRef,
    () => ({
      insert: (before, after = "") => {
        const editor = view.current;
        if (!editor) return;
        const selection = editor.state.selection.main;
        const text =
          editor.state.sliceDoc(selection.from, selection.to) || "内容";
        editor.dispatch({
          changes: {
            from: selection.from,
            to: selection.to,
            insert: before + text + after,
          },
          selection: {
            anchor: selection.from + before.length,
            head: selection.from + before.length + text.length,
          },
        });
        editor.focus();
      },
    }),
    [],
  );
  useEffect(() => {
    if (!host.current) return;
    const editor = new EditorView({
      parent: host.current,
      state: EditorState.create({
        doc: "",
        extensions: [
          lineNumbers(),
          history(),
          highlightActiveLine(),
          markdown(),
          syntaxHighlighting(
            HighlightStyle.define([
              { tag: tags.heading, class: "cm-token-heading" },
              { tag: [tags.link, tags.url], class: "cm-token-link" },
              { tag: tags.strong, class: "cm-token-strong" },
              { tag: tags.emphasis, class: "cm-token-emphasis" },
              { tag: tags.quote, class: "cm-token-quote" },
              { tag: tags.monospace, class: "cm-token-code" },
            ]),
          ),
          EditorView.lineWrapping,
          EditorView.contentAttributes.of({
            "aria-label": "Markdown 正文",
            role: "textbox",
            "aria-multiline": "true",
            tabindex: "0",
          }),
          keymap.of([
            {
              key: "Mod-s",
              run: () => {
                callbacks.current.onSave();
                return true;
              },
            },
            ...defaultKeymap,
            ...historyKeymap,
          ]),
          EditorView.updateListener.of((update) => {
            if (update.docChanged)
              callbacks.current.onChange(update.state.doc.toString());
          }),
          EditorView.theme({
            "&": { height: "100%" },
            ".cm-scroller": { overflow: "auto" },
            ".cm-content": { padding: "20px 16px", minHeight: "420px" },
            ".cm-focused": { outline: "none" },
          }),
        ],
      }),
    });
    editor.scrollDOM.tabIndex = 0;
    editor.scrollDOM.setAttribute("role", "region");
    editor.scrollDOM.setAttribute("aria-label", "正文滚动区域");
    view.current = editor;
    return () => {
      editor.destroy();
      view.current = null;
    };
  }, []);
  useEffect(() => {
    const editor = view.current;
    if (editor && editor.state.doc.toString() !== value) {
      editor.dispatch({
        changes: { from: 0, to: editor.state.doc.length, insert: value },
      });
    }
  }, [value]);
  return <div ref={host} className="min-h-0 min-w-0 flex-1" />;
}
