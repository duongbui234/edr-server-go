import { expect, test } from "@playwright/test";
import type { GroupNode } from "../src/groups/contracts";
import { deletedGroup, groupNode, rootGroup, serveTree } from "./groups";

test("Administrator cấp token một lần, báo tên nhóm trùng và thu hồi theo ID", async ({ page }) => {
  const groupID = "d658c5eb-2fa6-4c6b-b308-567338fa18d4";
  const tokenID = "d6bc1934-1fd5-40d0-ae10-d694006fcd4f";
  const secret = "edrenr_" + "a".repeat(43);
  const now = "2026-12-18T00:00:00Z";
  const csrf = "a".repeat(43);
  let groups: GroupNode[] = [rootGroup];
  let metadata: Record<string, unknown> | null = null;
  let issueUnavailable = true;
  let agentEnrolled = false;
  await page.route("**/api/v1/**", async (route) => {
    const request = route.request();
    const path = new URL(request.url()).pathname;
    if (path.endsWith("/auth/session")) {
      return route.fulfill({ json: {
        user_id: groupID, role: "administrator", password_change_required: false, csrf_token: csrf,
        idle_expires_at: "2027-01-01T00:00:00Z", absolute_expires_at: "2027-01-01T12:00:00Z",
      } });
    }
    if (path.endsWith("/auth/session/activity")) return route.fulfill({ status: 204 });
    if (request.method() === "GET") {
      if (metadata && agentEnrolled && metadata.status === "active") {
        metadata = { ...metadata, used_count: 1, status: "exhausted" };
      }
      if (path.endsWith("/agent-groups/tree")) return route.fulfill({ json: { groups, deleted: [deletedGroup] } });
      // Token cũ của một nhóm đã xoá vẫn hiện tên nhóm.
      const old = { token_id: "0c1f7a53-2a59-4c7a-8a0e-9d0f6b2e4c11", group_id: deletedGroup.group_id, expires_at: now, used_count: 1, max_uses: 2, status: "expired" };
      return route.fulfill({ json: { items: metadata ? [metadata, old] : [old], next_cursor: null } });
    }
    expect(request.headers()["x-csrf-token"]).toBe(csrf);
    if (path.endsWith("/agent-groups")) {
      if (groups.length > 1) {
        return route.fulfill({ status: 409, json: { code: "GROUP_NAME_CONFLICT" } });
      }
      groups = [rootGroup, groupNode(groupID, request.postDataJSON().name)];
      return route.fulfill({ status: 201, json: groups[1] });
    }
    if (path.endsWith("/enrollment-tokens")) {
      const { group_id, expires_at, max_uses } = request.postDataJSON();
      expect(group_id).toBe(groupID);
      if (issueUnavailable) {
        issueUnavailable = false;
        return route.fulfill({ status: 503, json: { code: "SERVICE_UNAVAILABLE" } });
      }
      metadata = { token_id: tokenID, group_id, expires_at, max_uses, created_at: now,
        created_by: groupID, used_count: 0, revoked_at: null, status: "active" };
      return route.fulfill({ status: 201, json: { token: metadata, enrollment_token: secret } });
    }
    expect(path).toBe(`/api/v1/enrollment-tokens/${tokenID}/revoke`);
    metadata = { ...metadata, revoked_at: now, status: "revoked" };
    return route.fulfill({ json: metadata });
  });

  await page.goto("/enrollment-tokens");
  await expect(page.getByRole("cell", { name: "Kho cũ (đã xoá)" })).toBeVisible();
  await page.getByRole("button", { name: "Tạo nhóm" }).click();
  await page.getByRole("dialog").getByLabel("Tên nhóm").fill("Kế toán");
  await page.getByRole("dialog").getByRole("button", { name: "Tạo nhóm" }).click();
  await expect(page.getByText("Kế toán", { exact: true })).toBeVisible();

  await page.getByRole("button", { name: "Tạo nhóm" }).click();
  await page.getByRole("dialog").getByLabel("Tên nhóm").fill("Kế toán");
  await page.getByRole("dialog").getByRole("button", { name: "Tạo nhóm" }).click();
  await expect(page.getByRole("alert")).toHaveText("Tên này đang dùng ở nhóm khác.");
  await page.getByRole("button", { name: "Huỷ" }).click();

  await page.getByRole("button", { name: "Cấp token" }).click();
  // Nhóm đích hiện theo cây và phải được chọn: chọn sẵn nhóm đầu là cấp nhầm token vào nhóm gốc.
  const target = page.getByRole("dialog").getByLabel("Nhóm Máy");
  await expect(target).toBeFocused();
  await expect(target).toHaveValue("");
  await expect(target.getByRole("option")).toHaveText(["Chọn nhóm", "Toàn tổ chức", "Kế toán"]);
  await page.getByRole("dialog").getByRole("button", { name: "Cấp token" }).click();
  await expect(target).toBeFocused(); // Trình duyệt chặn gửi và chỉ vào ô còn trống.
  expect(issueUnavailable).toBe(true);
  await page.keyboard.press("ArrowDown");
  await page.keyboard.press("ArrowDown");
  await expect(target).toHaveValue(groupID);
  await page.getByRole("dialog").getByRole("button", { name: "Cấp token" }).click();
  await expect(page.getByRole("alert")).toHaveText("Chưa thể kết nối với EDR Server. Vui lòng thử lại.");
  await expect(page.getByRole("dialog").getByLabel("Token đăng ký", { exact: true })).toHaveCount(0);
  await page.getByRole("dialog").getByRole("button", { name: "Cấp token" }).click();
  await expect(page.getByRole("dialog").getByLabel("Token đăng ký")).toHaveValue(secret);
  agentEnrolled = true;
  await page.reload();
  await expect(page.getByText(tokenID, { exact: true })).toBeVisible();
  await expect(page.getByRole("textbox", { name: "Token đăng ký", exact: true })).toHaveCount(0);
  await expect(page.getByRole("cell", { name: "1 / 1" })).toBeVisible();
  await expect(page.getByRole("cell", { name: "Hết lượt" })).toBeVisible();
  await page.getByRole("button", { name: `Thu hồi token ${tokenID}` }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Thu hồi" }).click();
  await expect(page.getByRole("cell", { name: "Đã thu hồi" })).toBeVisible();
});

// Tạo nhóm cần Administrator có phạm vi mọi nhóm (LLD 9.3 Đ13), và lỗi nói cùng câu với trang Nhóm.
test("chạm trần số nhóm thì nói rõ; Administrator giới hạn nhóm không thấy nút Tạo nhóm", async ({ page }) => {
  const branch = groupNode("d658c5eb-2fa6-4c6b-b308-567338fa18d4", "Kế toán", null);
  const groupTree = await serveTree(page, [rootGroup]);
  await page.route("**/api/v1/auth/session", (route) => route.fulfill({ json: {
    user_id: branch.group_id, role: "administrator", password_change_required: false, csrf_token: "a".repeat(43),
    idle_expires_at: "2027-01-01T00:00:00Z", absolute_expires_at: "2027-01-01T12:00:00Z",
  } }));
  await page.route("**/api/v1/auth/session/activity", (route) => route.fulfill({ status: 204 }));
  await page.route("**/api/v1/enrollment-tokens", (route) => route.fulfill({ json: { items: [], next_cursor: null } }));
  await page.route("**/api/v1/agent-groups", (route) => route.fulfill({ status: 409, json: { code: "GROUP_LIMIT" } }));
  await page.goto("/enrollment-tokens");
  await page.getByRole("button", { name: "Tạo nhóm" }).click();
  await page.getByRole("dialog").getByLabel("Tên nhóm").fill("Kho");
  await page.keyboard.press("Enter");
  await expect(page.getByRole("alert")).toContainText("Đã chạm số nhóm tối đa");

  groupTree.tree = { groups: [branch], deleted: [] };
  await page.reload();
  await expect(page.getByRole("button", { name: "Cấp token" })).toBeEnabled();
  await expect(page.getByRole("button", { name: "Tạo nhóm" })).toHaveCount(0);
});
