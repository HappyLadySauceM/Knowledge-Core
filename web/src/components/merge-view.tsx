"use client";
import { useEffect, useRef } from "react";
import { EditorState } from "@codemirror/state";
import { EditorView } from "@codemirror/view";
import { MergeView, unifiedMergeView } from "@codemirror/merge";
import { markdown } from "@codemirror/lang-markdown";

export default function ProposalDiff({
  before,
  after,
}: {
  before: string;
  after: string;
}) {
  const host = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (!host.current) return;
    const target = host.current,
      media = window.matchMedia("(min-width: 768px)");
    let instance: MergeView | EditorView;
    const readonly = [
      EditorState.readOnly.of(true),
      EditorView.editable.of(false),
      EditorView.lineWrapping,
      markdown(),
      EditorView.contentAttributes.of({
        "aria-label": "只读版本差异正文",
        "aria-readonly": "true",
      }),
    ];
    function mount() {
      instance?.destroy();
      target.replaceChildren();
      instance = media.matches
        ? new MergeView({
            parent: target,
            a: { doc: before, extensions: readonly },
            b: { doc: after, extensions: readonly },
            highlightChanges: true,
            gutter: true,
          })
        : new EditorView({
            parent: target,
            doc: after,
            extensions: [
              ...readonly,
              unifiedMergeView({ original: before, mergeControls: false }),
            ],
          });
      const editors =
        instance instanceof MergeView ? [instance.a, instance.b] : [instance];
      for (const editor of editors) {
        editor.scrollDOM.tabIndex = 0;
        editor.scrollDOM.setAttribute("role", "region");
        editor.scrollDOM.setAttribute("aria-label", "只读差异滚动区域");
      }
    }
    mount();
    media.addEventListener("change", mount);
    return () => {
      media.removeEventListener("change", mount);
      instance.destroy();
    };
  }, [before, after]);
  return (
    <div
      ref={host}
      aria-label="提案版本差异"
      className="min-w-0 overflow-hidden text-sm"
    />
  );
}
