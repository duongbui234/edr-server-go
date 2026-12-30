import { describe, expect, it } from "vitest";
import { ApiError } from "../api";
import { contentStateLabels, machineListSchema } from "../machines/contracts";
import {
  contentFailureText, contentLoadPageSchema, markedBadText, releaseActions, releaseProblemText, releaseReasonSchema, releaseStageText,
  quarantineEventsPath, returnBlockedText, rolloutLines, rolloutSchema, versionStateText, type ContentRelease, type ContentRollout,
} from "./content-contracts";

// Một lần phát hành đúng khuôn của API Gateway (internal/apigateway/content_rollout.go); phần khác biệt đưa vào change.
const release = (change: Partial<ContentRelease> = {}): ContentRelease => ({
  release_id: "7c9e6679-7425-40de-944b-e07fc1f90ae7", version: "1.1.0", origin: "release", stage: "released", available: true,
  started_at: "2027-01-14T06:52:00Z", started_by_name: "quan-tri", reason: null, trial_group: null, trial_hours: 0,
  held_at: null, paused_reason: null, paused_at: null, released_at: "2027-01-14T06:52:00Z", ended_reason: null, ended_at: null, ended_note: null, bad: false,
  machines: 1000, loaded: 940, failed: 2, clock_from: null, release_due_at: null, silent: 0, waiting_for: null,
  unreviewed_failures: 0, unreviewed_files: 0, unreviewed_lost: 0, not_retrying: 0, quarantined_files: 0, held_reason: null, hold_due_at: null,
  ...change,
});
const rollout = (change: Partial<ContentRollout> = {}): ContentRollout => ({
  revision: 7, trial: null, released: release(), previous: null, trial_group: null, trial_hours: 4, trial_group_machines: 0,
  newest_version: null, newest_imported_at: null, import_overdue: false, ...change,
});
const now = new Date("2027-01-14T10:00:00Z");

describe("khối tình hình phát hành", () => {
  it("nói bản đang phát hành, số Máy đã nạp, số lỗi, bản trước và việc chưa chọn nhóm thử", () => {
    const lines = rolloutLines(rollout({ previous: release({ version: "1.0.0", stage: "previous", machines: 0, loaded: 0, failed: 0 }) }), now);
    expect(lines[0]).toMatch(/^Đang phát hành 1\.1\.0 từ \d{2}:\d{2} \d{2}\/01\. 940 trên 1\.000 Máy đã nạp, 2 Máy lỗi\.$/);
    expect(lines.slice(1)).toEqual(["Bản trước: 1.0.0.", "Chưa chọn nhóm thử nên bản mới sẽ ra thẳng mọi Máy."]);
  });

  it("nói khi chưa phát hành bản nào, khi có bản đang thử, và khi gói không còn trong kho", () => {
    expect(rolloutLines(rollout({ released: null }), now)).toEqual([
      "Chưa phát hành bộ nhận diện nào. Máy chưa có bộ nhận diện thì lớp bảo vệ báo lỗi.",
      "Chưa chọn nhóm thử nên bản mới sẽ ra thẳng mọi Máy.",
    ]);
    const group = { group_id: "g", name: "CNTT" };
    const trial = release({ version: "1.2.0", stage: "trial", trial_group: group, machines: 10, loaded: 8, failed: 0, held_at: "2027-01-14T07:00:00Z" });
    expect(rolloutLines(rollout({ released: release({ available: false }), trial, trial_group: group }), now).slice(1)).toEqual([
      "Gói 1.1.0 không còn dùng được trong kho nên không Máy nào nhận thêm. Nhập lại tệp.",
      "Đang thử 1.2.0 ở nhóm CNTT, 8 trên 10 Máy đã nạp, 0 Máy lỗi.",
      "Nhóm thử cho lần phát hành kế tiếp: CNTT, 4 giờ.",
    ]);
  });

  it("nói bản đang thử bao giờ ra, đang chờ bao nhiêu Máy, hay vì sao không tự ra được", () => {
    const progress = (change: Partial<ContentRelease>) =>
      rolloutLines(rollout({ released: null, trial: release({ version: "1.2.0", stage: "trial", trial_hours: 4, failed: 0, ...change }) }), now)[1];
    const clock = { clock_from: "2027-01-14T08:00:00Z", release_due_at: "2027-01-14T12:00:00Z" };
    expect(progress({})).toBe("Đồng hồ thử chạy khi Máy đầu tiên nạp xong.");
    expect(progress(clock)).toMatch(/^Sớm nhất \d{2}:\d{2} 14\/01 thì ra mọi Máy\.$/);
    const late = { ...clock, release_due_at: "2027-01-14T09:00:00Z" };
    expect(progress({ ...late, waiting_for: "machines", silent: 3 })).toBe("Đã đủ 4 giờ thử, đang chờ Máy thử: 3 trên 1.000 Máy chưa ổn, có thể vì đang tắt.");
    expect(progress({ ...late, waiting_for: "machines" })).toBe("Đã đủ 4 giờ thử, đang chờ một Máy thử chạy ổn bản này.");
    expect(progress({ ...late, waiting_for: "package" })).toBe("Đã đủ 4 giờ thử, nhưng gói không còn trong kho: nhập lại tệp.");
    expect(progress(late)).toBe("Đã đủ 4 giờ thử, chờ server đưa ra mọi Máy.");
    expect(progress({ ...clock, unreviewed_failures: 1, unreviewed_files: 11 }))
      .toBe("Bản này sắp bị giữ lại: 1 Máy nạp lỗi, 11 tệp bị cách ly trên Máy thử.");
    const due = { hold_due_at: "2027-01-15T09:00:00Z" };
    expect(progress(due)).toMatch(/^Đồng hồ thử chạy khi Máy đầu tiên nạp xong\. Quá \d{2}:\d{2} 15\/01 mà chưa có thì bản này bị giữ lại\.$/);
    expect(progress({ ...late, ...due, waiting_for: "package" })).toMatch(/nhập lại tệp\. Quá \d{2}:\d{2} 15\/01 mà vẫn vậy thì bản này bị giữ lại\.$/);
    expect(progress({ ...clock, unreviewed_files: 10 })).toMatch(/^Sớm nhất/); // 10 tệp chưa phải là quá.
  });
});

it("nói bản đang tạm dừng giao gì cho Máy chưa nhận, và câu sau khôi phục đứng đầu", () => {
  const paused = release({ paused_at: "2027-01-14T07:00:00Z", paused_reason: "manual" });
  const previous = release({ version: "1.0.0", stage: "previous" });
  expect(rolloutLines(rollout({ released: paused, previous }), now)).toContain("1.1.0 đang tạm dừng: 60 Máy chưa nhận được giao 1.0.0.");
  expect(rolloutLines(rollout({ released: paused }), now))
    .toContain("1.1.0 đang tạm dừng: 60 Máy chưa nhận thì giữ nguyên bản đang chạy. Không có bản trước để giao.");
  expect(rolloutLines(rollout({ released: { ...paused, paused_reason: "restored" } }), now)[0])
    .toBe("Database vừa được khôi phục. Kiểm tra bản này có đúng là bản nên dùng không, rồi bấm Chạy tiếp.");
  const trial = release({ version: "1.2.0", stage: "trial", paused_at: "2027-01-14T07:00:00Z" });
  expect(rolloutLines(rollout({ trial }), now)).toContain("1.2.0 đang tạm dừng ở nhóm thử: Máy thử chưa nhận thì không nhận thêm.");
});

it("nút Quay lại nói vì sao đang tắt, và đường Sự kiện lọc từ lúc bản ra mọi Máy", () => {
  const previous = release({ version: "1.0.0", stage: "previous" });
  expect(returnBlockedText({ previous: null })).toBe("Chưa có bản trước. Muốn chặn Máy chưa nhận thì bấm Tạm dừng.");
  expect(returnBlockedText({ previous: { ...previous, available: false } })).toBe("Gói 1.0.0 không còn trong kho nên chưa quay lại được. Nhập lại tệp.");
  expect(returnBlockedText({ previous })).toBeNull();
  expect(quarantineEventsPath({ released_at: "2027-01-14T06:52:00Z" })).toBe("/events?class_uid=7002&from=2027-01-14T06%3A52%3A00.000Z");
});

it("trạng thái của một phiên bản theo lần phát hành đang mở, rồi theo dấu lỗi trong lịch sử", () => {
  const state = rollout({ trial: release({ version: "1.2.0", stage: "trial" }), previous: release({ version: "1.0.0", stage: "previous" }) });
  const history = [release({ version: "0.9.0", stage: "ended", bad: true, ended_reason: "dropped" })];
  expect(["1.2.0", "1.1.0", "1.0.0", "0.9.0", "1.3.0"].map((version) => versionStateText(version, state, history)))
    .toEqual(["Đang thử", "Đang phát hành", "Bản trước", "Đã đánh dấu lỗi", "Trong kho"]);
  expect(releaseStageText(release({ paused_at: "2027-01-14T07:00:00Z" }))).toBe("Đang phát hành, đang tạm dừng");
  expect(releaseStageText(release({ stage: "trial", held_at: "2027-01-14T07:00:00Z" }))).toBe("Bị giữ lại");
  expect(releaseStageText(release({ stage: "ended", ended_reason: "superseded" }))).toBe("Có bản thử khác thay");
});

it("chỉ đưa ra nút phát hành cho bản server sẽ nhận, so phiên bản theo từng số", () => {
  const state = rollout({ released: release({ version: "1.9.0" }), trial: release({ version: "1.10.0", stage: "trial" }) });
  const actions = (version: string, packageState: "available" | "missing" = "available") => releaseActions({ version, state: packageState }, state);
  expect(actions("1.11.0")).toEqual({ release: true, releaseNow: true });
  expect(actions("1.10.0")).toEqual({ release: false, releaseNow: true }); // Đang thử: chỉ Phát hành ngay.
  expect(actions("1.9.0")).toEqual({ release: false, releaseNow: false });
  expect(actions("1.2.0")).toEqual({ release: false, releaseNow: false });
  expect(actions("2.0.0", "missing")).toEqual({ release: false, releaseNow: false });
  expect(releaseActions({ version: "0.0.1", state: "available" }, rollout({ released: null }))).toEqual({ release: true, releaseNow: true });
});

it("câu hỏi lại, câu từ chối và lý do lỗi", () => {
  const bad = release({ version: "1.2.0", stage: "ended", bad: true, ended_at: "2027-01-14T07:05:00Z", ended_note: "bắt nhầm phần mềm kế toán" });
  expect(markedBadText("1.2.0", [bad], now)).toMatch(/^1\.2\.0 từng bị đánh dấu lỗi lúc \d{2}:\d{2} 14\/01: bắt nhầm phần mềm kế toán\. Vẫn phát hành\?$/);
  expect(markedBadText("1.3.0", [bad], now)).toBe("1.3.0 từng bị đánh dấu lỗi. Vẫn phát hành?");
  expect(["ROLLOUT_CHANGED", "CONTENT_UNAVAILABLE", "RELEASE_NOT_NEWER", "TRIAL_GROUP_GONE", "FORBIDDEN"]
    .map((code) => releaseProblemText(new ApiError(code === "FORBIDDEN" ? 403 : 409, code)))).toEqual([
    "Tình hình vừa đổi, xem lại rồi bấm.", "Bộ nhận diện này không còn trong kho gói.",
    "Bản này không cao hơn bản đang phát hành hoặc bản đang thử.", "Nhóm thử đã chọn vừa bị xoá.",
    "Chỉ Administrator có phạm vi toàn bộ nhóm phát hành được bộ nhận diện.",
  ]);
  expect(releaseProblemText(new ApiError(503, "TEMPORARILY_UNAVAILABLE"))).toContain("chưa biết lệnh đã được nhận chưa");
  expect(contentFailureText("storage")).toBe("Máy hết chỗ hoặc không ghi được đĩa");
  expect(contentFailureText("ma_moi")).toBe("ma_moi");
});

it("lý do Phát hành ngay dài 10 tới 500 ký tự trên một dòng", () => {
  const read = (reason: string) => releaseReasonSchema.safeParse({ reason });
  expect(read("   sửa gấp lỗi bắt nhầm  ").data).toEqual({ reason: "sửa gấp lỗi bắt nhầm" });
  for (const wrong of ["ngắn quá", "a".repeat(501), "dòng một của lý do\ndòng hai"]) expect(read(wrong).success).toBe(false);
});

it("đọc được thân của API Gateway, và trường bộ nhận diện của Máy khi server chưa gửi", () => {
  expect(rolloutSchema.parse(rollout()).released?.version).toBe("1.1.0");
  expect(contentLoadPageSchema.parse({ items: [], next_cursor: null, outside_scope: 3 }).outside_scope).toBe(3);
  const machine = {
    machine_id: "5d2f8b34-7c1a-4e96-b0d3-000000000001", identity_status: "verified", hostname: "KT-01",
    group_id: "e0b8d3dd-70af-43d1-a947-2e649ff431fa", agent_id: null, agent_version: "", connection: null, lifecycle: "uninstalled",
    last_seen_at: null, policy_state: null, policy_slow: false,
  };
  const read = (change: object) => machineListSchema.parse({ items: [{ ...machine, ...change }], next_cursor: null }).items[0]?.content;
  expect(read({})).toBeNull();
  for (const state of Object.keys(contentStateLabels)) {
    const content = { version: null, state, expected: null, failure: null, detail: null, overdue: false, in_trial: false, reported_at: null };
    expect(read({ content })?.state).toBe(state);
  }
});
