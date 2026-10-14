import type { DemoState, Schedule, Task } from "./types";

export const skills = [
  {
    id: "writing",
    name: "知识库写作",
    instruction:
      "先读取授权文档与基础版本，梳理证据，再修改草稿。冲突保留结果，仅在任务明确选择发布时公开。",
  },
  {
    id: "proofreading",
    name: "文档校对",
    instruction:
      "检查结构、措辞与论证。记录不确定性，以授权工具直接编辑或提交提案。",
  },
  {
    id: "assets",
    name: "素材整理",
    instruction:
      "检查附件类型、最新内容与引用。默认私有，替换公开素材须明确选择，不执行上传内容。",
  },
];
export const runStates = {
  queued: "待执行",
  running: "执行中",
  succeeded: "执行成功",
  failed: "执行失败",
  cancelled: "已取消",
  conflicted: "版本冲突",
  blocked: "执行受阻",
};
export function latestRun(state: DemoState, task: Task) {
  return state.runs
    .filter((r) => r.taskId === task.id)
    .sort((a, b) => b.attempt - a.attempt)[0];
}
export function taskStatus(state: DemoState, task: Task) {
  return latestRun(state, task)?.status ?? "queued";
}
export const boardColumns = [
  { id: "queued", name: "待执行" },
  { id: "running", name: "进行中" },
  { id: "attention", name: "待处理" },
  { id: "finished", name: "已结束" },
];
export function boardColumn(state: DemoState, task: Task) {
  const status = taskStatus(state, task);
  return status === "queued" || status === "running"
    ? status
    : ["failed", "blocked", "conflicted"].includes(status)
      ? "attention"
      : "finished";
}

// China Standard Time has no DST; recurrence calculation is explicitly UTC+08:00 and runs only on user actions.
// 中国标准时间无夏令时；重复计划明确使用 UTC+08:00，计算仅由用户操作触发。
export function nextOccurrence(
  schedule: Pick<Schedule, "kind" | "date" | "time" | "weekday">,
  after: Date,
): string {
  if (
    !/^([01]\d|2[0-3]):[0-5]\d$/.test(schedule.time) ||
    !Number.isInteger(schedule.weekday) ||
    schedule.weekday < 0 ||
    schedule.weekday > 6
  )
    throw new Error("请检查执行时间和星期。");
  if (schedule.kind === "once") {
    if (!/^\d{4}-\d{2}-\d{2}$/.test(schedule.date))
      throw new Error("请选择执行日期。");
    const value = new Date(`${schedule.date}T${schedule.time}:00+08:00`);
    if (!Number.isFinite(value.getTime()) || value <= after)
      throw new Error("一次性计划须选择有效的未来时间。");
    const localDate = new Date(value.getTime() + 8 * 3600000)
      .toISOString()
      .slice(0, 10);
    if (localDate !== schedule.date) throw new Error("执行日期无效。");
    return value.toISOString();
  }
  const china = new Date(after.getTime() + 8 * 3600000);
  const [hour, minute] = schedule.time.split(":").map(Number);
  let candidate = Date.UTC(
    china.getUTCFullYear(),
    china.getUTCMonth(),
    china.getUTCDate(),
    hour - 8,
    minute,
  );
  if (schedule.kind === "weekly")
    candidate += ((schedule.weekday - china.getUTCDay() + 7) % 7) * 86400000;
  if (candidate <= after.getTime())
    candidate += (schedule.kind === "weekly" ? 7 : 1) * 86400000;
  return new Date(candidate).toISOString();
}
export function chinaTime(iso?: string) {
  if (!iso) return "—";
  const date = new Date(iso);
  return Number.isFinite(date.getTime())
    ? new Date(date.getTime() + 8 * 3600000)
        .toISOString()
        .slice(0, 16)
        .replace("T", " ")
    : "—";
}
