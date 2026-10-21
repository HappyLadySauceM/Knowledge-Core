"use client";
import { useEffect, useState, type FormEvent } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { api, message, organizationPath } from "@/lib/api/client";
import { useOrganization } from "@/lib/api/queries";
import type { Site } from "@/lib/api/types";
import { Button } from "../ui/button";
import { Card, CardHeader, CardContent, CardTitle } from "../ui/card";
import { useGuard } from "../providers";
import { AssetPicker } from "./files";
import { Globe, Palette, Search } from "lucide-react";
const field =
  "mt-2 w-full rounded-lg border border-input bg-background px-3 py-2.5 text-sm outline-none focus-visible:border-ring focus-visible:ring-2 focus-visible:ring-ring/20";
function AssetField({
  name,
  label,
  value,
  organization,
  onDirty,
}: {
  name: string;
  label: string;
  value: string;
  organization: string;
  onDirty: () => void;
}) {
  const [id, setID] = useState(value),
    [picking, setPicking] = useState(false);
  return (
    <div className="space-y-4 rounded-xl border bg-muted/20 p-5">
      <label className="block text-sm font-medium">
        {label}
        <input name={name} value={id} readOnly className={field} />
      </label>
      {id ? (
        <div className="flex min-h-24 items-center justify-center rounded-lg border bg-background p-3">
          {/* Public raster bytes use the existing public route, not an image proxy.
          公开位图复用现有字节路由，不经过另一个图片代理。 */}
          {/* eslint-disable-next-line @next/next/no-img-element */}
          <img
            src={`/api/v1/files/${encodeURIComponent(id)}/bytes`}
            alt={`${label}预览`}
            loading="lazy"
            decoding="async"
            className="max-h-36 max-w-full object-contain"
          />
        </div>
      ) : (
        <p className="text-sm text-muted-foreground">尚未选择{label}。</p>
      )}
      <div className="flex flex-wrap gap-2">
        <Button
          variant="outline"
          type="button"
          onClick={() => setPicking(true)}
        >
          选择{label}
        </Button>
        <Button
          variant="ghost"
          type="button"
          disabled={!id}
          onClick={() => {
            setID("");
            onDirty();
          }}
        >
          清除{label}
        </Button>
      </div>
      {picking && (
        <AssetPicker
          organization={organization}
          publicImage
          onPick={(a) => {
            setID(a.id);
            onDirty();
            setPicking(false);
          }}
          onClose={() => setPicking(false)}
        />
      )}
    </div>
  );
}
export function SiteSettings() {
  const { organization } = useOrganization(),
    guard = useGuard(),
    [reload, setReload] = useState(0),
    [reloadError, setReloadError] = useState("");
  const query = useQuery({
    queryKey: ["site"],
    queryFn: ({ signal }) => api<Site>("/blog/site", { signal }),
  });
  return (
    <section className="max-w-4xl space-y-6">
      <header className="space-y-3">
        <h1 className="flex items-center gap-3 text-2xl font-semibold">
          <Globe className="size-6 text-primary" aria-hidden="true" />
          站点设置
        </h1>
        <p className="max-w-2xl text-sm leading-7 text-muted-foreground">
          品牌、外观与搜索分享信息分开维护。图片必须为公开位图；引用期间禁止删除或转为私有。
        </p>
      </header>
      <Button
        variant="outline"
        disabled={query.isFetching}
        onClick={async () => {
          if (!guard.canLeave()) return;
          setReloadError("");
          const result = await query.refetch();
          if (result.error) setReloadError(message(result.error));
          else setReload((v) => v + 1);
        }}
      >
        丢弃本地并重新载入站点
      </Button>
      {reloadError && <p role="alert">{reloadError}</p>}
      {query.isPending ? (
        <p role="status">正在读取站点…</p>
      ) : !query.data ? (
        <p role="alert">{message(query.error)}</p>
      ) : (
        <SiteForm
          key={`${organization?.id ?? "none"}:${reload}`}
          initial={query.data}
          organization={organization?.id}
          owner={organization?.role === "owner"}
        />
      )}
    </section>
  );
}
function SiteForm({
  initial,
  organization,
  owner,
}: {
  initial: Site;
  organization?: string;
  owner: boolean;
}) {
  const client = useQueryClient(),
    guard = useGuard(),
    [base, setBase] = useState(initial),
    [dirty, setDirty] = useState(false),
    [error, setError] = useState(""),
    [pending, setPending] = useState(false),
    [saved, setSaved] = useState(false);
  useEffect(() => {
    guard.setDirty(dirty, "site-settings");
    return () => guard.setDirty(false, "site-settings");
  }, [dirty, guard]);
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (pending || !organization || !owner) return;
    const data = new FormData(event.currentTarget);
    setPending(true);
    setError("");
    setSaved(false);
    try {
      await api(organizationPath(organization) + "/site", {
        method: "PUT",
        body: {
          title: data.get("title"),
          description: data.get("description"),
          logo_asset_id: data.get("logo_asset_id"),
          brand_color: data.get("brand_color"),
          theme: data.get("theme"),
          seo_title: data.get("seo_title"),
          seo_description: data.get("seo_description"),
          share_image_asset_id: data.get("share_image_asset_id"),
          expected_version: base.version,
        },
      });
      // The write endpoint returns no body; successful CAS advances exactly one version.
      // 写接口无返回实体；成功 CAS 只推进一版，不采纳可能已再次变化的后台快照。
      setBase({ ...base, version: base.version + 1 });
      setDirty(false);
      setSaved(true);
      await client.invalidateQueries({ queryKey: ["site"] });
    } catch (e) {
      setError(message(e) + " 本地输入保留；请核对当前站点版本后明确重载。");
    } finally {
      setPending(false);
    }
  }
  return (
    <form
      onSubmit={submit}
      onChange={() => {
        setDirty(true);
        setSaved(false);
      }}
      className="space-y-6"
    >
      {!owner && (
        <p className="rounded-xl border bg-muted/30 p-5 text-sm">
          只有组织所有者可以修改站点设置。
        </p>
      )}
      <fieldset disabled={!owner || pending} className="space-y-6">
        <Card>
          <CardHeader>
            <CardTitle>品牌与站点信息</CardTitle>
          </CardHeader>
          <CardContent className="space-y-5">
            <label className="block">
              站点标题
              <input
                name="title"
                className={field}
                required
                maxLength={200}
                defaultValue={base.title}
              />
            </label>
            <label className="block">
              站点描述
              <textarea
                name="description"
                rows={3}
                className={field}
                maxLength={2000}
                defaultValue={base.description}
              />
            </label>
            {organization && (
              <AssetField
                name="logo_asset_id"
                label="Logo 素材"
                value={base.logo_asset_id ?? ""}
                organization={organization}
                onDirty={() => {
                  setDirty(true);
                  setSaved(false);
                }}
              />
            )}
          </CardContent>
        </Card>
        <Card>
          <CardHeader>
            <h2 className="flex items-center gap-2 text-base font-semibold">
              <Palette
                className="size-5 text-muted-foreground"
                aria-hidden="true"
              />
              外观
            </h2>
          </CardHeader>
          <CardContent>
            <div className="grid gap-5 sm:grid-cols-2">
              <label className="block">
                品牌色
                <input
                  className="mt-2 block h-11 w-24 cursor-pointer rounded-lg border bg-background p-1"
                  type="color"
                  name="brand_color"
                  defaultValue={base.brand_color || "#2563eb"}
                />
              </label>
              <label className="block">
                默认主题
                <select
                  className={field}
                  name="theme"
                  defaultValue={base.theme || "system"}
                >
                  <option value="system">跟随系统</option>
                  <option value="light">浅色</option>
                  <option value="dark">深色</option>
                </select>
              </label>
            </div>
          </CardContent>
        </Card>
        <Card>
          <CardHeader>
            <h2 className="flex items-center gap-2 text-base font-semibold">
              <Search
                className="size-5 text-muted-foreground"
                aria-hidden="true"
              />
              搜索与分享
            </h2>
          </CardHeader>
          <CardContent className="space-y-5">
            <label className="block">
              SEO 标题
              <input
                name="seo_title"
                className={field}
                maxLength={200}
                defaultValue={base.seo_title}
              />
            </label>
            <label className="block">
              SEO 描述
              <textarea
                name="seo_description"
                className={field}
                rows={3}
                maxLength={2000}
                defaultValue={base.seo_description}
              />
            </label>
            {organization && (
              <AssetField
                name="share_image_asset_id"
                label="分享图"
                value={base.share_image_asset_id ?? ""}
                organization={organization}
                onDirty={() => {
                  setDirty(true);
                  setSaved(false);
                }}
              />
            )}
          </CardContent>
        </Card>
        <div className="flex flex-wrap items-center gap-4">
          <Button disabled={pending}>{pending ? "保存中…" : "保存站点"}</Button>
          <span className="text-xs text-muted-foreground">
            本地编辑基线 v{base.version}
          </span>
        </div>
      </fieldset>
      {error && <p role="alert">{error}</p>}
      {saved && <p role="status">站点设置已保存。</p>}
    </form>
  );
}
