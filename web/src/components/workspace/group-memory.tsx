"use client";
import { useState } from "react";
import { SafeLink } from "../providers";
import { useDemo } from "../prototype-context";
import { Button } from "../ui/button";
import { Panel, Selection, useAction } from "./common";

export function GroupMemory({ groupId }: { groupId: string }) {
  const { store, state } = useDemo(),
    action = useAction(),
    [simulation, setSimulation] = useState<
      "normal" | "conflict" | "duplicate" | "unknown"
    >("normal");
  const records = state.extractions.filter((e) => e.groupId === groupId),
    busy = records.some((e) => ["queued", "running"].includes(e.status));
  return (
    <Panel title="知识沉淀">
      <div className="space-y-3 text-xs">
        <p className="text-muted-foreground leading-6">
          默认安静窗口 10 分钟。这里只模拟触发；关键词匹配不代表真实语义理解。
        </p>
        <Selection
          label="提炼演示场景"
          value={simulation}
          onChange={(v) => setSimulation(v as typeof simulation)}
          options={[
            { value: "normal", label: "按关键词归类" },
            { value: "conflict", label: "矛盾结论" },
            { value: "duplicate", label: "重复结论" },
            { value: "unknown", label: "未知领域" },
          ]}
        />
        <div className="flex flex-wrap gap-2">
          <Button
            size="sm"
            disabled={busy}
            onClick={() =>
              action.run(() => {
                store.extractGroup(groupId, "manual", simulation);
              }, "已创建合成提炼记录。")
            }
          >
            沉淀本轮讨论
          </Button>
          <Button
            size="sm"
            variant="outline"
            disabled={busy}
            onClick={() =>
              action.run(() => {
                store.extractGroup(groupId, "quiet", simulation);
              }, "已模拟安静窗口到期。")
            }
          >
            模拟安静窗口到期
          </Button>
        </div>
        {action.message && <p role="status">{action.message}</p>}
        {records.slice(0, 5).map((e) => {
          const c = state.candidates.find((c) => c.id === e.candidate);
          return (
            <div key={e.id} className="rounded-lg border p-2 space-y-1">
              <p>
                {
                  {
                    queued: "待提炼",
                    running: "提炼中",
                    succeeded: "已提炼",
                    failed: "提炼失败",
                  }[e.status]
                }{" "}
                · {e.messageIds.length} 条消息
              </p>
              {e.reason && <p>{e.reason}</p>}
              {c && store.canViewCandidate(c) && (
                <>
                  <p>{c.reason}</p>
                  <SafeLink
                    href={`/workspace/knowledge?candidate=${c.id}`}
                    className="text-primary underline"
                  >
                    {c.status === "pending" ? "处理更新候选" : "查看沉淀记录"}
                  </SafeLink>
                </>
              )}
            </div>
          );
        })}
        {state.knowledge
          .filter(
            (k) =>
              store.canViewKnowledge(k.id) &&
              k.versions.at(-1)?.sources.some((s) => s.groupId === groupId),
          )
          .map((k) => (
            <SafeLink
              key={k.id}
              href={`/workspace/knowledge?knowledge=${k.id}`}
              className="block text-primary underline"
            >
              {k.title} · v{k.versions.at(-1)?.version}
            </SafeLink>
          ))}
        <SafeLink
          href="/workspace/knowledge"
          className="block text-primary underline"
        >
          进入知识记忆
        </SafeLink>
      </div>
    </Panel>
  );
}
