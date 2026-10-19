"use client";
import { useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { api, message } from "@/lib/api/client";
import type { TaskRun } from "@/lib/api/types";

export function ReplyStatus({
  runID,
  prefix,
  name,
  control,
}: {
  runID: string;
  prefix: string;
  name: (id: string) => string;
  control: boolean;
}) {
  const qc = useQueryClient(),
    [pending, setPending] = useState(false),
    [error, setError] = useState("");
  const query = useQuery({
    queryKey: ["reply-run", runID],
    queryFn: ({ signal }) =>
      api<TaskRun>(`${prefix}/task-runs/${runID}`, { signal }),
    refetchInterval: 2000,
  });
  if (query.error) return <p role="alert">回复来源或权限已不可用。</p>;
  if (!query.data) return <p role="status">正在读取回复状态…</p>;
  const run = query.data,
    active = run.status === "queued" || run.status === "running";
  async function act(action: "cancel" | "retry") {
    setPending(true);
    setError("");
    try {
      await api(
        action === "cancel"
          ? `${prefix}/task-runs/${runID}/cancel`
          : `${prefix}/tasks/${run.task_id}/retry`,
        { method: "POST" },
      );
      await qc.invalidateQueries({ queryKey: ["reply-run", runID] });
      await qc.invalidateQueries({ queryKey: ["messages"] });
    } catch (e) {
      setError(message(e));
    } finally {
      setPending(false);
    }
  }
  return (
    <section
      className="space-y-2 rounded border p-2 text-sm"
      aria-label={`Agent 回复 ${name(run.snapshot?.agent.agent_id ?? "")}`}
    >
      <p>
        {name(run.snapshot?.agent.agent_id ?? "")} · {run.status} · 第{" "}
        {run.number} 次
      </p>
      {run.failure && <p>{run.failure}</p>}
      {error && <p role="alert">{error}</p>}
      {control && active && (
        <button
          className="rounded border px-2 py-1"
          disabled={pending}
          onClick={() => void act("cancel")}
        >
          停止回复
        </button>
      )}
      {control && !active && run.status !== "succeeded" && (
        <button
          className="rounded border px-2 py-1"
          disabled={pending}
          onClick={() => void act("retry")}
        >
          重试回复
        </button>
      )}
      {(run.snapshot?.skills ?? []).map((s) => (
        <details key={s.id}>
          <summary>
            引用 Skill：{s.name} · v{s.revision}
          </summary>
          {s.knowledge.map((k) => (
            <p key={k.id} className="break-all">
              知识 {k.id} · v{k.revision} / 文档修订 {k.document_revision}
            </p>
          ))}
        </details>
      ))}
      {!active &&
        run.status !== "succeeded" &&
        run.artifacts
          ?.filter((a) => a.name === "reply")
          .map((a) => (
            <details key={a.id}>
              <summary>未提交的回复产物</summary>
              <pre className="whitespace-pre-wrap">{a.arguments}</pre>
            </details>
          ))}
    </section>
  );
}
