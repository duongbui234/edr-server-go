# 40: Nghiệm thu Đợt 4 và đóng Phase 4

**What to build:** Cả Phase 4 chạy được trên lab từ đầu tới cuối, nâng cấp được từ cuối Phase 3, và có bản hướng dẫn đọc. Xem [spec Phase 4](../spec.md), mục Testing Decisions và ngưỡng Q32.

**Blocked by:** [33 · Nghiệm thu Đợt 3](33-nghiem-thu-dot-3.md), [36 · Cài lại trên Máy đã huỷ đăng ký](36-cai-lai-tren-may-da-huy-dang-ky.md), [38 · Biết Máy đã gỡ hay chưa](38-biet-may-da-go-hay-chua.md), [39 · Cấp lại bí mật mã gỡ](39-cap-lai-bi-mat-ma-go.md)

**Status:** resolved

- [x] `make lab-smoke` có ca huỷ đăng ký, lấy mã gỡ và gỡ.
- [x] `make lab-console` có ca huỷ đăng ký, mã gỡ chỉ hiện một lần, cấp lại bí mật, và quyền của ba vai trò.
- [x] `make lab-upgrade` nâng thẳng từ cuối Phase 3 có dữ liệu: nhóm nằm dưới nhóm gốc, không Máy nào đổi hành vi, luật và cảnh báo vẫn chạy.
- [x] Bốn ngưỡng Q32 đo lại trên bản cuối và đều đạt.
- [x] Mọi dòng ở bảng Ca bắt buộc của spec có bằng chứng.
- [x] Đã chạy quy trình khôi phục PostgreSQL của Agent Management với đủ lệnh, policy, ngoại lệ và mã gỡ.
- [x] 04.3 mục 9.3, 9.4, 9.7 và 9.12 cập nhật dòng `Hiện trạng`, và sơ đồ nếu có khung nét đứt thành thật. 06.11 việc mở 7 và 8 đã đóng.
- [x] Code review cả đợt theo `CODING_STANDARDS.md`; điểm phát hiện được sửa hoặc ghi lý do.
- [x] Có bản tóm tắt và hướng dẫn đọc Phase 4 theo `docs/agents/phase-guide.md`, liên kết từ `README.md`.
- [x] `make check` đạt.

## Kết quả nghiệm thu, 26/12/2026

Mọi bước của `make check` đạt trên CI của PR #24, commit `25aec34` (16/16 việc). "CI" dưới đây là lượt đó; các bước ghi "trên máy" chạy riêng trên máy của người dùng.

| Bước | Kết quả |
| --- | --- |
| `make check-fast`, `secrets`, `vector-bin-check`, `lab-mtls` | Đạt trên CI |
| `test` | Đạt trên CI. Lượt trước đỏ ở `TestMalformedPolicyStatusKeepsSessionWorking`: bài khác chạy song song tính lại policy đích của cả cây nhóm trên cùng database. Đã tách nhóm và bỏ chạy song song ở các bài đó |
| Console | 310 bài Vitest và 300 bài trình duyệt với API giả đạt, có axe trên nền sáng và tối |
| `lab-smoke` | Đạt cả hai lượt trên máy và trên CI. Có ca cấp lại bí mật, gỡ bằng mã, huỷ đăng ký, cài lại, gỡ sau khi huỷ, và khôi phục database |
| `lab-console` | Đạt trên CI. Trên máy, lượt đủ bộ đạt 22/23 ca, có ca huỷ đăng ký, mã gỡ, cấp lại bí mật và ba vai trò; ca KT-05 của Phase 1 còn chờ câu "thu hồi" cho bản cài bị thay thế, sửa theo `UNENROLLED` rồi chạy riêng thì đạt |
| `lab-upgrade-phase4-dot4.sh` (mới) | Đạt ở lượt hai. Lượt đầu dừng vì câu SQL kiểm trong script sai kiểu. Nâng từ cuối Đợt 3, lùi từng dịch vụ, lên lại, nạp bản sao chụp ở Đợt 3 |
| `lab-upgrade-phase4-dot1.sh` | Đạt. Nâng thẳng từ cuối Phase 3: nhóm nằm dưới nhóm gốc, không Máy nào đổi nhóm hay vòng đời, luật giữ chế độ, cảnh báo cũ còn và luật vẫn ra cảnh báo mới, Máy đăng ký từ Phase 3 gỡ được bằng mã |
| `lab-events` | Đạt trên CI |

**Bốn ngưỡng Q32** trên bản cuối:

| Phép kiểm | Ngưỡng | Đo được |
| --- | --- | --- |
| Bấm quét tới khi Agent online nhận lệnh | p95 ≤ 5 giây | 200/200 lệnh trong 5 giây (`lab-events`) |
| Đổi policy nhóm gốc, 100 Agent online qua hai Gateway, danh sách 500 mục | ≤ 60 giây | Agent cuối cùng báo đã áp sau 1,1–1,3 giây ở bốn lần đổi (`lab-load policy`); Ack p95 151 ms lúc đổi, 117 ms lúc không đổi |
| Mất thông báo trên `agent.downlink` | ≤ 90 giây | 6 giây (`lab-events`); lâu nhất là chờ hết một lượt đối chiếu 60 giây |
| Nhận lại cùng một lệnh khi giết Agent, Gateway, Agent Management | Đúng một lần quét | Đúng một lần: `command_recovery_test.go`, và ca khôi phục database của `lab-events` |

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

**26/12/2026 · đã chốt** (người dùng, 26/12/2026): duyệt cả chín điểm phát sinh khi viết mã, ghi ở dòng Thay đổi "Ticket 35–40" của [LLD 9.7](../../../docs/06-thiet-ke-chi-tiet/09-07-vong-doi-agent.md), và gộp PR #16–#24 vào `main` theo thứ tự.

**26/12/2026** Khi gộp, `lab-console` đỏ một lượt trên CI ở ca huỷ đăng ký (`1f6a0c1`). Lỗi của bài thử: Agent bị cắt thì container dừng, card mạng ảo biến mất, và Chromium huỷ luôn lượt đọc lại của trang. Trang báo mất kết nối và chờ nhịp 30 giây như thiết kế, còn bài thử chỉ đợi 5 giây. Nay bài thử bấm **Làm mới** khi trang đang báo mất kết nối (`afterAgentLeaves` ở `phase4.spec.ts`). Đã chạy trên lab với cả hai lượt đọc lại bị cắt cố ý: đạt.
