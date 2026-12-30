# 35: Nâng cấp từ cuối Phase 5 và khôi phục database

**What to build:** Lab dựng từ cuối Phase 5 có dữ liệu và Agent bản cũ đang nối nâng được lên bản này, và quay lui được. Khôi phục database của từng service mới thì mọi thứ khớp lại. Xem [spec Phase 6](../spec.md), ca bắt buộc phần Chung.

**Blocked by:** [05 · Đứt giữa chừng không để lại gói dở](05-dut-giua-chung-khong-de-lai-goi-do.md), [06 · Gỡ khoá bị lộ](06-go-khoa-bi-lo.md), [13 · Server tự ngừng một phiên bản lỗi](13-tu-ngung-phien-ban-loi.md), [14 · Hạ phiên bản chỉ khi có xác nhận](14-ha-phien-ban-co-xac-nhan.md), [19 · Tạm dừng và quay lại bản trước](19-tam-dung-va-quay-lai-ban-truoc.md), [20 · Biết lớp bảo vệ trên Máy có đang bật không](20-tinh-trang-lop-bao-ve.md), [23 · Phiên bản mới của gói giữ nguyên cách luật đang chạy](23-phien-ban-moi-cua-goi-luat.md), [24 · Trang Luật theo gói, nhân bản và gỡ gói](24-trang-luat-theo-goi.md), [33 · Bốn mẫu báo cáo còn lại](33-bon-mau-bao-cao-con-lai.md), [34 · Xoá báo cáo và giới hạn người xem](34-xoa-bao-cao-va-pham-vi-xem.md)

**Status:** ready-for-agent

Phần gói luật: [06.16](../../../docs/06-thiet-ke-chi-tiet/16-detection-engine-va-luat.md) mục 26, 27 và ca G18 ở mục 28.

- [ ] `make lab-upgrade` nâng theo đúng thứ tự trong các LLD: mọi thứ cũ vẫn chạy ở từng bước. Agent cũ hiện "Agent chưa hỗ trợ" và "Chưa biết".
- [ ] Đã thử đường lùi. Khôi phục Agent Management trong lúc đang lùi rồi nâng lại: mọi việc nâng cấp Agent vẫn bị khoá (06.21 mục 10.1).
- [ ] `scripts/lab-restore.sh` có Update Service và Report Service. Khôi phục từng database: kho gói khớp lại, không Máy nào tự hạ phiên bản, bộ nhận diện không lùi.
- [ ] Khôi phục Agent Management xong thì mọi việc nâng cấp Agent bị khoá tới khi Administrator mở (Q37, [06.21 mục 10.1](../../../docs/06-thiet-ke-chi-tiet/21-nang-cap-agent.md#101-khoá-nâng-cấp-sau-khi-khôi-phục-database)). Khôi phục về lúc đích còn cao hơn: Máy vừa hạ đứng yên trong lúc khoá; sửa lại đích rồi mở thì không Máy nào lên, không sửa mà mở thì Máy lên lại, không Máy nào bị ghi Lỗi. Khôi phục database của dịch vụ khác thì không khoá.
- [ ] Hướng dẫn khôi phục có bước xem lại đích và mở khoá ở trang Gói cập nhật, sau khi dịch vụ chạy lại.
- [ ] Hai service mới có trong phần giám sát, sao lưu và danh sách kiểm sức khoẻ của lab.
- [ ] Khôi phục Detection engine về trước lúc nhận, áp dụng, gỡ gói luật, và gỡ khoá: đúng bốn dòng cuối ở 06.16 mục 26. Quy trình khôi phục nhắc chờ Update Service báo xong rồi mới áp dụng gói.
- [ ] Lùi bản khi đang có hơn 2.700 luật: API Gateway lùi trước Detection engine, trang Luật cũ vẫn mở được, nâng lại rồi áp dụng gói vẫn được.

## Comments

**Từ ticket 24 (30/12/2026).** Chưa chạy trên lab, vì lab đang được dùng cho việc khác:

- Ca G19 (06.16 mục 28) và một lượt gỡ gói luật trên lab; `scripts/lab-smoke.sh` chưa có bước nào về gói luật.
- `lab-smoke`, `lab-console`, `lab-upgrade` sau khi gộp ticket 24.
- Thứ tự nâng: Detection engine, rồi API Gateway và Web Console; lùi thì ngược lại (06.16 mục 27). Trang Luật mới đọc số luật lỗi từ các trường mà Detection engine bản cũ không gửi.
