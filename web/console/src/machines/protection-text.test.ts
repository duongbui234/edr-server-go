import { describe, expect, it } from "vitest";
import { machineDetailSchema, machineListSchema, shortMoment, type MachineProtection } from "./contracts";
import { protectionFilterLabels, protectionReasonText, protectionText } from "./protection-text";

// Bảng chữ ở LLD 9.4 mục 24, mỗi dòng một ca.
describe("chữ về lớp bảo vệ", () => {
  const now = new Date("2027-01-14T12:00:00+07:00");
  const at = (time: string) => `2027-01-14T${time}:00+07:00`;
  const moment = (time: string) => shortMoment(at(time), now);
  const report = (over: Partial<MachineProtection>): MachineProtection => ({
    state: "on", reason: null, detail: null, since: at("09:12"), reported_at: at("11:59"), last_state: "on", ...over,
  });
  const online = { connection: "online", lastSeen: at("11:59") };
  const offline = { connection: "offline", lastSeen: at("10:12") };

  it.each([
    ["đang bật", report({}), online, `Đang bật từ ${moment("09:12")}`],
    ["bị tắt", report({ state: "off", last_state: "off", reason: "turned_off", since: at("10:05") }), online,
      `Bị tắt từ ${moment("10:05")}: tắt trong phần cài đặt`],
    ["lỗi", report({ state: "error", last_state: "error", reason: "driver" }), online, `Lỗi từ ${moment("09:12")}: driver không nạp được`],
    ["thiếu bộ nhận diện", report({ state: "error", last_state: "error", reason: "no_content" }), online,
      `Lỗi từ ${moment("09:12")}: chưa có bộ nhận diện nào dùng được`],
    ["mất kết nối khi đang tắt", report({ state: "off", last_state: "off", reason: "turned_off" }), offline,
      `Trước khi mất kết nối lúc ${moment("10:12")}: bị tắt`],
    ["mất kết nối ngay sau khi tắt máy", report({ last_state: "off", reason: "service_stopped" }), offline,
      `Trước khi mất kết nối lúc ${moment("10:12")}: đang bật. Vài giây cuối Agent báo dịch vụ quét dừng, thường là do tắt máy`],
    ["mất kết nối khi đang bật", report({}), offline, `Trước khi mất kết nối lúc ${moment("10:12")}: đang bật`],
    ["đang nối mà ngừng báo", report({ state: "unknown", last_state: "off", reason: "turned_off", reported_at: at("10:12") }), online,
      `Chưa biết. Agent không báo từ ${moment("10:12")}. Lần cuối có báo: bị tắt`],
    ["vừa khởi động hoặc lùi về bản cũ", report({ state: "unknown", last_state: "off", reason: "turned_off" }), online,
      "Chưa biết. Lần cuối có báo: bị tắt"],
    ["chưa từng báo", report({ state: "unknown", last_state: null, since: null, reported_at: null }), online,
      "Chưa biết. Agent bản này không báo tình trạng lớp bảo vệ"],
  ])("%s", (_, protection, machine, want) => {
    expect(protectionText(protection, machine, now)).toBe(want);
  });

  it("server bản cũ không gửi phần này", () => {
    expect(protectionText(null, online, now)).toBe("Chưa biết. Server chưa báo tình trạng lớp bảo vệ");
  });

  it("lý do lạ hiện nguyên", () => {
    expect(protectionReasonText("moi")).toBe("moi");
    expect(protectionReasonText(null)).toBe("không rõ lý do");
  });

  it("ô lọc có đúng năm lựa chọn theo thứ tự", () => {
    expect(Object.entries(protectionFilterLabels)).toEqual([
      ["on", "Đang bật"], ["off", "Bị tắt"], ["error", "Lỗi"], ["not_on", "Tắt hoặc lỗi"], ["unknown", "Chưa biết"],
    ]);
  });

  // Server bản cũ và Máy đã kết thúc: trang vẫn đọc được danh sách.
  it("phản hồi thiếu protection đọc thành null", () => {
    const machine = {
      machine_id: "00000000-0000-4000-8000-000000000001", identity_status: "verified", hostname: "KT-11",
      group_id: "00000000-0000-4000-8000-000000000002", agent_id: null, agent_version: "1.0.0", connection: null,
      lifecycle: "uninstalled", last_seen_at: null, policy_state: null, policy_slow: false,
    };
    expect(machineListSchema.parse({ items: [machine], next_cursor: null }).items[0].protection).toBeNull();
    expect(machineDetailSchema.shape.protection).toBeDefined();
  });
});
