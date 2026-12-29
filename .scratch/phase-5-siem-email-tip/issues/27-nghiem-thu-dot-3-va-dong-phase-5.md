# 27: Nghiệm thu Đợt 3 và đóng Phase 5

**What to build:** Cả Phase 5 chạy được trên lab từ đầu tới cuối, nâng cấp được từ cuối Phase 4, và có bản hướng dẫn đọc. Xem [spec Phase 5](../spec.md), mục Testing Decisions và ngưỡng Q40.

**Blocked by:** [18 · Nghiệm thu Đợt 2](18-nghiem-thu-dot-2.md), [24 · IoC đã thu hồi không tự sống lại](24-ioc-da-thu-hoi-khong-tu-song-lai.md), [25 · Nguồn lớn không chiếm hết chỗ](25-nguon-lon-khong-chiem-het-cho.md), [26 · Tắt, xoá nguồn và biết nguồn hỏng](26-tat-xoa-nguon-va-biet-nguon-hong.md)

**Status:** resolved

- [x] `make lab-smoke` có ca nguồn TAXII giả lập đưa IoC về và KT-05 ra cảnh báo.
- [x] `make lab-console` có ca nhập tệp STIX, khai nguồn, kéo thử, bật, xác nhận bản kéo, tắt, xoá, và quyền của ba vai trò.
- [x] `make lab-upgrade` nâng thẳng từ cuối Phase 4 có dữ liệu: mọi tích hợp ở trạng thái chưa khai; luật, cảnh báo và danh sách IoC cũ vẫn chạy. Đã thử đường lùi.
- [x] Tám ngưỡng Q40 đo lại trên bản cuối. Không đạt thì báo số thật cho người dùng quyết, không tự nới.
- [x] Mọi dòng ở bảng Ca bắt buộc trong spec có bằng chứng.
- [x] Đã chạy quy trình khôi phục PostgreSQL của Integration Service, Alert Management và Detection engine với đủ SIEM, email và nguồn IoC.
- [x] 04.3 mục 9.10, 9.11, 9.12 và 11.7 cập nhật dòng `Hiện trạng`, và sơ đồ nếu có khung nét đứt thành thật. [06.17](../../../docs/06-thiet-ke-chi-tiet/17-ioc.md) và [danh mục LLD](../../../docs/06-thiet-ke-chi-tiet/README.md) sửa theo mã.
- [x] Việc 5.3 của kế hoạch ghi "chưa chứng minh" và chuyển sang việc 7.4 (Q1).
- [x] Code review cả đợt theo `CODING_STANDARDS.md`; điểm phát hiện được sửa hoặc ghi lý do.
- [x] Có bản tóm tắt và hướng dẫn đọc Phase 5 theo `docs/agents/phase-guide.md`, liên kết từ `README.md`.
- [x] `make check` đạt.

## Comments

29/12/2026. Đóng cả 11 ô.

**`make check`.** Mọi bước đạt trên mã sản phẩm của `f1d03a4`, nhưng theo nhiều lượt chứ không phải một lượt liền: lab-events vướng cổng 16443 bị project khác trên máy giữ (chạy lại với `EDR_EVENTS_LAB_PORT=26443`), còn lab-siem và lab-upgrade ba lần không kéo được image từ Docker Hub. Không lượt nào trong số này hỏng vì mã. Lượt đầu tiên, trên mã trước đó, đỏ hai test do đua trong chính bài kiểm, sửa ở `f1d03a4`. Sau các lượt đạt chỉ thêm một test tích hợp và sửa tài liệu; `make check-fast` và `test/integration/integrationservice -race` đạt lại.

**Tám ngưỡng Q40**, đo trên lab ở máy 20 nhân. Ngưỡng không đổi, cả tám đạt.

| Phép kiểm | Ngưỡng | Đo được |
| --- | --- | --- |
| Từ topic tới khi bộ nhận đọc đúng dòng CEF | p95 ≤ 5 giây | 600 dòng: p50 2 ms, p95 4 ms, lớn nhất 920 ms (`lab-siem`) |
| Giết bộ nhận hoặc Integration Service giữa 10.000 bản tin | Không thiếu ID | 20.600 ID ở bộ nhận trên 20.600 bản tin đã gửi, 31.800 dòng kể cả trùng (`lab-siem`) |
| Tồn 10.000 bản tin rồi chạy lại | ≤ 5 phút | 14 giây (`lab-siem`) |
| Cảnh báo Nghiêm trọng tới máy chủ thư giả | p95 ≤ 60 giây | 50 thư: p50 28 ms, p95 41 ms, lớn nhất 50 ms (`lab-smoke`). Chỉ đúng trong trần 10 thư gửi ngay mỗi (quy tắc, người nhận) mỗi 10 phút; phần vượt trần chờ cửa sổ gom |
| Giết Alert Management hoặc Integration Service giữa lúc gửi email | Không sót | `TestKilledBetweenStepsLosesNothing`, `TestKilledSenderLosesNothing` |
| Kéo 20.000 IoC tới khi có hiệu lực | ≤ 5 phút | 4,1 giây từ lúc bấm Bật (`lab-ioc`) |
| Ngắt kéo ở một trang bất kỳ | Bản cũ còn nguyên | `TestIocLoopKeepsListAndMarkWhenAPageFails`, `TestKilledIocPullLosesNothing`, `TestIocLoopLosesNothingWhenPostgreSQLStopsMidPull` |
| CA sai, tên máy sai, chứng chỉ hết hạn ở cả ba kết nối | Từ chối, nêu đúng lý do | `TestSendTestNamesEachCertificateProblem`, `TestSmtpTestMailReportsWhy`, `TestSmtpTestMailNamesExpiredAndMisnamedCertificates`, `TestIOCSourceCertificateProblems` |

**Phát hiện không chậm khi nạp 20.000 IoC** (ô còn treo của ticket 25; ngưỡng 10 giây). `lab-ioc`: 6 trong 10 lần chạy vào kho đúng lúc đang giao, p50 937 ms, lớn nhất 1,7 giây (chỉ đo IoC nhập tay). `TestLargeSourceDeliveryDoesNotDelayNewEvents`, máy rảnh (load khoảng 3): luật SOC lớn nhất 1,25 giây, IoC nhập tay 1,65 giây, IoC của nguồn với sự kiện tới sau khi giao xong 1,30 giây, với sự kiện tới trước khi giao xong 9,50 giây (đối chiếu lùi tìm ra, sát ngưỡng). Máy quá tải thì vượt ngưỡng, xem bảng ở ticket 25.

**Code review cả đợt** (`main..59ef063`). Sửa ở `5b26e0a`, `16953e2` và commit đóng ticket này: kéo thử báo đạt cho nguồn mà mọi lượt kéo thật đều hỏng; giao lại hỏng vĩnh viễn không có số đo; `Retry-After` đọc đồng hồ thật; thiếu chú thích; ca TAXII của `lab-smoke` đòi lưu được địa chỉ bị chặn; `lab-ioc` đạt được cả khi không sự kiện nào rơi vào lúc giao; thiếu ca giết Integration Service giữa lượt kéo, PostgreSQL dừng giữa lượt kéo, nguồn treo không làm chậm SIEM và email, và ca 37.000 cạnh 9.000 trên lab; ngày chỉ dấu ghi cứng trong lab sẽ hết hạn tháng 3/2027.

Giữ nguyên, kèm lý do:

- `ioc_source_delete.go` và `ioc_source_decide.go` không dùng `outlive()`: giá trị lấy từ context của yêu cầu còn tín hiệu dừng lấy từ vòng đời service, `outlive()` chỉ nhận một context.
- Điều kiện "việc không còn bị giữ" lặp ở bốn câu SQL, và `IocSources` chép lại danh sách cột của `selectIocSource` để thêm cột tình trạng: mùi mã, không đổi hành vi.
- Web Console xét tiền tố `STIX_` ở hai chỗ: một dòng giống nhau, chưa đáng một hàm riêng.
- `iocFailureCode` trả `STORE_REJECTED` cho lỗi không nhận ra, kể cả lỗi tạm thời của database: chữ trên trang là "Không ghi được kết quả kéo vào kho dữ liệu; xem log", đúng cho cả hai.
- `305b1d2` sửa phần email của Đợt 2 trong nhánh Đợt 3; nêu trong mô tả PR.

**Một lần đỏ chưa rõ nguyên nhân.** Ca Console KT-05 của Phase 1 đỏ một lần (câu đọc danh sách Máy bị huỷ) khi lab chạy song song với test Go; chạy riêng đạt 3/3 và lượt `lab-console` cuối đạt 26/26.

**Chưa làm được ở lab.** Việc 5.3 (SIEM thật) chưa chứng minh, chuyển sang việc 7.4. Máy chủ thư và server TAXII cũng chỉ là bản giả lập.
