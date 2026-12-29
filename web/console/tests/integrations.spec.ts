import { fileURLToPath } from "node:url";
import { expect, test, type Page } from "@playwright/test";

// Thân GET /api/v1/integrations khi chưa ai khai gì, đúng hợp đồng của API Gateway.
const notConfigured = {
  siem: {
    state: "not_configured", last_sent_at: null, last_error_code: "", last_error_at: null, down_since: null,
    pending_messages: 0, oldest_pending_at: null, updated_at: null, stale: false, gaps: [], resend: null,
  },
  smtp: {
    state: "not_configured", last_success_at: null, last_error_code: "", last_error_at: null, failing_since: null,
    waiting_emails: 0, oldest_waiting_at: null, failed_24h: 0, stale: false, updated_at: null,
  },
  ioc_sources: [] as object[],
};

// Thân GET /api/v1/integrations/smtp khi chưa ai khai máy chủ email.
const noMailServer = {
  version: 0, host: "", port: 0, tls_mode: "", ca: [], username: "", has_password: false, secret_readable: true,
  from_address: "", enabled: false,
};

// Dựng API giả cho một phiên của role. available quyết định GET /integrations trả thân hay 503, và có thể trả
// Promise để test giữ phản hồi lại; mọi đường dẫn khác ngoài phiên trả 404, đủ cho test vì test không đọc
// chúng. Trả số lần trang báo người dùng đang thao tác.
async function mockAPI(page: Page, role: string, available: () => boolean | Promise<boolean>) {
  const calls = { activity: 0, config: 0, mail: 0 };
  await page.route("**/api/v1/**", async (route) => {
    const path = new URL(route.request().url()).pathname;
    if (path === "/api/v1/auth/session") {
      await route.fulfill({ json: {
        user_id: "aaf55c44-85fa-4e20-9ab0-69b04c48350a", role, password_change_required: false,
        csrf_token: "a".repeat(43), idle_expires_at: "2027-01-01T00:00:00Z", absolute_expires_at: "2027-01-01T12:00:00Z",
      } });
    } else if (path === "/api/v1/auth/session/activity") {
      calls.activity++;
      await route.fulfill({ status: 204 });
    } else if (path === "/api/v1/integrations/siem") {
      calls.config++; // Chỉ Administrator được gọi.
      await route.fulfill({ json: {
        version: 0, host: "", port: 0, min_severity: 0, enabled: false, ca: [], client_certificate: null, secret_readable: true,
      } });
    } else if (path === "/api/v1/integrations/ioc-sources") {
      await route.fulfill({ json: { sources: [] } }); // Mục Nguồn IoC có test riêng ở ioc-sources.spec.ts.
    } else if (path === "/api/v1/integrations/smtp") {
      calls.mail++; // Như trên.
      await route.fulfill({ json: noMailServer });
    } else if (path === "/api/v1/integrations") {
      if (await available()) await route.fulfill({ json: notConfigured });
      else await route.fulfill({ status: 503, json: { code: "TEMPORARILY_UNAVAILABLE" } });
    } else {
      await route.fulfill({ status: 404, json: { code: "NOT_FOUND" } });
    }
  });
  return calls;
}

// Cả ba vai trò thấy mục điều hướng, mở trang bằng bàn phím và đọc được "Chưa khai SIEM".
for (const role of ["administrator", "soc_analyst", "read_only"]) {
  test(`Trang Tích hợp báo chưa khai SIEM cho ${role}`, async ({ page }) => {
    const calls = await mockAPI(page, role, () => true);
    await page.goto("/collection");
    const link = page.getByRole("navigation", { name: "Điều hướng chính" }).getByRole("link", { name: "Tích hợp", exact: true });
    await link.focus();
    await page.keyboard.press("Enter");
    await expect(page).toHaveURL("/integrations");
    // Đổi trang thì focus về tiêu đề, để người dùng bàn phím biết mình đang ở đâu.
    await expect(page.getByRole("heading", { name: "Tích hợp", level: 1 })).toBeFocused();
    await expect(page.getByRole("region", { name: "SIEM" }).getByText("Chưa khai SIEM")).toBeVisible();
    await expect(link).toHaveAttribute("aria-current", "page");
    // Chỉ Administrator thấy form; vai trò khác không gọi tuyến cấu hình.
    if (role === "administrator") {
      await expect(page.getByRole("form", { name: "Cấu hình SIEM" })).toBeVisible();
    } else {
      await expect(page.getByRole("button")).not.toContainText(["Lưu cấu hình", "Gửi bản thử"]);
      await expect(page.getByRole("form")).toHaveCount(0);
      expect(calls.config).toBe(0);
      expect(calls.mail).toBe(0);
    }
    await expect(page.getByRole("region", { name: "Email" }).getByRole("status")).toHaveText("Chưa khai máy chủ email");
    expect(calls.activity).toBe(0); // Chỉ xem thì phiên không được gia hạn.
  });
}

// Integration Service dừng: trang nói không lấy được tình trạng, nút thử lại dùng được bằng bàn phím,
// và các mục khác của Console vẫn mở được.
test("Trang Tích hợp báo không lấy được tình trạng và thử lại được", async ({ page }) => {
  // Câu trả lời cho lượt hỏi kế tiếp; false là dịch vụ đang dừng.
  let answer = Promise.resolve(false);
  const calls = await mockAPI(page, "read_only", () => answer);
  await page.goto("/integrations");
  const alert = page.getByRole("alert");
  await expect(alert).toHaveText("Không lấy được tình trạng tích hợp.");
  await expect(page.getByRole("region", { name: "SIEM" })).toHaveCount(0);

  // Giữ phản hồi của lượt thử lại để nhìn được lúc đang tải.
  let reply!: (up: boolean) => void;
  answer = new Promise((resolve) => { reply = resolve; });
  const retry = page.getByRole("button", { name: "Thử lại" });
  await retry.focus();
  await page.keyboard.press("Enter");
  // Đang tải: thông báo và nút còn đó, focus không rơi mất.
  await expect(retry).toHaveAttribute("aria-busy", "true");
  await expect(retry).toBeFocused();
  await expect(alert).toHaveText("Không lấy được tình trạng tích hợp.");
  await expect.poll(() => calls.activity).toBe(1);
  reply(false);
  await expect(retry).toHaveAttribute("aria-busy", "false");
  await expect(retry).toBeFocused();

  answer = Promise.resolve(true);
  await page.keyboard.press("Enter");
  await expect(page.getByRole("region", { name: "SIEM" }).getByText("Chưa khai SIEM")).toBeVisible();
  await expect(alert).toHaveCount(0);
  await expect(page.getByRole("heading", { name: "Tích hợp", level: 1 })).toBeFocused();

  await page.getByRole("link", { name: "Tình trạng thu thập", exact: true }).click();
  await expect(page).toHaveURL("/collection");
});

// Cấu hình đã khai, kèm CA nội bộ và chứng chỉ phía EDR, đúng hợp đồng của GET /integrations/siem.
const configured = {
  version: 3, host: "siem.example", port: 6514, min_severity: 4, enabled: false,
  ca: [{ subject: "CN=Lab Org CA", not_after: "2036-01-01T00:00:00.000Z" }],
  client_certificate: { subject: "CN=edr-client", not_after: "2028-06-30T00:00:00.000Z" }, secret_readable: true,
};

// PEM giả: trang chỉ chuyển chữ, server mới kiểm nội dung.
const pem = (label: string) => `-----BEGIN ${label}-----\nAAAA\n-----END ${label}-----\n`;

type Answer = { status: number; json: object };

const resendID = "3f0d5a1e-9f0c-4d8a-9c41-6b7a3f2c1d90";
const gapID = "0b5f3c7e-6a43-4d55-9a55-2a9b8f6f7a11";

// Ba khoảng, mới trước: còn gửi lại được, đã mất, đã gửi lại.
const gaps = [
  { id: gapID, from: "2026-12-28T01:00:00Z", to: "2026-12-28T02:00:00Z", resent: false, lost: false },
  { id: "c1a0f6b2-7d1e-4a4b-8c33-1f9b2e5d4a02", from: "2026-12-20T01:00:00Z", to: "2026-12-20T02:00:00Z", resent: false, lost: true },
  { id: "d2b1a7c3-8e2f-4b5c-9d44-2a0c3f6e5b13", from: "2026-12-27T01:00:00Z", to: "2026-12-27T02:00:00Z", resent: true, lost: false },
];

// Lần gửi lại đang chạy, đúng hợp đồng của GET /integrations.
const running = {
  id: resendID, state: "running", from: "2026-12-28T01:00:00Z", to: "2026-12-28T02:00:00Z",
  sent_count: 120, sent_until: "2026-12-28T01:30:00Z", error_code: "",
};

// Thẻ tình trạng của một SIEM đang gửi; change ghi đè trường cần thử.
const connected = (change: object) => ({ ...notConfigured, siem: {
  ...notConfigured.siem, state: "connected", updated_at: "2026-12-28T03:04:06Z", ...change,
} });

// API giả cho form của Administrator. config là thân GET hiện tại; write và send là câu trả lời của PUT và
// của bản thử. bodies giữ mọi thân PUT, reads đếm số lần đọc cấu hình.
async function mockSIEM(page: Page, config: object) {
  const server = {
    config,
    overview: notConfigured as object, // Thân GET /integrations mà thẻ tình trạng đọc.
    reads: 0,
    bodies: [] as unknown[],
    resends: [] as unknown[], // Thân mọi lượt POST …/siem/resends.
    cancels: [] as string[], // Đường dẫn mọi lượt huỷ.
    resend: (): Answer => ({ status: 202, json: { id: resendID } }),
    cancel: (): Answer => ({ status: 200, json: {} }),
    write: (): Answer => ({ status: 200, json: { version: 1 } }),
    send: (): Answer => ({ status: 200, json: { written: true, code: "EDR-TEST-7K3Q9F2M", error_code: "" } }),
    mail: noMailServer as object, // Thân GET /integrations/smtp.
    mailBodies: [] as unknown[], // Thân mọi lượt PUT …/smtp.
    mailTests: [] as unknown[], // Thân mọi lượt POST …/smtp/test.
    mailWrite: (): Answer => ({ status: 200, json: { version: 1 } }),
    mailSend: (): Answer => ({ status: 200, json: { accepted: true, code: "EDR-TEST-7K3Q9F2M", error_code: "" } }),
  };
  await page.route("**/api/v1/**", async (route) => {
    const path = new URL(route.request().url()).pathname;
    const method = route.request().method();
    if (path === "/api/v1/auth/session") {
      await route.fulfill({ json: {
        user_id: "aaf55c44-85fa-4e20-9ab0-69b04c48350a", role: "administrator", password_change_required: false,
        csrf_token: "a".repeat(43), idle_expires_at: "2027-01-01T00:00:00Z", absolute_expires_at: "2027-01-01T12:00:00Z",
      } });
    } else if (path === "/api/v1/auth/session/activity") {
      await route.fulfill({ status: 204 });
    } else if (path === "/api/v1/integrations") {
      await route.fulfill({ json: server.overview });
    } else if (path === "/api/v1/integrations/ioc-sources" && method === "GET") {
      await route.fulfill({ json: { sources: [] } });
    } else if (path === "/api/v1/integrations/smtp" && method === "GET") {
      await route.fulfill({ json: server.mail });
    } else if (path === "/api/v1/integrations/smtp" && method === "PUT") {
      server.mailBodies.push(route.request().postDataJSON());
      await route.fulfill(server.mailWrite());
    } else if (path === "/api/v1/integrations/smtp/test" && method === "POST") {
      server.mailTests.push(route.request().postDataJSON());
      await route.fulfill(server.mailSend());
    } else if (path === "/api/v1/integrations/siem" && method === "GET") {
      server.reads++;
      await route.fulfill({ json: server.config });
    } else if (path === "/api/v1/integrations/siem" && method === "PUT") {
      server.bodies.push(route.request().postDataJSON());
      await route.fulfill(server.write());
    } else if (path === "/api/v1/integrations/siem/test" && method === "POST") {
      await route.fulfill(server.send());
    } else if (path === "/api/v1/integrations/siem/resends" && method === "POST") {
      server.resends.push(route.request().postDataJSON());
      await route.fulfill(server.resend());
    } else if (path.startsWith("/api/v1/integrations/siem/resends/") && method === "POST") {
      server.cancels.push(path);
      await route.fulfill(server.cancel());
    } else {
      await route.fulfill({ status: 404, json: { code: "NOT_FOUND" } });
    }
  });
  return server;
}

const form = (page: Page) => page.getByRole("form", { name: "Cấu hình SIEM" });
const caGroup = (page: Page) => form(page).getByRole("group", { name: "Chứng chỉ CA của SIEM" });
const clientGroup = (page: Page) => form(page).getByRole("group", { name: "Chứng chỉ phía EDR" });
const save = (page: Page) => form(page).getByRole("button", { name: "Lưu cấu hình", exact: true });
const sendTest = (page: Page) => form(page).getByRole("button", { name: "Gửi bản thử", exact: true });

test("khai SIEM lần đầu với CA nội bộ và chứng chỉ phía EDR, rồi gửi bản thử", async ({ page }) => {
  const server = await mockSIEM(page, {
    version: 0, host: "", port: 0, min_severity: 0, enabled: false, ca: [], client_certificate: null, secret_readable: true,
  });
  await page.goto("/integrations");
  await expect(form(page).getByLabel("Cổng", { exact: true })).toHaveValue("6514");
  await expect(form(page).getByLabel("Mức độ tối thiểu")).toHaveValue("3");
  await expect(caGroup(page).getByRole("radio", { name: "Dùng CA của hệ thống" })).toBeChecked();
  await expect(clientGroup(page).getByRole("radio", { name: "Không dùng" })).toBeChecked();
  await expect(sendTest(page)).toBeDisabled();
  await expect(form(page).getByText("Lưu cấu hình trước rồi mới gửi bản thử.")).toBeVisible();

  await form(page).getByLabel("Địa chỉ SIEM").fill("siem.example");
  await caGroup(page).getByRole("radio", { name: "Dùng CA nội bộ" }).check();
  // Chọn tệp thì nội dung vào ô PEM, người dùng thấy đúng thứ sẽ gửi.
  await caGroup(page).getByLabel("Chọn tệp CA").setInputFiles({ name: "ca.pem", mimeType: "application/x-pem-file", buffer: Buffer.from(pem("CERTIFICATE")) });
  await expect(caGroup(page).getByLabel("CA dạng PEM")).toHaveValue(pem("CERTIFICATE"));
  await clientGroup(page).getByRole("radio", { name: "Nạp chứng chỉ và khoá" }).check();
  await clientGroup(page).getByLabel("Chứng chỉ (PEM)", { exact: true }).fill(pem("CERTIFICATE"));
  await clientGroup(page).getByLabel("Khoá riêng (PEM)", { exact: true }).fill(pem("PRIVATE KEY"));

  server.write = () => {
    server.config = { ...configured, version: 1, min_severity: 3 };
    return { status: 200, json: { version: 1 } };
  };
  await save(page).click();
  await expect(page.getByText("Đã lưu cấu hình.")).toBeVisible();
  expect(server.bodies).toEqual([{
    version: 0, host: "siem.example", port: 6514, min_severity: 3, enabled: false, ca_pem: pem("CERTIFICATE"),
    client_certificate: { remove: false, cert_pem: pem("CERTIFICATE"), key_pem: pem("PRIVATE KEY") },
  }]);
  // Bí mật đã lưu chỉ hiện là đã có: không còn ô nào giữ khoá.
  await expect(clientGroup(page).getByText(/Đã lưu: CN=edr-client, hết hạn/)).toBeVisible();
  await expect(clientGroup(page).getByRole("radio", { name: "Giữ chứng chỉ đã lưu" })).toBeChecked();
  await expect(clientGroup(page).getByLabel("Khoá riêng (PEM)", { exact: true })).toHaveCount(0);
  await expect(caGroup(page).getByText(/CN=Lab Org CA/)).toBeVisible();

  await sendTest(page).click();
  await expect(page.getByRole("status").filter({ hasText: "Đã gửi lên kết nối" }))
    .toHaveText("Đã gửi lên kết nối. Tìm mã EDR-TEST-7K3Q9F2M trên SIEM.");
  await expect(page.locator("body")).not.toContainText("thành công");
});

test("sửa một trường thì giữ nguyên CA và chứng chỉ, và phải lưu trước khi gửi thử", async ({ page }) => {
  const server = await mockSIEM(page, configured);
  await page.goto("/integrations");
  await expect(sendTest(page)).toBeEnabled();
  await expect(form(page).getByText("Đổi địa chỉ, cổng hoặc CA thì phải nạp lại chứng chỉ và khoá phía EDR.")).toBeVisible();
  await form(page).getByLabel("Mức độ tối thiểu").selectOption({ label: "Nghiêm trọng" });
  await expect(sendTest(page)).toBeDisabled();
  server.write = () => {
    server.config = { ...configured, version: 4, min_severity: 5 };
    return { status: 200, json: { version: 4 } };
  };
  await save(page).click();
  await expect(sendTest(page)).toBeEnabled();
  expect(server.bodies).toEqual([{ version: 3, host: "siem.example", port: 6514, min_severity: 5, enabled: false }]);
});

test("lỗi của trường hiện tại ô, người khác đã lưu thì mời tải lại", async ({ page }) => {
  const server = await mockSIEM(page, configured);
  await page.goto("/integrations");
  await clientGroup(page).getByRole("radio", { name: "Nạp chứng chỉ và khoá mới" }).check();
  await clientGroup(page).getByLabel("Chứng chỉ (PEM)", { exact: true }).fill(pem("PRIVATE KEY"));
  await clientGroup(page).getByLabel("Khoá riêng (PEM)", { exact: true }).fill(pem("PRIVATE KEY"));
  server.write = () => ({ status: 422, json: { code: "VALIDATION_FAILED", fields: {
    "client_certificate.cert_pem": "NOT_CERTIFICATE", "client_certificate.key_pem": "KEY_ENCRYPTED",
  } } });
  await save(page).click();
  const cert = clientGroup(page).getByLabel("Chứng chỉ (PEM)", { exact: true });
  await expect(cert).toHaveAttribute("aria-invalid", "true");
  await expect(cert).toHaveAccessibleDescription(/Chỉ dán khối CERTIFICATE/);
  await expect(cert).toBeFocused();
  await expect(clientGroup(page).getByLabel("Khoá riêng (PEM)", { exact: true })).toHaveAccessibleDescription(/còn đặt mật khẩu/);

  // Đổi đích mà giữ khoá cũ: server đòi nạp lại, lỗi đứng ở nhóm chứng chỉ.
  await clientGroup(page).getByRole("radio", { name: "Giữ chứng chỉ đã lưu" }).check();
  await form(page).getByLabel("Địa chỉ SIEM").fill("khac.example");
  server.write = () => ({ status: 422, json: { code: "VALIDATION_FAILED", fields: { client_certificate: "SECRET_REQUIRED" } } });
  await save(page).click();
  await expect(clientGroup(page)).toHaveAccessibleDescription(/phải nạp lại chứng chỉ và khoá phía EDR/);

  server.write = () => ({ status: 409, json: { code: "INTEGRATION_VERSION_CONFLICT" } });
  await save(page).click();
  await expect(page.getByRole("alert").filter({ hasText: "người khác" })).toBeVisible();
  server.config = { ...configured, version: 4, host: "moi.example" };
  await page.getByRole("button", { name: "Tải lại cấu hình" }).click();
  await expect(form(page).getByLabel("Địa chỉ SIEM")).toHaveValue("moi.example");
});

test("kết quả bản thử hỏng được nói bằng câu, và khoá không mở được thì đòi nạp lại", async ({ page }) => {
  const server = await mockSIEM(page, { ...configured, secret_readable: false });
  await page.goto("/integrations");
  await expect(page.getByRole("alert").filter({ hasText: "Không mở được khoá đã lưu" })).toBeVisible();
  server.send = () => ({ status: 200, json: { written: false, code: "", error_code: "SECRET_UNREADABLE" } });
  await sendTest(page).click();
  await expect(page.getByRole("alert").filter({ hasText: "hãy nạp lại" }).last()).toBeVisible();
  server.send = () => ({ status: 200, json: { written: false, code: "", error_code: "TLS_UNKNOWN_CA" } });
  await sendTest(page).click();
  await expect(page.getByRole("alert").filter({ hasText: "không do CA đã khai ký" })).toBeVisible();
  server.send = () => ({ status: 503, json: { code: "TEMPORARILY_UNAVAILABLE" } });
  await sendTest(page).click();
  await expect(page.getByRole("alert").filter({ hasText: "Chưa thể kết nối" })).toBeVisible();
});

// Công tắc Bật (06.22 mục 11): trang nói rõ chỉ gửi từ lúc bật, lưu gửi đúng trạng thái công tắc, và thẻ tình
// trạng đổi theo.
test("bật gửi cảnh báo, thẻ báo đang gửi và lần gửi cuối", async ({ page }) => {
  const server = await mockSIEM(page, configured);
  server.overview = { ...notConfigured, siem: { ...notConfigured.siem, state: "disabled" } };
  await page.goto("/integrations");
  const card = page.getByRole("region", { name: "SIEM" });
  await expect(card.getByText("Đang tắt")).toBeVisible();

  const toggle = form(page).getByRole("switch", { name: "Bật gửi cảnh báo tới SIEM" });
  await expect(toggle).not.toBeChecked();
  await expect(toggle).toHaveAccessibleDescription(/Chỉ gửi cảnh báo phát từ lúc bật/);
  await toggle.focus();
  await page.keyboard.press("Space"); // Bật được bằng bàn phím.
  server.write = () => {
    server.config = { ...configured, version: 4, enabled: true };
    server.overview = { ...notConfigured, siem: {
      ...notConfigured.siem, state: "connected", last_sent_at: "2026-12-28T03:04:05Z", updated_at: "2026-12-28T03:04:06Z",
    } };
    return { status: 200, json: { version: 4 } };
  };
  await save(page).click();
  expect(server.bodies).toEqual([{ version: 3, host: "siem.example", port: 6514, min_severity: 4, enabled: true }]);
  await expect(toggle).toBeChecked();
  await expect(card.getByText("Đang gửi")).toBeVisible();
  await expect(card.locator('time[datetime="2026-12-28T03:04:05Z"]')).toBeVisible();
  await expect(card.getByText("Gửi lần cuối")).toBeVisible();
});

test("không nối được thì thẻ nói lý do thành câu và lúc nào", async ({ page }) => {
  const server = await mockSIEM(page, { ...configured, enabled: true });
  server.overview = { ...notConfigured, siem: {
    ...notConfigured.siem, state: "reconnecting", last_error_code: "TLS_UNKNOWN_CA", last_error_at: "2026-12-28T03:04:05Z",
    updated_at: "2026-12-28T03:04:06Z",
  } };
  await page.goto("/integrations");
  const card = page.getByRole("region", { name: "SIEM" });
  await expect(card.getByRole("status")).toHaveText("Không nối được");
  await expect(card.getByText("Chứng chỉ của máy chủ không do CA đã khai ký")).toBeVisible();
  await expect(card.locator('time[datetime="2026-12-28T03:04:05Z"]')).toBeVisible();
  await expect(card).not.toContainText("TLS_UNKNOWN_CA"); // Không hiện mã thô.
});

// Phiếu 09: cả ba vai trò đọc được từ lúc nào việc gửi hỏng, còn bao nhiêu bản chờ, bản cũ nhất từ lúc nào và
// lỗi gần nhất; và thẻ không đọc là đang gửi bình thường khi cảnh báo có thể không tới SIEM.
test("thẻ SIEM đang hỏng nói hỏng từ lúc nào và còn bao nhiêu bản chờ", async ({ page }) => {
  const server = await mockSIEM(page, { ...configured, enabled: true });
  // SIEM không đóng theo yêu cầu: lúc này đang nối, nhưng đợt hỏng chưa hết.
  server.overview = connected({
    down_since: "2026-12-28T02:00:00Z", last_error_code: "PEER_NOT_CLOSING", last_error_at: "2026-12-28T03:00:00Z",
    pending_messages: 1234, oldest_pending_at: "2026-12-28T01:30:00Z",
  });
  await page.goto("/integrations");
  const card = page.getByRole("region", { name: "SIEM" });
  await expect(card.getByRole("status")).toHaveText("Đã nối lại, chưa ổn định");
  for (const at of ["2026-12-28T02:00:00Z", "2026-12-28T03:00:00Z", "2026-12-28T01:30:00Z"]) {
    await expect(card.locator(`time[datetime="${at}"]`)).toBeVisible();
  }
  for (const label of ["Hỏng từ", "Lỗi gần nhất", "Bản tin chờ", "Chờ lâu nhất từ", "Lý do"]) {
    await expect(card.getByText(label, { exact: true })).toBeVisible();
  }
  await expect(card.getByText("1.234", { exact: true })).toBeVisible();
  await expect(card.getByText("Máy chủ không đóng kết nối khi được yêu cầu, EDR sẽ gửi lại")).toBeVisible();
});

test("dòng đã gửi mà SIEM chưa xác nhận thì thẻ nói rõ thay vì chỉ ghi 0 bản chờ", async ({ page }) => {
  const server = await mockSIEM(page, { ...configured, enabled: true });
  server.overview = connected({ pending_messages: 0, oldest_pending_at: "2026-12-28T01:30:00Z" });
  await page.goto("/integrations");
  const card = page.getByRole("region", { name: "SIEM" });
  await expect(card.locator('time[datetime="2026-12-28T01:30:00Z"]')).toBeVisible();
  await expect(card.getByText("Đã gửi, SIEM chưa xác nhận")).toBeVisible();
});

test("thẻ SIEM khoẻ vẫn nói lỗi gần nhất và số bản chờ, không nói hỏng", async ({ page }) => {
  const server = await mockSIEM(page, { ...configured, enabled: true });
  server.overview = connected({ last_error_code: "CONNECTION_LOST", last_error_at: "2026-12-28T01:00:00Z" });
  await page.goto("/integrations");
  const card = page.getByRole("region", { name: "SIEM" });
  await expect(card.getByRole("status")).toHaveText("Đang gửi");
  await expect(card.getByText("Lỗi gần nhất", { exact: true })).toBeVisible();
  await expect(card.getByText("Kết nối bị đứt")).toBeVisible();
  await expect(card.getByText("Bản tin chờ", { exact: true })).toBeVisible();
  await expect(card).not.toContainText("Hỏng từ");
  await expect(card).not.toContainText("Lý do");
});

test("số liệu cũ thì thẻ không nói đang gửi", async ({ page }) => {
  const server = await mockSIEM(page, { ...configured, enabled: true });
  server.overview = connected({ stale: true });
  await page.goto("/integrations");
  const card = page.getByRole("region", { name: "SIEM" });
  await expect(card.getByRole("status")).toHaveText("Không rõ tình trạng");
  await expect(card.getByText(/Luồng gửi không còn cập nhật/)).toBeVisible();
  await expect(card.locator('time[datetime="2026-12-28T03:04:06Z"]')).toBeVisible(); // Số liệu là của lúc này.
});

for (const colorScheme of ["light", "dark"] as const) {
  test(`form SIEM đạt axe trên màn hình hẹp, nền ${colorScheme}`, async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await page.emulateMedia({ colorScheme, reducedMotion: "reduce" });
    const server = await mockSIEM(page, configured);
    server.overview = connected({
      gaps, resend: running, stale: true, down_since: "2026-12-28T02:00:00Z", pending_messages: 12,
      oldest_pending_at: "2026-12-28T01:30:00Z",
    });
    await page.goto("/integrations");
    await expect(page.getByRole("button", { name: "Huỷ lần gửi lại" })).toBeVisible();
    await caGroup(page).getByRole("radio", { name: "Thay bằng CA khác" }).check();
    await clientGroup(page).getByRole("radio", { name: "Nạp chứng chỉ và khoá mới" }).check();
    await save(page).click(); // Lỗi của ba ô PEM còn trống.
    await expect(caGroup(page).getByLabel("CA dạng PEM")).toHaveAttribute("aria-invalid", "true");
    await mailCA(page).getByRole("radio", { name: "Dùng CA nội bộ" }).check();
    await mailForm(page).getByRole("button", { name: "Lưu cấu hình" }).click();
    await expect(mailForm(page).getByLabel("Địa chỉ máy chủ")).toHaveAttribute("aria-invalid", "true");
    await page.addScriptTag({ path: fileURLToPath(import.meta.resolve("axe-core/axe.min.js")) });
    const violations = await page.evaluate(async () => {
      const { axe } = window as unknown as { axe: { run: (context: string, options: object) => Promise<{ violations: { id: string; nodes: { html: string }[] }[] }> } };
      const result = await axe.run("#main-content", { runOnly: ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa"] });
      return result.violations.map(({ id, nodes }) => `${id}: ${nodes.map(({ html }) => html).join(" ")}`);
    });
    expect(violations).toEqual([]);
    // Không có gì tràn ngang trên màn hình 390 px.
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  });
}

const card = (page: Page) => page.getByRole("region", { name: "SIEM" });
const rangeForm = (page: Page) => page.getByRole("form", { name: "Gửi lại theo khoảng giờ" });
const gapItem = (page: Page, text: string | RegExp) => card(page).getByRole("listitem").filter({ hasText: text });

test("gửi lại một khoảng chưa gửi, xem tiến độ rồi huỷ", async ({ page }) => {
  const server = await mockSIEM(page, { ...configured, enabled: true });
  server.overview = connected({ gaps });
  await page.goto("/integrations");
  await expect(gapItem(page, /^Chưa gửi: từ .* đến /)).toHaveCount(1);
  await expect(gapItem(page, /Đã mất: từ .* đến .*, quá hạn lưu, không gửi lại được/)).toHaveCount(1);
  await expect(gapItem(page, /Đã gửi lại: từ /)).toHaveCount(1);
  // Chỉ khoảng còn gửi lại được mới có nút.
  const button = card(page).getByRole("button", { name: "Gửi lại", exact: true });
  await expect(button).toHaveCount(1);
  await expect(button).toHaveAccessibleDescription(/^Chưa gửi: từ /);

  server.resend = () => {
    server.overview = connected({ gaps, resend: running });
    return { status: 202, json: { id: resendID } };
  };
  await button.focus();
  await page.keyboard.press("Enter");
  // Nút bị khoá trong lúc đang chạy nên focus về câu báo, không rơi mất.
  await expect(card(page).getByText("Đã tạo lần gửi lại.")).toBeVisible();
  await expect(card(page).getByText("Đã tạo lần gửi lại.").locator("..")).toBeFocused();
  expect(server.resends).toEqual([{ gap_id: gapID }]);
  await expect(card(page).getByText(/Đang gửi lại khoảng .*, đã gửi 120 dòng, tới /)).toBeVisible();
  await expect(button).toBeDisabled();
  await expect(rangeForm(page).getByRole("button", { name: "Gửi lại khoảng này" })).toBeDisabled();

  server.cancel = () => {
    server.overview = connected({ gaps, resend: { ...running, state: "cancelled" } });
    return { status: 200, json: {} };
  };
  await card(page).getByRole("button", { name: "Huỷ lần gửi lại" }).click();
  await expect(card(page).getByText("Đã huỷ lần gửi lại.")).toBeVisible();
  expect(server.cancels).toEqual([`/api/v1/integrations/siem/resends/${resendID}/cancel`]);
  await expect(card(page).getByText(/Đã huỷ lần gửi lại khoảng .*, sau 120 dòng\./)).toBeVisible();
  await expect(card(page).getByRole("button", { name: "Huỷ lần gửi lại" })).toHaveCount(0);
  await expect(button).toBeEnabled();
  await expect(page.locator("body")).not.toContainText(/thành công|SIEM đã nhận/);
});

test("gửi lại theo khoảng giờ, lỗi hiện tại ô và lời từ chối thành câu", async ({ page }) => {
  const server = await mockSIEM(page, { ...configured, enabled: true });
  server.overview = connected({});
  await page.goto("/integrations");
  const from = rangeForm(page).getByLabel("Từ", { exact: true });
  const to = rangeForm(page).getByLabel("Đến", { exact: true });
  const submit = rangeForm(page).getByRole("button", { name: "Gửi lại khoảng này" });

  await submit.click(); // Bỏ trống: chặn ngay ở trang.
  await expect(from).toHaveAttribute("aria-invalid", "true");
  await expect(from).toHaveAccessibleDescription(/Không được để trống/);
  expect(server.resends).toEqual([]);

  await from.fill("2026-12-28T01:00");
  await to.fill("2026-12-28T02:00");
  server.resend = () => ({ status: 422, json: { code: "VALIDATION_FAILED", fields: { from: "OUT_OF_RANGE" } } });
  await submit.click();
  await expect(from).toHaveAccessibleDescription(/7 ngày gần nhất/);
  await expect(from).toBeFocused();

  server.resend = () => ({ status: 409, json: { code: "SIEM_RESEND_RUNNING" } });
  await submit.click();
  await expect(page.getByRole("alert").filter({ hasText: "Đang có một lần gửi lại" })).toBeVisible();

  server.resend = () => ({ status: 202, json: { id: resendID } });
  await submit.click();
  await expect(card(page).getByText("Đã tạo lần gửi lại.")).toBeVisible();
  // Hai mốc đi ra theo UTC, đổi từ giờ của trình duyệt.
  const sent = await page.evaluate(() => ({
    from: new Date("2026-12-28T01:00").toISOString(), to: new Date("2026-12-28T02:00").toISOString(),
  }));
  expect(server.resends.at(-1)).toEqual(sent);
  await expect(page.getByRole("alert")).toHaveCount(0);
});

test("SIEM đang tắt thì thấy khoảng chưa gửi nhưng chưa gửi lại được", async ({ page }) => {
  const server = await mockSIEM(page, configured);
  server.overview = connected({ state: "disabled", gaps: [{ ...gaps[0], to: null }, gaps[2], { ...gaps[0], id: gaps[1].id }] });
  await page.goto("/integrations");
  await expect(gapItem(page, /Chưa gửi: từ .*, SIEM đang tắt/)).toHaveCount(1);
  await expect(card(page).getByRole("button", { name: "Gửi lại", exact: true })).toBeDisabled();
  await expect(rangeForm(page).getByRole("button", { name: "Gửi lại khoảng này" })).toBeDisabled();
  await expect(card(page).getByText("Bật SIEM để gửi lại.")).toBeVisible();
});

for (const role of ["soc_analyst", "read_only"]) {
  test(`${role} thấy khoảng chưa gửi và tiến độ nhưng không có nút hay form`, async ({ page }) => {
    await page.route("**/api/v1/**", async (route) => {
      const path = new URL(route.request().url()).pathname;
      if (path === "/api/v1/auth/session") {
        await route.fulfill({ json: {
          user_id: "aaf55c44-85fa-4e20-9ab0-69b04c48350a", role, password_change_required: false,
          csrf_token: "a".repeat(43), idle_expires_at: "2027-01-01T00:00:00Z", absolute_expires_at: "2027-01-01T12:00:00Z",
        } });
      } else if (path === "/api/v1/integrations") {
        await route.fulfill({ json: connected({ gaps, resend: running }) });
      } else {
        await route.fulfill({ status: 404, json: { code: "NOT_FOUND" } });
      }
    });
    await page.goto("/integrations");
    await expect(gapItem(page, /^Chưa gửi: từ /)).toHaveCount(1);
    await expect(card(page).getByText(/Đang gửi lại khoảng .*, đã gửi 120 dòng/)).toBeVisible();
    await expect(card(page).getByRole("button")).toHaveCount(0);
    await expect(page.getByRole("form")).toHaveCount(0);
  });
}

const mailForm = (page: Page) => page.getByRole("form", { name: "Cấu hình email" });
const mailCA = (page: Page) => mailForm(page).getByRole("group", { name: "Chứng chỉ CA của máy chủ email" });
const testForm = (page: Page) => page.getByRole("form", { name: "Gửi thư thử" });
const mailCard = (page: Page) => page.getByRole("region", { name: "Email" });

// Cấu hình máy chủ email đã khai, đúng hợp đồng của GET /integrations/smtp.
const mailServer = {
  version: 2, host: "mail.example", port: 587, tls_mode: "starttls",
  ca: [{ subject: "CN=Lab Mail CA", not_after: "2036-01-01T00:00:00.000Z" }], username: "edr", has_password: true,
  secret_readable: true, from_address: "edr@corp.example", enabled: true,
};

test("khai máy chủ email lần đầu rồi gửi thư thử", async ({ page }) => {
  const server = await mockSIEM(page, configured);
  await page.goto("/integrations");
  const port = mailForm(page).getByLabel("Cổng", { exact: true });
  await expect(port).toHaveValue("587");
  await expect(mailForm(page).getByRole("radio", { name: /^STARTTLS bắt buộc/ })).toBeChecked();
  const send = testForm(page).getByRole("button", { name: "Gửi thử" });
  await expect(send).toBeDisabled();
  await expect(testForm(page).getByText("Lưu cấu hình trước rồi mới gửi thử.")).toBeVisible();

  // Chọn chế độ thì cổng theo.
  await mailForm(page).getByRole("radio", { name: /^TLS ngay/ }).check();
  await expect(port).toHaveValue("465");
  await mailForm(page).getByRole("radio", { name: /^STARTTLS bắt buộc/ }).check();
  await expect(port).toHaveValue("587");

  await mailForm(page).getByLabel("Địa chỉ máy chủ").fill("mail.example");
  await mailCA(page).getByRole("radio", { name: "Dùng CA nội bộ" }).check();
  await mailCA(page).getByLabel("Chọn tệp CA")
    .setInputFiles({ name: "ca.pem", mimeType: "application/x-pem-file", buffer: Buffer.from(pem("CERTIFICATE")) });
  await expect(mailCA(page).getByLabel("CA dạng PEM")).toHaveValue(pem("CERTIFICATE"));
  await mailForm(page).getByLabel("Tên đăng nhập").fill("edr");
  await mailForm(page).getByLabel("Mật khẩu", { exact: true }).fill("mật-khẩu <&>");
  await mailForm(page).getByLabel("Địa chỉ gửi").fill("edr@corp.example");
  await mailForm(page).getByRole("switch", { name: "Bật gửi email" }).check();

  server.mailWrite = () => {
    server.mail = { ...mailServer, version: 1 };
    server.overview = { ...notConfigured, smtp: { ...notConfigured.smtp, state: "connected", updated_at: "2026-12-28T03:04:06Z" } };
    return { status: 200, json: { version: 1 } };
  };
  await mailForm(page).getByRole("button", { name: "Lưu cấu hình" }).click();
  await expect(page.getByText("Đã lưu cấu hình email.")).toBeVisible();
  expect(server.mailBodies).toEqual([{
    version: 0, host: "mail.example", port: 587, tls_mode: "starttls", ca_pem: pem("CERTIFICATE"), username: "edr",
    password: "mật-khẩu <&>", from_address: "edr@corp.example", enabled: true,
  }]);
  // Mật khẩu đã lưu không hiện lại, và không còn nằm trong ô.
  await expect(mailForm(page).getByLabel("Mật khẩu", { exact: true })).toHaveValue("");
  await expect(mailForm(page).getByLabel("Mật khẩu", { exact: true })).toHaveAccessibleDescription(/^Đã lưu\./);
  await expect(mailCard(page).getByRole("status")).toHaveText("Đang gửi được");

  // Gửi thử bằng bàn phím: Enter trong ô địa chỉ.
  await testForm(page).getByLabel("Gửi thử tới").fill("truc@corp.example");
  await page.keyboard.press("Enter");
  await expect(testForm(page).getByRole("status"))
    .toHaveText("Máy chủ đã nhận thư mã EDR-TEST-7K3Q9F2M, kiểm hộp thư.");
  expect(server.mailTests).toEqual([{ recipient: "truc@corp.example" }]);
  expect(server.mailBodies).toHaveLength(1); // Enter ở ô địa chỉ không lưu lại cấu hình.
  await expect(page.locator("body")).not.toContainText("thành công");
});

test("lỗi khi lưu và gửi thử email hiện đúng ô và thành câu", async ({ page }) => {
  const server = await mockSIEM(page, configured);
  server.mail = mailServer;
  await page.goto("/integrations");
  // Đổi máy chủ mà giữ mật khẩu: server đòi nhập lại, lỗi đứng ở ô mật khẩu.
  await mailForm(page).getByLabel("Địa chỉ máy chủ").fill("khac.example");
  await expect(testForm(page).getByRole("button", { name: "Gửi thử" })).toBeDisabled();
  server.mailWrite = () => ({ status: 422, json: { code: "VALIDATION_FAILED", fields: { password: "SECRET_REQUIRED" } } });
  await mailForm(page).getByRole("button", { name: "Lưu cấu hình" }).click();
  const password = mailForm(page).getByLabel("Mật khẩu", { exact: true });
  await expect(password).toBeFocused();
  await expect(password).toHaveAttribute("aria-invalid", "true");
  await expect(password).toHaveAccessibleDescription(/phải nhập lại mật khẩu/);
  expect(server.mailBodies).toEqual([{
    version: 2, host: "khac.example", port: 587, tls_mode: "starttls", username: "edr",
    from_address: "edr@corp.example", enabled: true,
  }]);

  server.mailWrite = () => ({ status: 409, json: { code: "CONSOLE_ORIGIN_REQUIRED" } });
  await mailForm(page).getByRole("button", { name: "Lưu cấu hình" }).click();
  await expect(mailForm(page).getByRole("alert")).toContainText("EDR_API_GATEWAY_ORIGIN");
  server.mailWrite = () => ({ status: 409, json: { code: "INTEGRATION_VERSION_CONFLICT" } });
  await mailForm(page).getByRole("button", { name: "Lưu cấu hình" }).click();
  await expect(mailForm(page).getByRole("alert")).toContainText("người khác");
  server.mail = { ...mailServer, version: 3, host: "moi.example" };
  await mailForm(page).getByRole("button", { name: "Tải lại cấu hình email" }).click();
  await expect(mailForm(page).getByLabel("Địa chỉ máy chủ")).toHaveValue("moi.example");

  // Địa chỉ nhận sai thì lỗi ở ô đó; máy chủ từ chối thì nói thành câu, không hiện mã.
  const recipient = testForm(page).getByLabel("Gửi thử tới");
  await recipient.fill("khong-phai-dia-chi");
  server.mailSend = () => ({ status: 422, json: { code: "VALIDATION_FAILED", fields: { recipient: "INVALID" } } });
  await testForm(page).getByRole("button", { name: "Gửi thử" }).click();
  await expect(recipient).toHaveAccessibleDescription(/Nhập một địa chỉ email/);
  await recipient.fill("truc@corp.example");
  for (const [code, sentence] of [
    ["AUTH_FAILED", "Đăng nhập bị từ chối"], ["SENDER_REJECTED", "từ chối địa chỉ gửi"],
    ["RECIPIENT_REJECTED", "từ chối người nhận"], ["STARTTLS_UNAVAILABLE", "không hỗ trợ STARTTLS"],
    ["TLS_HOSTNAME_MISMATCH", "không khớp tên máy"], ["ADDRESS_BLOCKED", "Địa chỉ bị chặn"],
  ]) {
    server.mailSend = () => ({ status: 200, json: { accepted: false, code: "", error_code: code } });
    await testForm(page).getByRole("button", { name: "Gửi thử" }).click();
    await expect(testForm(page).getByRole("alert")).toContainText(sentence);
    await expect(testForm(page)).not.toContainText(code);
  }
});

test("thẻ Email nói đang hỏng từ lúc nào, còn bao nhiêu thư chờ và lỗi gần nhất", async ({ page }) => {
  const server = await mockSIEM(page, configured);
  server.mail = mailServer;
  server.overview = { ...notConfigured, smtp: {
    ...notConfigured.smtp, state: "reconnecting", failing_since: "2026-12-28T02:00:00Z", last_error_code: "AUTH_FAILED",
    last_error_at: "2026-12-28T03:00:00Z", waiting_emails: 1234, oldest_waiting_at: "2026-12-28T01:30:00Z",
    failed_24h: 7, updated_at: "2026-12-28T03:04:06Z",
  } };
  await page.goto("/integrations");
  await expect(mailCard(page).getByRole("status")).toHaveText("Không gửi được");
  await expect(mailCard(page).getByText("Đăng nhập bị từ chối: kiểm lại tên đăng nhập và mật khẩu")).toBeVisible();
  for (const at of ["2026-12-28T02:00:00Z", "2026-12-28T03:00:00Z", "2026-12-28T01:30:00Z", "2026-12-28T03:04:06Z"]) {
    await expect(mailCard(page).locator(`time[datetime="${at}"]`)).toBeVisible();
  }
  await expect(mailCard(page).getByText("1.234", { exact: true })).toBeVisible();
  await expect(mailCard(page).getByText("Không gửi được trong 24 giờ", { exact: true })).toBeVisible();
  await expect(mailCard(page)).not.toContainText("AUTH_FAILED");
});

test("thẻ Email chưa khai mà có thư chờ thì nói sẽ bỏ sau 24 giờ", async ({ page }) => {
  const server = await mockSIEM(page, configured);
  server.overview = { ...notConfigured, smtp: { ...notConfigured.smtp, waiting_emails: 3 } };
  await page.goto("/integrations");
  await expect(mailCard(page).getByRole("status")).toHaveText("Chưa khai máy chủ email");
  await expect(mailCard(page).getByText("3 thư đang chờ, sẽ bỏ sau 24 giờ.")).toBeVisible();
});

// Integration Service bản cũ hơn (đang lùi riêng nó) không có khoá smtp: trang vẫn dùng được phần SIEM.
test("không có gửi email thì không có thẻ và form email", async ({ page }) => {
  const server = await mockSIEM(page, configured);
  server.overview = { ...notConfigured, smtp: null };
  await page.goto("/integrations");
  await expect(form(page)).toBeVisible();
  await expect(mailCard(page)).toHaveCount(0);
  await expect(mailForm(page)).toHaveCount(0);
});
