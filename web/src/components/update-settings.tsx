import { useEffect, useState } from "react";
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
  available: "有新的稳定版。",
  external:
    "有新的稳定版。此部署需要通过外部工具升级，请核对基础镜像和版本要求。",
};
const phases = {
  preparing: "下载并校验安装包",
  draining: "停止写入",
  backup: "离线备份",
  preflight: "试启 Web",
  verifying: "验证新版服务",
  recovery: "需要人工恢复",
  success: "升级成功",
  failed: "升级失败，已保留原版",
  rolled_back: "已回退到原版",
};
type Job = {
  id: string;
  from: string;
  version: string;
  phase: keyof typeof phases;
  failed_at?: keyof typeof phases;
  backup?: string;
  started: string;
  finished?: string;
};
const pendingKey = "kc-update-job";
type Status = {
  managed: boolean;
  jobs?: Job[];
  current: { version: string; commit: string; build_date: string };
  combined: boolean;
  state: keyof typeof descriptions;
  checking: boolean;
  checked_at?: string;
  verified_at?: string;
  latest?: {
    version: string;
    manifest_sha256: string;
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
  const [trackedId, setPending] = useState(() =>
    typeof window === "undefined" ? null : sessionStorage.getItem(pendingKey),
  );
  const { data, error, errorUpdateCount } = useQuery({
    queryKey,
    queryFn: ({ signal }) => api<Status>(path, { signal }),
    retry: false,
    refetchInterval: (query) => {
      const job = query.state.data?.jobs?.[0];
      if ((trackedId && !query.state.data) || (job && !job.finished))
        return Math.min(
          15000,
          2000 * 2 ** Math.min(3, query.state.errorUpdateCount),
        );
      return query.state.data?.checking ? 1500 : false;
    },
  });
  const check = useMutation({
    mutationFn: () => api<Status>(path + "/check", { method: "POST" }),
    onSuccess: (result) => cache.setQueryData(queryKey, result),
  });
  const install = useMutation({
    mutationFn: (target: { version: string; manifest_sha256: string }) =>
      api<Job>(path + "/install", { method: "POST", body: target }),
    onSuccess: (job) => {
      sessionStorage.setItem(pendingKey, job.id);
      setPending(job.id);
      cache.setQueryData<Status>(queryKey, (old) =>
        old
          ? {
              ...old,
              jobs: [
                job,
                ...(old.jobs ?? []).filter((item) => item.id !== job.id),
              ],
            }
          : old,
      );
      void cache.invalidateQueries({ queryKey });
    },
    onError: () => void cache.invalidateQueries({ queryKey }),
  });
  const recent = data?.jobs?.[0];
  const active = recent && !recent.finished ? recent : undefined;
  const tracked = data?.jobs?.find((job) => job.id === trackedId);

  useEffect(() => {
    if (
      tracked?.finished &&
      sessionStorage.getItem(pendingKey) === tracked.id
    ) {
      sessionStorage.removeItem(pendingKey);

      if (tracked.phase === "success") window.location.reload();
    }
  }, [tracked]);
  if (!data && trackedId && error)
    return (
      <p role="status">
        正在重连任务 {trackedId}，请勿重复安装。可在容器中运行 knowledge-core
        launcher --status 查看进度。
      </p>
    );
  if (!data)
    return <p className="notice">{error ? message(error) : "正在加载…"}</p>;
  const checking = check.isPending || data.checking;
  const busy = checking || !!active || install.isPending;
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
              {checking ? descriptions.checking : descriptions[data.state]}
            </p>
            {!data.managed && data.state === "available" && (
              <p>
                请通过部署工具更新。后台安装需要启用托管启动器、独立版本卷、SQLite
                和本地媒体。
              </p>
            )}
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
          {active && (
            <section className="panel" role="status">
              <h2>正在更新 {active.version}</h2>
              {error ? (
                <p>
                  {errorUpdateCount >= 8
                    ? "暂时无法确认更新结果，仍在尝试重连，请勿重复安装。"
                    : "服务可能正在备份或重启，正在自动重连。请勿重复安装。"}
                </p>
              ) : (
                <p>{phases[active.phase]}</p>
              )}
              <small>
                任务 {active.id} · 长时间无法连接时，在容器中运行 knowledge-core
                launcher --status 查看结果。
              </small>
            </section>
          )}
          {trackedId && !tracked && !active && (
            <p role="status">
              未能读取上次任务，请运行 knowledge-core launcher --status
              核对更新结果。
            </p>
          )}
          {data.jobs?.some((job) => job.finished) && (
            <section className="panel">
              <h2>最近升级记录</h2>
              {data.jobs
                .filter((job) => job.finished)
                .map((job) => (
                  <div key={job.id}>
                    <p>
                      {job.from} → {job.version} · {phases[job.phase]}
                    </p>
                    <small>
                      {date(job.started)}
                      {job.failed_at &&
                        ` · 失败阶段 ${phases[job.failed_at]}，请检查容器日志`}
                      {job.backup && ` · 备份目录 ${job.backup}`}
                    </small>
                  </div>
                ))}
            </section>
          )}
        </div>
      </div>
      <footer>
        {install.error || check.error || (error && !active) ? (
          <span role="alert">
            {message(install.error || check.error || error)}
          </span>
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
          {checking ? "检查中…" : "检查更新"}
        </button>
        {data.managed && latest && data.state === "available" && (
          <button
            type="button"
            className="solid"
            disabled={busy || !!error}
            onClick={() => {
              if (
                window.confirm(
                  `确认从 ${current.version} 更新至 ${latest.version}？\n系统将暂停访问，离线备份 SQLite 和媒体，再重启前后端。请单独保管加密密钥。迁移后验证失败可能需要人工恢复。`,
                )
              ) {
                install.mutate({
                  version: latest.version,
                  manifest_sha256: latest.manifest_sha256,
                });
              }
            }}
          >
            {install.isPending ? "提交中…" : "一键更新"}
          </button>
        )}
      </footer>
    </>
  );
}
