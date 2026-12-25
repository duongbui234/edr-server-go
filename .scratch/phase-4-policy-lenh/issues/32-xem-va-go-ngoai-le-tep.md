# 32: Xem và gỡ ngoại lệ tệp

**What to build:** SOC Analyst xem các ngoại lệ tệp của một Máy, ai tạo và khi nào, và gỡ một ngoại lệ khi biết tệp là xấu. Xem [spec Phase 4](../spec.md), nhu cầu 67–69.

**Blocked by:** [28 · Chặn ứng dụng cho nhóm](28-chan-ung-dung-cho-nhom.md), [31 · Khôi phục tệp bị cách ly nhầm](31-khoi-phuc-tep-bi-cach-ly-nham.md)

**Status:** ready-for-agent

- [ ] Gỡ ngoại lệ rồi quét lại: Agent cách ly tệp. Máy đang tắt thì nhận khi bật lại.
- [ ] Tệp có ngoại lệ vẫn không chạy được nếu đang bị chặn ứng dụng.
- [ ] Chuyển Máy sang nhóm khác thì ngoại lệ còn. Cài lại Agent thì ngoại lệ không theo sang bản cài mới.
- [ ] Mỗi lần gỡ có bản ghi kiểm toán. Read-only xem được, không gỡ được.
