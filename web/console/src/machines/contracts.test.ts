import { describe, expect, it } from "vitest";
import { awaitsPolicy, machineHostname, policyFailureText, policySectionLabels, policySourceText, receiveGapLabels, scanSourceLabels } from "./contracts";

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
