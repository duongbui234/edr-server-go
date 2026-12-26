import { describe, expect, it } from "vitest";
import { phase2EventClasses } from "./class-labels";
import {
  appBlock, countsCSV, eventClasses, eventFilterParams, eventHostname, eventsAround, eventStatusText, ruleQueryFromSearch, searchBody, slowIngest,
} from "./contracts";

const defaults = { query: "", agentID: "", groupID: "", classUID: "", basis: "event", from: "", to: "" };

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

  it("nhóm nằm trên địa chỉ và ở thân yêu cầu, cả khi đếm, mở nhóm của bảng đếm và tải thêm", () => {
    const groupID = "6f1d1c58-4b4e-4c7e-9a3e-5d1f0c2b7a11";
    const params = eventFilterParams({ ...defaults, query: "a=1 | stats count by user.name", groupID });
    expect(params.get("group_id")).toBe(groupID);
    expect(searchBody(params, null)).toEqual({ query: "a=1 | stats count by user.name", group_id: groupID });
    params.set("group_field", "user.name");
    params.set("group_value", "lan");
    expect(searchBody(params, "trang-2")).toEqual({
      query: "a=1 | stats count by user.name", group: { field: "user.name", value: "lan" }, group_id: groupID, cursor: "trang-2",
    });
  });

  it("báo lỗi khi đảo cận hoặc vượt 30 ngày", () => {
    expect(() => eventFilterParams({ ...defaults, from: "2026-12-20T12:00", to: "2026-12-19T12:00" }))
      .toThrow("Giờ kết thúc phải sau giờ bắt đầu.");
    expect(() => eventFilterParams({ ...defaults, from: "2026-10-19T12:00", to: "2026-12-19T12:00" }))
      .toThrow("Khoảng tra cứu tối đa 30 ngày.");
  });
});

describe("tìm bằng câu truy vấn", () => {
  const agent = "7dcff4ce-88bf-463e-8482-e9bf56ed7af1";

  it("giữ câu người dùng gõ trên URL, câu toàn khoảng trắng thì bỏ", () => {
    expect(eventFilterParams({ ...defaults, query: 'user.name="đỗ"' }).get("q")).toBe('user.name="đỗ"');
    expect(eventFilterParams({ ...defaults, query: " \n " }).has("q")).toBe(false);
  });

  it("dựng thân yêu cầu từ URL, class_uid là số và cursor chỉ có ở trang sau", () => {
    const params = new URLSearchParams({ q: "process.name=a", agent_id: agent, class_uid: "1007", time_basis: "received", from: "2026-12-19T01:00:00.000Z", machine_id: "bỏ qua" });
    expect(searchBody(params, null)).toEqual({ query: "process.name=a", agent_id: agent, class_uid: 1007, time_basis: "received", from: "2026-12-19T01:00:00.000Z" });
    expect(searchBody(new URLSearchParams(), "c2")).toEqual({ query: "", cursor: "c2" });
  });

  it("gửi class_uid sai khuôn nguyên chữ, để server từ chối thay vì lặng lẽ tìm mọi loại", () => {
    expect(searchBody(new URLSearchParams({ class_uid: "abc" }), null).class_uid).toBe("abc");
  });

  it("Tạo luật giữ điều kiện người dùng trong ngoặc trước khi AND với bộ lọc", () => {
    const filtered = new URLSearchParams({ q: "process.name=a OR process.name=b", agent_id: agent, class_uid: "1007" });
    expect(ruleQueryFromSearch(filtered)).toBe(`(process.name=a OR process.name=b) edr.agent_id=${agent} class_uid=1007`);
    expect(ruleQueryFromSearch(new URLSearchParams({ q: "process.name=a OR process.name=b" }))).toBe("process.name=a OR process.name=b");
  });

  it("Tạo luật đặt bộ lọc trước phần stats, không cắt ở dấu | nằm trong nháy", () => {
    const params = new URLSearchParams({ q: 'process.cmd_line="*a|""b*" | stats count by user.name | where count > 3', class_uid: "1007" });
    expect(ruleQueryFromSearch(params)).toBe('(process.cmd_line="*a|""b*") class_uid=1007 | stats count by user.name | where count > 3');
  });

  it("Tạo luật từ câu trống lấy riêng bộ lọc; không có gì thì không có câu", () => {
    expect(ruleQueryFromSearch(new URLSearchParams({ class_uid: "3002" }))).toBe("class_uid=3002");
    expect(ruleQueryFromSearch(new URLSearchParams({ agent_id: "không phải UUID", time_basis: "received" }))).toBe("");
  });
});

describe("đếm bằng stats", () => {
  it("mở một nhóm thì trường và giá trị đi riêng; không có giá trị là nhóm thiếu trường", () => {
    expect(searchBody(new URLSearchParams({ q: "a=1 | stats count by user.name", group_field: "user.name", group_value: "" }), null))
      .toEqual({ query: "a=1 | stats count by user.name", group: { field: "user.name", value: "" } });
    expect(searchBody(new URLSearchParams({ group_field: "user.name" }), null)).toEqual({ query: "", group: { field: "user.name" } });
  });

  it("chép bảng đếm thành CSV, chặn ô bắt đầu bằng ký tự công thức kể cả sau dấu chấm phẩy", () => {
    expect(countsCSV({ field: "process.cmd_line", items: [
      { value: "=cmd|' /c calc'!a1", count: 3 }, { value: 'a "b", c', count: 2 }, { value: "x;@y", count: 1 }, { value: "\tz", count: 1 },
    ] })).toBe([
      "process.cmd_line,Số sự kiện",
      "'=cmd|' /c calc'!a1,3",
      '"a ""b"", c",2',
      "\"x;'@y\",1",
      "\"'\tz\",1",
    ].join("\r\n") + "\r\n");
  });
});

describe("Mở trong Sự kiện từ một cảnh báo", () => {
  const agent = "7dcff4ce-88bf-463e-8482-e9bf56ed7af1";

  it("điền bản cài và khoảng từ 15 phút trước lần đầu tới 15 phút sau lần cuối", () => {
    expect(Object.fromEntries(eventsAround(agent, "2026-12-23T02:00:00.000Z", "2026-12-23T02:41:00.000Z")))
      .toEqual({ agent_id: agent, from: "2026-12-23T01:45:00.000Z", to: "2026-12-23T02:56:00.000Z" });
  });

  it("cảnh báo kéo dài hơn giới hạn tra cứu thì giữ 30 ngày gần lần cuối nhất", () => {
    const params = eventsAround(agent, "2026-09-01T00:00:00.000Z", "2026-12-23T00:00:00.000Z");
    expect(params.get("to")).toBe("2026-12-23T00:15:00.000Z");
    expect(params.get("from")).toBe("2026-11-23T00:15:00.000Z");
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

// LLD 9.4 mục 8.2: lần chạy bị chặn là sự kiện tiến trình thất bại, kèm mục policy đã chặn.
describe("lần chạy bị chặn", () => {
  it("nói bị chặn ở cột Kết quả, chỉ với sự kiện tiến trình", () => {
    expect(eventStatusText({ class_uid: 1007, status_id: 2 })).toBe("Đã bị chặn, không chạy");
    expect(eventStatusText({ class_uid: 1007, status_id: 0 })).toBe("Chưa biết");
    expect(eventStatusText({ class_uid: 3002, status_id: 2 })).toBe("Thất bại");
    expect(eventStatusText({ class_uid: 3002, status_id: 7 })).toBe("7");
  });

  it("đọc mục đã chặn, bỏ qua JSON của sự kiện khác hoặc sai khuôn", () => {
    const block = { kind: "file", value: "C:\\CongCu\\psexec.exe", attempts: 4 };
    expect(appBlock({ class_uid: 1007, edr: { agent_id: "x", app_block: block } })).toEqual(block);
    expect(appBlock({ class_uid: 1007, edr: { agent_id: "x" } })).toBeNull();
    expect(appBlock({ edr: { app_block: { ...block, kind: "la" } } })).toBeNull();
  });
});
