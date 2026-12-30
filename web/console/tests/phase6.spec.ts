import { randomBytes } from "node:crypto";
import { mkdtemp, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { expect, test, type BrowserContext, type Page, type Request } from "@playwright/test";
import { auditRows, compose, login, newUser, tabTo, writeHeaders } from "./lab";

// Ca Web Console của Phase 6 trên lab thật, chạy qua make lab-console, sau phase5.spec.ts.

const env = process.env;

// Update Service vừa dừng thì địa chỉ của nó không còn ai trả lời: API Gateway chờ hết hạn 5 giây rồi mới trả 503.
const gatewayWait = 15_000;
// Mã lỗi của Chromium khi một container bất kỳ trên máy bật hay dừng lúc yêu cầu đang chạy (xem network.ts). Lần gọi
// kéo dài 5 giây nên container của project khác cũng rơi vào đây, mà networkSettled chỉ chờ được lệnh của chính ca này.
const networkChanged = "net::ERR_NETWORK_CHANGED";

// storeCall chạy action, thao tác làm trang gọi GET /packages, rồi trả kết quả của lần gọi đó: mã HTTP dạng chữ, hoặc
// mã lỗi của Chromium khi không có phản hồi. Quá gatewayWait mà chưa xong thì báo lỗi.
async function storeCall(page: Page, action: () => Promise<unknown>): Promise<string> {
  const options = { predicate: (request: Request) => request.url().endsWith("/api/v1/packages"), timeout: gatewayWait };
  const [result] = await Promise.all([
    Promise.race([
      page.waitForEvent("requestfinished", options).then(async (request) => String((await request.response())!.status())),
      page.waitForEvent("requestfailed", options).then((request) => request.failure()!.errorText),
    ]),
    action(), // Chạy sau khi hai bộ chờ đã gắn, để không lỡ sự kiện tới sớm.
  ]);
  return result;
}

// logout đóng phiên Administrator của context: IAM giữ tối đa 3 phiên mỗi tài khoản, nên mỗi ca đăng xuất ở cuối.
async function logout(context: BrowserContext, baseURL: string) {
  const headers = await writeHeaders(context, new URL(baseURL).origin);
  expect((await context.request.post("/api/v1/auth/logout", { headers })).status()).toBe(204);
}

// Phiếu 03: kho còn trống. Đi hết đường Console → API Gateway → Update Service, với khoá công khai do lab tự sinh.
test("Phase 6 · Gói cập nhật: ba vai trò mở được bằng bàn phím, Update Service dừng chỉ hỏng trang này", async ({ page, context, browser, baseURL }) => {
  test.skip(!env.EDR_PHASE1_COMPOSE_PROJECT, "Cần lab Compose của make lab-console.");
  test.setTimeout(300_000);
  await login(page, env.EDR_CONSOLE_TEST_USERNAME!, env.EDR_CONSOLE_TEST_PASSWORD!);
  const people = [
    { username: "p6-phan-tich", ...await newUser(context, browser, baseURL!, "p6-phan-tich", "soc_analyst") },
    { username: "p6-chi-xem", ...await newUser(context, browser, baseURL!, "p6-chi-xem", "read_only") },
  ];
  try {
    const pages = [page];
    for (const { context: own, username, password } of people) {
      const other = await own.newPage();
      await login(other, username, password); // Đổi mật khẩu ở newUser đã đóng phiên cũ, nên phải đăng nhập lại.
      pages.push(other);
    }
    for (const [index, each] of pages.entries()) {
      // Thanh điều hướng đứng trước tiêu đề trang, nơi Console đặt tiêu điểm, nên đi lùi như ở phase5.spec.ts.
      await expect(each.locator("#page-heading")).toBeFocused();
      await tabTo(each, each.getByRole("link", { name: "Gói cập nhật", exact: true }), "Shift+Tab");
      await each.keyboard.press("Enter");
      await expect(each.getByRole("heading", { name: "Gói cập nhật", level: 1 })).toBeFocused();
      await expect(each.getByText(index === 0 ? "Chưa có gói nào. Bấm Nhập gói rồi chọn tệp .edrpkg do bên phát hành ký."
        : "Chưa có gói nào. Chỉ Administrator nhập được gói do bên phát hành ký.")).toBeVisible();
      await expect(each.getByText(/^\d.* (GB|TB) \(phải còn ít nhất 1 GB sau khi nhập\)$/)).toBeVisible();
      for (const name of ["Gói Agent", "Bộ nhận diện", "Gói luật"]) {
        await expect(each.getByRole("region", { name, exact: true })).toContainText("Chưa có gói loại này.");
      }
      // Lab có đủ một khoá cho mỗi loại, nên không có câu nào về khoá.
      await expect(each.getByRole("main")).not.toContainText("khoá công khai");
    }

    const retry = page.getByRole("button", { name: "Thử lại", exact: true }); // Đang thử lại thì nút mang tên khác.
    await compose(["stop", "update-service"]);
    let result = await storeCall(page, () => page.reload());
    // Chỉ thử lại khi chính mạng của máy chạy test đổi. Mọi kết quả khác để câu kiểm bên dưới báo hỏng.
    for (let left = 5; left > 0 && result === networkChanged; left--) result = await storeCall(page, () => retry.click());
    expect(result).toBe("503");
    await expect(page.getByRole("alert")).toHaveText("Trang Gói cập nhật tạm thời không dùng được. Các trang khác vẫn hoạt động.");
    for (const name of ["Máy", "Luật", "Tích hợp", "Người dùng"]) {
      await page.getByRole("link", { name, exact: true }).click();
      await expect(page.getByRole("heading", { name, exact: true, level: 1 })).toBeVisible();
      await expect(page.getByRole("alert")).toHaveCount(0);
    }
    await page.getByRole("link", { name: "Gói cập nhật", exact: true }).click();
    await expect(retry).toBeVisible({ timeout: gatewayWait });
    await compose(["start", "update-service"]);
    // Dịch vụ cần vài giây để mở cổng, nên bấm lại tới khi được như người dùng.
    await expect(async () => {
      if (await retry.isVisible()) await retry.click();
      await expect(page.getByRole("region", { name: "Gói Agent" })).toBeVisible({ timeout: 6_000 }); // Hơn hạn 5 giây của Gateway.
    }).toPass({ timeout: 60_000 });
  } finally {
    await compose(["start", "update-service"]); // Ca hỏng giữa chừng cũng không để dịch vụ dừng cho ca sau.
    for (const { context: own } of people) await own.close();
    await logout(context, baseURL!);
  }
});

// Phiếu 04 và 07: gói do chính công cụ của bên phát hành đóng và ký, đi qua trình duyệt, API Gateway và Update Service thật.
// Chạy sau ca trên, vì ca đó cần kho còn trống.
test("Phase 6 · Nhập gói: gói tốt, gói sai khoá, mất mạng rồi gửi tiếp, xem bằng Read-only, xoá", async ({ page, context, browser, baseURL }) => {
  test.skip(!env.EDR_PHASE1_COMPOSE_PROJECT, "Cần lab Compose của make lab-console.");
  test.setTimeout(300_000);
  await page.clock.install(); // Để chạy nhanh qua các lần chờ gửi lại; ngoài lúc đó đồng hồ chạy như thật.
  await login(page, env.EDR_CONSOLE_TEST_USERNAME!, env.EDR_CONSOLE_TEST_PASSWORD!);
  const work = await mkdtemp(join(tmpdir(), "edr-goi-")); // Tệp vào và gói ra của package-tool.
  // build đóng một gói Agent phiên bản version, ký bằng khoá của loại key, rồi trả đường dẫn tệp trên máy chạy test.
  const build = async (version: string, key: "agent" | "rules") => {
    const name = `agent-${version}.edrpkg`;
    await compose(["run", "--rm", "-T", "--no-deps", "-u", `${process.getuid!()}:${process.getgid!()}`, "-v", `${work}:/work`, "package-tool",
      "build", "--kind", "agent", "--version", version, "--min-server", "0.6.0", "--key", `/keys/${key}.key`, "--out", name, "agent.exe"]);
    return join(work, name);
  };
  // pick chọn tệp qua nút name như người dùng.
  const pick = async (name: string, path: string) => {
    const [chooser] = await Promise.all([page.waitForEvent("filechooser"), page.getByRole("button", { name, exact: true }).click()]);
    await chooser.setFiles(path);
  };
  const agent = page.getByRole("region", { name: "Gói Agent", exact: true });
  let reader: Awaited<ReturnType<typeof newUser>> | undefined;
  try {
    await writeFile(join(work, "agent.exe"), randomBytes(30 * 1024 ** 2)); // Tám phần: đủ để ngắt mạng ở giữa.
    const good = await build("1.1.0", "agent"), wrongKey = await build("1.2.0", "rules"), interrupted = await build("1.3.0", "agent");
    await page.getByRole("link", { name: "Gói cập nhật", exact: true }).click();

    await pick("Nhập gói", good);
    await expect(page.getByText("Gói Agent 1.1.0: Đã nhập.")).toBeVisible({ timeout: 60_000 });
    await expect(agent.getByRole("row").nth(1)).toContainText(/1\.1\.0.*30 MB.*Dùng được/);
    await expect(page.getByText("Gói Agent 1/10", { exact: true })).toBeVisible();
    // Nhập lại đúng tệp đó: không sinh bản thứ hai.
    await pick("Nhập gói", good);
    await expect(page.getByText(/^Gói Agent 1\.1\.0: Gói này đã có trong kho/)).toBeVisible({ timeout: 60_000 });
    await expect(agent.getByRole("row")).toHaveCount(2); // Tiêu đề và một gói.

    // Người vận hành cầm nhầm gói ký bằng khoá của loại khác: từ chối ngay phần đầu, kho không đổi, có kiểm toán.
    await pick("Nhập gói", wrongKey);
    await expect(page.getByRole("alert")).toContainText("Gói ký bằng khoá của loại gói khác.");
    await expect(agent.getByRole("row")).toHaveCount(2);
    expect(await auditRows("action = 'package.import' AND outcome = 'failure' AND reason_code = 'PACKAGE_WRONG_KEY'", "edr_update_service")).toBe("1");

    // Mất mạng giữa lúc gửi. Hãm đường lên còn 8 MB/giây để còn kịp ngắt.
    const network = await context.newCDPSession(page);
    const limit = (offline: boolean) => network.send("Network.emulateNetworkConditions",
      { offline, latency: 0, downloadThroughput: -1, uploadThroughput: 8 * 1024 ** 2 });
    await network.send("Network.enable");
    await limit(false);
    await pick("Nhập gói", interrupted);
    const progress = page.getByRole("progressbar", { name: "Tiến độ gửi gói" });
    await expect.poll(async () => Number(await progress.getAttribute("aria-valuenow"))).toBeGreaterThan(0);
    await limit(true);
    const resume = page.getByRole("button", { name: "Gửi tiếp", exact: true });
    await expect(async () => {
      await page.clock.fastForward(30_000);
      await expect(resume).toBeVisible({ timeout: 200 });
    }).toPass({ timeout: 60_000 });
    const sent = Number(await progress.getAttribute("aria-valuenow"));
    expect(sent).toBeGreaterThan(0);
    expect(sent).toBeLessThan(100);
    await expect(agent.getByRole("row")).toHaveCount(2); // Gói dở không hiện như gói dùng được.
    await limit(false);
    await resume.click();
    await expect(page.getByText("Gói Agent 1.3.0: Đã nhập.")).toBeVisible({ timeout: 60_000 });

    reader = await newUser(context, browser, baseURL!, "p6-xem-goi", "read_only");
    const other = await reader.context.newPage();
    await login(other, "p6-xem-goi", reader.password);
    await other.getByRole("link", { name: "Gói cập nhật", exact: true }).click();
    const rows = other.getByRole("region", { name: "Gói Agent", exact: true }).getByRole("row");
    await expect(rows).toHaveCount(3);
    await expect(rows.nth(1)).toContainText("1.3.0"); // Phiên bản mới trước.
    await expect(rows.nth(2)).toContainText("1.1.0");
    await expect(other.getByRole("button", { name: "Nhập gói" })).toHaveCount(0);
    await expect(other.getByText("Lượt nhập gần đây")).toHaveCount(0);
    await expect(other.getByRole("button", { name: /^Xoá / })).toHaveCount(0);

    // Phiếu 07: xoá bản cũ. Agent Management thật được hỏi, và đồng ý vì chưa nhóm Máy nào chọn phiên bản này.
    await page.getByRole("button", { name: "Xoá Gói Agent 1.1.0", exact: true }).click();
    await expect(page.getByRole("dialog", { name: "Xoá Gói Agent 1.1.0?" })).toContainText("Muốn dùng lại phải nhập lại tệp.");
    await page.getByRole("button", { name: "Xoá gói", exact: true }).click();
    await expect(page.getByRole("status").filter({ hasText: "Đã xoá Gói Agent 1.1.0." })).toBeVisible({ timeout: gatewayWait });
    await expect(agent.getByRole("row")).toHaveCount(2);
    await expect(page.getByText("Gói Agent 1/10", { exact: true })).toBeVisible();
    expect(await auditRows("action = 'package.remove' AND outcome = 'success' AND actor_type = 'user'", "edr_update_service")).toBe("1");
    await other.reload();
    await expect(rows).toHaveCount(2);
    await expect(rows.nth(1)).toContainText("1.3.0");
  } finally {
    await reader?.context.close();
    await rm(work, { recursive: true, force: true });
    await logout(context, baseURL!);
  }
});
