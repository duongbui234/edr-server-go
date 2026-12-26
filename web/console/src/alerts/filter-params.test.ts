import { describe, expect, it } from "vitest";
import { alertFilterForm, alertFilterParams, alertFilterSchema, alertFilterSummary } from "./filter-params";

const groupID = "e0b8d3dd-70af-43d1-a947-2e649ff431fa";
const ruleID = "0190f3c2-7a11-7c55-9d0e-2b6f0c1d4e5f";
const groups = new Map([[groupID, "Kế toán"]]);

// Áp dụng form đọc từ địa chỉ rồi sửa, như khi người dùng bấm "Áp dụng". Trả địa chỉ mới.
function apply(page: string, edit: Record<string, unknown> = {}) {
  return alertFilterParams(alertFilterSchema.parse({ ...alertFilterForm(new URLSearchParams(page)), ...edit })).toString();
}

// Lời nhắn lỗi của từng ô sai, theo tên ô.
function problems(edit: Record<string, unknown>) {
  const result = alertFilterSchema.safeParse({ ...alertFilterForm(new URLSearchParams()), ...edit });
  return Object.fromEntries(result.error?.issues.map((issue) => [issue.path.join("."), issue.message]) ?? []);
}

describe("form lọc và địa chỉ trang", () => {
  it("không đụng gì thì địa chỉ giữ nguyên bộ lọc mở sẵn", () => {
    expect(alertFilterForm(new URLSearchParams()).statuses).toEqual(["new", "in_progress"]);
    expect(apply("")).toBe("");
    expect(apply("", { statuses: ["in_progress", "new"] })).toBe("");
  });

  it("đọc lại đúng những gì đã ghi lên địa chỉ", () => {
    const page = `status=resolved%2Cfalse_positive&severity=4%2C5&source=ioc&q=KT-0&machine_id=m&group_id=${groupID}&rule_id=${ruleID}`;
    expect(apply(page)).toBe(page);
    expect(apply("status=all")).toBe("status=all");
    expect(apply("still_active=true")).toBe("still_active=true");
  });

  it("bỏ hết đánh dấu trạng thái là mọi trạng thái; còn tiếp diễn thì không gửi trạng thái", () => {
    expect(apply("", { statuses: [] })).toBe("status=all");
    expect(apply("", { stillActive: true })).toBe("still_active=true");
    // Bỏ đánh dấu "còn tiếp diễn" là về đúng bộ lọc mở sẵn.
    expect(apply("still_active=true", { stillActive: false })).toBe("");
  });

  it("đổi giờ của trình duyệt sang UTC, chỉ ghi mốc thời gian khi có cận", () => {
    const from = "2026-12-21T09:00", to = "2026-12-22T09:00";
    const params = new URLSearchParams(apply("", { basis: "event", from, to }));
    expect(params.get("from")).toBe(new Date(from).toISOString());
    expect(params.get("to")).toBe(new Date(to).toISOString());
    expect(params.get("time_basis")).toBe("event");
    expect(apply("", { basis: "event" })).toBe("");
    expect(apply("", { basis: "received", from })).not.toContain("time_basis");
    expect(alertFilterForm(params)).toMatchObject({ basis: "event", from: `${from}:00.000`, to: `${to}:00.000` });
  });

  it("cắt khoảng trắng thừa và xếp mức độ theo thứ tự", () => {
    expect(apply("", { q: "  KT-05 ", severities: ["5", "3"] })).toBe("severity=3%2C5&q=KT-05");
    expect(apply("", { q: "   " })).toBe("");
  });

  it("nói ô nào sai thay vì gửi đi", () => {
    expect(problems({ q: "đ" })).toEqual({ q: "Chuỗi tìm cần từ 2 tới 200 ký tự." });
    expect(problems({ q: "ệ".repeat(200) })).toEqual({});
    expect(problems({ q: "a".repeat(201) })).toHaveProperty("q");
    expect(problems({ ruleID: "T1110" })).toHaveProperty("ruleID");
    expect(problems({ from: "2026-12-22T09:00", to: "2026-12-22T09:00" })).toEqual({ to: "Giờ kết thúc phải sau giờ bắt đầu." });
  });
});

describe("dòng Đang lọc", () => {
  const summary = (page: string, machine = "") => alertFilterSummary(new URLSearchParams(page), groups, machine);

  it("nói bộ lọc mở sẵn", () => {
    expect(summary("")).toEqual(["Chưa đóng (Mới và Đang xử lý)"]);
    expect(summary("severity=4")).toEqual(["Chưa đóng (Mới và Đang xử lý)", "Mức Cao"]);
  });

  it("gọi tên trạng thái, mức độ, nguồn, Máy, nhóm và chuỗi tìm", () => {
    expect(summary(`status=all&severity=4%2C5&source=rule&q=certutil&machine_id=m&group_id=${groupID}`, "KT-05")).toEqual([
      "Mọi trạng thái", "Mức Cao, Nghiêm trọng", "Nơi phát hiện: Luật phát hiện", "Tìm “certutil”", "Máy KT-05", "Nhóm Kế toán và nhóm con",
    ]);
    expect(summary("status=resolved&rule_id=r&machine_id=m")).toEqual(["Đã xử lý", "Máy m", "Luật r"]);
    expect(summary("still_active=true")).toEqual(["Đã xử lý còn tiếp diễn"]);
  });

  it("nói khoảng giờ theo mốc đang chọn", () => {
    expect(summary("from=2026-12-21T02%3A00%3A00.000Z")[1]).toMatch(/^Nhận từ /);
    expect(summary("time_basis=event&to=2026-12-21T02%3A00%3A00.000Z")[1]).toMatch(/^Có sự kiện đến trước /);
  });
});
