import { defineConfig } from "@playwright/test";

const gateway = process.env.EDR_CONSOLE_BASE_URL;
const localPort = Number(process.env.EDR_CONSOLE_TEST_PORT ?? 4173);
const localURL = `http://127.0.0.1:${localPort}`;
if (gateway && new URL(gateway).protocol !== "https:") {
  throw new Error("EDR_CONSOLE_BASE_URL của lab phải dùng HTTPS.");
}

export default defineConfig({
  testDir: "./tests",
  testMatch: gateway ? ["gateway.spec.ts", "phase1.spec.ts", "phase2.spec.ts", "phase3.spec.ts", "phase4.spec.ts", "phase5.spec.ts", "phase6.spec.ts"] : ["console.spec.ts", "alerts.spec.ts", "alert-status.spec.ts", "machines.spec.ts", "enrollment-tokens.spec.ts", "events.spec.ts", "collection.spec.ts", "rules.spec.ts", "audit.spec.ts", "ioc.spec.ts", "commands.spec.ts", "groups.spec.ts", "policy-lists.spec.ts", "quarantine.spec.ts", "lifecycle.spec.ts", "integrations.spec.ts", "ioc-sources.spec.ts", "email-rules.spec.ts", "email-history.spec.ts", "packages.spec.ts", "rule-packages.spec.ts", "agent-version.spec.ts", "machine-upgrade.spec.ts", "protection.spec.ts", "content.spec.ts", "agent-upgrades.spec.ts"],
  use: {
    baseURL: gateway ?? localURL,
    ignoreHTTPSErrors: Boolean(gateway) && process.env.EDR_CONSOLE_TEST_SELF_SIGNED === "1",
    launchOptions: {
      executablePath: process.env.EDR_CONSOLE_BROWSER_EXECUTABLE,
      // Chỉ khi chạy với lab: các ca tạo và xoá container liên tục. Mỗi lần
      // Docker thêm hoặc bớt một card mạng, Chromium huỷ mọi request HTTP/2
      // đang chạy (net::ERR_NETWORK_CHANGED), trang báo không kết nối được và
      // ca đỏ lúc được lúc không. Ép HTTP/1.1 thì request không bị huỷ. Bỏ
      // dòng này thì lỗi ngẫu nhiên đó trở lại.
      args: gateway ? ["--disable-http2"] : [],
    },
  },
  webServer: gateway ? undefined : {
    // Cổng riêng cho phép chạy cùng Vite của người khác trong checkout chung.
    command: process.env.EDR_CONSOLE_TEST_STATIC === "1"
      ? `npx vite preview --host 127.0.0.1 --port ${localPort} --strictPort`
      : `npm run dev -- --host 127.0.0.1 --port ${localPort} --strictPort --bypass-lock`,
    url: localURL,
  },
});
