import { describe, expect, it } from "vitest";
import { ApiError } from "../api";
import { exportBody, exportErrorMessage, exportFailureMessage, exportListSchema } from "./exports";

const job = {
  job_id: "7a1f3c52-9d84-4b6e-a1c5-0e2f8b7d6a91", query: "status_id = 2", from: "2026-12-24T07:00:00.000Z",
  to: "2026-12-24T08:00:00.000Z", time_basis: "event", format: "csv", state: "queued", row_count: 0,
  created_at: "2026-12-24T08:00:01.000Z",
};
const agentID = "7dcff4ce-88bf-463e-8482-e9bf56ed7af1";

describe("xuất tệp", () => {
  it("gửi đúng câu đang xem đã ghép bộ lọc, cùng khoảng giờ và mốc thời gian", () => {
    const params = new URLSearchParams({
      q: "status_id = 1 OR status_id = 2", agent_id: agentID, class_uid: "3002", time_basis: "received",
      from: "2026-12-24T07:00:00.000Z", to: "2026-12-24T08:00:00.000Z", machine_id: "x",
    });
    expect(exportBody(params, "jsonl")).toEqual({
      query: `(status_id = 1 OR status_id = 2) edr.agent_id=${agentID} class_uid=3002`, format: "jsonl",
      time_basis: "received", from: "2026-12-24T07:00:00.000Z", to: "2026-12-24T08:00:00.000Z",
    });
    // Câu truy vấn không diễn đạt được nhóm và nhóm con, nên nhóm đi riêng.
    expect(exportBody(new URLSearchParams({ group_id: agentID }), "csv")).toEqual({ query: "", format: "csv", group_id: agentID });
    // Không có bộ lọc thì để server chốt khoảng mặc định, như lượt tìm.
    expect(exportBody(new URLSearchParams(), "csv")).toEqual({ query: "", format: "csv" });
  });

  it("đọc việc đã xong và việc hỏng; từ chối trạng thái lạ", () => {
    const done = { ...job, state: "done", row_count: 12, expires_at: "2026-12-25T08:00:00.000Z" };
    const failed = { ...job, state: "failed", reason: "EXPORT_TOO_LARGE", expires_at: "2026-12-25T08:00:00.000Z" };
    expect(exportListSchema.parse({ items: [job, done, failed] }).items).toHaveLength(3);
    expect(exportListSchema.safeParse({ items: [{ ...job, state: "xong" }] }).success).toBe(false);
    // group_id là null khi không lọc theo nhóm, và vắng ở việc của server bản cũ.
    const groups = [{ ...job, group_id: agentID }, { ...job, group_id: null }, job];
    expect(exportListSchema.parse({ items: groups }).items.map((item) => item.group_id)).toEqual([agentID, null, undefined]);
  });

  it("mỗi lý do hỏng có một câu nói phải làm gì tiếp", () => {
    expect(exportFailureMessage("EXPORT_TOO_LARGE")).toContain("100.000");
    expect(exportFailureMessage("EXPORT_UNAVAILABLE")).toContain("xuất lại");
    expect(exportFailureMessage("EXPORT_FAILED")).toContain("người quản trị");
    expect(exportFailureMessage("EXPORT_TIMEOUT")).toContain("30 phút");
    expect(exportFailureMessage("EXPORT_STALE")).toContain("bị chặn");
    expect(exportFailureMessage("EXPORT_STORAGE_FULL")).toContain("đầy");
    expect(exportFailureMessage("EXPORT_SCOPE_CHANGED")).toContain("hẹp hơn");
    for (const reason of ["EXPORT_TIMEOUT", "EXPORT_STALE", "EXPORT_STORAGE_FULL", "EXPORT_SCOPE_CHANGED"]) {
      expect(exportFailureMessage(reason), reason).toContain("xuất lại");
    }
    expect(exportFailureMessage("LY_DO_MOI")).toBe("Việc xuất hỏng. Hãy xuất lại.");
  });

  it("nói rõ vì sao chưa tạo được việc", () => {
    expect(exportErrorMessage(new ApiError(409, "EXPORT_IN_PROGRESS"))).toContain("chưa xong");
    expect(exportErrorMessage(new ApiError(503, "EXPORT_STORAGE_FULL"))).toContain("Xoá tệp");
    expect(exportErrorMessage(new ApiError(403, "FORBIDDEN"))).toBe("Bạn không có quyền thực hiện thao tác này.");
  });
});
