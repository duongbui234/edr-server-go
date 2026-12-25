import { describe, expect, it } from "vitest";
import { rangeLabel, rangeSeconds, savedFilters, savedListSchema } from "./saved";

const now = Date.parse("2026-12-24T08:00:00.000Z");
const saved = {
  query_id: "0b6c7a2e-5b8e-4f61-9a43-1c2d3e4f5a6b", owner_name: "an", mine: true, name: "Đăng nhập lỗi",
  query: "status_id = 2 | stats count by user.name", range_seconds: 3600, time_basis: "event" as const,
  shared: false, version: 1, updated_at: "2026-12-24T07:00:00.000Z",
};

describe("truy vấn đã lưu", () => {
  it("mở truy vấn thì tính khoảng giờ lùi từ lúc mở và bỏ bộ lọc cũ", () => {
    expect(savedFilters(saved, now).toString()).toBe(new URLSearchParams({
      q: saved.query, from: "2026-12-24T07:00:00.000Z", to: "2026-12-24T08:00:00.000Z",
    }).toString());
    expect(savedFilters({ ...saved, time_basis: "received" }, now).get("time_basis")).toBe("received");
  });

  it("lấy độ dài khoảng đang xem, trong giới hạn lưu được", () => {
    const range = (values: Record<string, string>) => rangeSeconds(new URLSearchParams(values), now);
    expect(range({})).toBe(86_400); // Mặc định của trang: 24 giờ.
    expect(range({ from: "2026-12-24T06:00:00.000Z" })).toBe(7_200);
    expect(range({ to: "2026-12-20T00:00:00.000Z" })).toBe(86_400);
    expect(range({ from: "2026-12-24T07:59:59.000Z" })).toBe(60);
    expect(range({ from: "2026-01-01T00:00:00.000Z" })).toBe(30 * 86_400);
    expect(range({ from: "sai" })).toBe(86_400); // URL sửa tay: server từ chối lượt tìm, không lưu số rác.
  });

  it("ghi khoảng giờ bằng đơn vị lớn nhất chia hết", () => {
    expect([60, 90, 5_400, 86_400, 604_800, 2_592_000].map(rangeLabel))
      .toEqual(["1 phút", "90 giây", "90 phút", "24 giờ", "7 ngày", "30 ngày"]);
  });

  it("từ chối truy vấn thiếu trường", () => {
    expect(savedListSchema.safeParse({ items: [saved], truncated: false }).success).toBe(true);
    const { mine: _, ...broken } = saved;
    expect(savedListSchema.safeParse({ items: [broken], truncated: false }).success).toBe(false);
  });
});
