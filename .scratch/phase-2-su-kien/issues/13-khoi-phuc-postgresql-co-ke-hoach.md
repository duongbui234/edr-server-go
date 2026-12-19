# 13: Khôi phục PostgreSQL có kế hoạch

**What to build:** Khôi phục PostgreSQL của Agent Management là bảo trì có kế hoạch: lệnh phục hồi lập phạm vi bị chặn sau khôi phục khi dịch vụ còn dừng; nhận và đọc tôn trọng phạm vi; đối soát chỉ thu hẹp phạm vi khi đủ bằng chứng. Xem [spec Phase 2](../spec.md), nhu cầu 22–25; Q50; [ADR 0011](../../../docs/adr/0011-chan-nhan-va-doc-sau-khoi-phuc.md); [06.1](../../../docs/06-thiet-ke-chi-tiet/01-giao-tiep-agent-server.md) mục “Mất dữ liệu giữ chỗ sau khôi phục”.

**Blocked by:** [03 · Đối chiếu mốc khi mở phiên và từ chối hàng đợi đã nghỉ](03-doi-chieu-moc-va-hang-doi-da-nghi.md), [09 · Event Search và API tra cứu sự kiện](09-event-search-va-api-tra-cuu.md), [12 · TLS và phân quyền cho Redpanda và ClickHouse](12-tls-va-phan-quyen-kho.md)

**Status:** ready-for-agent

- [ ] Quy trình lab: dừng Agent Gateway, Agent Management và Event Search; restore; chạy lệnh phục hồi bằng quyền phục hồi riêng khi dịch vụ còn dừng; chỉ khởi động lại khi phạm vi đã được ghi và kiểm.
- [ ] Lệnh phục hồi liệt kê epoch của từng Agent trong topic nguồn, DLQ và ClickHouse bằng danh tính chỉ đọc, đọc thẳng partition, không vào consumer group. Epoch nhận muộn nhất mà bản sao không có thành “chưa xác định”, các epoch còn lại thành “đã nghỉ”.
- [ ] Khoảng chặn cho epoch hiện hành và epoch chưa xác định đi từ mốc trong bản sao + 1 (hoặc 1 khi không có mốc) tới số lớn nhất còn thấy trong ba kho. Không đọc được kho cho một Agent thì chặn mọi epoch của Agent đó từ 1 đến MaxInt64; không đọc được cả một kho thì không mở dịch vụ.
- [ ] Giữ chỗ, xác nhận và khai báo khoảng giao với phạm vi chặn thì rollback và trả `RETRY_LATER`; luồng khác vẫn chạy. Đọc sự kiện loại phạm vi qua `GetUplinkHolds` (ticket 09).
- [ ] Đối soát xác minh nhóm, tên Máy, giờ nhận và fingerprint; dựng lại chỗ giữ, thu hẹp phạm vi và ghi kiểm toán trong cùng giao dịch. Epoch chưa xác định chỉ dựng lại chỗ giữ sau khi Agent mở phiên với epoch đó. Thiếu bằng chứng hoặc bản sao mâu thuẫn thì giữ chặn, kể cả qua khởi động lại.
- [ ] Số đo vận hành: số khoảng đang chặn và tuổi của khoảng lâu nhất.
- [ ] Ca bản sao có mốc 43, kho có 44–47, Máy đã đổi nhóm: không nhóm nào thấy 44–47; gửi lại 44 nhận `RETRY_LATER`; đủ bằng chứng thì chỉ nhóm gốc thấy 44 với tên và ba mốc giờ đúng. Chạy thêm các ca khôi phục của 06.1: epoch B đã nghỉ, C chưa xác định, ảnh đĩa B bị từ chối, C mở phiên thì A nghỉ.
