# 27: Loại trừ quét cho nhóm

**What to build:** Administrator cho Agent bỏ qua một thư mục, một tệp hoặc một SHA-256 khi quét. Danh sách của nhóm cha cộng với danh sách của nhóm con. Xem [spec Phase 4](../spec.md), nhu cầu 53, 57, 58, 60–62.

**Blocked by:** [25 · Nghiệm thu Đợt 2](25-nghiem-thu-dot-2.md), [26 · LLD loại trừ quét, chặn ứng dụng và tệp cách ly](26-lld-loai-tru-chan-ung-dung-cach-ly.md)

**Status:** ready-for-agent

- [ ] Agent không báo phát hiện với tệp đã loại trừ, và vẫn báo với tệp cùng nội dung nằm ngoài đường dẫn loại trừ.
- [ ] `C:\`, `C:\*`, đường dẫn tương đối và mục thiếu ghi chú bị từ chối; policy giữ nguyên.
- [ ] Lưu làm một Máy có hơn 500 mục sau khi cộng dồn thì bị từ chối, nêu nhóm nào vượt.
- [ ] Dời nhóm làm vượt 500 mục cũng bị từ chối. Trần xét ở mọi nhóm, kể cả nhóm chưa có Máy, nên chuyển Máy không bao giờ vượt (LLD 9.4 mục 4.2).
- [ ] Console phân biệt mục của nhóm này với mục kế thừa. Khoá, lịch sử và quay về dùng được cho mục này.
- [ ] Agent báo lỗi mục loại trừ thì lịch quét vẫn lên bản mới, và Console chỉ ra đúng mục lỗi.
