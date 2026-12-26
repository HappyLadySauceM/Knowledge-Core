import { useState } from "react";
import { Layers, Globe, ImageIcon } from "lucide-react";
import { AssetPicker } from "./real/files";
import { MediaImage } from "./media-image";
import { file } from "./blog-home";
export function ImageField({
  set,
  name,
  value: id,
  title,
}: {
  set: (value: string) => void;
  name:
    "sidebar" | "avatar" | "logo_asset_id" | "icon" | "share_image_asset_id";
  value: string;
  title: string;
}) {
  const [open, toggle] = useState(false);
  return (
    <div className="asset-field">
      <input type="hidden" name={name} value={id} />
      <div className="asset-swatch">
        {id ? (
          <MediaImage alt={title} src={file(id)} width={48} height={48} />
        ) : name === "logo_asset_id" ? (
          <Layers />
        ) : name === "icon" ? (
          <Globe />
        ) : (
          <ImageIcon />
        )}
      </div>
      <div className="min-w-0">
        <b>{title}</b>
        {id ? (
          <div className="mt-1 flex flex-wrap items-center gap-x-3 text-xs">
            <a
              className="action-link"
              href={file(id)}
              target="_blank"
              rel="noreferrer"
            >
              查看原图
            </a>
            <button
              type="button"
              className="text-destructive"
              aria-label={"移除" + title}
              onClick={() => set("")}
            >
              移除
            </button>
          </div>
        ) : (
          <small className="block">
            {name === "logo_asset_id"
              ? "默认图标"
              : name === "icon"
                ? "浏览器默认"
                : "未设置"}
          </small>
        )}
      </div>
      <button
        type="button"
        className="asset-select"
        aria-label={(id ? "更换" : "选择") + title}
        onClick={() => toggle(true)}
      >
        {id ? "更换" : "选择"}图片
      </button>
      {open && (
        <AssetPicker
          publicImage
          title={"选择" + title}
          onClose={() => toggle(false)}
          onPick={(a) => {
            set(a.id);
            toggle(false);
          }}
        />
      )}
    </div>
  );
}
