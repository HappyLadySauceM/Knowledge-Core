import type { Asset, AssetVersion } from "./types";

export function assetReferences(body: string) {
  return [...body.matchAll(/asset:([\w-]+)(?:@([1-9]\d*))?/g)].map((m) => ({
    id: m[1],
    revision: m[2] ? Number(m[2]) : undefined,
  }));
}
export function assetVersion(asset: Asset, revision = asset.revision) {
  return asset.versions.find((v) => v.revision === revision);
}
export function snapshotAsset(asset: Asset): AssetVersion {
  return {
    revision: asset.revision,
    name: asset.name,
    kind: asset.kind,
    size: asset.size,
    mime: asset.mime,
    preview: asset.preview,
  };
}
// Pin Markdown references at commit time, so later replacements cannot alter published or historical content.
// 提交时固定 Markdown 引用，防止后续附件替换改变公开或历史内容。
export function pinAssets(body: string, assets: Asset[]) {
  return body.replace(
    /asset:([\w-]+)(?:@([1-9]\d*))?/g,
    (value, id: string, version?: string) => {
      const asset = assets.find((a) => a.id === id);
      if (
        !asset ||
        !assetVersion(asset, version ? Number(version) : asset.revision)
      )
        throw new Error("引用了不存在或尚未就绪的附件版本。");
      return `asset:${id}@${version ?? asset.revision}`;
    },
  );
}
