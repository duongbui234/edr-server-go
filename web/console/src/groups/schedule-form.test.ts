import { describe, expect, it } from "vitest";
import type { GroupPolicy, Setting } from "./contracts";
import { formSetting, sameSetting, scheduleFormSchema, scheduleFormValues } from "./schedule-form";

const lunch = { mode: "quick" as const, days: [1, 2, 3, 4, 5], time: "12:30" };
const sunday = { mode: "full" as const, days: [7], time: "02:00" };
const policy = (own: Setting, effective: GroupPolicy["effective"]["value"]): GroupPolicy => ({
  version: 1, scan_schedule: own, effective: { value: effective, source: null, locked_by: null },
  scan_exclusions: { entries: [], locked: false }, app_blocks: { entries: [], locked: false },
  effective_exclusions: { entries: [], locked_by: null }, effective_blocks: { entries: [], locked_by: null }, lists_over_limit: false,
  saved_at: null, saved_by_name: null, agent_version: null, effective_agent_version: null,
});

describe("giá trị của biểu mẫu lịch", () => {
  it.each<[string, GroupPolicy, object]>([
    ["lịch riêng", policy({ value: sunday, locked: true }, sunday), { choice: "own", mode: "full", days: ["7"], time: "02:00", locked: true }],
    ["kế thừa: điền sẵn lịch đang có hiệu lực", policy({ value: null, locked: false }, lunch), { choice: "inherit", mode: "quick", days: ["1", "2", "3", "4", "5"], time: "12:30", locked: false }],
    ["không quét", policy({ value: { mode: "off" }, locked: false }, { mode: "off" }), { choice: "off", mode: "quick", days: ["1", "2", "3", "4", "5"], time: "12:00", locked: false }],
    ["chưa đặt gì", policy({ value: null, locked: false }, null), { choice: "inherit", mode: "quick", days: ["1", "2", "3", "4", "5"], time: "12:00", locked: false }],
  ])("%s", (_, given, values) => expect(scheduleFormValues(given)).toEqual(values));

  it("đọc rồi gửi lại ra đúng nội dung cũ", () => {
    for (const own of [{ value: sunday, locked: true }, { value: null, locked: true }, { value: { mode: "off" as const }, locked: false }]) {
      expect(scheduleFormSchema.parse(scheduleFormValues(policy(own, lunch)))).toEqual(own);
    }
  });

  it("ngày gửi đi tăng dần, dù ô được đánh dấu theo thứ tự nào", () => {
    expect(formSetting({ choice: "own", mode: "full", days: ["7", "2", "1"], time: "02:00", locked: false }))
      .toEqual({ value: { mode: "full", days: [1, 2, 7], time: "02:00" }, locked: false });
  });
});

describe("kiểm biểu mẫu lịch", () => {
  const own = { choice: "own", mode: "quick", days: ["1"], time: "12:30", locked: false };
  const problems = (values: object) => scheduleFormSchema.safeParse(values).error?.issues.map(({ path, message }) => [path[0], message]);
  it("lịch riêng cần ngày và giờ", () => {
    expect(problems({ ...own, days: [], time: "" })).toEqual([["days", "Chọn ít nhất một ngày."], ["time", "Nhập giờ quét."]]);
    expect(problems(own)).toBeUndefined();
  });
  it("kế thừa và không quét thì không cần", () => {
    expect(problems({ ...own, choice: "inherit", days: [], time: "" })).toBeUndefined();
    expect(problems({ ...own, choice: "off", days: [], time: "" })).toBeUndefined();
  });
});

describe("so hai phần cài đặt", () => {
  it.each<[Setting, Setting, boolean]>([
    [{ value: lunch, locked: false }, { value: { ...lunch, days: [5, 4, 3, 2, 1] }, locked: false }, true],
    [{ value: lunch, locked: false }, { value: lunch, locked: true }, false],
    [{ value: lunch, locked: false }, { value: { ...lunch, time: "12:31" }, locked: false }, false],
    [{ value: { mode: "off" }, locked: false }, { value: null, locked: false }, false],
    [{ value: null, locked: false }, { value: null, locked: false }, true],
  ])("%#", (a, b, same) => expect(sameSetting(a, b)).toBe(same));
});
