import { test, expect, type Page } from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";
async function group(page: Page) {
  await page.goto("/workspace/ai");
  await expect(
    page.getByRole("heading", { name: "组织群聊", exact: true, level: 1 }),
  ).toBeVisible();
}
async function close(page: Page, name: string) {
  await page
    .getByRole("dialog", { name, exact: true })
    .getByRole("button", { name: "关闭", exact: true })
    .click();
}
async function send(page: Page, text: string) {
  await page.getByRole("textbox", { name: "群消息", exact: true }).fill(text);
  await page.getByRole("button", { name: "发送消息", exact: true }).click();
  await expect(page.getByRole("log", { name: "群聊消息" })).toContainText(text);
}

test("tree folding and persisted resizing keep navigation and keyboard controls usable", async ({
  page,
}) => {
  await page.goto("/workspace/files");
  const tree = page.getByRole("navigation", { name: "文件目录树" });
  await expect(
    tree.getByRole("button", { name: "agent-0", exact: true }),
  ).toHaveCount(0);
  await tree.getByRole("button", { name: "展开 sandbox", exact: true }).click();
  await expect(
    tree.getByRole("button", { name: "agent-0", exact: true }),
  ).toBeVisible();
  await tree.getByRole("button", { name: "折叠 images", exact: true }).click();
  await expect(
    tree.getByRole("button", { name: "品牌素材", exact: true }),
  ).toHaveCount(0);
  await page.getByRole("button", { name: "文件详细内容", exact: true }).click();
  const separator = page.getByRole("separator", { name: "调整目录侧栏宽度" });
  await separator.focus();
  await page.keyboard.press("End");
  await expect(separator).toHaveAttribute("aria-valuenow", "360");
  await page.reload();
  await expect(
    page.getByRole("separator", { name: "调整目录侧栏宽度" }),
  ).toHaveAttribute("aria-valuenow", "360");
  await page.getByRole("button", { name: "收起目录侧栏", exact: true }).click();
  await expect(tree).not.toBeVisible();
  await page.getByRole("button", { name: "展开目录侧栏", exact: true }).click();
  await expect(tree).toBeVisible();
});

test("internal dragging moves a file through the same guarded operation as the menu", async ({
  page,
}) => {
  await page.goto("/workspace/files");
  await page.getByRole("button", { name: "新建文件", exact: true }).click();
  await page.getByRole("textbox", { name: "文本文件名称" }).fill("可拖拽.md");
  await page.getByRole("textbox", { name: "Markdown 正文" }).fill("# 拖拽");
  await page.getByRole("button", { name: "创建文本文件", exact: true }).click();
  await expect(page.getByRole("dialog")).toContainText("已保存 v1");
  await close(page, "编辑文本附件");
  const tree = page.getByRole("navigation", { name: "文件目录树" });
  await page
    .getByRole("link", { name: "目录文件 可拖拽.md", exact: true })
    .dragTo(tree.getByRole("button", { name: "attachment", exact: true }));
  await expect(page.getByRole("status")).toContainText("已移动");
  await tree.getByRole("button", { name: "attachment", exact: true }).click();
  await page.getByRole("button", { name: "文件详细内容", exact: true }).click();
  await expect(page.getByRole("button", { name: /可拖拽.md/ })).toBeVisible();
  await page
    .getByRole("button", { name: /可拖拽.md/ })
    .locator("..")
    .getByRole("button", { name: "文件操作菜单", exact: true })
    .click();
  await page.getByRole("menuitem", { name: "重命名或移动文件" }).click();
  await expect(page.getByRole("dialog", { name: "文件详情" })).toBeVisible();
});

test("group references are pinned, reply targets persist and image previews enlarge", async ({
  page,
}) => {
  await group(page);
  await send(page, `${new URL(page.url()).origin}/docs/knowledge-in-motion`);
  await expect(page.getByRole("log", { name: "群聊消息" })).toContainText(
    "文档版本引用",
  );
  await page
    .getByRole("log")
    .getByRole("button", { name: "回复消息", exact: true })
    .first()
    .click();
  await send(page, "回复原来的讨论。 ");
  await expect(page.getByRole("log")).toContainText("回复：");
  await send(
    page,
    `${new URL(page.url()).origin}/workspace/files?file=asset-cover&version=1`,
  );
  await page
    .getByRole("log")
    .getByRole("button", { name: "放大 知识流动.png", exact: true })
    .click();
  await expect(
    page
      .getByRole("dialog")
      .getByRole("img", { name: "知识流动.png", exact: true }),
  ).toBeVisible();
});

test("group uploads support media controls and hide private references after identity changes", async ({
  page,
}) => {
  await group(page);
  const wav = Buffer.alloc(64);
  wav.write("RIFF", 0);
  wav.writeUInt32LE(56, 4);
  wav.write("WAVEfmt ", 8);
  wav.writeUInt32LE(16, 16);
  wav.writeUInt16LE(1, 20);
  wav.writeUInt16LE(1, 22);
  wav.writeUInt32LE(8000, 24);
  wav.writeUInt32LE(16000, 28);
  wav.writeUInt16LE(2, 32);
  wav.writeUInt16LE(16, 34);
  wav.write("data", 36);
  wav.writeUInt32LE(20, 40);
  const transfer = await page.evaluateHandle(
    (bytes) => {
      const data = new DataTransfer();
      data.items.add(
        new File([Uint8Array.from(bytes)], "私有录音.wav", {
          type: "audio/wav",
        }),
      );
      return data;
    },
    [...wav],
  );
  await page
    .getByRole("textbox", { name: "群消息", exact: true })
    .dispatchEvent("drop", { dataTransfer: transfer });
  await expect(
    page.getByRole("button", { name: "发送消息", exact: true }),
  ).toBeEnabled();
  await page.getByRole("button", { name: "发送消息", exact: true }).click();
  await expect(page.getByRole("log").locator("audio")).toHaveCount(1);
  await expect(page.getByRole("log").locator("audio")).toHaveAttribute(
    "src",
    /^blob:/,
  );
  await page
    .getByLabel("演示身份", { exact: true })
    .selectOption({ label: "成员" });
  await expect(page.getByRole("log").locator("audio")).toHaveCount(0);
  await expect(page.getByRole("log")).not.toContainText("私有录音.wav");
  await expect(page.getByRole("log")).toContainText("私有引用不可访问");
});

test("discussion extraction is reviewed into an existing knowledge document and a versioned Skill", async ({
  page,
}) => {
  await group(page);
  await page.getByRole("button", { name: "沉淀本轮讨论", exact: true }).click();
  await page.getByRole("link", { name: "处理更新候选", exact: true }).click();
  const dialog = page.getByRole("dialog", { name: "知识更新候选" });
  await expect(dialog).toContainText("关键词匹配");
  await page.getByRole("textbox", { name: "未解决问题（每行一个）" }).fill("");
  await page
    .getByRole("button", { name: "确认更新知识与 Skill", exact: true })
    .click();
  await expect(dialog).toContainText("已更新知识和 Skill");
  await close(page, "知识更新候选");
  await page.getByRole("button", { name: "知识", exact: true }).click();
  await page.getByRole("button", { name: /文档发布规范.*v2/ }).click();
  await expect(page.getByRole("dialog")).toContainText("知识片段");
  await expect(
    page.getByLabel("知识版本", { exact: true }).locator("option"),
  ).toHaveCount(2);
  await close(page, "文档发布规范");
  await page.getByRole("button", { name: "Skill", exact: true }).click();
  await page.getByRole("button", { name: /发布检查.*v2/ }).click();
  await expect(page.getByRole("dialog")).toContainText(
    "name: publishing-check",
  );
});

test("unknown classifications remain pending and an exhausted message range does not create another candidate", async ({
  page,
}) => {
  await group(page);
  await page
    .getByLabel("提炼演示场景", { exact: true })
    .selectOption("unknown");
  await page
    .getByRole("button", { name: "模拟安静窗口到期", exact: true })
    .click();
  await page.getByRole("link", { name: "处理更新候选", exact: true }).click();
  await expect(page.getByRole("dialog")).toContainText("不会自动新建");
  await expect(
    page.getByRole("button", { name: "确认更新知识与 Skill", exact: true }),
  ).toBeDisabled();
  await close(page, "知识更新候选");
  await page.getByRole("link", { name: "组织群聊", exact: true }).click();
  await page.getByRole("button", { name: "沉淀本轮讨论", exact: true }).click();
  await expect(
    page.getByRole("status").filter({ hasText: "重复范围" }),
  ).toBeVisible();
});

test("configured automatic domains update knowledge and Skill without enabling the new Skill for an Agent", async ({
  page,
}) => {
  await page.goto("/workspace/knowledge");
  await page.getByRole("button", { name: /素材管理/ }).click();
  await page
    .getByLabel("自动更新策略", { exact: true })
    .selectOption("automatic");
  await page.getByRole("button", { name: "保存领域设置", exact: true }).click();
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await page.getByRole("link", { name: "组织群聊", exact: true }).click();
  await send(page, "素材管理：附件必须记录版本，图片素材权限需要检查。 ");
  await page.getByRole("button", { name: "沉淀本轮讨论", exact: true }).click();
  await page.getByRole("link", { name: "查看沉淀记录", exact: true }).click();
  await expect(page.getByRole("dialog")).toContainText("未自动授权 Agent");
  await close(page, "知识更新候选");
  await page.getByRole("button", { name: "Skill", exact: true }).click();
  await expect(
    page.getByRole("button", { name: /素材管理工作流程/ }),
  ).toBeVisible();
});

test("memory forms preserve failed edits, sources remain inspectable and narrow-screen controls are accessible", async ({
  page,
}) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto("/workspace/knowledge");
  await page.getByRole("button", { name: /文档发布规范/ }).click();
  await page
    .getByRole("textbox", { name: "领域说明" })
    .fill("需要保留的字段输入。");
  await page.getByLabel("演示场景", { exact: true }).selectOption("failure");
  await page.getByRole("button", { name: "保存领域设置", exact: true }).click();
  await expect(page.getByRole("textbox", { name: "领域说明" })).toHaveValue(
    "需要保留的字段输入。",
  );
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth + 1,
    ),
  ).toBe(true);
  await page.getByLabel("演示场景", { exact: true }).selectOption("normal");
  expect(
    (
      await new AxeBuilder({ page })
        .withTags(["wcag2a", "wcag2aa", "wcag21aa"])
        .analyze()
    ).violations,
  ).toEqual([]);
});

test("pane focus transfers space and pasted external links create information cards without picker buttons", async ({
  page,
}) => {
  await page.goto("/workspace/files");
  const detail = page.getByRole("button", {
    name: "文件详细内容",
    exact: true,
  });
  await page
    .getByRole("navigation", { name: "文件目录树" })
    .getByRole("button", { name: "documents", exact: true })
    .click();
  await expect(detail).toHaveAttribute("aria-expanded", "false");
  await detail.click();
  await expect(detail).toHaveAttribute("aria-expanded", "true");
  await page
    .getByRole("navigation", { name: "文件目录树" })
    .getByRole("button", { name: "展开 写作资料", exact: true })
    .click();
  const treeFile = page
    .getByRole("navigation", { name: "文件目录树" })
    .getByRole("link", { name: "目录文件 编辑协作指南.pdf", exact: true });
  await expect(treeFile).toHaveAttribute("draggable", "true");
  await page.goto("/workspace/ai");
  await expect(
    page.getByRole("button", { name: "引用站点文档", exact: true }),
  ).toHaveCount(0);
  await page
    .getByRole("textbox", { name: "群消息", exact: true })
    .fill("https://example.com/research");
  await expect(page.getByLabel("链接识别预览")).toContainText("example.com");
  await page.getByRole("button", { name: "发送消息", exact: true }).click();
  await expect(
    page.getByRole("log").getByRole("link", { name: /example.com/ }),
  ).toHaveAttribute("href", "https://example.com/research");
});
