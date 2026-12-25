import { describe, expect, it } from "vitest";
import { commandFilterForm, commandFilterParams, commandFilterSchema, commandFilterSummary, commandListPath } from "./filter-params";

const batch = "7f3a1c9e-6f0f-4b42-9f0e-2d1f3c5b7a90";
const group = "6f1d1c58-4b4e-4c7e-9a3e-5d1f0c2b7a11";

describe("bộ lọc của trang Lệnh", () => {
  it("đọc địa chỉ rồi ghi lại ra đúng địa chỉ đó", () => {
    const address = new URLSearchParams({
      machine_id: "5d2f8b34-7c1a-4e96-b0d3-6f4a9c8e2b17", group_id: group, states: "pending,unknown", created_by_name: "lan",
      created_from: "2026-12-24T01:00:00.000Z", created_to: "2026-12-25T01:00:00.000Z", batch_id: batch, alert_id: "ab".repeat(32),
    });
    expect(commandFilterParams(commandFilterForm(address)).toString()).toBe(address.toString());
    expect(commandFilterParams(commandFilterForm(new URLSearchParams())).size).toBe(0);
  });

  it("lọc theo đợt thì xin trọn 100 lệnh, ngoài ra để server chọn cỡ trang", () => {
    expect(commandListPath(new URLSearchParams())).toBe("/commands");
    expect(commandListPath(new URLSearchParams({ states: "sent", cursor: "abc" }))).toBe("/commands?states=sent&cursor=abc");
    expect(commandListPath(new URLSearchParams({ batch_id: batch }))).toBe(`/commands?batch_id=${batch}&limit=100`);
  });

  it("chặn ô sai trước khi gọi API", () => {
    const form = commandFilterForm(new URLSearchParams());
    const problems = (change: object) => commandFilterSchema.safeParse({ ...form, ...change }).error?.issues.map(({ path }) => path[0]);
    expect(problems({ author: "a".repeat(129) })).toEqual(["author"]);
    expect(problems({ from: "2026-12-25T08:00", to: "2026-12-25T08:00" })).toEqual(["to"]);
    expect(problems({ author: "  lan  " })).toBeUndefined();
  });

  it("nói đang lọc gì, kể cả giá trị lạ trên địa chỉ", () => {
    expect(commandFilterSummary(new URLSearchParams(), new Map(), "")).toEqual([]);
    const params = new URLSearchParams({ group_id: group, states: "failed,la", batch_id: batch });
    expect(commandFilterSummary(params, new Map([[group, "Kế toán"]]), "")).toEqual(["Nhóm Kế toán và nhóm con", "Lỗi, la", `Đợt ${batch}`]);
  });
});
