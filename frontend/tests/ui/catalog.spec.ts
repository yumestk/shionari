import { expect, test, type Page } from "@playwright/test";
import { resolve } from "node:path";
import { build } from "vite";

let script: string;
let css: string;

test.beforeAll(async () => {
  const mock = resolve("tests/ui/native.ts");
  const result = await build({
    configFile: false, logLevel: "error",
    define: { "process.env.NODE_ENV": JSON.stringify("production") },
    resolve: { alias: [
      { find: /^(?:\.\.\/)+bindings\/github\.com\/yumestk\/shionari$/, replacement: mock },
      { find: /^@wailsio\/runtime$/, replacement: mock },
    ] },
    build: { write: false, lib: { entry: "src/main.tsx", formats: ["iife"], name: "Shionari" } },
  });
  const bundle = Array.isArray(result) ? result[0] : result;
  if (!("output" in bundle)) throw Error("Expected a Vite build");
  for (const file of bundle.output) {
    if (file.type === "chunk" && file.isEntry) script = file.code;
    if (file.type === "asset" && file.fileName.endsWith(".css")) css = file.source.toString();
  }
  expect(script).toBeTruthy();
  expect(css).toBeTruthy();
});

function button(page: Page, name: string | RegExp) {
  return page.getByRole("button", { name, exact: true });
}
const title = (page: Page) => page.getByRole("textbox", { name: /作品名称/ });

test.beforeEach(async ({ page }) => {
  await page.setContent('<!doctype html><html lang="zh"><body><div id="root"></div></body></html>');
  await page.addStyleTag({ content: css });
  await page.addScriptTag({ content: script });
  await page.getByTitle("偏好设置").click();
  await button(page, "管理作品").click();
  await button(page, "添加作品").click();
  await button(page, "手动添加").click();
  await title(page).fill("夏日");
  await button(page, "保存作品").click();
  await page.waitForFunction(() => window.catalog.saving);
});

test.afterEach(async ({ page }) => {
  expect(await page.pageErrors()).toEqual([]);
});

test("late import keeps the new draft and the committed work", async ({ page }) => {
  await button(page, "首页").click();
  await button(page, "游戏库").click();
  await button(page, "手动添加").click();
  await title(page).fill("新草稿");
  await page.evaluate(() => window.catalog.commit());
  await expect(title(page)).toHaveValue("新草稿");
  await button(page, "取消导入").click();
  await expect(page.getByText("夏日", { exact: true })).toBeVisible();
});

test("an older list cannot hide a committed import", async ({ page }) => {
  await button(page, "首页").click();
  await expect(page.getByRole("option", { name: "潮鳴り" })).toBeVisible();
  await page.evaluate(() => { window.catalog.holdNextRead = true; });
  await button(page, "游戏库").click();
  await button(page, "取消导入").click();
  await page.waitForFunction(() => window.catalog.held);
  await page.evaluate(() => window.catalog.commit());
  await expect(page.getByText("夏日", { exact: true })).toBeVisible();
  await page.evaluate(() => window.catalog.release());
  await page.getByRole("searchbox", { name: "按名称搜索" }).fill("夏日");
  await expect(page.getByText("夏日", { exact: true })).toBeVisible();
});

test("an open empty Home shows the imported work without navigating", async ({ page }) => {
  await page.evaluate(() => { window.catalog.works = []; });
  await button(page, "首页").click();
  await expect(page.getByRole("heading", { name: "添加第一部作品" })).toBeVisible();
  await page.evaluate(() => window.catalog.commit());
  await expect(page.getByRole("heading", { name: "夏日" })).toBeVisible();
});

test("Home retains the old ranking on failure and retries without navigation", async ({ page }) => {
  await button(page, "首页").click();
  const original = page.getByRole("option", { name: "潮鳴り" });
  await expect(original).toBeVisible();
  await page.evaluate(() => { window.catalog.failReads = true; return window.catalog.commit(); });
  await expect(page.getByRole("alert")).toContainText("无法读取游戏库");
  await expect(original).toBeVisible();
  await page.evaluate(() => { window.catalog.failReads = false; });
  await button(page, "重试").click();
  await expect(page.getByRole("option", { name: "夏日" })).toBeVisible();
  await expect(page.getByRole("alert").filter({ hasText: "无法读取游戏库" })).toHaveCount(0);
  await original.press("Home");
  await expect(page.getByRole("option", { name: "夏日", selected: true })).toBeFocused();
  await page.keyboard.press("ArrowRight");
  await expect(original).toBeFocused();
  await expect(page.getByRole("heading", { name: "潮鳴り" })).toBeVisible();
});

test("the open profile follows a committed import", async ({ page }) => {
  await button(page, "个人档案").click();
  const count = page.getByText("作品总数", { exact: true }).locator("+ dd");
  await expect(count).toHaveText("1 部");
  await page.evaluate(() => window.catalog.commit());
  await expect(count).toHaveText("2 部");
});

for (const view of ["detail", "edit", "associate"]) {
  test(`concurrent removal leaves a way back from ${view}`, async ({ page }) => {
    await button(page, "首页").click();
    await button(page, "查看作品详情").click();
    await expect(page.getByRole("heading", { name: "潮鳴り" })).toBeVisible();
    if (view !== "detail") {
      await button(page, "编辑作品").click();
      if (view === "associate") await button(page, "关联 VNDB").click();
      else await title(page).fill("保留草稿");
    }
    await page.evaluate(() => { window.catalog.works = []; return window.catalog.commit(); });
    await expect(page.getByRole("alert").filter({ hasText: /已移除/ })).toBeVisible();
    if (view === "edit") {
      await expect(title(page)).toHaveValue("保留草稿");
      await expect(button(page, "保存作品")).toBeDisabled();
    }
    await button(page, /返回游戏库/).click();
    await expect(page.getByText("夏日", { exact: true })).toBeVisible();
    await expect(page.getByText("潮鳴り", { exact: true })).toHaveCount(0);
  });
}

test("a pending list cannot overwrite a newer work detail", async ({ page }) => {
  await button(page, "个人档案").click();
  await page.evaluate(() => { window.catalog.holdNextRead = true; return window.catalog.commit(); });
  await page.waitForFunction(() => window.catalog.held);
  await page.evaluate(() => {
    window.catalog.works[0] = { ...window.catalog.works[0], title: "新标题" };
  });
  await button(page, "首页").click();
  await page.getByRole("option", { name: "新标题" }).click();
  await button(page, "查看作品详情").click();
  const refreshed = page.getByRole("heading", { name: "新标题" });
  await expect(button(page, "编辑作品")).toBeVisible();
  await expect(refreshed).toBeVisible();
  await page.evaluate(() => window.catalog.release());
  await expect(refreshed).toBeVisible();
});

test("the coast follows a late import without taking focus from a new journal", async ({page}) => {
  await button(page, "‹ 返回海岸").click();
  await button(page, "翻开手记").click();
  const note = page.getByRole("textbox", { name: "我的手记" });
  await note.fill("灯塔");
  await page.evaluate(() => window.catalog.commit());
  await expect(note).toHaveValue("灯塔");
  await expect(page.locator("#journal-title")).toHaveText("潮鳴り");
  await button(page, "合上手记").click();
  await button(page, "游戏库").click();
  await expect(page.locator(".shelf-tile strong")).toHaveText(["夏日", "潮鳴り"]);
});

test("a library refresh cannot unmount the open draft of a removed work", async ({page}) => {
  await button(page, "‹ 返回海岸").click();
  await button(page, "翻开手记").click();
  const note = page.getByRole("textbox", { name: "我的手记" });
  await note.fill("尚未合上的一页");
  await page.evaluate(() => {
    window.catalog.works = [];
    return window.catalog.commit();
  });
  await expect(page.locator(".coast-caption h1")).toHaveText("夏日");
  await expect(note).toHaveValue("尚未合上的一页");
});
