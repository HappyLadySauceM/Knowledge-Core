"use client";
import { useState, type FormEvent } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { api, message, organizationPath } from "@/lib/api/client";
import { useOrganization } from "@/lib/api/queries";
import type { Site } from "@/lib/api/types";
import { Button } from "../ui/button";
import { AssetPicker } from "./files";
function AssetField({
  name,
  label,
  value,
  organization,
}: {
  name: string;
  label: string;
  value: string;
  organization: string;
}) {
  const [id, setID] = useState(value),
    [picking, setPicking] = useState(false);
  return (
    <div className="space-y-2">
      <label className="block">
        {label}
        <input
          name={name}
          value={id}
          readOnly
          className="mt-1 w-full rounded border p-2"
        />
      </label>
      <Button type="button" onClick={() => setPicking(true)}>
        选择{label}
      </Button>
      <Button type="button" onClick={() => setID("")}>
        清除{label}
      </Button>
      {picking && (
        <AssetPicker
          organization={organization}
          publicImage
          onPick={(a) => {
            setID(a.id);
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
    client = useQueryClient(),
    [error, setError] = useState(""),
    [pending, setPending] = useState(false),
    [saved, setSaved] = useState(false);
  const query = useQuery({
    queryKey: ["site"],
    queryFn: ({ signal }) => api<Site>("/blog/site", { signal }),
  });
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (pending || !organization) return;
    const data = new FormData(event.currentTarget);
    setPending(true);
    setError("");
    setSaved(false);
    try {
      await api(organizationPath(organization.id) + "/site", {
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
          expected_version: query.data?.version,
        },
      });
      await client.invalidateQueries({ queryKey: ["site"] });
      setSaved(true);
    } catch (e) {
      setError(message(e));
    } finally {
      setPending(false);
    }
  }
  return (
    <section className="max-w-2xl space-y-5">
      <h1 className="text-2xl font-semibold">站点设置</h1>
      {query.isPending ? (
        <p>正在读取站点…</p>
      ) : query.error ? (
        <p role="alert">{message(query.error)}</p>
      ) : (
        <form key={query.data?.version} onSubmit={submit} className="space-y-4">
          <fieldset
            disabled={organization?.role !== "owner" || pending}
            className="space-y-4"
          >
            <label className="block">
              站点标题
              <input
                name="title"
                className="mt-1 w-full rounded border p-2"
                required
                maxLength={200}
                defaultValue={query.data?.title}
              />
            </label>
            <label className="block">
              站点描述
              <textarea
                name="description"
                className="mt-1 w-full rounded border p-2"
                maxLength={2000}
                defaultValue={query.data?.description}
              />
            </label>
            {organization && (
              <AssetField
                name="logo_asset_id"
                label="Logo 素材"
                value={query.data?.logo_asset_id ?? ""}
                organization={organization.id}
              />
            )}
            <label className="block">
              品牌色
              <input
                type="color"
                name="brand_color"
                defaultValue={query.data?.brand_color || "#2563eb"}
              />
            </label>
            <label className="block">
              默认主题
              <select name="theme" defaultValue={query.data?.theme || "system"}>
                <option value="system">跟随系统</option>
                <option value="light">浅色</option>
                <option value="dark">深色</option>
              </select>
            </label>
            <label className="block">
              SEO 标题
              <input
                name="seo_title"
                className="w-full border p-2"
                maxLength={200}
                defaultValue={query.data?.seo_title}
              />
            </label>
            <label className="block">
              SEO 描述
              <textarea
                name="seo_description"
                className="w-full border p-2"
                maxLength={2000}
                defaultValue={query.data?.seo_description}
              />
            </label>
            {organization && (
              <AssetField
                name="share_image_asset_id"
                label="分享图"
                value={query.data?.share_image_asset_id ?? ""}
                organization={organization.id}
              />
            )}
            <Button>保存站点</Button>
          </fieldset>
        </form>
      )}
      {organization?.role !== "owner" && (
        <p>只有组织所有者可以修改站点设置。</p>
      )}
      {error && <p role="alert">{error}</p>}
      {saved && <p role="status">站点设置已保存。</p>}
      <p className="text-sm text-muted-foreground">
        站点图片必须为公开位图；引用期间禁止删除或转为私有。
      </p>
    </section>
  );
}
