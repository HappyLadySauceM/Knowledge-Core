import { describe, expect, it } from "vitest";
import { editorSchema, editorValues, toDraft } from "./editor-schema";

describe("draft input boundaries", () => {
  const valid = { ...editorValues(), title: "文章", slug: "note" };
  it("counts Unicode characters and UTF-8 body bytes independently", () => {
    expect(
      editorSchema.safeParse({ ...valid, title: "😀".repeat(200) }).success,
    ).toBe(true);
    expect(
      editorSchema.safeParse({ ...valid, title: "😀".repeat(201) }).success,
    ).toBe(false);
    expect(
      editorSchema.safeParse({ ...valid, body: "文".repeat(180000) }).success,
    ).toBe(false);
  });
  it("validates URL identifiers and inert metadata", () => {
    expect(
      editorSchema.safeParse({ ...valid, slug: "../../escape" }).success,
    ).toBe(false);
    expect(
      editorSchema.safeParse({ ...valid, title: "name\u0001" }).success,
    ).toBe(false);
    expect(
      editorSchema.safeParse({ ...valid, category: "bad\ncategory" }).success,
    ).toBe(false);
  });
  it("normalizes tags without mutating the form buffer", () => {
    const input = { ...valid, tags: " 技术， 写作,技术 , " };
    expect(toDraft(input).tags).toEqual(["技术", "写作"]);
    expect(input.tags).toBe(" 技术， 写作,技术 , ");
  });
});
