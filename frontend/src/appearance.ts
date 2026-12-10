import type { Appearance } from "../bindings/github.com/yumestk/shionari/internal/storage";

export type AppearanceStatus = { kind: "pending" | "saved" } | { kind: "error"; error: unknown };

export class AppearanceWrites {
  private revision = 0;
  private saved = 0;
  private timer?: ReturnType<typeof setTimeout>;
  private running?: Promise<boolean>;
  private draft?: Appearance;

  private readonly write: (value: Appearance) => PromiseLike<void>;
  private readonly report: (status: AppearanceStatus) => void;
  private readonly debounceMs: number;

  constructor(write: (value: Appearance) => PromiseLike<void>, report: (status: AppearanceStatus) => void, debounceMs = 280) {
    this.write = write;
    this.report = report;
    this.debounceMs = debounceMs;
  }

  change(value: Appearance) {
    this.draft = value;
    this.revision++;
    this.report({ kind: "pending" });
    clearTimeout(this.timer);
    this.timer = setTimeout(() => { void this.saveNext(); }, this.debounceMs);
  }

  async flush() {
    clearTimeout(this.timer);
    while (this.revision !== this.saved) {
      if (!await this.saveNext()) return false;
    }
    return true;
  }

  private async saveNext(): Promise<boolean> {
    if (this.running) {
      if (!await this.running) return false;
      return this.saveNext();
    }
    if (!this.draft || this.revision === this.saved) return true;
    clearTimeout(this.timer);
    const value = this.draft;
    const revision = this.revision;
    this.running = Promise.resolve().then(() => this.write(value)).then(() => {
      this.saved = revision;
      if (revision === this.revision) this.report({ kind: "saved" });
      return true;
    }, (error: unknown) => {
      if (revision !== this.revision) return true;
      this.report({ kind: "error", error });
      return false;
    }).finally(() => { this.running = undefined; });
    return this.running;
  }
}

export function backgroundStyle(appearance: Appearance) {
  return {
    "--cover-blur-factor": appearance.blur / 50,
    "--sharp-blur": `${Math.max(0, appearance.blur - 50) * .06}px`,
    "--background-brightness": appearance.brightness / 70,
  };
}
