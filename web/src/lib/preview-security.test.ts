import { describe, it, expect } from "vitest";
import { readFileSync } from "node:fs";
import { checkOfficeZip } from "./preview-security";
function buffer(bytes: Buffer) {
  return Uint8Array.from(bytes).buffer;
}
describe("Office preview boundaries", () => {
  it("accepts real DOCX and XLSX containers", () => {
    for (const name of ["sample.docx", "sample.xlsx"])
      expect(() =>
        checkOfficeZip(buffer(readFileSync("tests/fixtures/preview/" + name))),
      ).not.toThrow();
  });
  it("rejects corrupt, encrypted and oversized containers before inflation", () => {
    expect(() => checkOfficeZip(buffer(Buffer.from("invalid")))).toThrow(
      "有效",
    );
    const bytes = readFileSync("tests/fixtures/preview/sample.docx"),
      view = new DataView(buffer(bytes));
    let offset = 0;
    while (view.getUint32(offset, true) !== 0x02014b50) offset++;
    view.setUint16(offset + 8, 1, true);
    expect(() => checkOfficeZip(view.buffer)).toThrow("加密");
    view.setUint16(offset + 8, 0, true);
    view.setUint32(offset + 24, 21 * 1048576, true);
    expect(() => checkOfficeZip(view.buffer)).toThrow("限额");
  });
});
