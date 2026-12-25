"use client";
import Image, { type ImageProps } from "next/image";

export function imageBytes(asset: {
  id: string;
  visibility: string;
  generation?: number;
}) {
  const scope = asset.visibility === "public" ? "" : "admin/";
  return (
    "/api/v1/" +
    scope +
    "files/" +
    encodeURIComponent(asset.id) +
    "/bytes" +
    (asset.generation ? "?v=" + asset.generation : "")
  );
}

type Props = Omit<ImageProps, "src" | "unoptimized"> & {
  src: string;
  original?: boolean;
  edge?: 160 | 640 | 1600;
};

export function MediaImage({ src, edge, original, ...props }: Props) {
  const width = Number(props.width);
  const size = edge ?? (width <= 96 ? 160 : width <= 640 ? 640 : 1600);
  const local =
    /^\/api\/v1\/(?:admin\/)?files\/[\w-]+\/bytes(?:\?v=\d+)?$/.test(src);
  const url =
    local && !original
      ? src + (src.includes("?") ? "&" : "?") + "thumb=" + size
      : src;
  return (
    <Image
      key={url}
      decoding="async"
      loading="lazy"
      {...props}
      alt={props.alt}
      unoptimized
      src={url}
      data-display=""
      data-original={local ? src : undefined}
      onLoad={(event) => {
        event.currentTarget.dataset.ready = "";
        props.onLoad?.(event);
      }}
    />
  );
}
