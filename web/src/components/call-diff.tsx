"use client";

import {
  useCallback,
  useMemo,
  useState,
  useId,
  useLayoutEffect,
  useRef,
} from "react";
import { diffChars, diffLines } from "diff";
import {
  ChevronsUpDown,
  ChevronsDownUp,
  FileCode2,
  FileText,
  FoldVertical,
  ChevronUp,
  ChevronDown,
  Columns2,
  Rows2,
  List,
  Maximize2,
  Minimize2,
} from "lucide-react";

export type Change = {
  Field: string;
  Before: string;
  After: string;
  FullText?: boolean;
};

type Block = {
  kind: "add" | "remove" | "context";
  lines: string[];
  old: number;
  next: number;
  unterminated: boolean;
};

function compare(before: string, after: string) {
  const parts = diffLines(before, after, { timeout: 180, maxEditLength: 2000 });
  const chunks = parts ?? [
    { removed: true, added: false, value: before },
    { removed: false, added: true, value: after },
  ];
  const blocks: Block[] = [];
  let old = 1,
    next = 1,
    added = 0,
    removed = 0;
  for (const chunk of chunks) {
    if (!chunk.value) continue;
    const lines = chunk.value.split("\n");
    const unterminated = lines.at(-1) !== "";
    if (!unterminated) lines.pop();
    blocks.push({
      kind: chunk.added ? "add" : chunk.removed ? "remove" : "context",
      lines,
      old,
      next,
      unterminated,
    });
    if (!chunk.added) old += lines.length;
    if (!chunk.removed) next += lines.length;
    if (chunk.added) added += lines.length;
    if (chunk.removed) removed += lines.length;
  }
  return { blocks, added, removed, coarse: !parts };
}

function highlight(line: string, other: string | undefined, added: boolean) {
  if (!other || !line || line.length + other.length > 8000) return line;
  const parts = diffChars(added ? other : line, added ? line : other, {
    maxEditLength: 96,
    timeout: 5,
  });
  if (!parts) return line;
  return parts.map((part, i) => {
    if (added ? part.removed : part.added) return null;
    return part.added || part.removed ? (
      <mark key={i}>{part.value}</mark>
    ) : (
      part.value
    );
  });
}

const pageSize = 300;
const layouts = [
  ["unified", "单列", List],
  ["columns", "左右对比", Columns2],
  ["rows", "上下对比", Rows2],
] as const;
type Layout = (typeof layouts)[number][0];

type Group = {
  left?: Block;
  right?: Block;
  offset: number;
  length: number;
  hunk?: number;
};

// A replacement is one stop. Both panes use the same offsets even when one side is shorter.
// 相邻的删除与新增算作一处修改，按较长一侧的行数定位两栏。
function align(blocks: Block[]) {
  const groups: Group[] = [],
    stops: number[] = [];
  let total = 0;
  for (let i = 0; i < blocks.length; i++) {
    const block = blocks[i];
    const same = block.kind === "context";
    const left = block.kind === "add" ? undefined : block;
    const right =
      block.kind !== "remove"
        ? block
        : blocks[i + 1]?.kind === "add"
          ? blocks[++i]
          : undefined;
    const length = Math.max(left?.lines.length ?? 0, right?.lines.length ?? 0);
    groups.push({
      left,
      right,
      offset: total,
      length,
      hunk: same ? undefined : stops.length,
    });
    if (!same) stops.push(total);
    total += length;
  }
  return { groups, stops, total };
}

type Side = "left" | "right" | "both";
function renderLines(
  groups: Group[],
  side: Side,
  page: number,
  expand: (offset: number) => void,
) {
  const rows = [];
  let inlineBudget = 32;
  const compact = page < 0;
  for (const [index, group] of groups.entries()) {
    const { left, right, length, offset, hunk } = group;
    const same = hunk === undefined;
    const start = compact ? 0 : Math.max(0, page * pageSize - offset);
    const end = compact
      ? length
      : Math.min(length, (page + 1) * pageSize - offset);
    if (end <= start) continue;
    const head = same ? (index === 0 ? 0 : 3) : 10;
    const tail = same ? (index === groups.length - 1 ? 0 : 3) : 2;
    const parts =
      side === "both" ? (same ? [left] : [left, right]) : [group[side]];
    for (const block of parts) {
      if (!block && side === "both") continue;
      const limit = side === "both" ? Math.min(end, block!.lines.length) : end;
      for (let i = start; i < limit; i++) {
        const key = (block?.kind ?? "blank") + (offset + i);
        if (compact && i === head && limit > head + tail + 1) {
          const target = offset + i;
          rows.push(
            <button
              className="diff-gap"
              key={key}
              onClick={() => expand(target)}
            >
              <FoldVertical size={13} />
              展开 {limit - head - tail} 行{same ? "未修改内容" : "变更"}
            </button>,
          );
          i = limit - tail - 1;
          continue;
        }
        const value = block?.lines[i];
        if (!block || value === undefined) {
          rows.push(
            <div
              className="diff-line blank"
              data-hunk={hunk}
              key={key}
              aria-hidden="true"
            />,
          );
          continue;
        }
        const add = block.kind === "add",
          remove = block.kind === "remove";
        const other = add ? left : right;
        const text =
          !same && other && inlineBudget-- > 0
            ? highlight(value, other.lines[i], add)
            : value;
        rows.push(
          <div key={key} data-hunk={hunk} className={"diff-line " + block.kind}>
            {side !== "right" && (
              <span aria-hidden="true">{!add && block.old + i}</span>
            )}
            {side !== "left" && (
              <span aria-hidden="true">{!remove && block.next + i}</span>
            )}
            <b>{add ? "+" : remove ? "−" : " "}</b>
            <code>
              {text}
              {value.endsWith("\r") && <em>CR</em>}
              {block.unterminated && i === block.lines.length - 1 && !same && (
                <em title="末尾无换行">↵̸</em>
              )}
            </code>
          </div>,
        );
      }
    }
    if (compact && rows.length >= 32 && index < groups.length - 1) {
      rows.push(
        <button
          key="more"
          className="diff-gap"
          onClick={() => expand(offset + length)}
        >
          展开查看其余内容
        </button>,
      );
      break;
    }
  }
  return rows;
}

function DiffPanes({
  groups,
  layout,
  page,
  active,
  full,
  expand,
}: {
  groups: Group[];
  layout: Layout;
  page: number;
  active: number;
  full: boolean;
  expand: (offset: number) => void;
}) {
  const frame = useRef<HTMLDivElement>(null);
  const paired = layout !== "unified";
  const panes = useMemo(() => {
    const sides: Side[] = paired ? ["left", "right"] : ["both"];
    return sides.map((side) => ({
      side,
      lines: renderLines(groups, side, page, expand),
    }));
  }, [groups, page, paired, expand]);

  useLayoutEffect(() => {
    const [first, second] =
      frame.current!.querySelectorAll<HTMLElement>(".diff-code");
    if (!second) return;
    // Match wrapped row heights before synchronizing the scroll positions.
    // 先对齐换行后的行高，再同步两侧滚动位置。
    const rows = Array.from(first.children) as HTMLElement[];
    const other = Array.from(second.children) as HTMLElement[];
    function fit() {
      for (const row of [...rows, ...other]) row.style.minHeight = "";
      const heights = rows.map((row, i) =>
        Math.max(row.offsetHeight, other[i].offsetHeight),
      );
      rows.forEach((row, i) => {
        row.style.minHeight = other[i].style.minHeight = heights[i] + "px";
      });
    }
    fit();
    const observer = new ResizeObserver(fit);
    observer.observe(first);
    observer.observe(second);
    function sync(e: Event) {
      const source = e.target as HTMLElement;
      const dest = source === first ? second : first;
      if (Math.abs(dest.scrollTop - source.scrollTop) > 0.5)
        dest.scrollTop = source.scrollTop;
    }
    first.addEventListener("scroll", sync);
    second.addEventListener("scroll", sync);
    return () => {
      observer.disconnect();
      first.removeEventListener("scroll", sync);
      second.removeEventListener("scroll", sync);
    };
  }, [panes, layout, full]);

  useLayoutEffect(() => {
    for (const pane of frame.current!.querySelectorAll<HTMLElement>(
      ".diff-code",
    )) {
      pane
        .querySelectorAll(".current")
        .forEach((row) => row.classList.remove("current"));
      const matches = pane.querySelectorAll<HTMLElement>(
        '[data-hunk="' + active + '"]',
      );
      const target = matches[0];
      matches.forEach((row) => row.classList.add("current"));
      pane.scrollTop = target
        ? target.offsetTop - Math.min(pane.clientHeight / 3, 120)
        : 0;
    }
  }, [active, panes, layout, full]);
  return (
    <div className={"diff-panes " + layout} ref={frame}>
      {panes.map(({ side, lines }) => (
        <div className="diff-pane" key={side}>
          {side !== "both" && (
            <div className={"diff-label " + side}>
              {side === "left" ? "修改前" : "修改后"}
            </div>
          )}
          <div
            className="diff-code"
            tabIndex={0}
            aria-label={
              side === "left"
                ? "修改前"
                : side === "right"
                  ? "修改后"
                  : "统一差异"
            }
          >
            {lines}
          </div>
        </div>
      ))}
    </div>
  );
}

export function CallDiff({
  change,
  full,
  setFull,
  title,
}: {
  change: Change;
  full: boolean;
  setFull: (value: boolean) => void;
  title: string;
}) {
  const [layout, setLayout] = useState<Layout>("unified");
  const [expanded, setExpanded] = useState(false);
  const [page, setPage] = useState(0);
  const [active, setActive] = useState(0);
  const id = useId();
  const { groups, stops, total, added, removed, coarse } = useMemo(() => {
    const result = compare(change.Before, change.After);
    return { ...result, ...align(result.blocks) };
  }, [change]);
  const pages = Math.ceil(total / pageSize);
  const Icon = change.Field === "正文" ? FileText : FileCode2;
  const open = expanded || full;
  const next =
    active < 0 ? stops.findIndex((pos) => pos >= page * pageSize) : active + 1;
  const previous =
    active < 0 ? (next < 0 ? stops.length : next) - 1 : active - 1;
  const expand = useCallback(
    (offset: number) => {
      setExpanded(true);
      const segment = Math.floor(offset / pageSize);
      setPage(segment);
      setActive(stops.indexOf(offset));
    },
    [stops],
  );
  function jump(index: number) {
    if (index < 0 || index >= stops.length) return;
    setActive(index);
    setPage(Math.floor(stops[index] / pageSize));
    setExpanded(true);
  }
  function toggleFull() {
    if (!full && !expanded && stops.length)
      setPage(Math.floor(stops[0] / pageSize));
    setFull(!full);
  }
  return (
    <section
      className={"call-diff" + (open ? " expanded" : "")}
      aria-label={change.Field + "差异"}
      onKeyDown={(e) => {
        if (e.key === "F7") {
          e.preventDefault();
          jump(e.shiftKey ? previous : next);
        }
      }}
    >
      <div className="diff-bar">
        <div className="diff-summary">
          <Icon size={17} />
          <strong>{change.Field}</strong>
          <span className="diff-added" aria-label={"新增 " + added + " 行"}>
            +{added}
          </span>
          <span className="diff-removed" aria-label={"删除 " + removed + " 行"}>
            −{removed}
          </span>
          {full && title && (
            <span className="diff-title" title={title}>
              {title}
            </span>
          )}
        </div>
        <div className="diff-layout" role="group" aria-label="对比方式">
          {layouts.map(([mode, label, Symbol]) => (
            <button
              key={mode}
              title={label}
              aria-label={label}
              aria-pressed={layout === mode}
              onClick={() => setLayout(mode)}
            >
              <Symbol size={15} />
              {label}
            </button>
          ))}
        </div>
        <div className="diff-nav">
          <button
            aria-label="上一处修改"
            title="上一处修改 (Shift + F7)"
            disabled={previous < 0}
            onClick={() => jump(previous)}
          >
            <ChevronUp size={16} />
            <small>上一处</small>
          </button>
          <span aria-live="polite">
            {active < 0 ? "–" : Math.min(active + 1, stops.length)} /{" "}
            {stops.length}
          </span>
          <button
            aria-label="下一处修改"
            title="下一处修改 (F7)"
            disabled={next < 0 || next >= stops.length}
            onClick={() => jump(next)}
          >
            <small>下一处</small>
            <ChevronDown size={16} />
          </button>
        </div>
        {!full && (
          <button
            aria-expanded={expanded}
            aria-controls={id}
            onClick={() => {
              setExpanded(!expanded);
              setPage(
                !expanded && stops.length ? Math.floor(stops[0] / pageSize) : 0,
              );
              setActive(0);
            }}
          >
            {expanded ? (
              <ChevronsDownUp size={15} />
            ) : (
              <ChevronsUpDown size={15} />
            )}
            {expanded
              ? "收起差异"
              : change.FullText
                ? "展开完整差异"
                : "展开记录片段"}
          </button>
        )}
        <button
          className="diff-maximize"
          onClick={toggleFull}
          title={full ? "退出全屏 (Esc)" : "全屏查看"}
        >
          {full ? <Minimize2 size={15} /> : <Maximize2 size={15} />}
          {full ? "退出全屏" : "全屏"}
        </button>
      </div>
      {!change.FullText && <p>历史记录仅保存了片段，行号从片段开头计算。</p>}
      {coarse && <p>变更较多，按整段删除和新增展示。</p>}
      {open && pages > 1 && (
        <div className="diff-pager">
          <button
            disabled={!page}
            onClick={() => expand((page - 1) * pageSize)}
          >
            上一段
          </button>
          <span>
            第 {page + 1} / {pages} 段
          </span>
          <button
            disabled={page + 1 >= pages}
            onClick={() => expand((page + 1) * pageSize)}
          >
            下一段
          </button>
        </div>
      )}
      <div id={id} className="diff-view">
        {added + removed === 0 ? (
          <p>脱敏后两版内容相同。</p>
        ) : (
          <DiffPanes
            groups={groups}
            layout={layout}
            active={active}
            full={full}
            page={open ? page : -1}
            expand={expand}
          />
        )}
      </div>
    </section>
  );
}
