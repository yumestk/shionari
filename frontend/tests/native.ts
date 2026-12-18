import { App } from "../bindings/github.com/yumestk/shionari";
import { Call, Events } from "@wailsio/runtime";

declare const __SMOKE_DATA__: string;

async function waitForText(selector: string, text: string, label?: string) {
  for (;;) {
    const match = Array.from(document.querySelectorAll<HTMLElement>(selector))
      .find(item => item.innerText.trim() === text && (!label || item.previousElementSibling?.textContent === label));
    if (match) return match;
    await new Promise(requestAnimationFrame);
  }
}

async function smoke() {
  const details = await App.GetAppDetails();
  if (details.dataDir !== __SMOKE_DATA__ || details.startupIssue) throw Error("Unexpected data directory");
  const works = await App.ListWorks();
  if (works?.length) {
    const [work] = works;
    await waitForText("h1", "合成作品");
    if (!work.favorite) throw Error("Favorite missing after restart");
    (await waitForText("button", "翻开手记")).click();
    await waitForText("h2", "合成作品");
    for (;;) {
      const body = document.querySelector<HTMLTextAreaElement>(".journal-sheet textarea");
      if (body && !body.disabled) {
        if (body.value !== "潮声。") throw Error("Note missing after restart");
        break;
      }
      await new Promise(requestAnimationFrame);
    }
    const matches = await Call.ByName("main.App.SearchNotes", "潮声");
    if (matches[work.id + ":" + work.createdAtUtcMs]?.[0] !== "潮声") throw Error("Missing note match");
    const totals = await Call.ByName("main.App.GetPlayTotals");
    if (totals[work.id] !== 0) throw Error("Unexpected total");
    await App.SetFavorite(work.id, false);
  } else {
    await waitForText("h1", "添加第一部作品");
    document.querySelector<HTMLButtonElement>(".coast-header button[title=偏好设置]")!.click();
    (await waitForText("button", "管理作品")).click();
    (await waitForText("nav button", "个人档案")).click();
    await waitForText("dd", "0 部", "作品总数");
    const changed = new Promise<void>(resolve => Events.On("profile:changed", () => resolve()));
    const result = await App.SaveImport({
      title: "合成作品", synopsis: "", launchPath: null, progress: "unplayed", favorite: false,
    }, "", false, false);
    if (!result.work) throw Error("Import failed");
    await changed;
    await waitForText("dd", "1 部", "作品总数");
    await App.SetFavorite(result.work.id, true);
    (await waitForText("button", "‹ 返回海岸")).click();
    await waitForText("h1", "合成作品");
    (await waitForText("button", "翻开手记")).click();
    await waitForText("h2", "合成作品");
    while (!document.querySelector(".journal-sheet textarea:enabled")) await new Promise(requestAnimationFrame);
    const body = document.querySelector<HTMLTextAreaElement>(".journal-sheet textarea")!;
    Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, "value")!.set!.call(body, "潮声。");
    body.dispatchEvent(new Event("input", { bubbles:true }));
    document.querySelector<HTMLButtonElement>(".j-close")!.click();
    while (document.querySelector(".journal-sheet")) await new Promise(requestAnimationFrame);
  }
  await App.FinishAppearanceClose();
}

void smoke();
