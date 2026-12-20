import { describe, expect, it } from "vitest";
import { machineHostname, receiveGapLabels } from "./contracts";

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
