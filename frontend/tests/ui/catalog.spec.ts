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
  await expect(button(page, "夏日")).toBeVisible();
});

test("an older list cannot hide a committed import", async ({ page }) => {
  await button(page, "首页").click();
  await expect(page.getByRole("option", { name: "潮鳴り" })).toBeVisible();
  await page.evaluate(() => { window.catalog.holdNextRead = true; });
  await button(page, "游戏库").click();
  await button(page, "取消导入").click();
  await page.waitForFunction(() => window.catalog.held);
  await page.evaluate(() => window.catalog.commit());
  await expect(button(page, "夏日")).toBeVisible();
  await page.evaluate(() => window.catalog.release());
  await page.getByRole("searchbox", { name: "按名称搜索" }).fill("夏日");
  await expect(button(page, "夏日")).toBeVisible();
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
    await expect(button(page, "夏日")).toBeVisible();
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

test("roaming can reach older works and Space never activates the focused launch action", async ({page}) => {
  await button(page, "‹ 返回海岸").click();
  await page.evaluate(() => {
    const original = window.catalog.works[0];
    for (let i = 3; i <= 22; i++) {
      window.catalog.works.push({...original, id:String(i), createdAtUtcMs:i+100, title:"藏书" + i});
    }
    Math.random = () => 0;
    return window.catalog.commit();
  });
  const title = page.locator(".coast-caption h1");
  await expect(title).toHaveText("藏书22");
  await button(page, "月汐").click();
  await page.locator(".roam").click();
  await expect(title).toHaveText("潮鳴り");
  const selected = page.getByRole("option", {selected:true});
  await expect(selected).toHaveCSS("z-index","100");
  const bounds = await selected.boundingBox();
  expect(Math.abs(bounds!.x + bounds!.width / 2 - page.viewportSize()!.width / 2)).toBeLessThan(2);
  await page.locator(".roam").click();
  await expect(title).toHaveText("藏书22");
  const action = page.locator(".coast-actions .coast-primary");
  await action.focus();
  await page.keyboard.press("Space");
  await expect(page.locator(".coast")).toHaveAttribute("data-quiet", "true");
  await page.keyboard.press("Escape");
  await action.focus();
  await page.keyboard.press("ArrowRight");
  await expect(page.getByRole("option", {selected:true})).toBeFocused();
  await page.keyboard.press("Space");
  await expect(page.locator(".coast")).toHaveAttribute("data-quiet", "true");
});

test("search joins note words and metadata and sorts by actual credited time", async ({page}) => {
  await page.evaluate(() => window.catalog.commit());
  await button(page, "‹ 返回海岸").click();
  await page.keyboard.press("Control+k");
  const search = page.getByRole("searchbox");
  const titles = page.locator(".shelf-tile strong");
  await expect(titles).toHaveText(["夏日", "潮鳴り"]);
  await page.getByRole("combobox", {name:"排序"}).selectOption("total");
  await expect(titles).toHaveText(["潮鳴り", "夏日"]);
  await search.fill("潮 灯塔");
  await expect(titles).toHaveText(["潮鳴り"]);
  await search.fill("夏日 灯塔");
  await expect(page.getByText("这里没有匹配的藏书。")).toBeVisible();
});

test("path editing stays on the coast and never launches the game on save", async ({page}) => {
  await button(page, "‹ 返回海岸").click();
  await button(page, "月汐").click();
  await button(page, "设置启动路径").click();
  const editor = page.getByRole("dialog", {name:"设置启动路径"});
  const path = editor.getByRole("textbox", {name:/启动文件/});
  await expect(path).toBeFocused();
  await path.fill("wrong.txt");
  await button(page,"保存作品").click();
  await expect(editor.getByRole("alert")).toContainText(".exe");
  await page.evaluate(() => window.catalog.requestClose());
  await expect(editor.getByRole("alert")).toContainText("未保存");
  await expect(path).toHaveValue("wrong.txt");
  await button(page, "选择 EXE").click();
  await expect(path).toHaveValue("C:/fixture.exe");
  await page.evaluate(() => { window.catalog.works[0].favorite = true; });
  await button(page, "保存作品").click();
  await expect(editor).toHaveCount(0);
  await expect(page.locator(".coast")).toHaveAttribute("data-scene","moon");
  await expect(page.locator(".coast-caption h1")).toHaveText("潮鳴り");
  await expect(page.locator(".app-header")).toHaveCount(0);
  expect(await page.evaluate(() => window.catalog.works[0])).toMatchObject({launchPath:"C:/fixture.exe", favorite:true});
  expect(await page.evaluate(() => window.catalog.starts)).toBe(0);
});

test("both edit entries preserve the journal tab and shelf filter in amber", async ({page}) => {
  await button(page, "‹ 返回海岸").click();
  await page.keyboard.press("v");
  await page.keyboard.press("Control+k");
  await page.getByRole("searchbox").fill("潮");
  await page.getByRole("searchbox").press("Enter");
  await button(page, "作品资料").click();
  await button(page, "设置启动路径").click();
  await expect(page.locator(".work-editor")).toHaveAttribute("data-style","amber");
  await page.keyboard.press("Escape");
  await expect(button(page,"作品资料")).toHaveAttribute("aria-pressed","true");
  await button(page,"编辑作品").click();
  await title(page).fill("潮鳴り · 夏");
  await page.evaluate(() => { window.catalog.holdStatuses = true; });
  await button(page,"保存作品").click();
  await expect(page.locator("#journal-title")).toHaveText("潮鳴り · 夏");
  await expect(button(page,"作品资料")).toHaveAttribute("aria-pressed","true");
  await expect(page.locator(".j-play")).toBeDisabled();
  await page.evaluate(() => window.catalog.releaseStatuses());
  await expect(page.locator(".j-play")).toBeEnabled();
  await button(page,"合上手记").click();
  await expect(page.getByRole("searchbox")).toHaveValue("潮");
  await expect(page.locator(".shelf-tile strong")).toHaveText("潮鳴り · 夏");
});

test("close protection keeps the journal and the running session on cancel or minimise", async ({page}) => {
  await button(page, "‹ 返回海岸").click();
  await button(page, "翻开手记").click();
  const note = page.getByRole("textbox", { name: "我的手记" });
  await note.fill("海岸的风");
  await page.evaluate(() => {
    window.catalog.launchState = "running";
    window.catalog.requestClose();
    window.catalog.requestClose();
  });
  const prompt = page.getByRole("dialog", { name: "还有作品正在启动或运行" });
  await expect(prompt).toHaveCount(1);
  await expect(prompt.getByRole("button", { name:"取消" })).toBeFocused();
  await page.keyboard.press("Escape");
  await expect(note).toHaveValue("海岸的风");
  await page.evaluate(() => { window.catalog.failMinimise = true; window.catalog.requestClose(); });
  await button(page, "最小化到任务栏").click();
  await expect(page.getByRole("heading", { name:"未能最小化窗口" })).toBeVisible();
  await page.evaluate(() => { window.catalog.failMinimise = false; });
  await button(page, "最小化到任务栏").click();
  await expect(note).toHaveValue("海岸的风");
  await expect(note).toBeEnabled();
  expect(await page.evaluate(() => [window.catalog.minimised, window.catalog.exits, window.catalog.starts])).toEqual([1,0,0]);
});

test("close protection still checks launch state after discarding failed appearance writes", async ({page}) => {
  await button(page, "‹ 返回海岸").click();
  await page.getByTitle("偏好设置").click();
  await page.evaluate(() => { window.catalog.failAppearance = true; window.catalog.launchState = "starting"; });
  await button(page, "减弱动态").click();
  await page.evaluate(() => window.catalog.requestClose());
  await button(page, "放弃外观修改并退出").click();
  await expect(button(page, "仍然退出")).toBeVisible();
  expect(await page.evaluate(() => window.catalog.exits)).toBe(0);
  await page.evaluate(() => { window.catalog.failExit = true; });
  await button(page, "仍然退出").click();
  await expect(page.getByRole("heading", { name:"未能完成关闭" })).toBeVisible();
  await page.evaluate(() => { window.catalog.failExit = false; window.catalog.failAppearance = false; });
  await button(page, "重试").click();
  await button(page, "仍然退出").click();
  expect(await page.evaluate(() => window.catalog.exits)).toBe(1);
});

test("close protection does not silently exit on a slow status check or block interrupted launches", async ({page}) => {
  await page.evaluate(() => { window.catalog.holdStatuses = true; window.catalog.requestClose(); });
  await expect(page.getByRole("heading", { name:"暂时无法确认运行状态" })).toBeVisible();
  await page.evaluate(() => {
    window.catalog.releaseStatuses();
    window.catalog.holdStatuses = false;
    window.catalog.launchState = "interrupted";
  });
  expect(await page.evaluate(() => window.catalog.exits)).toBe(0);
  await button(page, "重新检查").click();
  expect(await page.evaluate(() => window.catalog.exits)).toBe(1);
});

test("automatic history describes observed processes without claiming a successful launch", async ({page}) => {
  await page.evaluate(() => { window.catalog.autoHistory = true; });
  await button(page, "‹ 返回海岸").click();
  await button(page, "翻开手记").click();
  await button(page, "游玩记录").click();
  await expect(page.getByText(/自动计时记录关联进程/)).toBeVisible();
  await expect(page.getByText(/关联进程已结束/)).toBeVisible();
  await expect(page.getByText(/正常退出/)).toHaveCount(0);
});

test("personal view keeps an imported title and can reveal all original samples", async ({page}) => {
  await page.evaluate(async () => { window.catalog.sampleIds = ["1"]; await window.catalog.commit(); });
  await button(page,"‹ 返回海岸").click();
  await button(page,"游戏库").click();
  await expect(page.locator(".shelf-tile strong")).toHaveText(["夏日"]);
  await page.locator(".collection-scope").click();
  await expect(page.locator(".shelf-tile strong")).toHaveCount(2);
  await page.locator(".collection-scope").click();
  await expect(page.locator(".shelf-tile strong")).toHaveText(["夏日"]);
  expect(await page.evaluate(() => window.catalog.works.length)).toBe(2);
});
