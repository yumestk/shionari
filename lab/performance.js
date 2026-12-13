// Loaded only by the perflab-tagged native application.
(() => {
  const request = window.fetch.bind(window);
  const now = () => performance.now();
  const epoch = () => performance.timeOrigin + now();
  const records = [];
  const ipc = {
    3838281429: "ListWorks", 3469612837: "GetAppearance", 3468179527: "GetPlayHistory",
    169949408: "GetProfile", 1440385242: "GetWork", 2110370980: "LaunchStatuses",
    4037645376: "SaveManualPlay", 2778383118: "DeleteManualPlay",
  };
  let firstIPC, worksPayload, profilePayload;
  window.fetch = async (url, options) => {
    let method;
    if (String(url).endsWith("/wails/runtime") && typeof options?.body === "string") {
      method = ipc[JSON.parse(options.body).args?.methodID];
    }
    if (!method) return request(url, options);
    const start = now();
    const response = await request(url, options);
    const headers = now();
    const json = response.json.bind(response);
    response.json = async () => {
      const decode = now();
      try {
        const value = await json();
        if (method === "ListWorks" && !worksPayload && Array.isArray(value)) worksPayload = value;
        if (method === "GetProfile" && config?.scenario === "mutations" && response.ok) profilePayload = value;
        return value;
      } finally {
        if (response.ok) firstIPC ??= epoch();
        records.push({event: "ipc", method, status: response.status, ms: now()-start,
          headers_ms: headers-start, body_parse_ms: now()-decode,
          response_bytes_header: response.headers.get("content-length")});
      }
    };
    return response;
  };

  async function emit(record) {
    const response = await request("/__perflab-evidence", {
      method: "POST", body: JSON.stringify({web_epoch_ms: epoch(), ...record}),
    });
    if (!response.ok) throw Error(`lab evidence HTTP ${response.status}`);
  }

  const q = (selector) => document.querySelector(selector);
  const all = (selector) => Array.from(document.querySelectorAll(selector));
  const frame = () => new Promise((resolve, reject) => {
    const next = requestAnimationFrame(ts => { clearTimeout(timer); resolve(ts); });
    const timer = setTimeout(() => {
      cancelAnimationFrame(next);
      reject(Error("no animation frame within 5s, visibility="+document.visibilityState));
    }, 5000);
  });
  const pause = ms => new Promise(resolve => setTimeout(resolve, ms));
  const front = () => q(".home .backdrop-frame:nth-last-child(2) img");
  const count = () => q(".work-grid")?.children.length ?? 0;
  const press = (selector, title) => {
    const item = all(selector).find(node => node.textContent.trim() === title);
    if (!item || item.disabled) throw Error(`missing control ${title}`);
    item.click();
  };
  const nav = title => press(".app-header nav button", title);
  const setInput = (selector, text) => {
    const field = q(selector);
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value").set.call(field, text);
    field.dispatchEvent(new Event("input", {bubbles: true}));
  };
  const input = text => setInput("input[name=query]", text);
  const choose = (selector, value) => {
    const field = q(selector);
    field.value = value;
    field.dispatchEvent(new Event("change", {bubbles: true}));
  };
  async function until(predicate, label) {
    const deadline = now()+15000;
    let result;
    while (!(result = predicate())) {
      if (now() >= deadline) throw Error(`timed out: ${label}`);
      await frame();
    }
    return result;
  }
  async function action(name, trigger, ready) {
    const start = now();
    trigger();
    const handler = now();
    await until(ready, name);
    const dom = now();
    await frame();
    await frame();
    records.push({event: "interaction", name, handler_ms: handler-start, dom_ms: dom-start, ms: now()-start});
  }
  async function section(name, fn) {
    try { await fn(); }
    catch (error) { records.push({event: "scenario-error", name, message: String(error)}); }
  }
  async function flush() {
    const batch = records.splice(0);
    if (batch.length) await emit({event: "batch", records: batch});
  }
  function sortOracle(works, order) {
    const collator = new Intl.Collator("zh-Hans", {numeric: true, sensitivity: "base"});
    const date = ms => {
      if (ms == null) return "";
      const d = new Date(ms);
      return [String(d.getFullYear()).padStart(4, "0"), String(d.getMonth()+1).padStart(2, "0"),
        String(d.getDate()).padStart(2, "0")].join("-");
    };
    const lookup = (work) => {
      const auto = date(work.lastPlayedAtUtcMs);
      const manual = (work.lastManualDate ?? "") > auto;
      return {title: work.title, date: manual ? work.lastManualDate : auto, manual,
        rating: work.personalRating ?? -1, recent: Number(work.id), at: work.lastPlayedAtUtcMs ?? 0};
    };
    function orderBy(a, b) {
      if (order === "title") return collator.compare(a.title, b.title);
      if (order === "rating") return b.rating-a.rating;
      if (order === "played") {
        if (a.date !== b.date) return a.date < b.date ? 1 : -1;
        if (a.manual || b.manual) return Number(a.manual)-Number(b.manual);
        return b.at-a.at;
      }
      return 0;
    }
    return works.map(lookup).sort((a, b) => orderBy(a, b) || b.recent-a.recent).slice(0, 3).map(item => item.title);
  }

  function info() {
    const images = all("img");
    return {dom: document.getElementsByTagName("*").length, images: images.length,
      loaded: images.filter(img => img.complete && img.naturalWidth).length,
      unresolved: images.filter(img => !img.complete).length,
      failed: images.filter(img => img.complete && !img.naturalWidth).length,
      resource_entries: performance.getEntriesByType("resource").filter(e => e.name.includes("/covers/")).length};
  }
  async function observeFrames(name, seconds, operation) {
    const times = [];
    const begin = now(), deadline = begin + seconds*1000;
    let last = await frame(), operations = 0;
    while (now() < deadline) {
      const current = await frame();
      times.push(current-last);
      last = current;
      operations += Number(operation(current-begin) ?? false);
    }
    records.push({event: "frames", name, operations, ms_samples: times, ...info()});
  }
  async function screenshot(name) {
    if (config.scenario !== "screens") return;
    await emit({event: "screenshot", name});
    await pause(1250);
  }
  let config;
  async function run() {
    const script = epoch();
    document.addEventListener("visibilitychange", () => {
      records.push({event: "visibility", value: document.visibilityState, web_epoch_ms: epoch()});
    });
    const supported = PerformanceObserver.supportedEntryTypes ?? [];
    if (supported.includes("long-animation-frame")) {
      new PerformanceObserver(list => {
        for (const entry of list.getEntries()) records.push({event: "long-animation-frame", ms: entry.duration});
      }).observe({type: "long-animation-frame", buffered: true});
    }
    const pending = request("/__perflab-config").then(r => r.json());
    await until(() => q(".home-title"), "home title");
    const homeDOM = epoch();
    await frame(); await frame();
    const homeAfterFrames = epoch();
    config = await pending;
    const works = Number(config.works);
    const images = config.fixture !== "db" && works > 0;
    if (images && config.fixture !== "anomalies") {
      await until(() => front()?.complete && front()?.naturalWidth, "startup valid background");
    }
    const background = front()?.naturalWidth ? epoch() : null;
    await until(() => firstIPC && (!works || !q(".home-facts")?.textContent.includes("读取中")), "first IPC and home facts");
    await emit({event: "startup", script_epoch_ms: script, dom_epoch_ms: homeDOM,
      raf2_epoch_ms: homeAfterFrames, first_ipc_epoch_ms: firstIPC, background_epoch_ms: background,
      interactive_proxy_epoch_ms: epoch(), navigation: performance.getEntriesByType("navigation")[0]?.toJSON(),
      supported_entries: supported, window: {width: innerWidth, height: innerHeight, scale: devicePixelRatio}, zone: Intl.DateTimeFormat().resolvedOptions().timeZone, ...info()});
    await screenshot("home");
    if (!works || config.scenario === "startup") return;
    await section("home-switch", async () => {
      const options = all(".rail-option");
      if (options.length < 3) throw Error("at least three rail choices are required");
      const end = options.length - 1;
      const expectedBackground = option => {
        const id = Number(option.title.match(/\d+$/)?.[0]);
        const custom = (id%83 === 0 || id > works-3) &&
          !(config.fixture === "anomalies" && id >= works-1);
        return custom ? id+10000 : id % 10 !== 0 ? id : null;
      };
      const ready = option => {
        return () => {
          const src = front()?.getAttribute("src") ?? "";
          const id = expectedBackground(option);
          return id ? src.includes(id.toString(16).padStart(32, "0")+"-") && front().naturalWidth : !src;
        };
      };
      for (const index of [1, 2, end, 0, 1, 2, 1, 0]) {
        const option = options[index];
        const current = q('.rail-option[aria-selected="true"]');
        const key = index === end ? "End" : index === 0 ? "Home" :
          options.indexOf(current) < index ? "ArrowRight" : "ArrowLeft";
        const start = now();
        await action("home-key", () => {
          current.dispatchEvent(new KeyboardEvent("keydown", {key, bubbles: true, cancelable: true}));
        }, () => option.getAttribute("aria-selected") === "true" && q(".home-title").textContent === option.title);
        if (images) {
          await until(ready(option), "expected effective background");
          records.push({event: "interaction", name: "home-effective-background", ms: now()-start,
            expected_background_id: expectedBackground(option)});
        }
      }
      let lastChoice = -1;
      await observeFrames("home-rapid-select", 2, elapsed => {
        const index = Math.floor(elapsed/55)%options.length;
        if (index === lastChoice) return false;
        lastChoice = index;
        options[index].click();
        return true;
      });
      const selected = q('.rail-option[aria-selected="true"]');
      if (images) await until(ready(selected), "final rapid choice background");
    });
    await flush();
    await section("library", async () => {
      const libraryStart = now();
      await action("library-first", () => nav("游戏库"), () => count() === works && !q(".library-view").hidden);
      if (images) {
        await until(() => all(".work-card").slice(0, 12).some(card => card.querySelector("img")?.naturalWidth), "visible cover decoded");
        records.push({event: "interaction", name: "library-first-decoded-cover", ms: now()-libraryStart});
      }
      await emit({event: "library-initial", count: count(), ...info()});
      await screenshot("library");
      const orders = ["title", "rating", "played", "recent"];
      const expected = Object.fromEntries(orders.map(order => [order, sortOracle(worksPayload ?? [], order)]));
      worksPayload = [];
      if (!expected.recent.length) throw Error("ListWorks response needed for independent fixture ordering check");
      for (let i = 0; i < 3; i++) {
        for (const order of ["title", "rating", "played", "recent"]) {
          await action("sort-"+order, () => choose("#work-sort", order),
            () => {
              const cards = q(".work-grid")?.children;
              return q("#work-sort").value === order && cards?.length === works &&
                expected[order].every((title, i) => cards[i].querySelector("strong").title === title);
            });
        }
        for (const [filter, expected] of [["已通关", Math.floor((works+2)/4)], ["收藏", Math.floor(works/3)], ["全部", works]]) {
          await action("filter-"+filter, () => press(".categories button", filter), () => count() === expected);
        }
        await action("search-exact", () => input(String(works).padStart(5, "0")), () => count() === 1);
        await action("search-clear", () => input(""), () => count() === works);
        await action("search-sort-filter", () => {
          input("海"); choose("#work-sort", "rating"); press(".categories button", "收藏");
        }, () => count() === Math.floor(works/3) && q("#work-sort").value === "rating");
        await action("quick-search-final", () => {
          input("記憶"); input("夏"); input("海"); input("does-not-exist");
        }, () => count() === 0 && q(".result-count")?.textContent.includes("没有符合"));
        await action("reset-library", () => {
          input(""); choose("#work-sort", "recent"); press(".categories button", "全部");
        }, () => count() === works);
      }
      for (const value of ["記憶", "夏", "海", "does-not-exist"]) {
        input(value);
        await pause(28);
      }
      await action("search-after-paced-input", () => input(String(works).padStart(5, "0")), () => count() === 1);
      await action("search-clear-paced", () => input(""), () => count() === works);
      await observeFrames("library-scroll", 3, elapsed => { window.scrollTo(0, elapsed*4.5); return true; });
      window.scrollTo(0, 0);
      await flush();
    });
    await section("detail", async () => {
      input(String(works).padStart(5, "0"));
      await until(() => count() === 1, "dense work lookup");
      await action("detail-open", () => q(".card-open").click(), () => q(".detail-scene h1,.detail-scene h2"));
      await action("personal-tab", () => q("#work-tab-personal").click(), () => !q("#work-panel-personal").hidden);
      await action("history-tab", () => q("#work-tab-history").click(), () => !q("#work-panel-history").hidden && q("#work-panel-history .history-facts"));
      await emit({event: "detail-history", count: q(".history-list")?.children.length ?? 0, ...info()});
      await screenshot("history");
      if (config.scenario === "mutations") {
        const size = q(".history-list")?.children.length ?? 0;
        const row = () => all(".archive-record").find(node => node.textContent.includes("2026年1月3日"));
        const matchesLength = minutes => {
          const stripped = row()?.textContent.replace(/\s/g, "") ?? "";
          return stripped.includes(minutes+"分钟") || stripped.includes(minutes*60+"秒");
        };
        async function verifyProfile(label, minutes) {
          profilePayload = undefined;
          await action(label, () => nav("个人档案"), () => {
            const day = profilePayload?.days?.find(value => value.date === "2026-01-03");
            return q(".profile-calendar") && profilePayload?.year === 2026 &&
              (day?.manualMs ?? 0) === minutes*60000;
          });
          nav("游戏库");
          await until(() => q(".detail-scene") && !q(".library-view").hidden, "return to manual work");
        }
        const dateInput = ".archive-dialog input[type=date]";
        const minutes = ".archive-dialog .archive-duration label:nth-child(2) input";
        press("#work-panel-history button", "补录游玩");
        await until(() => q(".archive-dialog[open]"), "manual create form");
        setInput(dateInput, "2026-01-03");
        setInput(minutes, "17");
        await action("manual-create", () => q(".archive-dialog button[type=submit]").click(),
          () => matchesLength(17) && q(".history-list")?.children.length === size+1);
        await verifyProfile("manual-create-profile", 17);
        row().querySelector("button:first-child").click();
        await until(() => q(".archive-dialog[open]"), "manual edit form");
        setInput(minutes, "34");
        await action("manual-edit", () => q(".archive-dialog button[type=submit]").click(),
          () => matchesLength(34));
        await verifyProfile("manual-edit-profile", 34);
        row().querySelector("button:last-child").click();
        await until(() => q(".archive-dialog[open]"), "manual delete confirmation");
        await action("manual-delete", () => q(".archive-dialog button[type=submit]").click(),
          () => !row() && (q(".history-list")?.children.length ?? 0) === size);
        await verifyProfile("manual-delete-profile", 0);
      }
      await action("detail-back", () => q(".detail-top button").click(), () => count() === 1);
      await action("detail-clear-search", () => input(""), () => count() === works);
    });
    await section("profile", async () => {
      await action("profile-open", () => nav("个人档案"), () => q(".profile-calendar"));
      const years = q(".profile select");
      for (const year of [2024, 2023, 2024, 2023, 2024]) {
        if (Array.from(years.options).some(option => option.value === String(year))) {
          await action("profile-year-"+year, () => choose(".profile select", year),
            () => q(".profile-calendar")?.getAttribute("aria-label").startsWith(String(year)));
        }
      }
      const day = q('.profile-calendar .profile-day[data-level]:not([data-level="0"])');
      if (day) await action("profile-day-open", () => day.click(), () => q(".profile-day-detail li"));
      await screenshot("profile");
    });
    await flush();
    if (Number(config.soakSeconds)) {
      await section("soak", async () => {
        const deadline = now()+Number(config.soakSeconds)*1000;
        let cycle = 0;
        while (now() < deadline) {
          nav("游戏库");
          await until(() => !q(".library-view").hidden && count() > 0, "soak grid");
          await observeFrames("soak-scroll", 2, elapsed => { window.scrollTo(0, elapsed*5); return true; });
          window.scrollTo(0,0);
          await action("soak-detail", () => q(".card-open").click(), () => q(".detail-scene"));
          await action("soak-return", () => q(".detail-top button").click(), () => count() === works);
          nav("首页");
          await until(() => q(".rail-option"), "soak home");
          await emit({event: "resource-sample", cycle: ++cycle, ...info()});
          await flush();
          await pause(300);
        }
      });
    }
  }

  run().then(flush).then(() => emit({event: "done"}), async error => {
    await flush();
    await emit({event: "fatal", message: String(error)});
  });
})();
