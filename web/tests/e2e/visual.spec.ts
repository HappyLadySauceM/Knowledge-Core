import { test, expect } from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";
import { FIRST_ID } from "../../src/lib/demo/fixtures";

const pages = [
  { name: "blog", path: "/" },
  { name: "reading", path: "/posts/knowledge-in-motion" },
  { name: "articles", path: "/workspace/articles" },
  { name: "editor", path: `/workspace/articles/${FIRST_ID}` },
  { name: "ai", path: "/workspace/ai" },
  { name: "tasks", path: "/workspace/ai/tasks" },
  { name: "agents", path: "/workspace/ai/agents" },
  { name: "files", path: "/workspace/files" },
  { name: "organization", path: "/workspace/organization" },
  { name: "site-settings", path: "/workspace/settings/site" },
];
for (const route of pages) {
  test(`${route.name}: theme, responsive layout and accessibility`, async ({
    page,
  }, info) => {
    const errors: string[] = [];
    page.on("pageerror", (error) => errors.push(error.message));
    const apiCalls: string[] = [];
    page.on("request", (request) => {
      if (request.url().includes("/api/v1")) apiCalls.push(request.url());
    });
    const response = await page.goto(route.path);
    expect(response?.headers()["x-robots-tag"]).toContain("noindex");
    await expect(
      page.getByText("设计预览", { exact: true }).first(),
    ).toBeVisible();
    if (route.name === "editor")
      await expect(page.getByRole("textbox", { name: "文章标题" })).toHaveValue(
        "让知识流动，而不只是被存储",
      );
    await expect(page.locator("html")).toHaveClass(
      info.project.name.endsWith("dark") ? /dark/ : /light/,
    );
    const overflowing = await page.evaluate(
      () => document.documentElement.scrollWidth > window.innerWidth + 1,
    );
    expect(overflowing, "page must fit its viewport").toBe(false);
    const scan = await new AxeBuilder({ page })
      .withTags(["wcag2a", "wcag2aa", "wcag21aa"])
      .analyze();
    expect(
      scan.violations.map((v) => ({
        id: v.id,
        nodes: v.nodes.map((n) => n.target),
      })),
    ).toEqual([]);
    expect(errors).toEqual([]);
    expect(apiCalls).toEqual([]);
    await page.screenshot({
      path: info.outputPath(`${route.name}-${info.project.name}.png`),
    });
  });
}
