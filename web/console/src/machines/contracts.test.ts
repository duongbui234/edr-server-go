import { describe, expect, it } from "vitest";
import { ApiError } from "../api";
import {
  awaitsPolicy, machineHostname, machineListSchema, policyFailureText, policySectionLabels, policySourceText, receiveGapLabels, scanSourceLabels,
  upgradeBlockedText, upgradeFailureText, upgradeRetryError, upgradeStateLabels,
} from "./contracts";

describe("nhãn chung của Máy", () => {
  // Spec câu chuyện 16 và 06.1 khối StatusV1: tên trống hoặc toàn khoảng trắng hiển thị "Chưa biết".
  it("hiện tên Máy trống hoặc toàn khoảng trắng là Chưa biết", () => {
    expect(machineHostname("")).toBe("Chưa biết");
    expect(machineHostname(" \t ")).toBe("Chưa biết");
    expect(machineHostname("PC-KETOAN-01")).toBe("PC-KETOAN-01");
  });

  // Spec câu chuyện 18: ba cụm từ phân biệt ba loại khoảng thiếu, dùng chung cho mọi trang.
  it("gọi ba loại khoảng thiếu đúng cụm từ của spec", () => {
    expect(receiveGapLabels).toEqual({
      1: "Dữ liệu đã bị bỏ",
      2: "Tạo lại hàng đợi, số mất chưa biết",
      3: "Cần đối soát vì dữ liệu có thể còn trong kho",
    });
  });
});

describe("policy của Máy", () => {
  const section = { section: "scan_schedule", state: "pending" as const, slow: false, failure: null, detail: null, reported_at: null };

  // Máy đang tắt không áp được gì, nên hỏi dày không giúp ích.
  it("chỉ hỏi dày khi Máy online còn mục đang chờ", () => {
    expect(awaitsPolicy({ connection: "online", policy: [section] })).toBe(true);
    expect(awaitsPolicy({ connection: "offline", policy: [section] })).toBe(false);
    expect(awaitsPolicy({ connection: "online", policy: [{ ...section, state: "failed" }] })).toBe(false);
    expect(awaitsPolicy({ connection: null, policy: [] })).toBe(false);
  });

  it("nói lịch lấy từ đâu mà không lộ nhóm ngoài phạm vi", () => {
    expect(policySourceText(null)).toBe("Chưa nhóm nào đặt");
    expect(policySourceText({ group_id: "g", name: "Kế toán", outside_scope: false })).toBe("Kế toán");
    expect(policySourceText({ group_id: null, name: null, outside_scope: true })).toBe("Một nhóm phía trên ngoài phạm vi của bạn");
  });

  it("có tên cho cả bốn mục policy của một Máy", () => {
    expect(["scan_schedule", "scan_exclusions", "app_blocks", "file_exceptions"].map((section) => policySectionLabels[section]))
      .toEqual(["Lịch quét", "Loại trừ quét", "Chặn ứng dụng", "Ngoại lệ tệp"]);
  });

  it("đổi mã lỗi áp policy thành câu, mã lạ thì hiện nguyên", () => {
    expect(["invalid_content", "storage", "engine", "other", "la"].map(policyFailureText)).toEqual([
      "Agent không hiểu nội dung policy", "Agent không ghi được policy xuống đĩa", "Bộ quét trên Máy từ chối policy",
      "Agent không nêu lý do rõ ràng", "la",
    ]);
  });

  it("lần quét gần nhất có nguồn theo lịch", () => {
    expect(scanSourceLabels.schedule).toBe("Theo lịch");
  });
});

// 06.21 mục 5.2, 15 và ca 34.
describe("nâng cấp Agent của Máy", () => {
  const machine = {
    machine_id: "a7fc72bc-b9eb-42f1-85f5-b8d532b2549a", identity_status: "verified", hostname: "KT-05", group_id: "e0b8d3dd-70af-43d1-a947-2e649ff431fa",
    agent_id: "7dcff4ce-88bf-463e-8482-e9bf56ed7af1", agent_version: "1.0.0", connection: "online", lifecycle: "active", last_seen_at: null,
    policy_state: "applied", policy_slow: false,
  };
  const upgrade = {
    state: "waiting", target: "1.1.0", reason: null, detail: null, blocked: null, changed_at: null, retryable: false, downgrade_confirmed_at: null,
  };
  const read = (extra: object) => machineListSchema.parse({ items: [{ ...machine, ...extra }], next_cursor: null }).items[0]!.upgrade;

  it("gọi đúng tên bảy trạng thái", () => {
    expect(upgradeStateLabels).toEqual({
      on_target: "Đã lên", waiting: "Đang chờ", downloading: "Đang tải", restarting: "Chờ khởi động lại", failed: "Lỗi", higher: "Cao hơn đích",
      unsupported: "Agent chưa hỗ trợ",
    });
    for (const state of Object.keys(upgradeStateLabels)) expect(read({ upgrade: { ...upgrade, state } })?.state).toBe(state);
  });

  it("đọc được Máy không có đích và phản hồi của API Gateway bản cũ", () => {
    expect(read({ upgrade: null })).toBeNull();
    expect(read({})).toBeNull();
  });

  it("đổi mã lý do thành câu, mã lạ thì hiện nguyên", () => {
    expect(["package_invalid", "storage", "install_failed", "start_failed", "silent", "other", "la"].map(upgradeFailureText)).toEqual([
      "Gói không qua được kiểm tra trên Máy", "Máy hết chỗ hoặc không ghi được đĩa", "Không cài được bản mới; bản cũ vẫn chạy",
      "Bản mới không chạy được, đã quay về bản cũ", "Quá 30 phút mà không nối lại sau khi khởi động lại",
      "Máy không giữ được bản vừa cài, hoặc Agent báo một lỗi mà server chưa biết", "la",
    ]);
  });

  it("nói vì sao server chưa cho cài", () => {
    expect(["halted", "package_missing", "restore_locked", "la"].map(upgradeBlockedText)).toEqual([
      "Phiên bản đang ngừng", "Gói không còn trong kho", "Đang khoá sau khi khôi phục database", "la",
    ]);
  });

  it("nói vì sao Thử lại không được, và khi nào bấm lại vẫn an toàn", () => {
    expect(upgradeRetryError(new ApiError(409, "UPGRADE_NOT_FAILED"))).toContain("Máy không còn lỗi ở phiên bản này");
    expect(upgradeRetryError(new ApiError(409, "AGENT_VERSION_UNAVAILABLE"))).toContain("không còn trong kho");
    expect(upgradeRetryError(new ApiError(404, "NOT_FOUND"))).toContain("Không tìm thấy bản cài này nữa");
    expect(upgradeRetryError(new ApiError(403, "FORBIDDEN"))).toBe("Bạn không có quyền thực hiện thao tác này.");
    for (const error of [new ApiError(503, "TEMPORARILY_UNAVAILABLE"), new TypeError("mất mạng")]) {
      expect(upgradeRetryError(error)).toBe("Chưa biết đã ghi lần thử lại hay chưa. Bấm lại vẫn an toàn.");
    }
  });
});
