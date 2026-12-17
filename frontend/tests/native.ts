import { App } from "../bindings/github.com/yumestk/shionari";
import { Events } from "@wailsio/runtime";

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
    await App.SetFavorite(work.id, false);
  } else {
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
  }
  await App.FinishAppearanceClose();
}

void smoke();
