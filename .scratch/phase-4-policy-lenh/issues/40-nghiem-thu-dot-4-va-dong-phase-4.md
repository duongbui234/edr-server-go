# 40: Nghiệm thu Đợt 4 và đóng Phase 4

**What to build:** Cả Phase 4 chạy được trên lab từ đầu tới cuối, nâng cấp được từ cuối Phase 3, và có bản hướng dẫn đọc. Xem [spec Phase 4](../spec.md), mục Testing Decisions và ngưỡng Q32.

**Blocked by:** [33 · Nghiệm thu Đợt 3](33-nghiem-thu-dot-3.md), [36 · Cài lại trên Máy đã huỷ đăng ký](36-cai-lai-tren-may-da-huy-dang-ky.md), [38 · Biết Máy đã gỡ hay chưa](38-biet-may-da-go-hay-chua.md), [39 · Cấp lại bí mật mã gỡ](39-cap-lai-bi-mat-ma-go.md)

**Status:** ready-for-agent

- [ ] `make lab-smoke` có ca huỷ đăng ký, lấy mã gỡ và gỡ.
- [ ] `make lab-console` có ca huỷ đăng ký, mã gỡ chỉ hiện một lần, cấp lại bí mật, và quyền của ba vai trò.
- [ ] `make lab-upgrade` nâng thẳng từ cuối Phase 3 có dữ liệu: nhóm nằm dưới nhóm gốc, không Máy nào đổi hành vi, luật và cảnh báo vẫn chạy.
- [ ] Bốn ngưỡng Q32 đo lại trên bản cuối và đều đạt.
- [ ] Mọi dòng ở bảng Ca bắt buộc của spec có bằng chứng.
- [ ] Đã chạy quy trình khôi phục PostgreSQL của Agent Management với đủ lệnh, policy, ngoại lệ và mã gỡ.
- [ ] 04.3 mục 9.3, 9.4, 9.7 và 9.12 cập nhật dòng `Hiện trạng`, và sơ đồ nếu có khung nét đứt thành thật. 06.11 việc mở 7 và 8 đã đóng.
- [ ] Code review cả đợt theo `CODING_STANDARDS.md`; điểm phát hiện được sửa hoặc ghi lý do.
- [ ] Có bản tóm tắt và hướng dẫn đọc Phase 4 theo `docs/agents/phase-guide.md`, liên kết từ `README.md`.
- [ ] `make check` đạt.

## Kết quả nghiệm thu, 26/12/2026

@@BANG@@

**Ca bắt buộc của Đợt 4** ở [spec](../spec.md):

| Ca | Bằng chứng |
| --- | --- |
| Huỷ đăng ký khi Máy tắt, rồi nối lại | `TestUnenrolledAgentCleansUp` đi qua Agent Management, Gateway và Agent giả lập; `lab-smoke` với KT-09 |
| Huỷ đăng ký, thu hồi khẩn cấp khi kiểm toán hỏng | `TestUnenrollNeedsAudit`, `TestRevocationDropsWaitingSecret`, và các bài thu hồi khẩn cấp có từ Phase 1 |
| Mã gỡ hết hạn, của Agent khác, bị sửa giờ | `uninstallcodecontract` (unit và fuzz), `TestMalformedAndExpiredCodesDoNotCount` |
| Lùi đồng hồ Máy, dùng mã đã hết hạn khi còn mạng | Hai nửa: `TestClockSetBackRevivesOldCode` ở Agent, `TestUninstallReportVerdicts` ở server. Chưa có bài đi liền một mạch trên lab, vì hạn ngắn nhất của mã là 1 giờ |
| Tìm bí mật và mã gỡ trong log, bus, kiểm toán | `TestUninstallCodeNeverLeaves`; `lab-smoke` tìm trong log mọi container và của Agent, mọi topic, bản dump của hai database |
| Read-only và SOC Analyst gọi thẳng API | `phase4.spec.ts` trên lab; bài của API Gateway |
| Nâng cấp lab cuối Phase 3 có dữ liệu | `lab-upgrade-phase4-dot1.sh` |

Ca của Đợt 1–3 nằm ở biên bản của [ticket 12](12-nghiem-thu-dot-1.md), [ticket 25](25-nghiem-thu-dot-2.md) và [ticket 33](33-nghiem-thu-dot-3.md); các bài đó chạy lại trên bản này cùng CI.

**Khôi phục PostgreSQL của Agent Management** chạy trong `lab-smoke` khi database đang có lệnh Chờ gửi, policy của nhóm, hai danh sách, ngoại lệ tệp, mã gỡ đã cấp và bản cài đã huỷ. Tin gỡ đọc lại từ topic không sinh cảnh báo thứ hai; mã mất hồ sơ thành "chưa đối chiếu được"; Máy đã đổi bí mật sau bản sao thì báo mất và cấp lại được.

**Review cả đợt** (ba agent: Agent Management; Agent Gateway, Agent giả lập và script lab; API Gateway, Console và tài liệu), theo `CODING_STANDARDS.md` và LLD 9.7. Một lỗi nặng là hai ca lab của Phase 1 còn chờ câu chữ cũ. Đã sửa, đáng kể nhất, đều kèm bài thử:

- Mất khoá mã hoá khi đang có bí mật chờ giao thì Cấp lại luôn báo thành công mà Agent không bao giờ nhận được.
- Trang không nói được mã đã dùng hết hạn từ lúc nào và lần khôi phục nào làm mất hồ sơ, dù thiết kế đòi.
- Ở Agent giả lập, mở sẵn nhiều lệnh gỡ thì vượt được khoá 15 phút, và hai tiến trình cùng gỡ có thể làm mất tin gỡ hoặc xoá nhầm bản cài mới. Agent thật cũng phải theo quy tắc mới ở LLD 9.7 mục 4.3 và 5.1.
- Bấm hai lần thật nhanh ở hộp Lấy mã gỡ thì cấp hai mã.
- Máy gỡ xong lúc người trực đang mở ngăn thì ngăn đóng mà không chỉ chỗ tìm lại.
- Chưa có bài đua cho các đường kết thúc bản cài. `TestLifecycleOperationsRace` chạy tám đường cùng lúc, và đỏ khi đảo thứ tự khoá.

Để lại, chưa sửa:

1. Bấm Cấp lại đúng lúc tin gỡ đã tới bus mà chưa được áp thì lần gỡ hợp lệ đó thành mức Cao. Sai về phía báo động, và chỉ trong vài giây (LLD 9.7 mục 11).
2. Chưa có bài riêng cho việc giữ `CommitUplink` lại tới khi server áp xong tin gỡ, và cho từng dịch vụ dừng đúng lúc đang gỡ.
3. Bản cài đã gỡ vẫn có nút **Lấy mã gỡ**, vì LLD 9.7 mục 4.4 cho phép.
