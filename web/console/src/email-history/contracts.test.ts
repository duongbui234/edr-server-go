import { describe, expect, test } from "vitest";
import { historyFilterSchema, historyReason, noFilter, ruleOptions } from "./contracts";

describe("ô người nhận", () => {
  test("bỏ trống được, và bỏ khoảng trắng hai đầu của địa chỉ", () => {
    expect(historyFilterSchema.parse(noFilter).recipient).toBe("");
    expect(historyFilterSchema.parse({ ...noFilter, recipient: "  Truc@Example.test " }).recipient).toBe("Truc@Example.test");
  });
  test.each(["truc", "example.test", "a@example.test, b@example.test"])("không nhận %s vì server chỉ tìm cả địa chỉ", (value) => {
    const result = historyFilterSchema.safeParse({ ...noFilter, recipient: value });
    expect(result.error?.issues[0].message).toBe("Nhập đầy đủ một địa chỉ email.");
  });
});

test("lý do của EDR Server và lý do gửi thư đều thành câu", () => {
  expect(historyReason("EXPIRED")).toBe("Chờ quá 24 giờ mà chưa gửi được");
  expect(historyReason("RECIPIENT_REJECTED")).toBe("Máy chủ từ chối người nhận");
  expect(historyReason("MA_MOI")).toBe("Lỗi gửi (mã MA_MOI)");
});

test("ô Quy tắc dùng tên hiện tại và chỉ gọi là đã xoá khi biết danh sách hiện tại", () => {
  const entries = [{ rule_id: "a", rule_name: "Tên cũ" }, { rule_id: "b", rule_name: "Kho" }, { rule_id: "b", rule_name: "Kho" }];
  expect(ruleOptions([{ id: "a", name: "Tên mới" }], entries))
    .toEqual([{ id: "a", name: "Tên mới" }, { id: "b", name: "Kho (đã xoá)" }]);
  expect(ruleOptions(undefined, entries)).toEqual([{ id: "a", name: "Tên cũ" }, { id: "b", name: "Kho" }]);
});
