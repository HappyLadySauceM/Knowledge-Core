import { expect, it } from "vitest";
import { zipSync, strToU8 } from "fflate";
import { parseNote, unpack, projectFiles } from "./notebook";
it("保留属性及图片尺寸并忽略代码示例", () => {
  const n = parseNote(
    "---\naliases: [海]\ntags: [海岸]\n---\n# 风\n![[图.png|400]]\n\n[[山|路径]] #笔记\n\n`[[忽略]]`\n~~~\n# 示例\n#代码\n~~~",
    "demo.md",
  );
  expect(n.note.title).toBe("风");
  expect(JSON.parse(n.note.properties)).toEqual({ aliases: ["海"] });
  expect(n.labels).toEqual(["海岸", "笔记"]);
  expect(n.refs.map((r) => [r.url, r.label])).toEqual([
    ["图.png", "400"],
    ["山", "路径"],
  ]);
});
it("限制附件路径及 YAML 别名", () => {
  expect(() => unpack(zipSync({ "../bad.md": strToU8("bad") }))).toThrow();
  expect(() => parseNote("---\na: &a hi\nb: *a\n---\n", "a.md")).toThrow();
});

import { planVault } from "./vault";
it("识别外层笔记库文件夹、相对路径及别名，重名不猜测", () => {
  const plan = planVault(
    new Map([
      ["库/笔记/首页.md", strToU8("[[课程/甲#正文]] ![[图/湖.png]]")],
      ["库/课程/甲.md", strToU8("---\naliases: [介绍]\n---\n## 正文")],
      ["库/其他/甲.md", strToU8("其他")],
      ["库/图/湖.png", new Uint8Array()],
    ]),
    [],
  );
  expect(plan.missing).toEqual([]);
  expect(plan.resolve("库/笔记/首页.md", "介绍")).toBe("库/课程/甲.md");
  expect(plan.resolve("库/笔记/首页.md", "甲")).toBeUndefined();
  expect(plan.resolve("库/笔记/首页.md", "../图/湖.png")).toBe("库/图/湖.png");
});

it("项目 ZIP 保留构建目录内的相对路径并校验 WASM 模块", async () => {
  const index = strToU8('<script src="./assets/main.js"></script>');
  const zip = (entries: Record<string, Uint8Array>) =>
    new Blob([Uint8Array.from(zipSync(entries))]);
  const files = await projectFiles(
    zip({
      "dist/index.html": index,
      "dist/assets/main.js": strToU8("fetch('test.wasm')"),
      "dist/test.wasm": Uint8Array.of(0, 97, 115, 109, 1, 0, 0, 0),
    }),
  );
  expect([...files.keys()]).toEqual([
    "index.html",
    "assets/main.js",
    "test.wasm",
  ]);
  await expect(projectFiles(zip({ "a.js": index }))).rejects.toThrow(
    "index.html",
  );
  await expect(
    projectFiles(zip({ "index.html": index, "../a.js": index })),
  ).rejects.toThrow("路径");
  await expect(
    projectFiles(zip({ "index.html": index, "bad.wasm": index })),
  ).rejects.toThrow("WASM");
});
