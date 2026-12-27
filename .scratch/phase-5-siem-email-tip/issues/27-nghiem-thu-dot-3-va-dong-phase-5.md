# 27: Nghiệm thu Đợt 3 và đóng Phase 5

**What to build:** Cả Phase 5 chạy được trên lab từ đầu tới cuối, nâng cấp được từ cuối Phase 4, và có bản hướng dẫn đọc. Xem [spec Phase 5](../spec.md), mục Testing Decisions và ngưỡng Q40.

**Blocked by:** [18 · Nghiệm thu Đợt 2](18-nghiem-thu-dot-2.md), [24 · IoC đã thu hồi không tự sống lại](24-ioc-da-thu-hoi-khong-tu-song-lai.md), [25 · Nguồn lớn không chiếm hết chỗ](25-nguon-lon-khong-chiem-het-cho.md), [26 · Tắt, xoá nguồn và biết nguồn hỏng](26-tat-xoa-nguon-va-biet-nguon-hong.md)

**Status:** ready-for-agent

- [ ] `make lab-smoke` có ca nguồn TAXII giả lập đưa IoC về và KT-05 ra cảnh báo.
- [ ] `make lab-console` có ca nhập tệp STIX, khai nguồn, kéo thử, bật, xác nhận bản kéo, tắt, xoá, và quyền của ba vai trò.
- [ ] `make lab-upgrade` nâng thẳng từ cuối Phase 4 có dữ liệu: mọi tích hợp ở trạng thái chưa khai; luật, cảnh báo và danh sách IoC cũ vẫn chạy. Đã thử đường lùi.
- [ ] Tám ngưỡng Q40 đo lại trên bản cuối. Không đạt thì báo số thật cho người dùng quyết, không tự nới.
- [ ] Mọi dòng ở bảng Ca bắt buộc trong spec có bằng chứng.
- [ ] Đã chạy quy trình khôi phục PostgreSQL của Integration Service, Alert Management và Detection engine với đủ SIEM, email và nguồn IoC.
- [ ] 04.3 mục 9.10, 9.11, 9.12 và 11.7 cập nhật dòng `Hiện trạng`, và sơ đồ nếu có khung nét đứt thành thật. [06.17](../../../docs/06-thiet-ke-chi-tiet/17-ioc.md) và [danh mục LLD](../../../docs/06-thiet-ke-chi-tiet/README.md) sửa theo mã.
- [ ] Việc 5.3 của kế hoạch ghi "chưa chứng minh" và chuyển sang việc 7.4 (Q1).
- [ ] Code review cả đợt theo `CODING_STANDARDS.md`; điểm phát hiện được sửa hoặc ghi lý do.
- [ ] Có bản tóm tắt và hướng dẫn đọc Phase 5 theo `docs/agents/phase-guide.md`, liên kết từ `README.md`.
- [ ] `make check` đạt.
