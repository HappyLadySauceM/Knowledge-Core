import { test, expect } from "@playwright/test";
import path from "node:path";

test("real document readers open safe content and readonly previews exclude management fields", async ({
  page,
}, testInfo) => {
  await page.goto("/workspace/files");
  await page
    .getByLabel("添加本地文件")
    .setInputFiles(
      ["sample.pdf", "sample.docx", "sample.xlsx"].map((name) =>
        path.resolve("tests/fixtures/preview", name),
      ),
    );
  await page
    .getByRole("navigation", { name: "文件目录树" })
    .getByRole("button", { name: "documents", exact: true })
    .click();
  for (const name of ["sample.pdf", "sample.docx", "sample.xlsx"]) {
    await page
      .getByRole("button", { name: new RegExp(name.replace(".", "\\.")) })
      .click();
    const viewer = page.getByRole("dialog", { name, exact: true });
    await expect(viewer).toContainText("引用位置");
    await expect(viewer.getByLabel("文件名称")).toHaveCount(0);
    await expect(viewer.getByLabel("附件版本")).toHaveCount(0);
    await expect(viewer.getByRole("link", { name: "下载文件" })).toBeVisible();
    if (name.endsWith(".pdf"))
      await expect(viewer.locator("canvas")).toHaveAttribute(
        "width",
        /^[1-9]\d*$/,
      );
    if (name.endsWith(".docx")) {
      await expect(viewer).toContainText("DOCX preview fixture");
      await expect(viewer).toContainText("Table value");
      await expect(viewer.locator('[href^="javascript:"]')).toHaveCount(0);
    }
    if (name.endsWith(".xlsx")) {
      await expect(viewer).toContainText("Row 1");
      await viewer.getByRole("button", { name: "下一页", exact: true }).click();
      await expect(viewer).toContainText("Row 105");
      await viewer.getByLabel("工作表").selectOption("1");
      await expect(viewer).toContainText("Second sheet");
    }
    await page.screenshot({
      path: testInfo.outputPath(
        "reader-" + name.split(".")[1] + "-desktop-light.png",
      ),
    });
    await viewer.getByRole("button", { name: "关闭", exact: true }).click();
  }
});

test("fixed file panes have no selection or resize controls and the group page has no outer scrolling", async ({
  page,
}) => {
  await page.goto("/workspace/files");
  await expect(page.getByRole("checkbox")).toHaveCount(0);
  await expect(
    page.getByRole("separator", { name: "调整目录侧栏宽度" }),
  ).toHaveCount(0);
  await expect(page.getByText("浏览器内存演示", { exact: true })).toHaveCount(
    0,
  );
  const width = await page
    .getByRole("navigation", { name: "文件目录树" })
    .boundingBox();
  await page
    .getByRole("navigation", { name: "文件目录树" })
    .getByRole("button", { name: "images", exact: true })
    .click();
  expect(
    (await page.getByRole("navigation", { name: "文件目录树" }).boundingBox())
      ?.width,
  ).toBe(width?.width);
  await page.goto("/workspace/ai");
  expect(
    await page.evaluate(
      () => document.documentElement.scrollHeight <= innerHeight + 1,
    ),
  ).toBe(true);
  await expect(
    page.getByRole("button", { name: "发送消息", exact: true }),
  ).toBeVisible();
});

test("corrupt Office files fail safely while archive files only offer metadata and download", async ({
  page,
}) => {
  await page.goto("/workspace/files");
  await page.getByLabel("添加本地文件").setInputFiles([
    {
      name: "broken.docx",
      mimeType:
        "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
      buffer: Buffer.from("invalid"),
    },
    {
      name: "archive.zip",
      mimeType: "application/zip",
      buffer: Buffer.from("not unpacked"),
    },
  ]);
  await page
    .getByRole("navigation", { name: "文件目录树" })
    .getByRole("button", { name: "documents", exact: true })
    .click();
  await page.getByRole("button", { name: /broken.docx/ }).click();
  await expect(page.getByRole("dialog")).toContainText("不是有效");
  await expect(
    page.getByRole("dialog").getByRole("link", { name: "下载文件" }),
  ).toBeVisible();
  await page
    .getByRole("dialog")
    .getByRole("button", { name: "关闭", exact: true })
    .click();
  await page
    .getByRole("navigation", { name: "文件目录树" })
    .getByRole("button", { name: "attachment", exact: true })
    .click();
  await page.getByRole("button", { name: /archive.zip/ }).click();
  await expect(page.getByRole("dialog")).toContainText("此格式不提供内容预览");
  await expect(
    page.getByRole("dialog").getByRole("link", { name: "下载文件" }),
  ).toBeVisible();
  await expect(page.getByRole("dialog").locator("iframe,canvas")).toHaveCount(
    0,
  );
});
