import { describe, expect, it } from "vitest";
import { ApiError } from "../api";
import {
  commandErrorMessage, commandNotes, commandOutcome, commandReason, commandSchema, commandTitle, existingNotice, pollInterval, scanBlock, scanErrorMessage,
  scanOutcome, scanRequestBody, selectionProblem, stateLabels, targetRefusal, type Command, type CommandTarget,
} from "./contracts";

// Lệnh mẫu của LLD 9.3 mục 6.5, chép nguyên.
const sample = {
  command_id: "c1a7e0d2-3b54-4f1e-9c86-5a2b7d9e4f10",
  batch_id: "7f3a1c9e-6f0f-4b42-9f0e-2d1f3c5b7a90",
  kind: "scan", scan_mode: "quick", state: "succeeded",
  agent_id: "0b9e6c1e-52a0-4c58-8a53-0d3a8f6b1c05",
  machine_id: "5d2f8b34-7c1a-4e96-b0d3-6f4a9c8e2b17",
  hostname: "KT-05", group_id: "6f1d1c58-4b4e-4c7e-9a3e-5d1f0c2b7a11",
  created_by_name: "lan",
  created_at: "2026-12-25T07:35:10Z", expires_at: "2026-12-26T07:35:10Z",
  sent_at: "2026-12-25T07:35:10Z", received_at: "2026-12-25T07:35:10Z",
  started_at: "2026-12-25T07:35:10Z", finished_at: "2026-12-25T07:41:52Z",
  ended_at: "2026-12-25T07:41:52Z", last_activity_at: "2026-12-25T07:41:52Z",
  scan_id: "S-20261225-0001", num_files: 48213, num_detections: 1,
  reason: null, detail: null, cancel_reason: null, cancelled_by_name: null,
  alert_id: "9d1c4e0b7a52f36c8e4410d9b7c25a6f03e18b94d7c6a5120f3e9b8d7c6a5e41", restore: null,
};
const command = (change: Partial<Command>): Command => ({ ...commandSchema.parse(sample), ...change });
// Lệnh khôi phục theo khuôn LLD 9.4 mục 8.4.
const restore = (change: Partial<Command>): Command => command({
  kind: "restore", scan_mode: null, num_files: null, num_detections: null,
  restore: { item_id: "8f14e45f-ceea-467f-a0f4-5c3b7e1d2a90", file_name: "hoadon.dll", path: "C:\\KeToan\\bin\\hoadon.dll", sha256: "5e88".repeat(16) }, ...change,
});

const target = (change: Partial<CommandTarget>): CommandTarget => ({
  agent_id: sample.agent_id, hostname: "KT-05", result: "created", command_id: sample.command_id, machine_id: sample.machine_id,
  ended_reason: null, ...change,
});

describe("hợp đồng của lệnh", () => {
  it("đọc được lệnh mẫu của LLD", () => {
    expect(commandSchema.parse(sample).num_files).toBe(48213);
  });

  // Số tệp do Agent tự khai. Một Agent gửi số khổng lồ không được làm hỏng trang lệnh.
  it("nhận số tệp lớn hơn mức JavaScript biểu diễn chính xác", () => {
    expect(commandSchema.safeParse({ ...sample, num_files: 2 ** 62 }).success).toBe(true);
  });

  it("có đủ mười nhãn trạng thái của LLD 9.3 mục 9", () => {
    expect(stateLabels).toEqual({
      pending: "Chờ gửi", sent: "Đã gửi", received: "Đã nhận", running: "Đang chạy", succeeded: "Xong", failed: "Lỗi",
      interrupted: "Bị gián đoạn", expired: "Hết hạn", cancelled: "Đã huỷ", unknown: "Không rõ kết quả",
    });
  });
});

describe("nhịp tự làm mới", () => {
  it("3 giây trong 2 phút đầu, sau đó 30 giây", () => {
    expect(pollInterval(1_000, 1_000)).toBe(3_000);
    expect(pollInterval(1_000, 120_999)).toBe(3_000);
    expect(pollInterval(1_000, 121_000)).toBe(30_000);
  });
});

describe("lời của trang chi tiết lệnh", () => {
  it("nói vì sao lệnh không rõ kết quả", () => {
    expect(commandNotes(command({ state: "unknown", reason: null }))).toEqual(["Kết quả tới sau vẫn được ghi vào lệnh này."]);
    expect(commandNotes(command({ state: "unknown", reason: "certificate_revoked" })))
      .toEqual(["Agent đã bị thu hồi, không báo kết quả được nữa."]);
    expect(commandNotes(command({ state: "unknown", reason: "agent_replaced" })))
      .toEqual(["Agent đã bị thay, không báo kết quả được nữa."]);
    // LLD 9.7 mục 10: hai lý do này cũng không hứa kết quả tới sau.
    expect(commandNotes(command({ state: "unknown", reason: "agent_unenrolled" })))
      .toEqual(["Agent đã bị huỷ đăng ký, không báo kết quả được nữa."]);
    expect(commandNotes(command({ state: "unknown", reason: "agent_uninstalled" })))
      .toEqual(["Agent đã được gỡ, không báo kết quả được nữa."]);
    expect(commandNotes(command({ state: "unknown", reason: "database_restored" })))
      .toEqual(["Lệnh bị đóng khi khôi phục database.", "Kết quả tới sau vẫn được ghi vào lệnh này."]);
  });

  it("nói rõ khi lệnh đã huỷ mà Agent vẫn báo kết quả", () => {
    expect(commandNotes(command({ state: "succeeded", cancel_reason: "user" }))).toEqual(["Đã huỷ, nhưng sau đó Agent báo kết quả."]);
    expect(commandNotes(command({ state: "succeeded" }))).toEqual([]);
  });

  it("nói vì sao lệnh bị huỷ", () => {
    expect(commandNotes(command({ state: "cancelled", cancel_reason: "user", cancelled_by_name: "minh" }))).toEqual(["minh đã huỷ lệnh này."]);
    expect(commandNotes(command({ state: "cancelled", cancel_reason: "agent_replaced" }))).toEqual(["Lệnh tự huỷ vì Agent đã bị thay."]);
    expect(commandNotes(command({ state: "cancelled", cancel_reason: "certificate_revoked" }))).toEqual(["Lệnh tự huỷ vì Agent đã bị thu hồi."]);
    expect(commandNotes(command({ state: "cancelled", cancel_reason: "database_restored" }))).toEqual(["Lệnh bị đóng khi khôi phục database."]);
    expect(commandNotes(command({ state: "cancelled", cancel_reason: "agent_unenrolled" }))).toEqual(["Lệnh tự huỷ vì Agent đã bị huỷ đăng ký."]);
    expect(commandNotes(command({ state: "cancelled", cancel_reason: "agent_uninstalled" }))).toEqual(["Lệnh tự huỷ vì Agent đã được gỡ."]);
  });

  it("đổi mã lý do của lệnh Lỗi và Bị gián đoạn thành câu, mã lạ thì hiện nguyên", () => {
    expect(commandReason(command({ state: "interrupted", reason: "expired_before_start" }))).toBe("Quá hạn trước khi chạy");
    expect(commandReason(command({ state: "failed", reason: "scan_engine" }))).toBe("Bộ quét gặp lỗi");
    expect(commandReason(command({ state: "failed", reason: "disk_gone" }))).toBe("disk_gone");
    expect(commandReason(command({ state: "succeeded" }))).toBeNull();
    // Lý do của Không rõ kết quả đã có câu riêng ở commandNotes.
    expect(commandReason(command({ state: "unknown", reason: "agent_replaced" }))).toBeNull();
  });

  // LLD 9.3 mục 23.1: lý do này chỉ có nghĩa khi lệnh còn ở Đã nhận.
  it("lệnh Đã nhận nói đang chờ lần quét theo lịch, ở cả danh sách lẫn chi tiết", () => {
    const waiting = command({ state: "received", reason: "waiting_scan", ended_at: null });
    expect(commandNotes(waiting)).toEqual(["Đang chờ lần quét theo lịch chạy xong."]);
    expect(commandOutcome(waiting)).toBe("Đang chờ lần quét theo lịch chạy xong");
    expect(commandNotes(command({ state: "received", ended_at: null }))).toEqual([]);
    expect(commandOutcome(command({ state: "running", reason: "waiting_scan", ended_at: null }))).toBe("");
  });

  // LLD 9.4 mục 10: tên tệp thay cho kiểu quét.
  it("gọi tên lệnh khôi phục bằng tên tệp", () => {
    expect(commandTitle(restore({}))).toBe("Khôi phục hoadon.dll");
    expect(commandTitle(command({}))).toBe("Quét nhanh");
    expect(existingNotice(restore({ state: "sent" }))).toBe("KT-05 đang có lệnh khôi phục hoadon.dll chưa kết thúc, chưa tạo lệnh mới.");
  });

  // LLD 9.4 mục 6.1: Agent chưa báo nhận danh sách ngoại lệ thì server chưa gửi lệnh.
  it("lệnh khôi phục Chờ gửi nói đang chờ Máy nhận ngoại lệ tệp", () => {
    const waiting = restore({ state: "pending", ended_at: null });
    expect(commandNotes(waiting)).toEqual(["Đang chờ Máy nhận ngoại lệ tệp."]);
    expect(commandOutcome(waiting)).toBe("Đang chờ Máy nhận ngoại lệ tệp");
    expect(commandNotes(command({ state: "pending", ended_at: null }))).toEqual([]);
  });

  it("kết quả của lệnh khôi phục nói tệp ở đâu", () => {
    expect(commandOutcome(restore({ state: "succeeded" }))).toBe("Tệp đã về chỗ cũ");
    expect(commandNotes(restore({ state: "expired" }))).toEqual(["Tệp vẫn nằm trong khu cách ly."]);
    expect(commandNotes(restore({ state: "cancelled", cancel_reason: "user", cancelled_by_name: "minh" })))
      .toEqual(["minh đã huỷ lệnh này.", "Tệp vẫn nằm trong khu cách ly."]);
    // Hệ thống tự huỷ: Agent có thể đã trả tệp rồi (LLD 9.4 mục 11), hoặc khu cách ly đã mất theo bản cài cũ.
    expect(commandNotes(restore({ state: "cancelled", cancel_reason: "database_restored" })))
      .toEqual(["Lệnh bị đóng khi khôi phục database.", "Chưa biết tệp đang ở đâu: Agent có thể đã khôi phục nó sau lúc sao lưu."]);
    expect(commandNotes(restore({ state: "cancelled", cancel_reason: "agent_replaced" })))
      .toEqual(["Lệnh tự huỷ vì Agent đã bị thay.", "Chưa biết tệp đang ở đâu: bản cài giữ nó không còn."]);
    // LLD 9.7: gỡ Agent xoá luôn khu cách ly (Đ9); huỷ đăng ký thì Agent vẫn giữ nó.
    expect(commandNotes(restore({ state: "cancelled", cancel_reason: "agent_uninstalled" })))
      .toEqual(["Lệnh tự huỷ vì Agent đã được gỡ.", "Tệp đã bị xoá cùng khu cách ly khi gỡ Agent."]);
    expect(commandNotes(restore({ state: "cancelled", cancel_reason: "agent_unenrolled" })))
      .toEqual(["Lệnh tự huỷ vì Agent đã bị huỷ đăng ký.", "Tệp vẫn nằm trong khu cách ly."]);
    // Đ7: giữ ngoại lệ, và nói rõ để người trực quyết định.
    expect(commandNotes(restore({ state: "unknown", reason: null })))
      .toEqual(["Chưa biết tệp đã về chỗ cũ hay chưa. Ngoại lệ tệp còn tới khi có người gỡ.", "Kết quả tới sau vẫn được ghi vào lệnh này."]);
    expect(commandNotes(restore({ state: "unknown", reason: "agent_replaced" })))
      .toEqual(["Chưa biết tệp đã về chỗ cũ hay chưa.", "Agent đã bị thay, không báo kết quả được nữa."]);
  });

  it("sáu lý do lỗi của lệnh khôi phục có câu riêng", () => {
    const reasons = ["item_not_found", "path_occupied", "content_mismatch", "exception_missing", "storage", "path_changed"];
    const texts = reasons.map((reason) => commandReason(restore({ state: "failed", reason })));
    expect(new Set(texts).size).toBe(6);
    texts.forEach((text, index) => expect(text).not.toBe(reasons[index]));
    expect(texts[1]).toBe("Chỗ cũ đã có tệp khác");
    expect(texts[5]).toBe("Thư mục cũ nay dẫn tới chỗ khác nên không khôi phục. Kiểm tra Máy trước khi thử lại");
    // Câu của lệnh quét nói tới việc quét nên không dùng cho khôi phục.
    expect(commandReason(restore({ state: "interrupted", reason: "agent_stopped" }))).toBe("Máy hoặc Agent dừng giữa chừng");
  });

  it("báo không tìm thấy lệnh và không hiện lỗi máy chủ như thể lệnh không có", () => {
    expect(commandErrorMessage(new ApiError(404, "NOT_FOUND"))).toBe("Không tìm thấy lệnh.");
    expect(commandErrorMessage(new ApiError(503, "TEMPORARILY_UNAVAILABLE"))).toMatch(/^Chưa đọc được lệnh\. /);
  });
});

describe("kết quả của hộp thoại Quét", () => {
  it("một Máy: mở lệnh vừa tạo hoặc lệnh đang có", () => {
    expect(scanOutcome([target({})])).toEqual({ kind: "command", commandID: sample.command_id, existing: false });
    expect(scanOutcome([target({ result: "existing" })])).toEqual({ kind: "command", commandID: sample.command_id, existing: true });
  });

  it("nhiều Máy: chỉ sang trang Lệnh khi mọi Máy đều được tạo lệnh", () => {
    expect(scanOutcome([target({}), target({})])).toEqual({ kind: "batch" });
    expect(scanOutcome([target({}), target({ result: "existing" })])).toEqual({ kind: "report" });
    expect(scanOutcome([target({}), target({ result: "unsupported", command_id: null })])).toEqual({ kind: "report" });
  });

  it("Máy bị từ chối thì hộp thoại ở lại, kể cả khi chỉ chọn một Máy", () => {
    expect(scanOutcome([target({ result: "unsupported", command_id: null })])).toEqual({ kind: "report" });
  });

  it("nói lý do của từng loại từ chối", () => {
    const ended = (ended_reason: string) => targetRefusal(target({ result: "agent_ended", command_id: null, ended_reason }));
    expect(targetRefusal(target({ result: "unsupported" }))).toBe("Agent chưa hỗ trợ nhận lệnh");
    expect(ended("replaced")).toBe("Bản cài này đã bị thay");
    expect(ended("certificate_revoked")).toBe("Chứng chỉ của Agent đã bị thu hồi");
    expect(ended("certificate_expired")).toBe("Chứng chỉ của Agent đã hết hạn");
    expect(ended("unenrolled")).toBe("Agent đã huỷ đăng ký");
    expect(ended("uninstalled")).toBe("Agent đã gỡ");
    expect(ended("lạ")).toBe("Agent không nhận lệnh được nữa");
    expect(targetRefusal(target({ result: "out_of_scope" }))).toBe("Không có Máy này, hoặc Máy ngoài phạm vi của bạn");
    expect(targetRefusal(target({ result: "existing" }))).toBe("Đang có lệnh quét chưa kết thúc, chưa tạo lệnh mới");
    expect(targetRefusal(target({}))).toBeNull();
  });

  it("nói đang có lệnh kiểu nào", () => {
    expect(existingNotice(command({ state: "running" }))).toBe("KT-05 đang có lệnh quét nhanh chưa kết thúc, chưa tạo lệnh mới.");
    expect(existingNotice(command({ scan_mode: "full", hostname: null })))
      .toBe("Máy này đang có lệnh quét toàn bộ chưa kết thúc, chưa tạo lệnh mới.");
  });

  // Q13: tối đa 100 Máy, dù hộp thoại mở từ đâu.
  it("chỉ gửi được khi chọn từ 1 tới 100 Máy", () => {
    expect(selectionProblem(0)).toBe("Chọn ít nhất một Máy.");
    expect(selectionProblem(1)).toBeNull();
    expect(selectionProblem(100)).toBeNull();
    expect(selectionProblem(101)).toBe("Mỗi lần quét tối đa 100 Máy. Hãy bỏ bớt.");
  });

  it("gửi đúng thân của LLD, alert_id là null khi mở từ trang Máy", () => {
    expect(scanRequestBody(sample.batch_id, { agentIDs: [sample.agent_id], mode: "quick", ttlSeconds: 86_400 }, null)).toEqual({
      batch_id: sample.batch_id, kind: "scan", agent_ids: [sample.agent_id], scan_mode: "quick", expires_in_seconds: 86_400, alert_id: null,
    });
  });

  it("lỗi không rõ kết cục thì nói gửi lại không tạo thêm lệnh", () => {
    for (const error of [new TypeError("mất mạng"), new ApiError(503, "TEMPORARILY_UNAVAILABLE")]) {
      expect(scanErrorMessage(error)).toBe("Chưa biết lệnh đã được tạo hay chưa. Bấm Thử lại sẽ không tạo thêm lệnh.");
    }
    expect(scanErrorMessage(new ApiError(400, "COMMAND_TOO_MANY_TARGETS"))).toBe("Mỗi lần quét tối đa 100 Máy. Chưa tạo lệnh nào.");
    expect(scanErrorMessage(new ApiError(409, "COMMAND_BATCH_CONFLICT"))).toBe("Yêu cầu này đã được gửi với nội dung khác. Hãy đóng hộp thoại rồi mở lại.");
    expect(scanErrorMessage(new ApiError(403, "FORBIDDEN"))).toBe("Bạn không có quyền thực hiện thao tác này.");
  });
});

describe("lý do tắt nút Quét ngay", () => {
  const now = Date.parse("2026-12-25T08:00:00Z");
  const certificate = { serial_hex: "1a", not_before: "2026-12-01T00:00:00Z", not_after: "2027-12-01T00:00:00Z", revoked_at: null };
  const machine = { agent_id: sample.agent_id, supports_scan: true, certificate };

  it("chỉ bật khi Agent hiện hành nhận lệnh được", () => {
    expect(scanBlock(machine, now)).toBeNull();
    expect(scanBlock({ ...machine, supports_scan: false }, now)).toBe("Agent chưa hỗ trợ nhận lệnh");
    expect(scanBlock({ ...machine, certificate: { ...certificate, revoked_at: "2026-12-24T00:00:00Z" } }, now)).toBe("Chứng chỉ của Agent đã bị thu hồi");
    expect(scanBlock({ ...machine, certificate: { ...certificate, not_after: "2026-12-25T07:55:00Z" } }, now)).toBe("Chứng chỉ của Agent đã hết hạn");
    expect(scanBlock({ agent_id: null, supports_scan: false, certificate: null }, now)).toBe("Máy không còn Agent hiện hành");
  });

  // Hạn do server ghi còn now là đồng hồ của trình duyệt: máy người xem chạy nhanh vài phút thì không được tự tắt nút.
  it("chưa quá 5 phút sau hạn chứng chỉ thì vẫn bật, để server quyết định", () => {
    expect(scanBlock({ ...machine, certificate: { ...certificate, not_after: "2026-12-25T07:55:01Z" } }, now)).toBeNull();
  });

  // Server xét chứng chỉ trước khả năng của Agent (LLD 9.3 mục 4.2), nên nút phải nói cùng một lý do.
  it("chứng chỉ hỏng được nói trước việc chưa hỗ trợ", () => {
    expect(scanBlock({ ...machine, supports_scan: false, certificate: { ...certificate, revoked_at: "2026-12-24T00:00:00Z" } }, now))
      .toBe("Chứng chỉ của Agent đã bị thu hồi");
  });
});
