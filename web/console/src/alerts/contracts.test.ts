import { describe, expect, it } from "vitest";
import { ApiError } from "../api";
import { machineTime } from "../machines/contracts";
import {
  alertCount, alertEntity, alertErrorMessage, alertListPath, alertMachine, dispositionLabel, nextStatuses, pulseBuckets, sinceClosed,
  statusChangeSchema, type Alert,
} from "./contracts";

const agentID = "7dcff4ce-88bf-463e-8482-e9bf56ed7af1";
const groupID = "e0b8d3dd-70af-43d1-a947-2e649ff431fa";
const alert: Alert = {
  alert_id: "a".repeat(64), source: "rule", rule_id: "0190f3c2-7a11-7c55-9d0e-2b6f0c1d4e5f", rule_version: 1,
  title: "Đăng nhập sai nhiều lần", attack: ["T1110"], severity_id: 3, risk_score: 40,
  entity_fields: ["src_endpoint.ip"], entity_value: "198.51.100.7", event_count: 11, partial: false,
  first_seen_at: "2026-12-23T02:00:00.000Z", last_seen_at: "2026-12-23T02:05:00.000Z", last_received_at: "2026-12-23T02:05:01.000Z",
  status: "new", status_seq: 1, events_after_close: null, still_active: false, agent_count: 1, latest_hostname: "KT-05", account_name: "",
};

describe("số lần xuất hiện", () => {
  it("nói rõ khi con số chỉ là mức tối thiểu", () => {
    expect(alertCount(11, false)).toBe("11 lần");
    expect(alertCount(1000, true)).toBe("từ 1.000 lần trở lên");
  });
});

describe("thực thể", () => {
  const groups = new Map([[groupID, "Kế toán"]]);

  it("hiện giá trị kèm tên trường mà đội SOC đọc được", () => {
    expect(alertEntity(alert, groups)).toEqual({ label: "IP nguồn", value: "198.51.100.7" });
    expect(alertEntity({ ...alert, entity_fields: ["user.name", "src_endpoint.ip"], entity_value: "an, 198.51.100.7" }, groups))
      .toEqual({ label: "Tài khoản, IP nguồn", value: "an, 198.51.100.7" });
    expect(alertEntity({ ...alert, entity_fields: ["file.hash.sha256"], entity_value: "ab12" }, groups))
      .toEqual({ label: "file.hash.sha256", value: "ab12" });
  });

  it("hiện tên thay cho UUID của bản cài, Máy và nhóm, và giữ UUID khi chưa biết tên", () => {
    const installation = { ...alert, entity_fields: ["edr.agent_id"], entity_value: agentID };
    expect(alertEntity(installation, groups)).toEqual({ label: "Máy", value: "KT-05" });
    expect(alertEntity({ ...installation, entity_fields: ["edr.machine_id"] }, groups)).toEqual({ label: "Máy", value: "KT-05" });
    expect(alertEntity({ ...installation, latest_hostname: "" }, groups)).toEqual({ label: "Máy", value: agentID });
    const group = { ...alert, entity_fields: ["edr.group_id"], entity_value: groupID };
    expect(alertEntity(group, groups)).toEqual({ label: "Nhóm", value: "Kế toán" });
    expect(alertEntity(group, new Map())).toEqual({ label: "Nhóm", value: groupID });
  });

  it("hiện giờ thấy đầu tiên thay cho mã của đợt mất lớp bảo vệ", () => {
    const burst = { ...alert, entity_fields: ["edr.protection_burst"], entity_value: agentID };
    expect(alertEntity(burst, groups)).toEqual({ label: "Đợt mất bảo vệ", value: machineTime(alert.first_seen_at) });
  });
});

describe("phát hiện và can thiệp do Agent báo", () => {
  const forwarded = { ...alert, entity_fields: ["edr.agent_id", "finding_info.types"], entity_value: JSON.stringify([agentID, "trojan"]) };

  it("đọc thực thể nhiều trường thành tên Máy và loại, không hiện mảng JSON", () => {
    expect(alertEntity(forwarded, new Map())).toEqual({ label: "Máy, Loại phát hiện", value: "KT-05 · trojan" });
    expect(alertEntity({ ...forwarded, entity_fields: ["edr.agent_id", "edr.tamper_type"], entity_value: JSON.stringify([agentID, "service_stop"]) },
      new Map())).toEqual({ label: "Máy, Loại can thiệp", value: "KT-05 · service_stop" });
    // Chưa biết tên Máy thì giữ ID; phần không có giá trị thì nói là không có.
    expect(alertEntity({ ...forwarded, latest_hostname: "", entity_value: JSON.stringify([agentID, ""]) }, new Map()).value)
      .toBe(`${agentID} · Không có`);
  });

  it("giữ nguyên giá trị không phải mảng khớp số trường", () => {
    for (const entity_value of ["không phải JSON", `["chỉ một phần"]`, `[1,2]`, `{"a":1}`]) {
      expect(alertEntity({ ...forwarded, entity_value }, new Map()).value).toBe(entity_value);
    }
  });

  it("nói Agent đã làm gì, và nói chưa biết khi không có thông tin", () => {
    expect([2, 3, 5, 15, null].map(dispositionLabel)).toEqual(["Đã chặn", "Đã cách ly", "Đã xoá", "Chỉ ghi nhận", "Chưa biết"]);
    expect(dispositionLabel(99)).toBe("OCSF 99");
  });
});

describe("cảnh báo tình trạng phát hiện", () => {
  const health = { ...alert, source: "system" as const, agent_count: 0, latest_hostname: "" };

  it("gọi tên đối tượng gặp lỗi bằng lời đội SOC đọc được", () => {
    expect(alertEntity({ ...health, entity_fields: ["edr.rule_id"], entity_value: agentID }, new Map()))
      .toEqual({ label: "Luật", value: agentID });
    for (const [check, value] of [["horizon", "Nhịp quét"], ["clock", "Đồng hồ của kho sự kiện"], ["holds", "Phạm vi chặn"]]) {
      expect(alertEntity({ ...health, entity_fields: ["edr.check"], entity_value: check }, new Map()))
        .toEqual({ label: "Phần gặp sự cố", value });
    }
    // Bản server mới hơn có thể thêm một phép kiểm mà console chưa biết: hiện nguyên mã, không để trống.
    expect(alertEntity({ ...health, entity_fields: ["edr.check"], entity_value: "disk" }, new Map()))
      .toEqual({ label: "Phần gặp sự cố", value: "disk" });
  });
});

describe("cảnh báo về kết nối ra ngoài", () => {
  const integration = { ...alert, source: "system" as const, agent_count: 0, latest_hostname: "", entity_fields: ["edr.integration"] };

  it("gọi tên kết nối bằng lời, không để tên trường thô", () => {
    expect(alertEntity({ ...integration, entity_value: "siem" }, new Map())).toEqual({ label: "Kết nối", value: "SIEM" });
    // Kết nối của bản server mới hơn (SMTP, TIP) hiện nguyên mã, không để trống.
    expect(alertEntity({ ...integration, entity_value: "smtp" }, new Map())).toEqual({ label: "Kết nối", value: "smtp" });
  });
});

describe("thực thể là tài khoản", () => {
  const account = { ...alert, source: "system" as const, entity_fields: ["user.uid"], entity_value: agentID };

  it("hiện tên đăng nhập khi server có, và giữ ID khi chưa có", () => {
    expect(alertEntity({ ...account, account_name: "an.ke-toan" }, new Map())).toEqual({ label: "Tài khoản", value: "an.ke-toan" });
    expect(alertEntity(account, new Map())).toEqual({ label: "Tài khoản", value: agentID });
  });
});

describe("trạng thái chuyển tới được", () => {
  it("theo đúng bảng bước chuyển: không về Mới, Đã xử lý và Cảnh báo sai chỉ mở lại", () => {
    expect(nextStatuses("new")).toEqual(["in_progress", "resolved", "false_positive"]);
    expect(nextStatuses("in_progress")).toEqual(["resolved", "false_positive"]);
    expect(nextStatuses("resolved")).toEqual(["in_progress"]);
    expect(nextStatuses("false_positive")).toEqual(["in_progress"]);
  });
});

describe("sau khi đóng", () => {
  it("nói còn bao nhiêu lần, hoặc còn tiếp diễn khi số đã chạm trần, và không nói gì khi đang mở", () => {
    expect(sinceClosed(alert)).toBeNull();
    expect(sinceClosed({ ...alert, status: "resolved", events_after_close: 0 })).toBeNull();
    expect(sinceClosed({ ...alert, status: "resolved", events_after_close: 1200, still_active: true })).toBe("còn 1.200 lần sau khi đóng");
    // Cảnh báo đã chạm trần: bản tin vẫn tới mà số lần đứng yên, chỉ still_active nói ra, ở bất kỳ danh sách nào.
    expect(sinceClosed({ ...alert, status: "resolved", events_after_close: 0, still_active: true })).toBe("còn tiếp diễn sau khi đóng");
  });
});

describe("tên Máy của một dòng", () => {
  it("nói còn bao nhiêu Máy khác, và phân biệt không gắn Máy với chưa biết tên", () => {
    expect(alertMachine(alert)).toBe("KT-05");
    expect(alertMachine({ ...alert, agent_count: 1201 })).toBe("KT-05 và 1.200 Máy khác");
    expect(alertMachine({ ...alert, latest_hostname: "" })).toBe("Chưa biết");
    expect(alertMachine({ ...alert, latest_hostname: "", agent_count: 0 })).toBe("Không có");
  });
});

describe("địa chỉ đọc danh sách", () => {
  const path = (page: string) => alertListPath(new URLSearchParams(page));

  it("mở sẵn bộ lọc chưa đóng và chuyển nguyên mốc trang", () => {
    expect(path("")).toBe("/alerts?status=new%2Cin_progress");
    expect(path("cursor=a_-b%3D")).toBe("/alerts?cursor=a_-b%3D&status=new%2Cin_progress");
    expect(path("severity=4&q=KT")).toBe("/alerts?severity=4&q=KT&status=new%2Cin_progress");
  });

  it("không thêm trạng thái khi người dùng chọn mọi trạng thái, một trạng thái khác hay còn tiếp diễn", () => {
    expect(path("status=all&rule_id=x")).toBe("/alerts?rule_id=x");
    expect(path("status=resolved")).toBe("/alerts?status=resolved");
    expect(path("still_active=true")).toBe("/alerts?still_active=true");
  });

});

describe("nhịp xuất hiện", () => {
  const at = (time: string, event_count: number) => ({ received_at: `2026-12-23T${time}Z`, event_count });

  it("cộng các bản tin vào những khoảng bằng nhau, kể cả khoảng trống ở giữa", () => {
    const buckets = pulseBuckets([at("02:41:00.000", 6), at("02:12:59.999", 0), at("02:12:00.000", 2), at("02:07:00.000", 11)]);
    expect(buckets).toHaveLength(35);
    expect(buckets[0]).toEqual({ from: Date.parse("2026-12-23T02:07:00Z"), to: Date.parse("2026-12-23T02:08:00Z"), events: 11, messages: 1 });
    expect(buckets[5]).toMatchObject({ events: 2, messages: 2 });
    expect(buckets[6]).toMatchObject({ events: 0, messages: 0 });
    expect(buckets[34]).toMatchObject({ events: 6, messages: 1 });
  });

  it("chọn khoảng dài hơn khi cảnh báo kéo dài, và luôn vừa bề ngang", () => {
    const day = pulseBuckets([at("20:00:00.000", 5), at("03:00:00.000", 1)]);
    expect(day[0].to - day[0].from).toBe(30 * 60_000);
    expect(day).toHaveLength(35);
    const long = pulseBuckets([{ received_at: "2027-12-23T00:00:00Z", event_count: 1 }, at("00:00:00.000", 1)]);
    expect(long.length).toBeLessThanOrEqual(48);
    expect(long.reduce((sum, bucket) => sum + bucket.events, 0)).toBe(2);
  });

  it("một bản tin thì chỉ có một khoảng", () => {
    expect(pulseBuckets([at("02:07:00.000", 1)])).toHaveLength(1);
    expect(pulseBuckets([])).toEqual([]);
  });
});

describe("ô đổi trạng thái", () => {
  const reason = (status: string, text: string) => statusChangeSchema.safeParse({ status, reason: text });

  it("chỉ Cảnh báo sai bắt buộc ghi lý do, và khoảng trắng không phải lý do", () => {
    expect(reason("false_positive", " \t\u00a0 ").success).toBe(false);
    expect(reason("false_positive", " \tcông cụ quản trị\t ").data).toEqual({ status: "false_positive", reason: "công cụ quản trị" });
    expect(reason("resolved", "").success).toBe(true);
    expect(reason("new", "").success).toBe(false);
  });

  it("đổi ký tự điều khiển thành khoảng trắng và đếm trần theo điểm mã", () => {
    expect(reason("resolved", "bản\tdán\u2028hai dòng").data?.reason).toBe("bản dán hai dòng");
    expect(reason("resolved", "🙂".repeat(500)).success).toBe(true);
    expect(reason("resolved", "a".repeat(501)).success).toBe(false);
  });
});

describe("lời báo lỗi", () => {
  it("nói rõ khi không tìm thấy, và nói chưa đọc được khi máy chủ lỗi", () => {
    expect(alertErrorMessage(new ApiError(404, "ALERT_NOT_FOUND"))).toContain("Không tìm thấy cảnh báo");
    expect(alertErrorMessage(new ApiError(503, "TEMPORARILY_UNAVAILABLE"))).toMatch(/^Chưa đọc được cảnh báo\./);
    expect(alertErrorMessage(new ApiError(503, "ALERT_QUERY_TIMEOUT"))).toContain("5 giây");
    expect(alertErrorMessage(new Error("sai khuôn"))).toMatch(/^Chưa đọc được cảnh báo\./);
    expect(alertErrorMessage(new ApiError(403, "FORBIDDEN"))).toBe("Bạn không có quyền thực hiện thao tác này.");
  });
});
