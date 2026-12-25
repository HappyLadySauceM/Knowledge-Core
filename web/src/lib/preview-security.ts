import { Unzip, UnzipInflate } from "fflate";
// Reject oversized or encrypted ZIP containers before inflation.
// 在解压前拒绝过大或加密的 ZIP 容器。
export function checkZipDirectory(buffer: ArrayBuffer) {
  const bytes = new Uint8Array(buffer),
    view = new DataView(buffer);
  let end = -1;
  for (let i = bytes.length - 22; i >= Math.max(0, bytes.length - 65557); i--) {
    if (view.getUint32(i, true) === 0x06054b50) {
      end = i;
      break;
    }
  }
  if (end < 0) throw new Error("文件不是有效的 ZIP 压缩包。");
  const count = view.getUint16(end + 10, true),
    start = view.getUint32(end + 16, true);
  if (
    !count ||
    count > 2000 ||
    start === 0xffffffff ||
    view.getUint16(end + 4, true)
  )
    throw new Error("文档条目过多或格式不受支持。");
  let offset = start,
    total = 0;
  for (let i = 0; i < count; i++) {
    if (offset + 46 > end || view.getUint32(offset, true) !== 0x02014b50)
      throw new Error("文档目录损坏。");
    const size = view.getUint32(offset + 24, true),
      packed = view.getUint32(offset + 20, true);
    total += size;
    if (
      view.getUint16(offset + 8, true) & 1 ||
      size > 20 * 1048576 ||
      total > 100 * 1048576 ||
      (size > 1048576 && size > Math.max(1, packed) * 1000)
    )
      throw new Error("文档加密或展开大小超过预览限额。");
    offset +=
      46 +
      view.getUint16(offset + 28, true) +
      view.getUint16(offset + 30, true) +
      view.getUint16(offset + 32, true);
    if (offset > end) throw new Error("文档目录损坏。");
  }
}
export function checkOfficeZip(buffer: ArrayBuffer) {
  checkZipDirectory(buffer);
  const bytes = new Uint8Array(buffer);
  // Verify actual expansion too: container size declarations are untrusted.
  // 同时核对实际展开大小：容器声明的大小不可信。
  let expanded = 0,
    entries = 0;
  const archive = new Unzip((file) => {
    if (++entries > 2000) throw new Error("文档条目超过预览限额。");
    let length = 0;
    file.ondata = (error, data) => {
      if (error) throw error;
      length += data.length;
      expanded += data.length;
      if (length > 20 * 1048576 || expanded > 100 * 1048576)
        throw new Error("文档实际展开大小超过预览限额。");
    };
    file.start();
  });
  archive.register(UnzipInflate);
  for (let i = 0; i < bytes.length; i += 8192)
    archive.push(bytes.subarray(i, i + 8192), i + 8192 >= bytes.length);
}
