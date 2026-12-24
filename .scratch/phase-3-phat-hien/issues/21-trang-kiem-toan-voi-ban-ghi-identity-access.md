# 21: Trang Kiểm toán với bản ghi của Identity & Access

**What to build:** Administrator mở trang **Kiểm toán**, lọc theo người, hành động, đối tượng, nơi ghi, thời gian và kết quả, thấy các thao tác của Identity & Access, gồm cả thao tác bị từ chối. Ticket này dựng kho gom, đường đọc và trang; các nơi ghi khác vào sau. Xem [spec Phase 3](../spec.md), nhu cầu 64–66 và 70, và [06.23](../../../docs/06-thiet-ke-chi-tiet/23-danh-tinh-va-quan-tri.md) mục 8.6, 8.7.

**Blocked by:** Không

**Status:** resolved

- [x] Tài liệu ở 06.23 mục 8.11 đã sửa trước khi viết mã.
- [x] Kho gom `audit_archive` và trigger của Identity & Access; bản ghi có trước nâng cấp có trong kho, mỗi ID một dòng.
- [x] Role runtime chỉ thêm và đọc được kho gom; sửa và xoá bị từ chối.
- [x] `GET /api/v1/audit` lọc đủ bảy điều kiện, `actor` nhận ID hoặc tên đăng nhập, phân trang bằng cursor giữ khoảng giờ.
- [x] Mỗi lượt xem ghi `audit.read` kèm bộ lọc và số dòng; ghi lỗi thì 503, không trả dòng nào.
- [x] SOC Analyst và Read-only nhận 403, có `access_denied`; mở thẳng `/audit` thấy "Bạn không có quyền truy cập trang này.".
- [x] Trang hiện mới nhất trước, mở được `details`, bộ lọc nằm trên URL, có nút **Tải thêm**.

## Comments

**24/12/2026** Chờ người dùng duyệt 06.23 mục 8. Duyệt xong đổi `Status` sang `ready-for-agent`.

**24/12/2026** **Đã chốt** (người dùng, 24/12/2026): duyệt 06.23 mục 8, bắt đầu viết mã.

**24/12/2026** Đã làm xong, merge vào `phase3/dot-4`.

| Tiêu chí | Bằng chứng |
| --- | --- |
| Tài liệu sửa trước khi viết mã | Commit duyệt mục 8 trên `phase3/dot-4` |
| Kho gom, trigger, bản ghi trước nâng cấp | migration `00005`, `00006`; `TestAuditArchiveReceivesRecordsFromBeforeUpgrade` |
| Role runtime chỉ thêm và đọc | `TestAuditArchiveIsAppendOnlyForRuntime` |
| Bảy điều kiện lọc, cursor giữ khoảng giờ | `TestAuditSearchFiltersAndPages`, `TestAuditSearchKeepsFutureRecordsWithoutUpperBound` |
| Ghi `audit.read`, lỗi ghi thì 503 | `TestAuditViewIsRecordedOrRefused` |
| Vai trò khác nhận 403 và thấy lời từ chối | `TestAuditSearchShowsIdentityRecordsToAdministrator`, `audit.spec.ts` hai ca "mở thẳng /audit" |
| Trang: mới nhất trước, `details`, bộ lọc trên URL, **Tải thêm** | `audit.spec.ts`, `src/audit/*.test.ts` |

Hai chi tiết thêm khi làm, **đề xuất của người viết, chưa chốt** (06.23 mục 8.7): một trang dừng trước `limit` khi `details` quá 2 MiB; `action`, `object_type`, `service` chỉ nhận `[a-z0-9_.-]`. Ngoài ticket: dưới 1536px, thanh đầu trang của Administrator ẩn chữ vai trò cạnh ảnh tài khoản, để tám mục điều hướng nằm trên một dòng.
