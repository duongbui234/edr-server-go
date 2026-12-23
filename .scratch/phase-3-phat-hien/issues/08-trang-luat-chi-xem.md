# 08: Trang Luật: xem hệ thống đang canh những gì

**What to build:** Mọi vai trò mở trang Luật và thấy từng luật cùng chế độ, lần chạy cuối, số lần khớp và lỗi. Xem [spec Phase 3](../spec.md), nhu cầu 27 và 42, và [06.16](../../../docs/06-thiet-ke-chi-tiet/16-detection-engine-va-luat.md) mục 3.2, 10.

**Blocked by:** [03 · `certutil -urlcache` trên KT-05 thành một cảnh báo](03-certutil-thanh-canh-bao.md)

**Status:** resolved

- [x] Detection engine dùng hai cặp khoá nội bộ riêng: một để gọi service khác, một để nhận lời gọi (người dùng, 23/12/2026; [06.16](../../../docs/06-thiet-ke-chi-tiet/16-detection-engine-va-luat.md), việc mở 12). Khoá phía nhận không dùng được để gọi Agent Management.
- [x] Trang hiện luật tạo sẵn và luật hệ thống, kèm truy vấn, phiên bản, cách gộp và mức độ.
- [x] Luật đang lỗi hoặc quét chậm nhìn ra ngay, không lẫn với luật đang chạy tốt.
- [x] Chỉ API Gateway gọi được API này của Detection engine; service khác bị từ chối.
- [x] Từ cảnh báo mở được luật đã sinh ra nó.

## Comments

**23/12/2026.** Đủ các tầng: cặp khoá nhận lời gọi trong `internal-ca-init`, RPC `ListRules` và `GetRule` trên gRPC mTLS của Detection engine, `GET /api/v1/rules` và `GET /api/v1/rules/{rule_id}` với hành động `rules.read`, trang `/rules` chỉ đọc và liên kết "Mở luật này" ở chi tiết cảnh báo.

Bằng chứng (`-race`, PostgreSQL, ClickHouse, Redpanda thật; trang chạy bằng Playwright với API giả):

- Hai cặp khoá: `TestDetectionEngineServerPairCannotCallAgentManagement` (cặp nhận lời gọi bị Agent Management từ chối), `TestProvisionInternalCAAddsServerPairToExistingVolume` (volume đã có cặp cũ nhận thêm cặp mới, cặp cũ giữ nguyên), `TestEngineServesRulesToAPIGateway` (dịch vụ chạy thật với cả hai cặp), `TestObserveExpiryReportsTheEarliestCertificate`.
- Luật tạo sẵn và luật hệ thống kèm truy vấn, phiên bản, cách gộp, mức độ: `TestListRulesShowsEveryRuleWithItsContent`, `TestGetRuleReturnsEveryVersion`, `TestRulesJSON`, `rules.spec.ts`. Server chưa tạo luật hệ thống nào (ticket 14 và 15), nên ca kiểm tự chèn một luật nguồn `system`.
- Lỗi và chậm nhìn ra ngay: `TestListRulesShowsHowARuleIsRunning` (chạy tốt, lỗi, chậm lịch, tạm dừng, Nháp, khoảng trống), `rules.spec.ts` (hai loại đứng đầu, có nhãn, có dòng đếm, không mang nhãn "Bình thường").
- Chỉ API Gateway gọi được: `TestRPCPolicyAllowsAPIGatewayOnEveryMethod`, `TestOnlyAPIGatewayReadsRules`. Cả ba vai trò xem được: `TestEveryRoleMayReadRules`.
- Từ cảnh báo mở được luật: `rules.spec.ts`, ca "từ cảnh báo mở được luật đã sinh ra nó".

**Chờ CI chạy lab**, chưa chạy lab nào trên máy này; phần mới mới được kiểm bằng `tsc` và `bash -n`:

- `make lab-smoke`: chứng chỉ nhận lời gọi có trong volume; API luật trả luật mẫu `certutil` đang bật, không lỗi, không chậm.
- `make lab-upgrade`: volume nâng từ bản trước có thêm cặp khoá thứ hai.
- `make lab-console`, `phase3.spec.ts`: mở luật từ cảnh báo `certutil`; Read-only xem được trang Luật.

**Đề xuất của người viết, chưa chốt** (06.16 dòng thay đổi ngày 23/12/2026): `RuleHealth.behind` do server tính; cặp khoá thứ hai ở thư mục con `server/`; cảnh báo "Hệ thống" không có liên kết tới luật. Câu hỏi còn mở về luật đã xoá và cảnh báo hệ thống ở 06.16 việc mở 16.
