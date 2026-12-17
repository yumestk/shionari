import { defineConfig } from "@playwright/test";

export default defineConfig({
  testDir: "tests/ui",
  use: {
    channel: process.env.SHIONARI_BROWSER ?? "chrome",
    viewport: { width: 859, height: 671 },
    trace: "retain-on-failure",
  },
});
