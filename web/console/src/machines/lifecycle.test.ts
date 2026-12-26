import { describe, expect, it } from "vitest";
import { ApiError } from "../api";
import { machineDetailSchema, machineListSchema, shortMoment, type InstallationUninstall, type MachineInstallation } from "./contracts";
import {
  availabilityText, awaitsSecret, canRotate, canUnenroll, codeTTLChoices, doubtText, installationNotes, issuedSchema, lifecycleErrorMessage, lifecycleReason,
  pendingRequestsText, quarantineWarning, rotateRefusal, rotateWarnings, shownInstallation, unenrolledNotice, unenrolledSchema, unenrollWarnings,
} from "./lifecycle";

// Ví dụ xuyên suốt của LLD 9.7 mục 2, giờ Việt Nam. Bài kiểm chạy ở múi giờ của máy, nên mọi mốc dựng theo giờ địa phương.
const local = (day: number, hour: number, minute = 0) => new Date(2027, 0, day, hour, minute).toISOString();
const now = new Date(2027, 0, 4, 12, 0);

const uninstall = (change: Partial<InstallationUninstall> = {}): InstallationUninstall => ({
  code_availability: "available", rotation: null, last_code: null, usable_codes: 0, uninstalled_at: null, verdict: null,
  secret_doubtful_since: null, quarantined_files: 0, quarantine_incomplete: false, used_code_expires_at: null, unverified_restored_at: null, ...change,
});
const installation = (change: Partial<MachineInstallation> = {}): MachineInstallation => ({
  agent_id: "0b9e6c1e-52a0-4c58-8a53-0d3a8f6b1c05", install_id: "0351b21f-d691-4c13-b219-40690541a8a3", group_id: "6f1d1c58-4b4e-4c7e-9a3e-5d1f0c2b7a11",
  enrolled_at: local(1, 8), agent_version: "1.4.0", lifecycle: "active", replaced_by: null,
  certificate: { serial_hex: "1a2b", not_before: local(1, 8), not_after: new Date(2028, 0, 1).toISOString(), revoked_at: null },
  last_seen_at: null, last_event_received_at: null, receive_gaps: [], unenrollment: null, uninstall: uninstall(), ...change,
});
const code = (change: Partial<NonNullable<InstallationUninstall["last_code"]>> = {}) => ({
  issued_at: local(4, 9), expires_at: local(5, 9), issued_by_name: "hoa", reason: "thanh lý, biên bản 12", status: "usable" as const, voided_at: null, ...change,
});
const revoked = { ...installation().certificate!, revoked_at: local(4, 8) };
const expired = { ...installation().certificate!, not_after: local(4, 8) };
// Mọi câu của phần gỡ, theo thứ tự trên trang.
const notes = (item: MachineInstallation, others: MachineInstallation[] = [], online = true) => installationNotes(item, [item, ...others], online, now);
const issuedLine = "Đã cấp mã gỡ lúc 09:00 04/01, dùng tới 09:00 05/01, chưa có xác nhận đã gỡ.";
const issuer = "Người lấy mã: hoa. Lý do: thanh lý, biên bản 12.";
const stays = "Việc này không gỡ phần mềm khỏi Máy: chưa ai gỡ thì nó vẫn còn đó, và khi gỡ xong Máy không báo về được.";

describe("khuôn của phần huỷ đăng ký và gỡ", () => {
  // JSON của API Gateway, chép từ TestGetMachineLifecycleFields.
  const machine = {
    machine_id: "5d2f8b34-7c1a-4e96-b0d3-6f4a9c8e2b17", identity_status: "verified", hostname: "KT-12", group_id: "6f1d1c58-4b4e-4c7e-9a3e-5d1f0c2b7a11",
    agent_id: null, agent_version: "1.4.0", connection: null, lifecycle: "unenrolled", last_seen_at: null, policy_state: null, policy_slow: false,
  };

  it("đọc được Máy đã kết thúc trong danh sách", () => {
    expect(machineListSchema.parse({ items: [machine], next_cursor: null }).items[0]).toMatchObject({ agent_id: null, connection: null, policy_state: null });
  });

  it("đọc được chi tiết Máy, kể cả khi API Gateway bản cũ không gửi hai trường mới", () => {
    const row = {
      agent_id: "0b9e6c1e-52a0-4c58-8a53-0d3a8f6b1c05", install_id: "0351b21f-d691-4c13-b219-40690541a8a3", group_id: machine.group_id,
      enrolled_at: "2027-01-01T01:00:00Z", agent_version: "1.4.0", lifecycle: "unenrolled", replaced_by: null, certificate: null,
    };
    const full = {
      ...row, unenrollment: { unenrolled_at: "2027-01-04T02:00:00Z", unenrolled_by_name: "hoa", reason: "<b>thanh lý</b>" },
      uninstall: {
        code_availability: "available", rotation: { requested_at: "2027-01-04T03:00:00Z", requested_by_name: "minh", reason: "nghi lộ" },
        last_code: { issued_at: "2027-01-04T01:00:00Z", expires_at: "2027-01-04T09:00:00Z", issued_by_name: "hoa", reason: "biên bản 12", status: "voided",
          voided_at: "2027-01-04T03:00:00Z" },
        usable_codes: 2, uninstalled_at: "2027-01-04T04:00:00Z", verdict: "voided", secret_doubtful_since: "2027-01-04T00:00:00Z",
        quarantined_files: 3, quarantine_incomplete: true, used_code_expires_at: "2027-01-04T09:00:00Z", unverified_restored_at: null,
      },
    };
    const parsed = machineDetailSchema.parse({
      ...machine, os_version: "Windows 11 Pro", connection_ip: null, session_opened_at: null, certificate: null, uninstall_secret_status: null,
      supports_scan: false, last_scan: null, policy: [], installations: [full, row],
    });
    expect(parsed.lifecycle).toBe("unenrolled");
    expect(parsed.installations[0]!.uninstall).toEqual(full.uninstall);
    expect(parsed.installations[1]!.unenrollment).toBeNull();
    expect(parsed.installations[1]!.uninstall).toBeNull();
  });

  it("đọc kết quả của huỷ đăng ký và lấy mã; mã sai khuôn thì coi như chưa nhận được", () => {
    expect(unenrolledSchema.parse({ unenrolled_at: "2027-01-04T02:00:00Z", unenrolled_by: "hoa", reason: "x", existing: false, closed_requests: 1 }).closed_requests).toBe(1);
    const issued = { code: "10G7-0RD7-XVR3-5Z0Y", issued_at: "2027-01-04T02:00:00Z", expires_at: "2027-01-05T02:00:00Z" };
    expect(issuedSchema.parse(issued).code).toBe("10G7-0RD7-XVR3-5Z0Y");
    expect(issuedSchema.safeParse({ ...issued, code: "10G7-0RD7-XVR3" }).success).toBe(false);
    expect(issuedSchema.safeParse({ ...issued, code: "10G7-0RD7-XVR3-5ZOY" }).success).toBe(false); // Chữ O không có trong bảng chữ.
  });
});

describe("giờ viết gọn", () => {
  it("ghi giờ rồi ngày và tháng, thêm năm khi khác năm nay", () => {
    expect(shortMoment(local(4, 9), now)).toBe("09:00 04/01");
    expect(shortMoment(new Date(2026, 11, 28, 14, 5).toISOString(), now)).toBe("14:05 28/12/2026");
  });
});

// Mỗi bài là một dòng của bảng ở LLD 9.7 mục 10.
describe("trang nói gì về một bản cài", () => {
  it("đang hoạt động, chưa lấy mã", () => {
    expect(notes(installation())).toEqual([]);
    const say = (code_availability: InstallationUninstall["code_availability"]) => availabilityText(installation({ uninstall: uninstall({ code_availability }) }), false, now);
    expect(say("available")).toBe("Có thể lấy mã gỡ.");
    expect(say("unsupported")).toBe("Agent bản này chưa gỡ được bằng mã, hãy nâng cấp Agent.");
    expect(say("not_stored")).toBe("Agent chưa xác nhận đã lưu bí mật, chờ nó nối vào.");
    expect(say("lost")).toBe("Cần xử lý: Agent báo mất bí mật, hãy cấp lại.");
    expect(availabilityText(installation({ uninstall: null }), false, now)).toBe("Chưa đọc được trạng thái mã gỡ của bản cài này.");
  });

  it("đã lấy mã, chưa có tin gỡ: nói ai lấy, vì sao, và thôi nói là có thể lấy mã", () => {
    const item = installation({ uninstall: uninstall({ last_code: code() }) });
    expect(notes(item)).toEqual([issuedLine, issuer]);
    expect(availabilityText(item, false, now)).toBeNull();
    // Máy đang tắt thì có thể đã gỡ lúc mất mạng (LLD 9.7 mục 5.5).
    expect(notes(item, [], false)).toEqual([issuedLine, issuer, "Nếu biết chắc Agent đã được gỡ lúc Máy mất mạng, hãy huỷ đăng ký để ngừng quản lý Máy."]);
  });

  it("mã đã bị huỷ mà Máy chưa nhận bí mật mới thì vẫn gỡ được", () => {
    const voided = uninstall({ last_code: code({ status: "voided", voided_at: local(4, 10) }) });
    expect(notes(installation({ uninstall: voided }))).toEqual([issuedLine, issuer,
      "Mã đã bị huỷ lúc 10:00 04/01, nhưng vẫn gỡ được Máy cho tới khi Máy nhận bí mật mới."]);
    expect(notes(installation({ uninstall: voided, certificate: revoked })).at(-1))
      .toBe("Mã đã bị huỷ lúc 10:00 04/01, nhưng Máy sẽ không nhận được bí mật mới, nên mã vẫn gỡ được Máy tới hết hạn.");
    // Quá hạn rồi thì Agent từ chối: không được nói là vẫn gỡ được.
    const old = uninstall({ last_code: code({ status: "voided", voided_at: local(3, 10), issued_at: local(2, 9), expires_at: local(3, 12) }) });
    expect(notes(installation({ uninstall: old })).at(-1)).toBe("Mã đã bị huỷ lúc 10:00 03/01.");
  });

  it("Máy đã nhận bí mật mới thì mã cũ hết dùng được", () => {
    const line = (expires_at: string) => notes(installation({ uninstall: uninstall({ last_code: code({ status: "superseded", expires_at }) }) })).at(-1);
    expect(line(local(5, 9))).toBe("Mã không dùng được nữa: Máy đã nhận bí mật mới, trừ khi Máy mất kết nối đúng lúc đổi.");
    expect(line(local(4, 11))).toBe("Mã không dùng được nữa: Máy đã nhận bí mật mới.");
  });

  it("đã kết thúc hoặc bị thu hồi mà không lấy được mã thì không khuyên nâng cấp hay cấp lại", () => {
    const say = (code_availability: InstallationUninstall["code_availability"], newer = false) => availabilityText(
      installation({ lifecycle: "unenrolled", uninstall: uninstall({ code_availability }) }), newer, now);
    const again = "Đăng ký lại Máy bằng token rồi lấy mã của bản cài mới.";
    expect(say("not_stored")).toBe(`Không gỡ được bằng mã: Agent chưa từng xác nhận đã lưu bí mật. ${again}`);
    expect(say("unsupported")).toBe(`Không gỡ được bằng mã: Agent bản này chưa biết kiểm mã. ${again}`);
    expect(say("lost")).toBe(`Không gỡ được bằng mã: Agent đã báo mất bí mật. ${again}`);
    expect(availabilityText(installation({ certificate: revoked, uninstall: uninstall({ code_availability: "lost" }) }), false, now))
      .toBe(`Không gỡ được bằng mã: Agent đã báo mất bí mật. ${again}`);
    // Máy đã có bản cài mới hơn thì không phải đăng ký lại lần nữa.
    expect(say("lost", true)).toBe("Không gỡ được bằng mã: Agent đã báo mất bí mật. Hãy lấy mã của bản cài mới.");
    expect(say("available")).toBe("Có thể lấy mã gỡ.");
  });

  it("đã gỡ: nói giờ và kết luận về mã", () => {
    const gone = (verdict: InstallationUninstall["verdict"], change: Partial<InstallationUninstall> = {}) => notes(installation({
      lifecycle: "uninstalled", uninstall: uninstall({ uninstalled_at: local(4, 9, 12), verdict, ...change }),
    }))[0];
    expect(gone("valid")).toBe("Đã gỡ lúc 09:12 04/01 bằng mã server đã cấp.");
    expect(gone("expired", { used_code_expires_at: local(3, 9) })).toBe("Đã gỡ lúc 09:12 04/01 bằng mã đã hết hạn từ 09:00 03/01.");
    expect(gone("expired")).toBe("Đã gỡ lúc 09:12 04/01 bằng mã đã hết hạn.");
    expect(gone("voided")).toBe("Đã gỡ lúc 09:12 04/01 bằng mã đã bị huỷ.");
    expect(gone("unknown")).toBe("Đã gỡ lúc 09:12 04/01 bằng mã server không có hồ sơ.");
    expect(gone("unverified")).toBe("Đã gỡ lúc 09:12 04/01, chưa đối chiếu được mã, vì database vừa khôi phục.");
    expect(gone("unverified", { unverified_restored_at: local(3, 14) }))
      .toBe("Đã gỡ lúc 09:12 04/01, chưa đối chiếu được mã, vì database vừa khôi phục lúc 14:00 03/01.");
    // Mốc "chưa nối lại từ lúc khôi phục" nói về bí mật, không phải lý do của kết luận.
    expect(gone("unverified", { secret_doubtful_since: local(4, 11) })).toBe("Đã gỡ lúc 09:12 04/01, chưa đối chiếu được mã, vì database vừa khôi phục.");
  });

  it("đã gỡ thì vẫn nói ai lấy mã, và không nói phần mềm còn trên Máy", () => {
    const item = installation({
      lifecycle: "uninstalled", unenrollment: { unenrolled_at: local(4, 9, 20), unenrolled_by_name: "hoa", reason: "chuyển phòng Kinh doanh" },
      uninstall: uninstall({ uninstalled_at: local(4, 9, 12), verdict: "voided", last_code: code({ status: "voided", voided_at: local(4, 9, 5) }) }),
    });
    expect(notes(item, [], false)).toEqual([
      "Đã gỡ lúc 09:12 04/01 bằng mã đã bị huỷ.",
      "Đã huỷ đăng ký ở server lúc 09:20 04/01 bởi hoa: chuyển phòng Kinh doanh.",
      "Đã cấp mã gỡ lúc 09:00 04/01, dùng tới 09:00 05/01.", issuer, "Mã đã bị huỷ lúc 09:05 04/01.",
    ]);
    expect(availabilityText(item, false, now)).toBeNull();
    // Hồ sơ tin gỡ mất khi lùi migration thì vòng đời vẫn còn.
    expect(notes(installation({ lifecycle: "uninstalled" }))).toEqual(["Đã gỡ."]);
  });

  it("đã huỷ đăng ký: nói rõ phần mềm còn trên Máy, rồi tới lần cấp mã", () => {
    const item = installation({
      lifecycle: "unenrolled", unenrollment: { unenrolled_at: local(4, 9, 20), unenrolled_by_name: "hoa", reason: "chuyển phòng Kinh doanh." },
      uninstall: uninstall({ last_code: code() }),
    });
    expect(notes(item, [], false)).toEqual([`Đã huỷ đăng ký ở server lúc 09:20 04/01 bởi hoa: chuyển phòng Kinh doanh. ${stays}`, issuedLine, issuer]);
    expect(notes(installation({ lifecycle: "unenrolled" }))).toEqual([`Đã huỷ đăng ký ở server. ${stays}`]);
  });

  it("bị thu hồi, hết hạn chứng chỉ, bị thay thế: đổi câu đầu", () => {
    expect(notes(installation({ certificate: revoked }))).toEqual([`Chứng chỉ đã bị thu hồi lúc 08:00 04/01. ${stays}`]);
    expect(notes(installation({ certificate: expired }))).toEqual([`Chứng chỉ đã hết hạn lúc 08:00 04/01. ${stays}`]);
    const newer = installation({ agent_id: "552c71c8-f1ae-497d-9b1a-2d686d140fe5", enrolled_at: local(4, 10, 30) });
    const old = installation({ lifecycle: "replaced", replaced_by: newer.agent_id, certificate: revoked });
    expect(notes(old, [newer])).toEqual([`Đã bị thay bằng bản cài mới lúc 10:30 04/01. ${stays}`]);
    // Bản cài mới nằm ngoài phạm vi của người xem.
    expect(notes({ ...old, replaced_by: null })).toEqual([`Đã bị thay bằng bản cài mới. ${stays}`]);
  });

  it("đang chờ bí mật mới", () => {
    const rotation = { requested_at: local(4, 10), requested_by_name: "minh", reason: "nghi lộ" };
    const item = installation({ uninstall: uninstall({ rotation }) });
    expect(notes(item)).toEqual([
      "Đang chờ Agent nhận bí mật mới từ 10:00 04/01. Trong lúc chờ, mã gỡ vẫn theo bí mật cũ.", "Người cấp lại: minh. Lý do: nghi lộ.",
    ]);
    // Agent đã mất bí mật cũ thì không có mã nào để lấy trong lúc chờ, và cũng không khuyên cấp lại lần nữa.
    const lost = installation({ uninstall: uninstall({ rotation, code_availability: "lost" }) });
    expect(notes(lost)[0]).toBe("Đang chờ Agent nhận bí mật mới từ 10:00 04/01.");
    expect(availabilityText(lost, false, now)).toBe("Agent đã báo mất bí mật cũ, nên chưa lấy được mã gỡ cho tới khi nó nhận bí mật mới.");
  });
});

describe("nút nào bấm được", () => {
  it("chỉ huỷ đăng ký được Agent hiện hành, kể cả khi chứng chỉ đã bị thu hồi", () => {
    expect(canUnenroll(installation())).toBe(true);
    expect(canUnenroll(installation({ lifecycle: "lost", certificate: revoked }))).toBe(true);
    for (const lifecycle of ["replaced", "unenrolled", "uninstalled"] as const) expect(canUnenroll(installation({ lifecycle }))).toBe(false);
  });

  it("cấp lại bí mật chỉ khi bí mật mới còn đường xuống Máy và đã có bí mật để thay", () => {
    const item = (code_availability: InstallationUninstall["code_availability"], change: Partial<MachineInstallation> = {}) =>
      installation({ uninstall: uninstall({ code_availability }), ...change });
    expect(canRotate(item("available"), now)).toBe(true);
    expect(canRotate(item("lost"), now)).toBe(true);
    expect(canRotate(item("unsupported"), now)).toBe(false);
    expect(canRotate(item("not_stored"), now)).toBe(false);
    expect(canRotate(item("available", { lifecycle: "unenrolled" }), now)).toBe(false);
    expect(canRotate(item("lost", { certificate: revoked }), now)).toBe(false);
    expect(canRotate(installation({ uninstall: null }), now)).toBe(false);
    expect(rotateRefusal(item("lost", { certificate: revoked }), now))
      .toBe("Không cấp lại được bí mật: chứng chỉ của Agent đã bị thu hồi, nên bí mật mới không tới được Máy.");
    expect(rotateRefusal(item("available", { certificate: expired }), now))
      .toBe("Không cấp lại được bí mật: chứng chỉ của Agent đã hết hạn, nên bí mật mới không tới được Máy.");
    expect(rotateRefusal(item("available"), now)).toBeNull();
    // Agent đã kết thúc thì các câu khác đã nói đủ.
    expect(rotateRefusal(item("available", { lifecycle: "unenrolled", certificate: revoked }), now)).toBeNull();
  });

  it("Máy chỉ còn lịch sử thì trang nói về bản cài mới nhất", () => {
    const [newest, older] = [installation({ lifecycle: "unenrolled" }), installation({ agent_id: "e0229c98-4226-4c5a-91d8-2c36a2ba640b", lifecycle: "replaced" })];
    expect(shownInstallation({ agent_id: null, installations: [newest, older] })).toBe(newest);
    expect(shownInstallation({ agent_id: older.agent_id, installations: [newest, older] })).toBe(older);
    expect(shownInstallation({ agent_id: null, installations: [] })).toBeUndefined();
  });

  it("chỉ hỏi dày khi Máy online đang chờ bí mật mới", () => {
    const waiting = installation({ uninstall: uninstall({ rotation: { requested_at: local(4, 10), requested_by_name: "minh", reason: "x" } }) });
    expect(awaitsSecret({ agent_id: waiting.agent_id, connection: "online", installations: [waiting] })).toBe(true);
    expect(awaitsSecret({ agent_id: waiting.agent_id, connection: "offline", installations: [waiting] })).toBe(false);
    expect(awaitsSecret({ agent_id: waiting.agent_id, connection: "online", installations: [installation()] })).toBe(false);
  });
});

describe("câu trong ba hộp thoại", () => {
  it("hộp Huỷ đăng ký nói hai điều chung, thêm câu khi chưa gỡ được bằng mã", () => {
    const common = [
      "KT-12 sẽ thôi gửi dữ liệu và không nhận lệnh, policy nữa. Dữ liệu cũ vẫn tra được.",
      "Việc này không gỡ phần mềm khỏi Máy. Nếu định gỡ, hãy lấy mã gỡ và gỡ trước: sau khi huỷ, Máy không báo về được là đã gỡ.",
    ];
    expect(unenrollWarnings("KT-12", "available")).toEqual(common);
    expect(unenrollWarnings("KT-12", undefined)).toEqual(common);
    const rest = "Huỷ xong thì muốn gỡ phải đăng ký lại Máy bằng token.";
    expect(unenrollWarnings("KT-12", "unsupported")).toEqual([...common, `KT-12 hiện chưa gỡ được bằng mã, vì Agent bản này chưa biết kiểm mã. ${rest}`]);
    expect(unenrollWarnings("KT-12", "not_stored").at(-1)).toBe(`KT-12 hiện chưa gỡ được bằng mã, vì Agent chưa từng xác nhận đã lưu bí mật. ${rest}`);
    expect(unenrollWarnings("KT-12", "lost").at(-1)).toBe(`KT-12 hiện chưa gỡ được bằng mã, vì Agent đã báo mất bí mật. ${rest}`);
  });

  it("cảnh báo yêu cầu cài lại đang chờ", () => {
    expect(pendingRequestsText(1)).toBe("Có một bản cài đang chờ duyệt trên Máy này. Huỷ xong nó có thể tự vào thẳng mà không cần ai duyệt, "
      + "nếu token của nó còn dùng được. Nếu không nhận ra nó, hãy từ chối yêu cầu trước.");
    expect(pendingRequestsText(2)).toContain("Có 2 bản cài đang chờ duyệt trên Máy này.");
  });

  it("báo kết quả huỷ, kể cả khi người khác đã huỷ trước và khi có yêu cầu bị đóng", () => {
    const result = { unenrolled_at: local(4, 9, 20), unenrolled_by: "hoa", reason: "x", existing: false, closed_requests: 0 };
    expect(unenrolledNotice(result, "KT-12", now)).toBe("Đã huỷ đăng ký KT-12.");
    expect(unenrolledNotice({ ...result, closed_requests: 1 }, "KT-12", now)).toBe("Đã huỷ đăng ký KT-12. Đã đóng 1 yêu cầu cài lại.");
    expect(unenrolledNotice({ ...result, existing: true }, "KT-12", now)).toBe("KT-12 đã được hoa huỷ đăng ký từ trước, lúc 09:20 04/01.");
  });

  it("hộp Lấy mã gỡ có năm hạn và nói tệp cách ly sẽ mất", () => {
    expect(codeTTLChoices.map(({ label }) => label)).toEqual(["1 giờ", "4 giờ", "24 giờ", "3 ngày", "7 ngày"]);
    expect(codeTTLChoices.map(({ seconds }) => seconds)).toEqual([3_600, 14_400, 86_400, 259_200, 604_800]);
    expect(quarantineWarning("KT-09", uninstall({ quarantined_files: 3 }))).toBe("KT-09 đang giữ 3 tệp cách ly. Gỡ Agent sẽ xoá chúng.");
    expect(quarantineWarning("KT-09", uninstall({ quarantined_files: 1200, quarantine_incomplete: true }))).toBe("KT-09 đang giữ ít nhất 1.200 tệp cách ly. Gỡ Agent sẽ xoá chúng.");
    expect(quarantineWarning("KT-09", uninstall({ quarantine_incomplete: true })))
      .toBe("KT-09 có thể đang giữ tệp cách ly mà server chưa biết. Gỡ Agent sẽ xoá chúng.");
    expect(quarantineWarning("KT-09", uninstall())).toBeNull();
  });

  it("nói trước khi mã có thể sai sau khôi phục database", () => {
    expect(doubtText("KT-05", local(3, 14), now)).toBe("Database được khôi phục lúc 14:00 03/01 và KT-05 chưa nối lại từ đó. "
      + "Nếu bí mật của Máy đã được cấp lại sau bản sao lưu thì mã này sẽ không đúng.");
  });

  it("hộp Cấp lại bí mật nói bao nhiêu mã bị huỷ", () => {
    const later = "Bí mật mới có hiệu lực khi Agent xác nhận đã lưu. Máy đang tắt thì chờ tới lần nối sau.";
    expect(rotateWarnings("KT-05", uninstall({ usable_codes: 2 }), now)).toEqual([
      "2 mã còn hạn của KT-05 bị huỷ. Tới khi Máy nhận bí mật mới, chúng vẫn có thể gỡ được Máy, và SOC sẽ có cảnh báo mức Cao.", later]);
    expect(rotateWarnings("KT-05", uninstall(), now)).toEqual(["KT-05 không có mã nào còn hạn để huỷ.", later]);
    expect(rotateWarnings("KT-05", uninstall({ rotation: { requested_at: local(4, 10), requested_by_name: "minh", reason: "x" } }), now)[1])
      .toBe("KT-05 đang chờ nhận bí mật mới từ 10:00 04/01. Cấp lại lần nữa vẫn giữ bí mật đó, chỉ huỷ thêm các mã đã cấp từ lúc ấy.");
  });

  it("lý do là một dòng 1–500 ký tự, đếm như server", () => {
    const problem = (text: string) => lifecycleReason.safeParse(text).error?.issues[0]?.message ?? null;
    expect(lifecycleReason.parse("  thanh lý, biên bản 12 ")).toBe("thanh lý, biên bản 12");
    expect(problem("   ")).toBe("Hãy ghi lý do.");
    expect(problem("ế".repeat(500))).toBeNull();
    expect(problem("😀".repeat(500))).toBeNull(); // Server đếm ký tự Unicode, không đếm đơn vị UTF-16.
    expect(problem("ế".repeat(501))).toBe("Lý do dài quá 500 ký tự.");
    for (const text of ["a\nb", "a\tb", "a\u2028b", "a\u0000b"]) expect(problem(text)).toBe("Lý do chỉ được là một dòng chữ.");
  });
});

describe("lời báo khi thao tác không xong", () => {
  const api = (status: number, code: string, endedReason?: string) => new ApiError(status, code, {}, undefined, [], [], 0, {}, [], [], endedReason);

  it("không rõ kết cục thì nói bấm lại có an toàn không", () => {
    for (const error of [new TypeError("mất mạng"), api(503, "TEMPORARILY_UNAVAILABLE")]) {
      expect(lifecycleErrorMessage(error, "unenroll")).toBe("Chưa biết đã huỷ đăng ký hay chưa. Bấm Thử lại vẫn an toàn.");
      expect(lifecycleErrorMessage(error, "issue")).toBe("Chưa nhận được mã. Bấm Thử lại sẽ cấp một mã mới.");
      expect(lifecycleErrorMessage(error, "rotate")).toBe("Chưa biết bí mật đã được cấp lại hay chưa. Bấm Thử lại vẫn an toàn.");
    }
  });

  it("bản cài đã kết thúc thì nói đúng vì sao", () => {
    expect(lifecycleErrorMessage(api(409, "AGENT_ENDED", "replaced"), "unenroll")).toBe("Bản cài này đã bị thay, nên không cần huỷ đăng ký nữa.");
    expect(lifecycleErrorMessage(api(409, "AGENT_ENDED", "uninstalled"), "unenroll")).toBe("Agent đã gỡ, nên không cần huỷ đăng ký nữa.");
    expect(lifecycleErrorMessage(api(409, "AGENT_ENDED", "certificate_revoked"), "rotate"))
      .toBe("Chứng chỉ của Agent đã bị thu hồi, nên bí mật mới không tới được Máy.");
    expect(lifecycleErrorMessage(api(409, "AGENT_ENDED"), "rotate")).toBe("Bản cài này đã kết thúc, nên bí mật mới không tới được Máy.");
  });

  it("các lý do từ chối khác", () => {
    expect(lifecycleErrorMessage(api(409, "AGENT_UNSUPPORTED"), "issue")).toBe("Agent bản này chưa biết kiểm mã. Hãy nâng cấp Agent.");
    expect(lifecycleErrorMessage(api(409, "UNINSTALL_SECRET_NOT_STORED"), "issue")).toBe("Agent chưa từng xác nhận đã lưu bí mật.");
    expect(lifecycleErrorMessage(api(409, "UNINSTALL_SECRET_LOST"), "issue")).toBe("Agent đã báo mất bí mật, nên chưa lấy được mã gỡ.");
    expect(lifecycleErrorMessage(api(404, "NOT_FOUND"), "issue")).toBe("Không tìm thấy bản cài này, hoặc Máy nằm ngoài phạm vi của bạn.");
    expect(lifecycleErrorMessage(api(400, "INVALID_REQUEST"), "issue")).toBe("Lý do hoặc hạn không hợp lệ. Ghi lý do trong một dòng, tối đa 500 ký tự.");
    expect(lifecycleErrorMessage(api(403, "FORBIDDEN"), "issue")).toBe("Bạn không có quyền thực hiện thao tác này.");
  });
});
