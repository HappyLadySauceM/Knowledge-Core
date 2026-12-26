"use client";
import { useState, useEffect, useRef } from "react";
import dynamic from "next/dynamic";
import {
  Sparkles,
  ArrowUp,
  Square,
  Copy,
  FileText,
  ArrowUpRight,
  X,
  Plus,
} from "lucide-react";
import { useQuery } from "@tanstack/react-query";
import { api, message, streamAnswer } from "@/lib/api/client";

const Answer = dynamic(() => import("./chat-answer"), { ssr: false });
type Turn = {
  question: string;
  answer: string;
  sources?: { Title: string; Slug: string }[];
};
const storage = "kc.chat.v1";
function read(): Turn[] {
  try {
    return JSON.parse(sessionStorage.getItem(storage) ?? "[]");
  } catch {
    return [];
  }
}
export function Chat({ slug }: { slug?: string }) {
  const config = useQuery({
    queryKey: ["chat-enabled"],
    queryFn: () => api<{ enabled: boolean }>("/blog/ai/config"),
    retry: false,
  });
  const dialog = useRef<HTMLDialogElement>(null),
    end = useRef<HTMLDivElement>(null),
    controller = useRef<AbortController | null>(null);
  const [items, list] = useState<Turn[]>([]),
    [query, set] = useState(""),
    [busy, wait] = useState(false),
    [error, fail] = useState(""),
    [copied, copy] = useState(-1);
  useEffect(() => () => controller.current?.abort(), []);
  useEffect(() => {
    if (busy || error) end.current?.scrollIntoView({ block: "nearest" });
  }, [items, busy, error]);
  async function send(text: string) {
    if (!text.trim() || busy) return;
    const history = items
      .filter((i) => i.sources?.length)
      .slice(-6)
      .flatMap((i) => [
        { role: "user", content: i.question },
        { role: "assistant", content: i.answer.slice(0, 4000) },
      ]);
    const abort = new AbortController();
    controller.current = abort;
    const previous = items.slice(-11);
    let turn: Turn = { question: text, answer: "" };
    list([...previous, turn]);
    wait(true);
    fail("");
    set("");
    copy(-1);
    try {
      await streamAnswer(
        { Question: text, History: history, Slug: slug },
        abort.signal,
        (frame) => {
          turn = {
            ...turn,
            answer: turn.answer + (frame.text ?? ""),
            sources: frame.sources,
          };
          list([...previous, turn]);
        },
      );
      try {
        sessionStorage.setItem(storage, JSON.stringify([...previous, turn]));
      } catch {
        fail("当前浏览器无法保留对话。");
      }
    } catch (e) {
      fail(abort.signal.aborted ? "已停止生成" : message(e));
    } finally {
      wait(false);
    }
  }
  if (!config.data?.enabled) return null;
  return (
    <>
      <button
        title="AI 问答"
        aria-label="AI 问答"
        className="chat-open"
        onClick={() => {
          if (!items.length) list(read());
          dialog.current?.showModal();
        }}
      >
        <Sparkles size={19} />
      </button>
      <dialog
        ref={dialog}
        aria-label="站内 AI 问答"
        className="chat-window"
        onClose={() => controller.current?.abort()}
      >
        <div className="chat-top">
          <Sparkles size={20} />
          <strong>站内 AI 问答</strong>
          <button
            className="ml-auto"
            disabled={busy}
            onClick={() => {
              list([]);
              fail("");
              set("");
              copy(-1);
              sessionStorage.removeItem(storage);
            }}
          >
            <Plus size={15} />
            新对话
          </button>
          <button aria-label="关闭问答" onClick={() => dialog.current?.close()}>
            <X size={18} />
          </button>
        </div>
        <div className="chat-log">
          {!items.length && (
            <div className="chat-welcome">
              <Sparkles size={30} />
              <strong>想了解什么？</strong>
              <p>我会从本站公开文章中寻找答案，附上原文供你查阅。</p>
              {[
                ...(slug ? ["总结当前文章的主要观点"] : []),
                "推荐几篇关于 Go 的文章",
                "有哪些前端开发的实用技巧？",
              ].map((t) => (
                <button key={t} onClick={() => send(t)}>
                  {t}
                  <ArrowUpRight size={15} />
                </button>
              ))}
            </div>
          )}
          {items.map((item, i) => (
            <div key={i}>
              <p className="chat-question">{item.question}</p>
              {item.answer ? (
                <Answer text={item.answer} />
              ) : busy && i === items.length - 1 ? (
                <p role="status">正在查阅文章…</p>
              ) : null}
              {!!item.sources?.length && (
                <div className="chat-links">
                  <small>参考文章 · {item.sources.length}</small>
                  {item.sources.map((r, j) => (
                    <a
                      key={r.Slug}
                      href={"/posts/" + encodeURIComponent(r.Slug)}
                    >
                      <FileText size={17} />
                      <span>
                        {j + 1}. {r.Title}
                      </span>
                      <ArrowUpRight size={15} />
                    </a>
                  ))}
                </div>
              )}
              {item.answer && (
                <button
                  className="chat-copy"
                  onClick={() =>
                    navigator.clipboard
                      .writeText(item.answer)
                      .then(() => copy(i))
                      .catch(() => fail("请手动复制内容"))
                  }
                >
                  <Copy size={14} />
                  {copied === i ? "已复制" : "复制回答"}
                </button>
              )}
            </div>
          ))}
          {error && <p role="alert">{error}</p>}
          <div ref={end} />
        </div>
        <div className="chat-bottom">
          <form
            onSubmit={(e) => {
              e.preventDefault();
              if (!busy) void send(query);
            }}
          >
            <textarea
              aria-label="输入问题"
              placeholder="输入问题，Shift + Enter 换行"
              maxLength={900}
              rows={2}
              value={query}
              onChange={(e) => set(e.target.value)}
              onKeyDown={(e) => {
                if (
                  e.key === "Enter" &&
                  !e.shiftKey &&
                  !e.nativeEvent.isComposing
                ) {
                  e.preventDefault();
                  void send(query);
                }
              }}
            />
            {busy ? (
              <button
                key="stop"
                type="button"
                aria-label="停止生成"
                onClick={() => controller.current?.abort()}
              >
                <Square size={16} />
              </button>
            ) : (
              <button key="send" disabled={!query.trim()} aria-label="发送问题">
                <ArrowUp size={19} />
              </button>
            )}
          </form>
          <small>
            问题及最近对话会发送至模型服务，回答可能有误。记录仅保留在本标签页。
          </small>
        </div>
      </dialog>
    </>
  );
}
