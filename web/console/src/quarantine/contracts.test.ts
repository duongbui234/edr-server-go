import { describe, expect, it } from "vitest";
import { ApiError } from "../api";
import { rootGroupID, type GroupPolicy } from "../groups/contracts";
import {
  blockedIn, blockedText, exceptionsSchema, folderOf, inventoryText, missingFields, quarantineSchema, removeErrorMessage, restoreBlock, restoreErrorMessage,
  restoreRequestBody, type QuarantineItem,
} from "./contracts";

const sha256 = "5e88".repeat(16);
// Mục mẫu theo khuôn LLD 9.4 mục 8.4 và ví dụ ở mục 2.
const item: QuarantineItem = {
  item_id: "8f14e45f-ceea-467f-a0f4-5c3b7e1d2a90", file_name: "hoadon.dll", path: "C:\\KeToan\\bin\\hoadon.dll", sha256, detection_type: "LabTrojan",
  size: 48128, quarantined_at: "2026-12-29T05:30:00Z", command_id: null, command_state: null, gone: false,
};

describe("hợp đồng của tệp cách ly", () => {
  it("đọc được tệp đủ thông tin, tệp của Agent bản cũ và danh sách trống", () => {
    const old = { ...item, item_id: "cu-1", path: null, sha256: null, detection_type: null, size: null };
    expect(quarantineSchema.parse({ items: [item, old], next_cursor: "trang-2", inventory_at: "2026-12-29T01:02:00Z", incomplete: true, can_restore: true }).items).toHaveLength(2);
    expect(quarantineSchema.parse({ items: [], next_cursor: null, inventory_at: null, incomplete: false, can_restore: false }).items).toEqual([]);
  });

  // Cỡ tệp do Agent khai: một số khổng lồ không được làm hỏng cả danh sách.
  it("nhận cỡ tệp lớn hơn mức JavaScript biểu diễn chính xác", () => {
    expect(quarantineSchema.safeParse({ items: [{ ...item, size: 2 ** 62 }], next_cursor: null, inventory_at: null, incomplete: false, can_restore: true }).success).toBe(true);
  });

  it("đọc được ngoại lệ mà lệnh đã xoá theo hạn lưu", () => {
    const exception = { sha256, file_name: "hoadon.dll", path: null, created_at: "2026-12-29T06:05:00Z", created_by_name: "lan", command_id: null, command_state: null };
    expect(exceptionsSchema.parse({ items: [exception], next_cursor: null }).items).toEqual([exception]);
  });
});

describe("tình trạng của danh sách", () => {
  it("nói giờ bản kê gần nhất, hoặc chưa có bản kê", () => {
    const at = new Date(2026, 11, 29, 8, 2).toISOString();
    expect(inventoryText(at, new Date(2026, 11, 29, 14, 0))).toBe("Bản kê gần nhất 08:02 hôm nay.");
    expect(inventoryText(at, new Date(2026, 11, 30, 7, 0))).toBe("Bản kê gần nhất 08:02 29/12/2026.");
    expect(inventoryText(null, new Date())).toBe("Chưa có bản kê: có thể thiếu tệp cách ly từ trước.");
  });

  it("nói tệp thiếu thông tin gì", () => {
    expect(missingFields(item)).toEqual([]);
    expect(missingFields({ ...item, path: null, sha256: null, detection_type: null })).toEqual(["chỗ cũ", "SHA-256", "lý do"]);
  });
});

describe("vì sao chưa khôi phục được", () => {
  const now = Date.parse("2026-12-29T06:00:00Z");
  const certificate = { serial_hex: "1a", not_before: "2026-12-01T00:00:00Z", not_after: "2027-12-01T00:00:00Z", revoked_at: null };
  it.each([
    ["bấm được", item, true, certificate, null],
    ["không có mã băm", { ...item, sha256: null }, true, certificate, "Tệp không có mã SHA-256 nên không khôi phục được"],
    ["Agent chưa hỗ trợ", item, false, certificate, "Agent chưa hỗ trợ khôi phục tệp"],
    ["chứng chỉ bị thu hồi", item, false, { ...certificate, revoked_at: "2026-12-28T00:00:00Z" }, "Bản cài đã kết thúc: chứng chỉ của Agent đã bị thu hồi"],
    ["chứng chỉ hết hạn", item, false, { ...certificate, not_after: "2026-12-28T00:00:00Z" }, "Bản cài đã kết thúc: chứng chỉ của Agent đã hết hạn"],
  ] as const)("%s", (_, given, canRestore, cert, reason) => expect(restoreBlock(given, canRestore, cert, now)).toBe(reason));

  // Trang cảnh báo không biết chứng chỉ của bản cài, nên nói cả hai khả năng.
  it("không biết vì sao server nói không thì nêu cả hai lý do", () => {
    expect(restoreBlock(item, false, null, now)).toBe("Bản cài đã kết thúc, hoặc Agent chưa hỗ trợ khôi phục tệp");
  });
});

describe("tệp đang bị chặn ứng dụng", () => {
  const root = { group_id: rootGroupID, name: "Toàn tổ chức", outside_scope: false };
  const policy = (...entries: GroupPolicy["effective_blocks"]["entries"]) => ({ effective_blocks: { entries, locked_by: null } });

  it("so theo SHA-256 và theo đường dẫn, không kể hoa thường và cách gõ dấu", () => {
    expect(blockedIn(policy({ kind: "sha256", value: sha256, note: "cấm", source: root }), item)).toEqual(root);
    expect(blockedIn(policy({ kind: "file", value: "c:\\ketoan\\BIN\\hoadon.dll", note: "cấm", source: root }), item)).toEqual(root);
    const accented = { ...item, path: "C:\\Kế toán\\a.exe".normalize("NFD") };
    expect(blockedIn(policy({ kind: "file", value: "C:\\Kế toán\\a.exe".normalize("NFC"), note: "cấm", source: root }), accented)).toEqual(root);
    expect(blockedIn(policy({ kind: "sha256", value: "0".repeat(64), note: "cấm", source: root }), item)).toBeNull();
    expect(blockedIn(policy(), { ...item, path: null })).toBeNull();
  });

  it("nói nhóm nào chặn mà không lộ nhóm ngoài phạm vi", () => {
    expect(blockedText(root)).toBe("Tệp vẫn không chạy được vì đang bị chặn ở nhóm Toàn tổ chức.");
    expect(blockedText({ group_id: null, name: null, outside_scope: true })).toBe("Tệp vẫn không chạy được vì đang bị chặn ở một nhóm phía trên ngoài phạm vi của bạn.");
  });
});

it("thư mục chứa tệp, từ chỗ cũ mà Agent gửi", () => {
  expect(folderOf("C:\\KeToan\\bin\\hoadon.dll")).toBe("C:\\KeToan\\bin");
  expect(folderOf("C:\\a.exe")).toBe("C:\\");
  expect(folderOf("hoadon.dll")).toBeNull();
  expect(folderOf(null)).toBeNull();
});

describe("gửi yêu cầu khôi phục", () => {
  it("đúng thân của LLD, alert_id là null khi mở từ trang Máy", () => {
    expect(restoreRequestBody("7f3a1c9e-6f0f-4b42-9f0e-2d1f3c5b7a90", "0b9e6c1e-52a0-4c58-8a53-0d3a8f6b1c05", item.item_id, 86_400, null)).toEqual({
      batch_id: "7f3a1c9e-6f0f-4b42-9f0e-2d1f3c5b7a90", agent_id: "0b9e6c1e-52a0-4c58-8a53-0d3a8f6b1c05", item_id: item.item_id, expires_in_seconds: 86_400, alert_id: null,
    });
  });

  it("mỗi mã từ chối một câu; không rõ kết cục thì nói gửi lại không tạo thêm lệnh", () => {
    const codes: [number, string][] = [[404, "NOT_FOUND"], [409, "AGENT_ENDED"], [409, "AGENT_UNSUPPORTED"], [409, "RESTORE_NO_HASH"], [409, "FILE_EXCEPTION_LIMIT"]];
    const texts = codes.map(([status, code]) => restoreErrorMessage(new ApiError(status, code)));
    expect(new Set(texts).size).toBe(codes.length);
    expect(texts[4]).toBe("Máy này đã có 1.000 ngoại lệ tệp. Gỡ bớt ngoại lệ không còn cần rồi khôi phục lại.");
    for (const error of [new TypeError("mất mạng"), new ApiError(503, "TEMPORARILY_UNAVAILABLE")]) {
      expect(restoreErrorMessage(error)).toBe("Chưa biết lệnh đã được tạo hay chưa. Bấm Thử lại sẽ không tạo thêm lệnh.");
      expect(removeErrorMessage(error)).toBe("Chưa biết ngoại lệ đã được gỡ hay chưa. Bấm Thử lại vẫn an toàn.");
    }
    expect(restoreErrorMessage(new ApiError(403, "FORBIDDEN"))).toBe("Bạn không có quyền thực hiện thao tác này.");
  });
});
