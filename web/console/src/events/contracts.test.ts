import { describe, expect, it } from "vitest";
import { phase2EventClasses } from "./class-labels";
import { eventClasses, eventFilterParams, eventHostname, slowIngest } from "./contracts";

const defaults = { agentID: "", classUID: "", basis: "event", from: "", to: "" };

describe("bộ lọc tra cứu sự kiện", () => {
  it("để API đặt cửa sổ UTC mặc định, kể cả khi chọn giờ nhận và một bản cài", () => {
    expect(eventFilterParams({ ...defaults, basis: "received", agentID: "7dcff4ce-88bf-463e-8482-e9bf56ed7af1", classUID: "3002" }).toString())
      .toBe("agent_id=7dcff4ce-88bf-463e-8482-e9bf56ed7af1&class_uid=3002&time_basis=received");
  });

  it("đổi giờ địa phương sang UTC và giữ nguyên thời điểm khi mở lại bộ lọc", () => {
    const params = eventFilterParams({ ...defaults, from: "2026-12-19T17:30", to: "2026-12-19T18:30" });
    expect(params.get("from")).toMatch(/T[0-9:]+\.000Z$/);
    expect(new Date(params.get("from")!).getHours()).toBe(17);
    expect(new Date(params.get("to")!).getHours()).toBe(18);
  });

  it("báo lỗi khi đảo cận hoặc vượt 30 ngày", () => {
    expect(() => eventFilterParams({ ...defaults, from: "2026-12-20T12:00", to: "2026-12-19T12:00" }))
      .toThrow("Giờ kết thúc phải sau giờ bắt đầu.");
    expect(() => eventFilterParams({ ...defaults, from: "2026-10-19T12:00", to: "2026-12-19T12:00" }))
      .toThrow("Khoảng tra cứu tối đa 30 ngày.");
  });
});

describe("hiển thị sự kiện", () => {
  // Cột Loại và bộ lọc dùng cùng bảng này; thiếu mã thì chỉ hiện "OCSF <mã>".
  it("có tên cho Xác thực và mọi loại TELEMETRY, ALERT, SCAN của Phase 2", () => {
    expect(eventClasses[3002]).toBe("Xác thực");
    for (const [classUID, label] of Object.entries(phase2EventClasses)) {
      expect(eventClasses[Number(classUID)], `class_uid ${classUID}`).toBe(label);
    }
  });

  it("giữ tên lúc nhận và hiện tên thiếu là Chưa biết", () => {
    expect(eventHostname("KT-05")).toBe("KT-05");
    expect(eventHostname("  ")).toBe("Chưa biết");
  });

  it("chỉ báo chậm ghi khi chênh lệch đủ lớn sau khi trừ dung sai đồng hồ", () => {
    const received = "2026-12-19T10:00:00Z";
    expect(slowIngest(received, "2026-12-19T09:59:58Z")).toBe(false);
    expect(slowIngest(received, "2026-12-19T10:01:04.999Z")).toBe(false);
    expect(slowIngest(received, "2026-12-19T10:01:05Z")).toBe(true);
  });
});
