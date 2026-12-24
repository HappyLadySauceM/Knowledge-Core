import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { PackageCheck, RefreshCw } from "lucide-react";
import { api, message } from "@/lib/api/client";

const descriptions = {
  unchecked: "尚未检查稳定版本",
  checking: "正在检查稳定版本…",
  disabled: "部署配置已关闭联网检查。",
  missing_key: "未找到有效的发行公钥，已暂停联网检查。",
  no_release: "GitHub Releases 尚未发布正式版。",
  no_manifest: "最新正式版缺少更新清单。",
  unavailable: "暂时无法获取发行清单或签名，请稍后重试。",
  invalid_signature: "清单签名验证失败，已拒绝本次结果。",
  invalid_manifest: "清单格式或目标平台不符合要求，已拒绝本次结果。",
  current: "没有比当前版本更新的稳定版。",
  available: "有新的稳定版。请先备份数据，再通过部署工具更新镜像。",
  external:
    "有新的稳定版。此部署需要通过外部工具升级，请核对基础镜像和版本要求。",
};
type Status = {
  current: { version: string; commit: string; build_date: string };
  combined: boolean;
  state: keyof typeof descriptions;
  checking: boolean;
  checked_at?: string;
  verified_at?: string;
  latest?: {
    version: string;
    notes: string;
    published_at: string;
    min_version: string;
    runtime: string;
  };
};
const path = "/admin/updates";
const queryKey = [path];
const date = (s: string) => new Date(s).toLocaleString("zh-CN");

export function UpdateSettings() {
  const cache = useQueryClient();
  const { data, error } = useQuery({
    queryKey,
    queryFn: ({ signal }) => api<Status>(path, { signal }),
    refetchInterval: (query) => (query.state.data?.checking ? 1500 : false),
  });
  const check = useMutation({
    mutationFn: () => api<Status>(path + "/check", { method: "POST" }),
    onSuccess: (result) => cache.setQueryData(queryKey, result),
  });
  if (!data)
    return <p className="notice">{error ? message(error) : "正在加载…"}</p>;
  const busy = check.isPending || data.checking;
  const offline = ["disabled", "missing_key"].includes(data.state);
  const { current, latest } = data;
  return (
    <>
      <div className="sheet-scroll">
        <div className="agent-fields">
          <section className="panel">
            <h2>
              <PackageCheck size={18} />
              当前版本<span className="ml-auto">{current.version}</span>
            </h2>
            <p>
              {data.combined ? "单容器部署" : "独立部署"} ·{" "}
              {current.commit === "unknown" ? "本地构建" : current.commit}
            </p>
            {current.build_date !== "unknown" && (
              <p>构建时间 {date(current.build_date)}</p>
            )}
          </section>
          <section className="panel">
            <h2>稳定通道 · GitHub Releases</h2>
            <p role="status">
              {busy ? descriptions.checking : descriptions[data.state]}
            </p>
            {data.checked_at && <small>上次检查 {date(data.checked_at)}</small>}
            {latest && data.verified_at && (
              <>
                <h3>上次验证通过的版本 {latest.version}</h3>
                <small>
                  验证于 {date(data.verified_at)} · 发布于{" "}
                  {date(latest.published_at)}
                </small>
                {latest.notes && (
                  <p className="whitespace-pre-wrap">{latest.notes}</p>
                )}
                <small>
                  运行环境 {latest.runtime} · 最低来源版本 {latest.min_version}
                </small>
              </>
            )}
          </section>
        </div>
      </div>
      <footer>
        {check.error || error ? (
          <span role="alert">{message(check.error || error)}</span>
        ) : (
          !offline && <small>每天自动检查，手动检查间隔 1 分钟</small>
        )}
        <button
          type="button"
          className="solid ml-auto"
          disabled={offline || busy}
          onClick={() => check.mutate()}
        >
          <RefreshCw size={15} />
          {busy ? "检查中…" : "检查更新"}
        </button>
      </footer>
    </>
  );
}
