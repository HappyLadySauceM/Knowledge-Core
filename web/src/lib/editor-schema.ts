import { z } from "zod";
import type { Document, Draft } from "./demo/types";

const characters = (value: string) => [...value].length;
const singleLine = (value: string) =>
  [...value].every((character) => {
    const code = character.codePointAt(0)!;
    return code >= 32 && !(code >= 127 && code <= 159);
  });
export const editorSchema = z.object({
  title: z
    .string()
    .trim()
    .min(1, "请填写标题")
    .refine((v) => characters(v) <= 200, "标题最多 200 字符")
    .refine(singleLine, "标题不能包含控制字符"),
  slug: z
    .string()
    .regex(
      /^[a-z0-9][a-z0-9-]{0,99}$/,
      "链接名称限 1–100 个小写字母、数字和连字符",
    ),
  body: z
    .string()
    .refine(
      (v) => new TextEncoder().encode(v).length <= 512 * 1024,
      "正文最多 512 KiB",
    ),
  category: z
    .string()
    .refine((v) => characters(v) <= 80, "分类最多 80 字符")
    .refine(singleLine, "分类不能包含控制字符"),
  tags: z
    .string()
    .refine(
      (v) =>
        v
          .split(/[,，]/)
          .map((t) => t.trim())
          .filter(Boolean).length <= 20,
      "最多 20 个标签",
    )
    .refine(
      (v) =>
        v
          .split(/[,，]/)
          .every((t) => characters(t.trim()) <= 40 && singleLine(t)),
      "每个标签最多 40 字符，不能包含控制字符",
    ),
  visibility: z.enum(["private", "organization"]),
});
export type EditorValues = z.infer<typeof editorSchema>;
export function editorValues(document?: Document): EditorValues {
  return {
    title: document?.title ?? "",
    slug: document?.slug ?? "",
    body: document?.body ?? "",
    category: document?.category ?? "",
    tags: document?.tags.join(", ") ?? "",
    visibility: document?.visibility ?? "organization",
  };
}
export function toDraft(values: EditorValues): Draft {
  return {
    ...values,
    tags: [
      ...new Set(
        values.tags
          .split(/[,，]/)
          .map((v) => v.trim())
          .filter(Boolean),
      ),
    ],
  };
}
