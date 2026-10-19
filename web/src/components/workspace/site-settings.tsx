"use client";
import { useEffect, useRef, useState, useSyncExternalStore } from "react";
import { Eye, Globe, Palette, Save, Search } from "lucide-react";
import { SafeLink, useGuard } from "../providers";
import { useDemo } from "../prototype-context";
import { Button } from "../ui/button";
import { Input } from "../ui/input";
import { Textarea } from "../ui/textarea";
import { primaryForeground } from "@/lib/demo/workspace-store";
import { AssetPicker, AssetPreview } from "./files";
import {
  Field,
  Modal,
  ModulePage,
  Panel,
  Selection,
  useAction,
} from "./common";
import type { SiteSettings } from "@/lib/demo/types";

const subscribeHydration = () => () => {};

export function SiteSettingsPage() {
  const ready = useSyncExternalStore(
    subscribeHydration,
    () => true,
    () => false,
  );
  const { state, store } = useDemo(),
    guard = useGuard(),
    action = useAction();
  const [values, setValues] = useState(() => ({ ...state.site })),
    [base, setBase] = useState(() => ({ ...state.site })),
    [picker, setPicker] = useState<"logo" | "shareImage" | null>(null),
    [visitor, setVisitor] = useState(false);
  const latest = useRef(values);
  useEffect(() => {
    latest.current = values;
  }, [values]);
  const dirty = JSON.stringify(values) !== JSON.stringify(base),
    owner = store.actor().role === "owner";
  useEffect(() => {
    guard.setDirty(dirty);
    return () => guard.setDirty(false);
  }, [dirty, guard]);
  function patch<T extends keyof SiteSettings>(key: T, value: SiteSettings[T]) {
    setValues({ ...values, [key]: value });
  }
  async function save() {
    const captured = { ...values };
    if (
      await action.run(
        () => store.saveSite(captured),
        "站点设置已保存，公开知识库已同步展示。",
      )
    ) {
      setBase(captured);
      if (JSON.stringify(latest.current) === JSON.stringify(captured))
        setValues(captured);
    }
  }
  return (
    <ModulePage
      title="站点设置"
      description="一个组织，一处共同的知识空间。调整基础信息、品牌和分享展示，保存后查看知识库效果。"
      message={action.message}
      actions={
        <>
          <Button size="sm" variant="outline" onClick={() => setVisitor(true)}>
            <Eye className="size-4" />
            新访客预览
          </Button>
          <Button asChild size="sm" variant="outline">
            <SafeLink href="/">查看知识库</SafeLink>
          </Button>
          <Button
            size="sm"
            disabled={!ready || !owner || !dirty || action.busy}
            onClick={save}
          >
            <Save className="size-4" />
            保存设置
          </Button>
        </>
      }
    >
      {!owner && (
        <p role="status" className="rounded-lg border bg-muted p-4 text-sm">
          只有组织所有者可修改站点设置。当前为只读预览。
        </p>
      )}
      <fieldset
        disabled={!ready || !owner}
        className="grid min-w-0 gap-5 xl:grid-cols-[minmax(0,1fr)_320px]"
      >
        <div className="min-w-0 space-y-5">
          <Panel title="基础信息">
            <div className="mb-4 flex items-center gap-2 text-xs text-muted-foreground">
              <Globe className="size-4 text-primary" />
              知识库标题与首页介绍
            </div>
            <div className="space-y-4">
              <Field label="站点标题">
                <Input
                  value={values.title}
                  maxLength={120}
                  onChange={(e) => patch("title", e.target.value)}
                />
              </Field>
              <Field label="站点介绍">
                <Textarea
                  value={values.description}
                  rows={4}
                  maxLength={2000}
                  onChange={(e) => patch("description", e.target.value)}
                />
              </Field>
            </div>
          </Panel>
          <Panel title="品牌与主题">
            <div className="mb-4 flex items-center gap-2 text-xs text-muted-foreground">
              <Palette className="size-4 text-primary" />
              品牌图片来自公开图片库
            </div>
            <div className="space-y-4">
              <div>
                <p className="mb-2 text-xs font-medium">站点 Logo</p>
                {values.logo &&
                  state.assets.find((a) => a.id === values.logo) && (
                    <div className="mb-3 max-w-40">
                      <AssetPreview
                        asset={state.assets.find((a) => a.id === values.logo)!}
                      />
                    </div>
                  )}
                <div className="flex gap-2">
                  <Button
                    variant="outline"
                    size="sm"
                    onClick={() => setPicker("logo")}
                  >
                    选择 Logo
                  </Button>
                  {values.logo && (
                    <Button
                      variant="ghost"
                      size="sm"
                      onClick={() => patch("logo", "")}
                    >
                      移除 Logo
                    </Button>
                  )}
                </div>
              </div>
              <Field label="品牌色">
                <div className="flex gap-3">
                  <input
                    type="color"
                    aria-label="选择品牌色"
                    className="h-9 w-12 rounded border bg-card"
                    value={
                      /^#[\da-f]{6}$/i.test(values.color)
                        ? values.color
                        : "#2563eb"
                    }
                    onChange={(e) => patch("color", e.target.value)}
                  />
                  <Input
                    value={values.color}
                    onChange={(e) => patch("color", e.target.value)}
                  />
                </div>
              </Field>
              <p className="text-xs text-muted-foreground">
                按钮自动选择浅色或深色文字，阅读链接使用对比度合格的颜色。
              </p>
              <Selection
                label="新访客默认主题"
                value={values.theme}
                onChange={(v) => patch("theme", v as SiteSettings["theme"])}
                options={[
                  { value: "system", label: "跟随系统" },
                  { value: "light", label: "浅色" },
                  { value: "dark", label: "深色" },
                ]}
              />
              <p className="text-xs leading-6 text-muted-foreground">
                访客已保存的手动主题优先。修改默认主题不会覆盖当前工作台的主题选择。
              </p>
            </div>
          </Panel>
          <Panel title="搜索与分享">
            <div className="mb-4 flex items-center gap-2 text-xs text-muted-foreground">
              <Search className="size-4 text-primary" />
              展示未来接入后的效果；设计稿继续禁止收录
            </div>
            <div className="space-y-4">
              <Field label="默认搜索标题">
                <Input
                  value={values.seoTitle}
                  onChange={(e) => patch("seoTitle", e.target.value)}
                />
              </Field>
              <Field label="默认搜索描述">
                <Textarea
                  value={values.seoDescription}
                  rows={3}
                  onChange={(e) => patch("seoDescription", e.target.value)}
                />
              </Field>
              <div>
                <p className="mb-2 text-xs font-medium">分享图片</p>
                <div className="flex gap-2">
                  <Button
                    variant="outline"
                    size="sm"
                    onClick={() => setPicker("shareImage")}
                  >
                    选择分享图片
                  </Button>
                  {values.shareImage && (
                    <Button
                      variant="ghost"
                      size="sm"
                      onClick={() => patch("shareImage", "")}
                    >
                      移除分享图片
                    </Button>
                  )}
                </div>
              </div>
            </div>
          </Panel>
        </div>
        <div className="min-w-0 space-y-5">
          <Panel title="品牌效果">
            <div className="rounded-lg border p-4">
              <h3 className="break-words text-lg font-semibold">
                {values.title || "站点标题"}
              </h3>
              <p className="mt-3 text-xs leading-6 text-muted-foreground">
                {values.description}
              </p>
              <span
                className="mt-4 inline-block rounded-lg px-3 py-2 text-xs"
                style={{
                  background: /^#[\da-f]{6}$/i.test(values.color)
                    ? values.color
                    : "#2563eb",
                  color: primaryForeground(values.color),
                }}
              >
                浏览文档
              </span>
            </div>
          </Panel>
          <Panel title="搜索结果示意">
            <p className="text-xs text-muted-foreground">
              blog.example.invalid
            </p>
            <p className="mt-2 text-base text-primary">
              {values.seoTitle || values.title}
            </p>
            <p className="mt-2 text-xs leading-6 text-muted-foreground">
              {values.seoDescription || values.description}
            </p>
          </Panel>
          <Panel title="分享卡片示意">
            {state.assets.find((a) => a.id === values.shareImage) && (
              <AssetPreview
                asset={state.assets.find((a) => a.id === values.shareImage)!}
              />
            )}
            <p className="mt-3 text-sm font-semibold">
              {values.seoTitle || values.title}
            </p>
            <p className="mt-2 text-xs leading-6 text-muted-foreground">
              {values.seoDescription || values.description}
            </p>
          </Panel>
          <p role="status" className="text-xs text-muted-foreground">
            {dirty
              ? "有未保存的设置；知识库仍显示已保存内容。"
              : "设置已保存。"}
          </p>
        </div>
      </fieldset>
      <AssetPicker
        open={Boolean(picker)}
        onClose={() => setPicker(null)}
        imageOnly
        publicOnly
        onSelect={(a) => {
          if (picker)
            setValues({
              ...values,
              [picker]: a.id,
            });
        }}
      />
      <Modal
        title="新访客主题预览"
        description="使用已保存的站点默认主题，不覆盖当前浏览器的手动主题偏好。"
        open={visitor}
        onClose={() => setVisitor(false)}
      >
        <div
          className="rounded-xl border p-6"
          style={
            state.site.theme === "dark"
              ? { background: "#191C22", color: "#ECF0F7" }
              : state.site.theme === "light"
                ? { background: "#FFFFFF", color: "#172033" }
                : undefined
          }
        >
          <p className="text-xs">
            默认主题：
            {
              { dark: "深色", light: "浅色", system: "跟随系统" }[
                state.site.theme
              ]
            }
          </p>
          <h3 className="mt-4 text-xl font-semibold">{state.site.title}</h3>
          <p className="mt-4 text-sm leading-7">{state.site.description}</p>
        </div>
      </Modal>
    </ModulePage>
  );
}
