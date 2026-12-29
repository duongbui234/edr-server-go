import { execFile } from "node:child_process";
import { randomUUID } from "node:crypto";
import { readFileSync } from "node:fs";
import { promisify } from "node:util";
import { expect, type Browser, type BrowserContext, type Locator, type Page } from "@playwright/test";
import { changesNetwork, networkSettled } from "./network";

// Phần dùng chung của các ca chạy trên lab thật (make lab-console), từ Phase 3.

const execute = promisify(execFile);
const env = process.env;

// compose chỉ gọi project tạm do lab-console tạo, như ở phase2.spec.ts. variables đi qua môi trường để token
// không hiện trong danh sách đối số khi lệnh lỗi. input là stdin của lệnh, cho nội dung dài hay có bí mật.
export async function compose(args: string[], variables: NodeJS.ProcessEnv = {}, input = "") {
  const { EDR_PHASE1_COMPOSE_PROJECT: project, EDR_PHASE1_COMPOSE_FILE: main, EDR_PHASE1_COMPOSE_OVERRIDE: override,
    EDR_PHASE1_COMPOSE_ENV: config } = env;
  if (!project || !main || !override || !config) throw new Error("Chạy test này qua make lab-console.");
  try {
    const running = execute("docker", ["compose", "-p", project, "--env-file", config, "-f", main, "-f", override, ...args], {
      env: { ...env, ...variables }, timeout: 65_000,
    });
    if (input) running.child.stdin!.end(input);
    return (await running).stdout.trim();
  } finally {
    if (changesNetwork(args[0])) await networkSettled();
  }
}

// docker gọi thẳng docker, cho container do "compose run" tạo mà compose stop không đụng tới.
export async function docker(args: string[]) {
  try {
    return (await execute("docker", args, { timeout: 65_000 })).stdout.trim();
  } finally {
    if (changesNetwork(args[0])) await networkSettled();
  }
}

// labSQL chạy một câu SQL trên database bằng superuser của lab, cho việc sản phẩm không có API: đọc bảng kiểm toán, hay
// đưa một mốc giờ về hiện tại thay vì chờ tới đêm.
export function labSQL(database: string, statement: string) {
  const line = readFileSync(env.EDR_PHASE1_COMPOSE_ENV!, "utf8").split("\n").find((entry) => entry.startsWith("EDR_POSTGRES_PASSWORD="));
  return compose(["exec", "-T", "-e", "PGPASSWORD", "postgres", "psql", "-h", "127.0.0.1", "-U", "postgres",
    "-d", database, "-v", "ON_ERROR_STOP=1", "-tAc", statement],
  { PGPASSWORD: line!.slice("EDR_POSTGRES_PASSWORD=".length).replace(/^['"]|['"]$/g, "") });
}

// auditRows đếm dòng của bảng kiểm toán: nhật ký kiểm toán không có API đọc. Mặc định là database của Identity &
// Access; thay đổi luật và IoC nằm ở database của Detection engine, cấu hình tích hợp ở database của Integration Service.
export function auditRows(where: string, database = "edr_identity_access") {
  return labSQL(database, `SELECT count(*) FROM audit_events WHERE ${where}`);
}

export async function login(page: Page, username: string, password: string) {
  await page.goto("/login");
  await page.getByLabel("Tên đăng nhập").fill(username);
  await page.getByLabel("Mật khẩu", { exact: true }).fill(password);
  await page.getByRole("button", { name: "Đăng nhập", exact: true }).click();
  await expect(page).toHaveURL("/alerts"); // Đăng nhập xong Console mở trang Cảnh báo.
}

// Header cho lệnh ghi gọi thẳng API bằng cookie của context.
export async function writeHeaders(context: BrowserContext, origin: string) {
  const session = await (await context.request.get("/api/v1/auth/session")).json();
  return { Origin: origin, "X-CSRF-Token": session.csrf_token as string };
}

// newUser để Administrator tạo tài khoản rồi đổi mật khẩu tạm như người dùng thật. Trả context còn trống của
// người đó, user_id và mật khẩu dùng được.
export async function newUser(admin: BrowserContext, browser: Browser, baseURL: string, username: string, role: string) {
  const origin = new URL(baseURL).origin;
  const temporary = `tam-${randomUUID()}`, password = `moi-${randomUUID()}`;
  const created = await admin.request.post("/api/v1/users", { headers: await writeHeaders(admin, origin),
    data: { username, role, temporary_password: temporary } });
  expect(created.status()).toBe(201);
  const userID = (await created.json()).user_id as string;
  const context = await browser.newContext({ baseURL, ignoreHTTPSErrors: true });
  const first = await context.request.post("/api/v1/auth/login", { headers: { Origin: origin }, data: { username, password: temporary } });
  expect(first.status()).toBe(200);
  const changed = await context.request.post("/api/v1/auth/password/change", { headers: {
    Origin: origin, "X-CSRF-Token": (await first.json()).csrf_token,
  }, data: { current_password: temporary, new_password: password } });
  expect(changed.status()).toBe(204);
  return { context, userID, password };
}

// tabTo bấm Tab tới khi target nhận tiêu điểm, để bài thử chỉ dùng bàn phím mà không đếm cứng số lần Tab. Bấm 80
// lần vẫn không tới thì phần tử đó không dùng được bằng bàn phím. key là "Shift+Tab" khi target đứng trước chỗ đang có
// tiêu điểm, như thanh điều hướng so với tiêu đề trang.
export async function tabTo(page: Page, target: Locator, key: "Tab" | "Shift+Tab" = "Tab") {
  await expect(target).toBeEnabled(); // Nút đang khoá thì Tab nhảy qua.
  for (let presses = 0; presses < 80; presses++) {
    await page.keyboard.press(key);
    if (await target.evaluate((node) => node === document.activeElement)) return;
  }
  throw new Error(`Không Tab tới được ${target}`);
}
