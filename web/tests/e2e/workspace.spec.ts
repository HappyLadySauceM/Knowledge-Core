import { test, expect } from "@playwright/test";
import { readFileSync } from "node:fs";
import { FIRST_ID } from "../../src/lib/demo/fixtures";

test("multiple agents reply only when mentioned and conversation drafts stay separate", async ({
  page,
}) => {
  await page.goto("/workspace/ai");
  await page.getByRole("button", { name: "@写作助手", exact: true }).click();
  await page.getByRole("button", { name: "@校对助手", exact: true }).click();
  await page
    .getByRole("textbox", { name: "群消息", exact: true })
    .fill("分别给出结构和表达建议");
  await page.getByRole("button", { name: "发送消息", exact: true }).click();
  await expect(page.getByRole("log")).toContainText("分别给出结构和表达建议");
  await expect(
    page.getByRole("log").getByText(/合成演示回复，未调用模型/),
  ).toHaveCount(2);
  await page.getByRole("button", { name: "新建群" }).click();
  await page.getByRole("textbox", { name: "群聊名称" }).fill("单独的研究讨论");
  await page.getByRole("checkbox", { name: "校对助手", exact: true }).check();
  await page.getByRole("button", { name: "保存群聊" }).click();
  await page
    .getByRole("textbox", { name: "群消息", exact: true })
    .fill("另一个会话中的未发送内容");
  await page.getByRole("button", { name: /下一篇文档 · 编辑讨论/ }).click();
  await expect(
    page.getByRole("textbox", { name: "群消息", exact: true }),
  ).toHaveValue("");
  await expect(
    page.getByRole("log").getByText(/合成演示回复，未调用模型/),
  ).toHaveCount(2);
  await page.getByRole("button", { name: /单独的研究讨论/ }).click();
  await expect(
    page.getByRole("textbox", { name: "群消息", exact: true }),
  ).toHaveValue("另一个会话中的未发送内容");
  await expect(page.getByRole("log")).not.toContainText(
    "分别给出结构和表达建议",
  );
});

test("a dispatched task produces a pending document proposal without publishing", async ({
  page,
}) => {
  await page.goto("/workspace/ai");
  await page.getByRole("button", { name: "分派任务", exact: true }).click();
  await page.getByRole("textbox", { name: "任务标题" }).fill("浏览器协作任务");
  await page
    .getByRole("textbox", { name: "任务说明" })
    .fill("补充组织中的协作案例");
  await page
    .getByLabel("结果提交方式", { exact: true })
    .selectOption("proposal");
  await page.getByRole("button", { name: "确认分派" }).click();
  await page.getByRole("link", { name: "查看已分派任务" }).click();
  await page.getByRole("button", { name: /浏览器协作任务/ }).click();
  await expect(page.getByRole("dialog")).toContainText("已提交修改提案");
  await page.getByRole("link", { name: "查看文档／提案" }).click();
  await expect(page).toHaveURL(new RegExp(FIRST_ID));
  await expect(page.getByText("已保存 v23", { exact: true })).toBeVisible();
  await page.getByRole("tab", { name: "提案", exact: true }).click();
  await expect(page.getByText("3 待审核", { exact: true })).toBeVisible();
});

test("cancelled tasks cannot create late proposals", async ({ page }) => {
  await page.goto("/workspace/ai/tasks");
  await page.clock.install();
  await page.clock.pauseAt(new Date(Date.now() + 1000));
  await page.getByRole("button", { name: "分派任务", exact: true }).click();
  await page.getByRole("textbox", { name: "任务标题" }).fill("即刻取消任务");
  await page.getByRole("textbox", { name: "任务说明" }).fill("不应产生结果");
  await page.getByLabel("目标文档").selectOption(FIRST_ID);
  await page.getByRole("button", { name: "确认分派" }).click();
  await page
    .getByRole("dialog")
    .getByRole("button", { name: "关闭", exact: true })
    .click();
  await page.getByRole("button", { name: /即刻取消任务/ }).click();
  await page.getByRole("button", { name: "取消任务", exact: true }).click();
  await page.clock.runFor(5000);
  await expect(page.getByRole("dialog")).toContainText(
    "任务已取消，后续结果不再提交",
  );
  await expect(page.getByRole("link", { name: "查看文档／提案" })).toHaveCount(
    0,
  );
  await page
    .getByRole("dialog")
    .getByRole("button", { name: "关闭", exact: true })
    .click();
  await page.clock.resume();
  await page.getByRole("link", { name: "文档工作区", exact: true }).click();
  await page.locator(`a[href="/workspace/documents/${FIRST_ID}"]`).click();
  await expect(page.getByText("已保存 v23", { exact: true })).toBeVisible();
});

test("local raster files are previewed privately and archive view stays metadata-only", async ({
  page,
}) => {
  await page.goto("/workspace/files");
  await page.getByLabel("上传附件文件").setInputFiles({
    name: "本地图片.png",
    mimeType: "image/png",
    buffer: readFileSync("public/demo-logo.png"),
  });
  await expect(
    page.getByRole("button", { name: /本地图片.png/ }),
  ).toBeVisible();
  await page.getByRole("button", { name: /本地图片.png/ }).click();
  await expect(
    page.getByRole("dialog").getByRole("img", { name: "本地图片.png" }),
  ).toBeVisible();
  await expect(page.getByRole("dialog")).toContainText("可见性：私有");
  await page
    .getByRole("dialog")
    .getByRole("button", { name: "关闭", exact: true })
    .click();
  await page.getByLabel("附件类型", { exact: true }).selectOption("archive");
  await page.getByRole("button", { name: /项目资料.zip/ }).click();
  await expect(page.getByRole("dialog")).toContainText("类型：压缩包");
  await expect(page.getByRole("dialog").getByRole("img")).toHaveCount(0);
});

test("referenced assets resist deletion and material insertion reaches Markdown preview", async ({
  page,
}) => {
  page.on("dialog", (dialog) => dialog.accept());
  await page.goto("/workspace/files");
  await page
    .locator('article[data-asset-id="asset-cover"]')
    .getByRole("button", { name: "管理附件", exact: true })
    .click();
  await page.getByRole("button", { name: "删除附件", exact: true }).click();
  await expect(page.getByRole("dialog", { name: "管理附件" })).toContainText(
    "文件仍被引用，不能删除",
  );
  await page
    .getByRole("dialog")
    .getByRole("button", { name: "关闭", exact: true })
    .click();
  await page.getByRole("link", { name: "文档工作区", exact: true }).click();
  await page.locator(`a[href="/workspace/documents/${FIRST_ID}"]`).click();
  await expect(page.getByRole("textbox", { name: "文档标题" })).toHaveValue(
    "让知识流动，而不只是被存储",
  );
  await page.getByRole("button", { name: "插入素材", exact: true }).click();
  await page
    .getByRole("dialog")
    .getByRole("button", { name: /知识流动.png/ })
    .click();
  await expect(
    page
      .getByRole("region", { name: "Markdown 实时预览" })
      .getByRole("img", { name: "知识流动.png" }),
  ).toBeVisible();
  await expect(
    page.getByRole("button", { name: "发布", exact: true }),
  ).toBeDisabled();
});

test("organization invitations, department rules and owner protection are interactive", async ({
  page,
}) => {
  await page.goto("/workspace/organization");
  await page
    .getByRole("button", { name: /演示所有者 owner@example.invalid/ })
    .click();
  await expect(
    page.getByRole("button", { name: "保存成员", exact: true }),
  ).toBeDisabled();
  await page
    .getByRole("dialog")
    .getByRole("button", { name: "关闭", exact: true })
    .click();
  await page.getByRole("button", { name: "部门", exact: true }).click();
  await page.getByRole("button", { name: /内容中心/ }).click();
  await page.getByLabel("父部门").selectOption("research");
  await page.getByRole("button", { name: "保存部门", exact: true }).click();
  await expect(page.getByRole("dialog")).toContainText("不能移入自身或子部门");
  await page
    .getByRole("dialog")
    .getByRole("button", { name: "关闭", exact: true })
    .click();
  await page.getByRole("button", { name: "邀请成员", exact: true }).click();
  await page
    .getByRole("textbox", { name: "邀请邮箱" })
    .fill("invited@example.invalid");
  await page.getByRole("button", { name: "创建邀请", exact: true }).click();
  const invite = page
    .locator("div.rounded-lg.border.p-4")
    .filter({ hasText: "invited@example.invalid" });
  await invite.getByRole("button", { name: "模拟接受" }).click();
  await expect(invite).toContainText("已接受");
  await page.getByRole("button", { name: "成员", exact: true }).click();
  await expect(
    page.getByRole("button", { name: /invited@example.invalid/ }),
  ).toBeVisible();
});

test("suspending an Agent in organization management disables its collaboration entry", async ({
  page,
}) => {
  await page.goto("/workspace/organization");
  await page.getByRole("button", { name: /写作助手 Agent/ }).click();
  await page.getByLabel("状态", { exact: true }).selectOption("suspended");
  await page.getByRole("button", { name: "保存成员", exact: true }).click();
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await page.getByRole("link", { name: "组织群聊", exact: true }).click();
  await expect(
    page.getByRole("button", { name: "@写作助手", exact: true }),
  ).toHaveCount(0);
  await page.getByRole("button", { name: "分派任务", exact: true }).click();
  await expect(page.getByLabel("负责 Agent").locator("option")).toHaveCount(2);
});

test("site settings preserve failed input and saved branding reaches the public blog", async ({
  page,
}) => {
  await page.goto("/workspace/settings/site");
  await page
    .getByRole("textbox", { name: "站点标题", exact: true })
    .fill("组织里的知识花园");
  await page
    .getByRole("textbox", { name: "站点介绍", exact: true })
    .fill("一起写作，把经验留给团队。");
  await page.getByLabel("演示场景", { exact: true }).selectOption("conflict");
  await page.getByRole("button", { name: "保存设置", exact: true }).click();
  await expect(
    page.getByRole("status").filter({ hasText: "记录已经变化" }),
  ).toBeVisible();
  await expect(
    page.getByRole("textbox", { name: "站点标题", exact: true }),
  ).toHaveValue("组织里的知识花园");
  await page.getByLabel("演示场景", { exact: true }).selectOption("normal");
  await page.getByRole("button", { name: "保存设置", exact: true }).click();
  await expect(page.getByText("设置已保存。", { exact: true })).toBeVisible();
  await page.getByRole("link", { name: "查看知识库", exact: true }).click();
  await expect(page.getByRole("heading", { level: 1 })).toContainText(
    "组织里的知识花园",
  );
  await expect(
    page.getByText("一起写作，把经验留给团队。", { exact: true }),
  ).toBeVisible();
});

test("site forms warn before losing input and ordinary members cannot save settings", async ({
  page,
}) => {
  await page.goto("/workspace/settings/site");
  await page
    .getByRole("textbox", { name: "站点标题", exact: true })
    .fill("尚未保存的站点标题");
  page.once("dialog", (dialog) => dialog.dismiss());
  await page.getByRole("link", { name: "附件库", exact: true }).click();
  await expect(page).toHaveURL(/settings\/site/);
  await expect(
    page.getByRole("textbox", { name: "站点标题", exact: true }),
  ).toHaveValue("尚未保存的站点标题");
  page.once("dialog", (dialog) => dialog.accept());
  await page.getByLabel("演示身份").selectOption("human-editor");
  await expect(
    page.getByRole("button", { name: "保存设置", exact: true }),
  ).toBeDisabled();
  await expect(
    page.getByRole("textbox", { name: "站点标题", exact: true }),
  ).toBeDisabled();
  page.once("dialog", (dialog) => dialog.accept());
  await page.getByRole("link", { name: "文档工作区", exact: true }).click();
  await expect(
    page.getByRole("button", { name: "全部文档 20", exact: true }),
  ).toBeVisible();
  await page.locator(`a[href="/workspace/documents/${FIRST_ID}"]`).click();
  await expect(page.getByRole("textbox", { name: "文档标题" })).toHaveValue(
    "让知识流动，而不只是被存储",
  );
  await expect(
    page.getByRole("button", { name: "发布", exact: true }),
  ).toBeDisabled();
});

test("all new modules expose reviewable loading, empty and forbidden states", async ({
  page,
}) => {
  for (const path of [
    "/workspace/ai",
    "/workspace/ai/tasks",
    "/workspace/ai/agents",
    "/workspace/files",
    "/workspace/organization",
    "/workspace/settings/site",
  ]) {
    await page.goto(path);
    await page.getByLabel("演示场景", { exact: true }).selectOption("loading");
    await expect(page.getByRole("status", { name: "正在加载" })).toBeVisible();
    await page
      .getByLabel("演示场景", { exact: true })
      .selectOption("forbidden");
    await expect(page.getByText("你暂时没有访问权限")).toBeVisible();
    await page.getByLabel("演示场景", { exact: true }).selectOption("failure");
    await expect(page.getByText("内容暂时无法加载")).toBeVisible();
    await page.getByRole("button", { name: "返回正常场景" }).click();
    if (!path.includes("settings")) {
      await page.getByLabel("演示场景", { exact: true }).selectOption("empty");
      await expect(
        page.getByRole("heading", { name: /没有|这里还没有/ }).first(),
      ).toBeVisible();
    }
  }
});

test("new agents share organizational identity without per-resource permission configuration", async ({
  page,
}) => {
  await page.goto("/workspace/ai/agents");
  await page.getByRole("button", { name: "创建 Agent", exact: true }).click();
  await page.getByRole("textbox", { name: "Agent 名称" }).fill("研究助手");
  await page.getByRole("textbox", { name: "职责描述" }).fill("整理证据与问题");
  await page
    .getByRole("textbox", { name: "系统提示词" })
    .fill("依据授权素材提出建议。发布交由人工审核。");
  await expect(page.getByRole("group", { name: "文档访问范围" })).toHaveCount(
    0,
  );
  await expect(page.getByLabel("命令沙箱", { exact: true })).toHaveCount(0);
  await page.getByRole("button", { name: "保存 Agent", exact: true }).click();
  await expect(
    page.getByRole("heading", { name: "研究助手", exact: true }),
  ).toBeVisible();
  await page.getByRole("link", { name: "组织管理", exact: true }).click();
  await page.getByLabel("成员类型", { exact: true }).selectOption("agent");
  await expect(
    page.getByRole("button", { name: /研究助手 Agent/ }),
  ).toBeVisible();
});

test("the site's default theme applies to new visitors while manual preferences win", async ({
  page,
}) => {
  await page.goto("/workspace/settings/site");
  await page.getByLabel("新访客默认主题", { exact: true }).selectOption("dark");
  await page.getByRole("button", { name: "保存设置", exact: true }).click();
  await expect(page.getByText("设置已保存。", { exact: true })).toBeVisible();
  await page.getByRole("link", { name: "查看知识库", exact: true }).click();
  await expect(page.locator("html")).toHaveClass(/dark/);
  await page.getByRole("button", { name: "切换主题", exact: true }).click();
  await page.getByRole("menuitem", { name: "浅色", exact: true }).click();
  await expect(page.locator("html")).toHaveClass(/light/);
  await page.getByRole("link", { name: /创作空间/ }).click();
  await page.getByRole("link", { name: "站点设置", exact: true }).click();
  await page.getByRole("link", { name: "查看知识库", exact: true }).click();
  await expect(page.locator("html")).toHaveClass(/light/);
});

test("custom API connections bind Agents and protect referenced models", async ({
  page,
}) => {
  await page.goto("/workspace/ai/agents");
  await page.getByRole("tab", { name: "AI API Key 管理" }).click();
  await page.getByRole("button", { name: "添加 API 连接" }).click();
  await page.getByLabel("连接名称", { exact: true }).fill("自定义推理连接");
  await page.getByLabel("AI 厂商", { exact: true }).selectOption("自定义");
  await page.getByLabel("API Base URL").fill("http://localhost:8000/v1");
  await page.getByLabel("演示 API Key", { exact: true }).fill("demo-example");
  await page
    .getByLabel("可用模型（每行一个模型 ID）")
    .fill("local-model\nsecond-model");
  await page.getByRole("button", { name: "保存连接", exact: true }).click();
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await page.getByRole("tab", { name: "Agent 管理", exact: true }).click();
  await page.getByRole("button", { name: "创建 Agent" }).click();
  await page.getByLabel("Agent 名称").fill("自定义模型助手");
  await page.getByLabel("职责描述").fill("检查文档");
  await page.getByLabel("系统提示词").fill("根据可见资料给出建议");
  await page
    .getByLabel("AI API 连接", { exact: true })
    .selectOption({ label: "自定义推理连接 · 自定义" });
  await page.getByLabel("模型", { exact: true }).selectOption("second-model");
  await page.getByRole("button", { name: "保存 Agent", exact: true }).click();
  await expect(page.getByText("自定义推理连接 / second-model")).toBeVisible();
  await page.getByRole("tab", { name: "AI API Key 管理" }).click();
  await page.getByRole("button", { name: "删除连接" }).last().click();
  await expect(
    page.getByRole("region", { name: "AI API Key 管理" }).getByRole("status"),
  ).toContainText("连接已被 Agent 使用");
  await page.getByLabel("演示身份").selectOption("human-editor");
  await expect(
    page.getByRole("button", { name: "添加 API 连接" }),
  ).toBeDisabled();
  await expect(
    page.getByRole("button", { name: "编辑连接" }).last(),
  ).toBeDisabled();
});
