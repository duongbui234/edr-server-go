# 14: Detection engine tự báo khi việc phát hiện gặp sự cố

**What to build:** SOC Analyst được báo khi hệ thống đang không canh đủ, thay vì hiểu nhầm im lặng là an toàn. Xem [spec Phase 3](../spec.md), nhu cầu 47 và 51, và [06.16](../../../docs/06-thiet-ke-chi-tiet/16-detection-engine-va-luat.md) mục 8.3.

**Blocked by:** [13 · Chịu được tấn công dồn dập](13-chiu-tan-cong-don-dap.md)

**Status:** ready-for-agent

- [ ] Có cảnh báo khi: luật lỗi tới mức bỏ lát, luật đọc chưa đủ hoặc chạm trần ngày, luật quét chậm, đồng hồ kho lùi, không lấy được phạm vi chặn quá 5 phút, dữ liệu hết hạn trước khi quét.
- [ ] Mỗi tình huống gộp theo đối tượng gặp lỗi và chờ 1 giờ giữa hai lần báo.
- [ ] Từ cảnh báo mở được luật đang gặp sự cố.
- [ ] Luật "Tình trạng phát hiện" không tạm dừng và không xoá được.
- [ ] Sự cố hết thì không có bản tin mới.
