import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import { phase2EventClasses } from "./class-labels";

// Fixture tổng hợp TELEMETRY và ALERT của ticket 17, dùng chung với test tích
// hợp Go (test/integration/event_types_test.go). Mỗi phần tử có class_uid mà
// Event normalize phải sinh ra cho bản ghi đó.
const fixtures = JSON.parse(
  readFileSync(new URL("../../../../test/integration/testdata/event-types.json", import.meta.url), "utf8"),
) as { ocsf: { class_uid: number } }[];

// Năm class của luồng SCAN theo 06.4 mục 3: Scan Activity, File Remediation
// Activity, Detection Finding, bản kê cách ly (LLD 9.4 mục 8.2) và tin gỡ Agent
// (LLD 9.7 mục 8.5).
const scanClasses = [6007, 7002, 2004, 5001, 6002];

describe("phase2EventClasses", () => {
  // Bộ lọc và cột "Loại" của trang Sự kiện lấy tên từ danh sách này. Thiếu
  // một mã thì Console chỉ hiện "OCSF <mã>" và bộ lọc không có lựa chọn đó.
  it("có tên cho mọi class mà fixture TELEMETRY, ALERT và SCAN sinh ra", () => {
    const classes = new Set([...fixtures.map((fixture) => fixture.ocsf.class_uid), ...scanClasses]);
    for (const classUID of classes) {
      expect(phase2EventClasses[classUID]?.trim(), `class_uid ${classUID}`).toBeTruthy();
    }
  });

  it("gọi bản kê cách ly đúng tên trong GLOSSARY", () => {
    expect(phase2EventClasses[5001]).toBe("Bản kê cách ly");
  });

  it("gọi tin gỡ Agent là Vòng đời Agent", () => {
    expect(phase2EventClasses[6002]).toBe("Vòng đời Agent");
  });

  // Authentication (3002) đã có trong danh sách của trang Sự kiện (ticket 10);
  // danh sách này chỉ bổ sung loại mới để gộp vào đó mà không ghi đè tên cũ.
  it("không định nghĩa lại Authentication", () => {
    expect(phase2EventClasses).not.toHaveProperty("3002");
  });
});
