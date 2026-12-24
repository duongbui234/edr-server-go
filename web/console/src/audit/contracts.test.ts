import { describe, expect, it } from "vitest";
import { ApiError } from "../api";
import {
  auditActor, auditErrorMessage, auditExportBody, auditExportErrorMessage, auditHistoryPath, auditListPath, auditPageSchema,
} from "./contracts";

// Mốc đầy đủ khi còn một nơi chưa gửi mốc.
const completeness = {
  complete_until: null,
  sources: [{ service: "agent-management", complete_until: "2026-12-24T03:00:00.25Z", stale: false },
    { service: "event-search", complete_until: null, stale: false }],
};

// Một dòng như Gateway trả cho thao tác của người chưa đăng nhập.
const record = {
  id: "0190f3c2-7a11-7c55-9d0e-2b6f0c1d4e5f", occurred_at: "2026-12-24T03:00:00Z", service: "identity-access",
  event_type: "authentication", actor_type: "anonymous", actor_id: null, actor_username: null, actor_ip: "198.51.100.7",
  agent_id: null, action: "auth.login", object_type: "user", object_id: null, outcome: "failure",
  reason_code: "LOGIN_DENIED", operation_reason: null, request_id: "0190f3c2-7a11-7c55-9d0e-2b6f0c1d4e60",
  details: null, received_at: "2026-12-24T03:00:01.5Z",
};

describe("hợp đồng trang Kiểm toán", () => {
  it("đọc trang của Gateway, giữ nguyên details", () => {
    const page = auditPageSchema.parse({ ...completeness, items: [{ ...record, details: { rows: 2, from: "x" } }], next_cursor: "abc",
      rejected_count: 0 });
    expect(page.items[0].details).toEqual({ rows: 2, from: "x" });
    expect(page.next_cursor).toBe("abc");
  });

  it("từ chối phản hồi thiếu trường", () => {
    const { outcome: _, ...missing } = record;
    expect(auditPageSchema.safeParse({ ...completeness, items: [missing], next_cursor: null, rejected_count: 0 }).success).toBe(false);
    // Thiếu số bản bị từ chối hay mốc đầy đủ thì trang không được coi là đầy đủ.
    expect(auditPageSchema.safeParse({ ...completeness, items: [record], next_cursor: null }).success).toBe(false);
    expect(auditPageSchema.safeParse({ items: [record], next_cursor: null, rejected_count: 0 }).success).toBe(false);
  });

  it("gửi bộ lọc trên địa chỉ trang, thêm cursor của trang trước", () => {
    expect(auditListPath(new URLSearchParams(), null)).toBe("/audit");
    expect(auditListPath(new URLSearchParams("actor=an&outcome=failure"), "c1")).toBe("/audit?actor=an&outcome=failure&cursor=c1");
  });

  it("chỉ gửi tham số mà API nhận", () => {
    // Liên kết dán từ nơi khác có thể mang tham số lạ hoặc rỗng; API trả 400 cho chúng.
    expect(auditListPath(new URLSearchParams("actor=an&actor=binh&utm=1&action=&cursor=cu"), null)).toBe("/audit?actor=an");
  });

  it("xuất đúng bộ lọc đang xem", () => {
    expect(auditExportBody(new URLSearchParams())).toEqual({});
    expect(auditExportBody(new URLSearchParams("actor=an&outcome=failure&utm=1&action=&cursor=cu"))).toEqual({ actor: "an", outcome: "failure" });
  });

  it("nói rõ vì sao không xuất được", () => {
    expect(auditExportErrorMessage(new ApiError(422, "EXPORT_TOO_LARGE"))).toMatch(/thu hẹp/);
    expect(auditExportErrorMessage(new ApiError(403, "FORBIDDEN"))).toBe("Bạn không có quyền thực hiện thao tác này.");
    expect(auditExportErrorMessage(new ApiError(503, "TEMPORARILY_UNAVAILABLE"))).toBe("Chưa xuất được. Vui lòng thử lại.");
    expect(auditExportErrorMessage(new TypeError("mạng"))).toBe("Chưa xuất được. Vui lòng thử lại.");
  });

  it("gọi tên người thực hiện", () => {
    expect(auditActor(record as never)).toBe("Chưa xác thực");
    expect(auditActor({ ...record, actor_type: "user", actor_id: "u-1", actor_username: "an" } as never)).toBe("an");
    // Tài khoản không tra được tên vẫn phân biệt được bằng ID.
    expect(auditActor({ ...record, actor_type: "user", actor_id: "u-1" } as never)).toBe("Người dùng u-1");
    expect(auditActor({ ...record, actor_type: "operator", actor_id: "root@host" } as never)).toBe("Người vận hành root@host");
    expect(auditActor({ ...record, actor_type: "system" } as never)).toBe("Hệ thống");
  });

  it("nói rõ lỗi đọc nhật ký", () => {
    expect(auditErrorMessage(new ApiError(503, "TEMPORARILY_UNAVAILABLE"))).toMatch(/^Chưa đọc được nhật ký kiểm toán\./);
    expect(auditErrorMessage(new ApiError(400, "INVALID_REQUEST"))).toBe("Bộ lọc trên địa chỉ trang không hợp lệ. Hãy bấm “Đặt lại”.");
    expect(auditErrorMessage(new ApiError(403, "FORBIDDEN"))).toBe("Bạn không có quyền thực hiện thao tác này.");
  });
});

describe("auditHistoryPath", () => {
  it("lọc đúng một đối tượng trong 365 ngày tính tới lúc dựng liên kết", () => {
    expect(auditHistoryPath("user", "aaf55c44-85fa-4e20-9ab0-69b04c48350a", Date.parse("2026-12-24T03:00:00Z")))
      .toBe("/audit?object_type=user&object_id=aaf55c44-85fa-4e20-9ab0-69b04c48350a&from=2025-12-24T03%3A00%3A00.000Z");
  });
});
