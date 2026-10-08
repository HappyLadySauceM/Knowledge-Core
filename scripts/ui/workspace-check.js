// Run through playwright-cli run-code against an isolated, initialized local deployment.
// 通过 playwright-cli run-code 在隔离的已初始化本机部署上执行。
async (page) => {
  const check = (ok, message) => {
    if (!ok) throw new Error(message);
  };
  const origin = new URL(page.url()).origin;
  const csrf = (
    await (await page.request.get(origin + "/api/v1/auth/csrf")).json()
  ).data.token;
  const org = (
    await (await page.request.get(origin + "/api/v1/organizations")).json()
  ).data[0].id;
  const base = `/api/v1/organizations/${org}/articles`;
  const write = async (url, method, data) => {
    const response = await page.request.fetch(origin + url, {
      method,
      data,
      headers: { "X-CSRF-Token": csrf, Origin: origin },
    });
    check(response.ok(), `fixture request failed: ${response.status()}`);
    return (await response.json()).data;
  };
  const stamp = Date.now();
  const a = await write(base, "POST", {
    title: `Browser A ${stamp}`,
    slug: `browser-a-${stamp}`,
    body: "initial A",
    visibility: "organization",
    tags: [],
  });
  const b = await write(base, "POST", {
    title: `Browser B ${stamp}`,
    slug: `browser-b-${stamp}`,
    body: "initial B",
    visibility: "organization",
    tags: [],
  });
  await page.reload();
  await page.getByRole("button", { name: a.title, exact: false }).click();
  await page.waitForFunction(
    (title) => document.querySelector("[name=title]").value === title,
    a.title,
  );
  await page.locator("[name=body]").fill("submitted A");
  let release, arrived;
  const held = new Promise((resolve) => {
    release = resolve;
  });
  const intercepted = new Promise((resolve) => {
    arrived = resolve;
  });
  const saveRoute = async (route) => {
    if (route.request().method() !== "PATCH") return route.continue();
    arrived();
    await held;
    await route.continue();
  };
  await page.route(`**${base}/${a.id}`, saveRoute);
  await page.getByRole("button", { name: "保存草稿", exact: true }).click();
  await intercepted;
  await page.locator("[name=body]").fill("typed while saving");
  release();
  await page.waitForFunction(() =>
    document.getElementById("notice").textContent.includes("保存"),
  );
  check(
    (await page.locator("[name=body]").inputValue()) === "typed while saving",
    "late save response discarded new input",
  );
  await page.unroute(`**${base}/${a.id}`, saveRoute);
  await page.getByRole("button", { name: "保存草稿", exact: true }).click();
  await page.waitForFunction(() =>
    document.getElementById("revision-label").textContent.includes("v3"),
  );

  // Older reads must not replace a later selection, even when responses arrive out of order.
  // 即使响应逆序返回，旧读取也不得覆盖后选择的文章。
  let releaseRead, readArrived;
  const readGate = new Promise((resolve) => {
    releaseRead = resolve;
  });
  const readSignal = new Promise((resolve) => {
    readArrived = resolve;
  });
  const readRoute = async (route) => {
    readArrived();
    await readGate;
    await route.continue();
  };
  await page.route(`**${base}/${a.id}`, readRoute);
  await page.getByRole("button", { name: a.title, exact: false }).click();
  await readSignal;
  await page.getByRole("button", { name: b.title, exact: false }).click();
  await page.waitForFunction(
    (title) => document.querySelector("[name=title]").value === title,
    b.title,
  );
  releaseRead();
  await page.unroute(`**${base}/${a.id}`, readRoute);
  await page.waitForLoadState("networkidle");
  check(
    (await page.locator("#article-form [name=title]").inputValue()) === b.title,
    "late article response replaced current selection",
  );

  const p = await write(`${base}/${b.id}/proposals`, "POST", {
    title: "Reviewed candidate",
    body: "candidate <script>window.unsafe=true</script>",
    base_revision: 1,
  });
  await page.getByRole("button", { name: b.title, exact: false }).click();
  await page.getByRole("button", { name: "驳回提案", exact: true }).waitFor();
  await page.getByRole("button", { name: "查看差异", exact: true }).click();
  check(
    (await page.locator(".comparison").count()) > 0,
    "proposal comparison missing",
  );
  check(
    await page.evaluate(() => !window.unsafe),
    "candidate executed active content",
  );
  await page.locator('[aria-label="驳回理由"]').fill("needs sources");
  await page.getByRole("button", { name: "驳回提案", exact: true }).click();
  await page.waitForFunction(() =>
    document.getElementById("proposals").textContent.includes("needs sources"),
  );
  const proposals = (
    await (await page.request.get(`${origin}${base}/${b.id}/proposals`)).json()
  ).data;
  check(
    proposals.find((row) => row.id === p.id).status === "rejected",
    "rejection was not persisted",
  );

  // A failed save preserves the editor; navigation protection remains active.
  // 保存失败保留编辑内容；切换保护仍然生效。
  await page.locator("[name=body]").fill("keep after failure");
  const failure = (route) =>
    route.fulfill({
      status: 409,
      contentType: "application/json",
      body: JSON.stringify({ message: "conflict" }),
    });
  await page.route(`**${base}/${b.id}`, failure);
  await page.getByRole("button", { name: "保存草稿", exact: true }).click();
  await page.waitForFunction(
    () => document.getElementById("notice").className === "error",
  );
  check(
    (await page.locator("[name=body]").inputValue()) === "keep after failure",
    "failed save discarded input",
  );
  await page.unroute(`**${base}/${b.id}`, failure);
  const dismissed = new Promise((resolve) =>
    page.once("dialog", async (dialog) => {
      await dialog.dismiss();
      resolve();
    }),
  );
  await page.getByRole("button", { name: a.title, exact: false }).click();
  await dismissed;
  check(
    (await page.locator("[name=body]").inputValue()) === "keep after failure",
    "dismissed navigation discarded input",
  );
  console.log(
    "Workspace save/read races, rejection, comparison, safe text and unsaved protection passed.",
  );
  return {
    passed: true,
    scenarios: [
      "save-race",
      "read-race",
      "reject",
      "comparison",
      "safe-text",
      "failed-save",
      "unsaved-navigation",
    ],
  };
};
