import { describe, expect, test } from "vitest";
import type { RuleContent } from "./contracts";
import { ruleFormSchema, ruleFormValues, serverFieldErrors, type RuleFormValues } from "./form";

// Biểu mẫu hợp lệ của một luật lọc mới; edit đổi phần mà từng ca cần.
const values = (edit: Partial<RuleFormValues> = {}): RuleFormValues => ({ ...ruleFormValues(), name: "Luật", query: "class_uid=1007", ...edit });

// Các ô bị báo lỗi, không trùng, theo thứ tự chữ cái.
function refused(edit: Partial<RuleFormValues>): string[] {
  const result = ruleFormSchema.safeParse(values(edit));
  return result.success ? [] : [...new Set(result.error.issues.map((issue) => String(issue.path[0])))].sort();
}

describe("ruleFormSchema", () => {
  test("luật mới mặc định chạy mỗi phút, gộp một ngày, cách nhau 5 phút", () => {
    expect(ruleFormSchema.parse(values())).toEqual({
      name: "Luật", description: "", query: "class_uid=1007", every_seconds: 60, window_seconds: 0, alert_per_event: false,
      entity_fields: [], group_seconds: 86_400, cooldown_seconds: 300, severity_id: 3, risk_score: 50, attack: [],
    });
  });

  test("mở một luật rồi lưu lại không đổi số nào", () => {
    const content: RuleContent = {
      name: "Luật cũ", description: "Xem dòng lệnh.", query: 'class_uid=1007 process.name="a.exe"', every_seconds: 1, window_seconds: 0,
      alert_per_event: false, entity_fields: ["edr.agent_id", "finding_info.types"], group_seconds: 3_601, cooldown_seconds: 0,
      severity_id: 0, risk_score: 0, attack: ["T1105", "T1059.001"],
    };
    expect(ruleFormSchema.parse(ruleFormValues(content))).toEqual(content);
  });

  test.each([
    ["cửa sổ gộp 1 giờ", { group: "1", group_unit: "h" }, []],
    ["cửa sổ gộp 59 phút", { group: "59", group_unit: "m" }, ["group"]],
    ["cửa sổ gộp 7 ngày", { group: "7", group_unit: "d" }, []],
    ["cửa sổ gộp 169 giờ", { group: "169", group_unit: "h" }, ["group"]],
    ["không chờ", { cooldown: "0" }, []],
    ["chờ 24 giờ", { cooldown: "24", cooldown_unit: "h" }, []],
    ["chờ 25 giờ", { cooldown: "25", cooldown_unit: "h" }, ["cooldown"]],
    ["chờ bỏ trống", { cooldown: "" }, ["cooldown"]],
    ["tức thời", { every: "1", every_unit: "s" }, []],
    ["chu kỳ 4 giây", { every: "4", every_unit: "s" }, ["every"]],
    ["chu kỳ không nguyên", { every: "1.5" }, ["every"]],
    ["chu kỳ không phải số", { every: "abc" }, ["every"]],
    ["đếm trong 25 giờ", { window: "25", window_unit: "h" }, ["window"]],
    ["điểm rủi ro 101", { risk_score: "101" }, ["risk_score"]],
    ["điểm rủi ro âm", { risk_score: "-1" }, ["risk_score"]],
    ["tên chỉ có dấu cách", { name: "   " }, ["name"]],
    ["tên 200 ký tự ngoài mặt phẳng cơ bản", { name: "🔒".repeat(200) }, []],
    ["tên 201 ký tự", { name: "a".repeat(201) }, ["name"]],
    ["mô tả 2001 ký tự", { description: "a".repeat(2001) }, ["description"]],
    ["câu trống", { query: "  " }, ["query"]],
    ["mã ATT&CK sai khuôn", { attack: "T11" }, ["attack"]],
    ["mã ATT&CK lặp", { attack: "T1105, T1105" }, ["attack"]],
    ["trường thực thể lặp", { entity_fields: "user.name, user.name" }, ["entity_fields"]],
  ] as const)("%s", (_name, edit, expected) => {
    expect(refused(edit)).toEqual(expected);
  });

  test("có cửa sổ đếm thì là luật đếm: không gửi trường gộp hay mỗi sự kiện một cảnh báo", () => {
    expect(ruleFormSchema.parse(values({ window: "10", window_unit: "m", entity_fields: "user.name", alert_per_event: true }))).toMatchObject({
      window_seconds: 600, entity_fields: [], alert_per_event: false,
    });
    expect(refused({ window: "10", window_unit: "m", every: "1", every_unit: "s", severity_id: "0" })).toEqual(["every", "severity_id"]);
  });

  test("mỗi sự kiện một cảnh báo thì không gửi trường gộp", () => {
    expect(ruleFormSchema.parse(values({ entity_fields: "user.name", alert_per_event: true }))).toMatchObject({
      entity_fields: [], alert_per_event: true,
    });
  });
});

test("lỗi của server về đúng ô, bằng tiếng Việt", () => {
  expect(serverFieldErrors({ window_seconds: "REQUIRED", entity_fields: "UNKNOWN_FIELD" })).toEqual([
    { field: "window", message: "Truy vấn có stats count by là luật đếm: nhập cửa sổ đếm." },
    { field: "entity_fields", message: "Có tên trường không dùng được trong truy vấn." },
  ]);
  // Lỗi mà trang chưa biết vẫn hiện được, kèm mã để tra.
  expect(serverFieldErrors({ risk_score: "LA_LAM" })).toEqual([{ field: "risk_score", message: "Giá trị không dùng được (LA_LAM)." }]);
});
