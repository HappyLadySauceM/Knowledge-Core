import { useEffect, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  ArrowRight,
  CircleCheck,
  CircleAlert,
  Download,
  LoaderCircle,
  PackageCheck,
  RefreshCw,
  ShieldCheck,
} from "lucide-react";
import Markdown from "react-markdown";
import remarkGfm from "remark-gfm";
import { Button } from "./ui/button";
import { Modal } from "./ui/modal";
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
  current: "当前已是最新版本",
  available: "发现新版本",
  external:
    "有新的稳定版。此部署需要通过外部工具升级，请核对基础镜像和版本要求。",
};
const phases = {
  preparing: "下载并校验安装包",
  draining: "停止写入",
  backup: "离线备份",
  preflight: "试启动前端服务",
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
  const [confirming, setConfirming] = useState<string | null>(null);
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
  if (!data && trackedId) return <UpdateProgress id={trackedId} reconnecting />;
  if (!data)
    return <p className="notice">{error ? message(error) : "正在加载…"}</p>;
  const checking = check.isPending || data.checking;
  const { current, latest } = data;
  if (active || install.isPending)
    return (
      <UpdateProgress
        job={active}
        id={active?.id}
        reconnecting={!!error && !!active}
        delayed={errorUpdateCount >= 8}
      />
    );
  const offline = ["disabled", "missing_key"].includes(data.state);
  const available = data.state === "available";
  const canInstall = data.managed && available && !!latest;
  const failed = recent?.finished && recent.phase !== "success";
  return (
    <>
      <div className="sheet-scroll">
        <div className="agent-fields">
          {failed && (
            <p
              role="alert"
              className="mb-4 rounded-lg bg-destructive/10 p-4 text-destructive"
            >
              {phases[recent.phase]}。请查看最近升级记录和容器日志。
            </p>
          )}
          <section className="panel update-summary">
            <h2 aria-live="polite">
              {checking ? (
                <RefreshCw className="motion-safe:animate-spin" />
              ) : data.state === "current" ? (
                <CircleCheck />
              ) : (
                <PackageCheck />
              )}
              {checking ? descriptions.checking : descriptions[data.state]}
            </h2>
            <div className="flex flex-wrap items-center gap-4">
              <div>
                <small>当前版本</small>
                <strong className="text-2xl">{current.version}</strong>
              </div>
              {latest &&
                data.verified_at &&
                (available || data.state === "external") && (
                  <>
                    <ArrowRight className="text-muted-foreground" size={20} />
                    <div className="text-primary">
                      <small>最新稳定版</small>
                      <strong className="text-2xl">{latest.version}</strong>
                    </div>
                  </>
                )}
            </div>
            {!data.managed && available && (
              <p>
                请通过部署工具更新。后台安装需要启用托管启动器、独立版本卷、SQLite
                和本地媒体。
              </p>
            )}
            <small>
              稳定通道 · GitHub Releases
              {data.checked_at && " · 上次检查 " + date(data.checked_at)}
            </small>
            <details className="border-t pt-3">
              <summary className="w-fit text-sm">部署与构建信息</summary>
              <div className="mt-2 text-sm text-muted-foreground">
                {data.combined ? "单容器部署" : "独立部署"} ·{" "}
                {current.commit === "unknown" ? "本地构建" : current.commit}
                {current.build_date !== "unknown" && (
                  <p>构建时间 {date(current.build_date)}</p>
                )}
                {latest && data.verified_at && (
                  <p>
                    清单验证于 {date(data.verified_at)} · 运行环境{" "}
                    {latest.runtime} · 最低来源版本 {latest.min_version}
                  </p>
                )}
              </div>
            </details>
          </section>
          {latest && data.verified_at && (
            <section className="panel">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <h2>版本说明 · {latest.version}</h2>
                <span className="inline-flex items-center gap-1 rounded-full bg-primary/10 px-2.5 py-1 text-xs text-primary">
                  <ShieldCheck size={14} />
                  签名已验证
                </span>
              </div>
              <small>
                {!available &&
                  data.state !== "current" &&
                  "上次验证通过的版本 · "}
                发布于 {date(latest.published_at)}
              </small>
              {latest.notes && (
                <div className="update-notes">
                  <Markdown
                    skipHtml
                    disallowedElements={["img", "input"]}
                    remarkPlugins={[remarkGfm]}
                    components={{
                      a: ({ href, children }) =>
                        href ? (
                          <a
                            href={href}
                            target="_blank"
                            rel="noopener noreferrer"
                          >
                            {children}
                          </a>
                        ) : (
                          <>{children}</>
                        ),
                    }}
                  >
                    {latest.notes}
                  </Markdown>
                </div>
              )}
            </section>
          )}
          {trackedId && !tracked && (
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
      <footer className="flex-wrap">
        {install.error || check.error || error ? (
          <span role="alert">
            {message(install.error || check.error || error)}
          </span>
        ) : (
          !offline && <small>每天自动检查，手动检查间隔 1 分钟</small>
        )}
        <div className="ml-auto flex gap-3">
          <Button
            variant={canInstall ? "outline" : "default"}
            disabled={offline || checking}
            onClick={() => check.mutate()}
          >
            <RefreshCw className={checking ? "motion-safe:animate-spin" : ""} />
            {checking ? "检查中…" : "检查更新"}
          </Button>
          {canInstall && (
            <Button
              disabled={checking || !!error}
              onClick={() => setConfirming(latest.manifest_sha256)}
            >
              <Download />
              一键更新
            </Button>
          )}
        </div>
      </footer>
      {canInstall && (
        <Modal
          title="确认系统更新"
          description={`将从 ${current.version} 更新至 ${latest.version}`}
          open={confirming === latest.manifest_sha256}
          onClose={() => setConfirming(null)}
        >
          <div className="flex gap-3 rounded-lg bg-amber-500/10 p-4 text-sm leading-6 text-amber-900 dark:text-amber-200">
            <CircleAlert className="mt-0.5 shrink-0" size={19} />
            <div>
              <strong>更新期间站点将暂停访问</strong>
              <p>
                系统将离线备份 SQLite
                数据库和媒体文件，再重启前后端服务。请单独保管加密密钥。数据库迁移后若验证失败，可能需要人工恢复。
              </p>
            </div>
          </div>
          <div className="flex justify-end gap-3">
            <Button variant="outline" onClick={() => setConfirming(null)}>
              取消
            </Button>
            <Button
              disabled={checking || !!error}
              onClick={() => {
                setConfirming(null);
                install.mutate({
                  version: latest.version,
                  manifest_sha256: latest.manifest_sha256,
                });
              }}
            >
              确认更新
            </Button>
          </div>
        </Modal>
      )}
    </>
  );
}

const steps = [
  "preparing",
  "draining",
  "backup",
  "preflight",
  "verifying",
] as const;
function UpdateProgress({
  job,
  id,
  reconnecting,
  delayed,
}: {
  job?: Job;
  id?: string;
  reconnecting: boolean;
  delayed?: boolean;
}) {
  const recovery = job?.phase === "recovery";
  const index = steps.findIndex((step) => step === job?.phase);
  return (
    <div className="sheet-scroll">
      <div className="mx-auto grid max-w-lg gap-6 py-6 text-sm [overflow-wrap:anywhere]">
        <div
          role={recovery ? "alert" : "status"}
          className="grid justify-items-center gap-3 text-center"
        >
          <div
            className={
              recovery
                ? "rounded-full bg-destructive/10 p-4 text-destructive"
                : "rounded-full bg-primary/10 p-4 text-primary"
            }
          >
            {recovery ? (
              <CircleAlert size={32} />
            ) : (
              <LoaderCircle size={32} className="motion-safe:animate-spin" />
            )}
          </div>
          <h2 className="text-xl font-semibold">
            {recovery
              ? "更新暂停，需要人工恢复"
              : reconnecting
                ? "正在重新连接系统"
                : job
                  ? "系统正在更新，请稍候"
                  : "正在提交更新，请稍候"}
          </h2>
          {job && (
            <div className="flex items-center gap-3 font-medium">
              {job.from}
              <ArrowRight size={16} />
              {job.version}
            </div>
          )}
          <p className="text-muted-foreground">
            {recovery
              ? "请保留备份，检查容器日志并按恢复说明处理。"
              : reconnecting
                ? delayed
                  ? "暂时无法确认更新结果，仍在尝试重连。请勿重复安装。"
                  : "系统可能正在备份或重启，恢复连接后将自动显示进度。请勿重复安装。"
                : job
                  ? `正在${phases[job.phase]}。更新期间站点会暂停访问，请勿重复安装。`
                  : "请勿重复提交。"}
          </p>
        </div>
        {!recovery && !reconnecting && index >= 0 && (
          <ol
            aria-label="更新进度"
            className="grid gap-1 rounded-xl border p-3"
          >
            {steps.map((step, i) => (
              <li
                key={step}
                aria-current={i === index ? "step" : undefined}
                className={`flex items-center gap-3 rounded-lg px-4 py-3 ${i === index ? "bg-primary/10 font-medium text-primary" : "text-muted-foreground"}`}
              >
                {i < index ? (
                  <CircleCheck
                    size={18}
                    className="text-primary"
                    aria-label="已完成"
                  />
                ) : i === index ? (
                  <span className="flex size-[18px] items-center justify-center rounded-full bg-primary text-xs text-primary-foreground">
                    {i + 1}
                  </span>
                ) : (
                  <span className="size-[18px] rounded-full border text-center text-xs">
                    {i + 1}
                  </span>
                )}
                {phases[step]}
              </li>
            ))}
          </ol>
        )}
        {id && (
          <div className="text-center text-xs leading-6 text-muted-foreground">
            任务 {id}
            {reconnecting || recovery ? (
              <p>
                可在容器中运行 <code>knowledge-core launcher --status</code>{" "}
                查看结果。
              </p>
            ) : (
              <p>关闭面板不会中断更新。</p>
            )}
          </div>
        )}
      </div>
    </div>
  );
}
