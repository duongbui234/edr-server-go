import { expect, test, type Page, type Request } from "@playwright/test";
import { compose, login, newUser, tabTo } from "./lab";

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
    for (const each of pages) {
      // Thanh điều hướng đứng trước tiêu đề trang, nơi Console đặt tiêu điểm, nên đi lùi như ở phase5.spec.ts.
      await expect(each.locator("#page-heading")).toBeFocused();
      await tabTo(each, each.getByRole("link", { name: "Gói cập nhật", exact: true }), "Shift+Tab");
      await each.keyboard.press("Enter");
      await expect(each.getByRole("heading", { name: "Gói cập nhật", level: 1 })).toBeFocused();
      await expect(each.getByText("Chưa có gói nào. Chỉ Administrator nhập được gói do bên phát hành ký.")).toBeVisible();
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
  }
});
