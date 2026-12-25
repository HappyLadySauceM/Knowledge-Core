import { useState } from "react";
import { Clock3 } from "lucide-react";

type Range = { start: string; end: string };
export type Bucket = { Start: number; Success: number; Failed: number };
const stamp = (ms: number) => new Date(ms).toISOString().slice(0, 19) + "Z";
export function recent(seconds: number) {
  const now = Date.now();
  return { start: stamp(now - (seconds - 1) * 1000), end: stamp(now) };
}

export function CallWindow({
  range,
  oldest,
  today,
  period,
  change,
}: {
  range: Range;
  oldest: string;
  today: string;
  period: string;
  change: (period: string, range: Range) => void;
}) {
  const [custom, edit] = useState(false);
  const [draft, set] = useState(range);
  return (
    <>
      <select
        aria-label="MCP 时间范围"
        value={custom ? "custom" : period}
        onChange={(e) => {
          const value = e.target.value;
          edit(value === "custom");
          if (value === "custom") set(range);
          else change(value, recent(Number(value)));
        }}
      >
        {[
          [300, "5 分钟"],
          [900, "15 分钟"],
          [3600, "1 小时"],
          [21600, "6 小时"],
          [86400, "24 小时"],
          [604800, "7 天"],
          [2592000, "30 天"],
        ].map(([n, label]) => (
          <option key={n} value={n}>
            近 {label}
          </option>
        ))}
        <option value="custom">自定义时间</option>
      </select>
      {custom && (
        <form
          className="time-window"
          onSubmit={(e) => {
            e.preventDefault();
            change("custom", {
              start: stamp(Date.parse(draft.start)),
              end: stamp(Date.parse(draft.end)),
            });
          }}
        >
          {(["start", "end"] as const).map((k) => (
            <label key={k}>
              {k === "start" ? "从" : "至"}
              <input
                required
                type="datetime-local"
                step="1"
                aria-label={k === "start" ? "开始时间 (UTC)" : "结束时间 (UTC)"}
                value={draft[k].replace("Z", "")}
                min={
                  k === "end" && draft.start
                    ? draft.start.replace("Z", "")
                    : oldest + "T00:00:00"
                }
                max={today + "T23:59:59"}
                onChange={(e) =>
                  set({
                    ...draft,
                    [k]: e.target.value ? e.target.value + "Z" : "",
                  })
                }
              />
            </label>
          ))}
          <button>应用时间</button>
        </form>
      )}
    </>
  );
}

export function Volume({
  buckets,
  range,
  failed,
  total,
}: {
  buckets: Bucket[];
  range: Range;
  failed: number;
  total: number;
}) {
  const peak = Math.max(1, ...buckets.map((b) => b.Success + b.Failed));
  const display = (s: string) => s.slice(0, 19).replace("T", " ");
  return (
    <section className="panel call-volume" aria-label="MCP 调用量">
      <div className="row">
        <h2>
          <Clock3 size={16} />
          调用量
        </h2>
        <div className="monitor-legend">
          <span>
            <i />
            成功 {total - failed}
          </span>
          <span>
            <i />
            失败 {failed}
          </span>
        </div>
      </div>
      <div className="volume-columns">
        {buckets.map((b, i) => {
          const next = buckets[i + 1];
          const end = next ? stamp((next.Start - 1) * 1000) : range.end;
          return (
            <div
              key={b.Start}
              title={
                display(stamp(b.Start * 1000)) +
                " — " +
                display(end) +
                " UTC · 成功 " +
                b.Success +
                " · 失败 " +
                b.Failed
              }
            >
              <i
                data-active={b.Success || undefined}
                style={{ height: (b.Success / peak) * 100 + "%" }}
              />
              <i
                data-active={b.Failed || undefined}
                style={{ height: (b.Failed / peak) * 100 + "%" }}
              />
            </div>
          );
        })}
      </div>
      <small className="monitor-ticks">
        <span>{display(range.start)}</span>
        <span>{display(range.end)}</span>
      </small>
    </section>
  );
}
