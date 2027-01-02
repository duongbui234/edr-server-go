# Kiến trúc backend EDR Server

| | |
| --- | --- |
| Mã tài liệu | 04.3 |
| Phiên bản | 1.67 |
| Ngày | 30/12/2026 |
| Dựa trên | Mã trên `main`, [ADR 0001–0023](adr/), các [LLD](06-thiet-ke-chi-tiet/README.md) và [kế hoạch triển khai](04-ke-hoach-trien-khai-backend-va-console.md) |

EDR Server nhận sự kiện từ các máy trạm Windows, lưu lại, tìm dấu hiệu tấn công và đưa cảnh báo cho người trực SOC. Trang này cho biết hệ thống gồm những khối nào, dữ liệu đi qua chúng ra sao và vì sao chia như vậy. Chi tiết từng phần nằm ở LLD được dẫn trong mỗi mục.

**Ai đọc phần nào.** Người mới: mục 1, 7, 8 rồi 9.1. Người sửa một service: dòng của service đó ở mục 8.1, luồng liên quan ở mục 9 và mô tả ở mục 11. Người vận hành: mục 10, 12.2 và 16.

**Cách ghi hiện trạng.** Mỗi luồng ở mục 9 mở đầu bằng một dòng **Hiện trạng**. "Đã có" nghĩa là chạy được trên `main` và có kiểm thử. "Phase N" nghĩa là mới có thiết kế, làm ở phase đó của kế hoạch. Trong sơ đồ, khung nét đứt là phần chưa có.

**Thay đổi 23/12/2026 (v1.1).** Theo grill Phase 3 (người dùng, 23/12/2026; bảng Q1–Q22 ở [kế hoạch](04-ke-hoach-trien-khai-backend-va-console.md)). (1) IoC đối chiếu bằng lượt quét, không gắn nhãn lúc ghi; nhập từ tệp chuyển sang Phase 3. Sửa theo: mục 1, 7, 9.1, 9.10 bước 10, 9.11, 11.4, 11.7, việc mở 16. (2) Bản ghi kiểm toán được gom một bản về Identity & Access qua một topic mới ([ADR 0014](adr/0014-gom-ban-ghi-kiem-toan-ve-identity-access.md)). Sửa theo: mục 8.1, 9.8, 12.1, 12.2. (3) "Cảnh báo sai" phải có lý do; số cảnh báo còn tiếp diễn luôn hiện ở đầu trang. Sửa theo: mục 9.12. (4) Ba kịch bản tức thời là luật mẫu; luật từ gói có ký chờ Phase 6. Sửa theo: mục 9.10. Sơ đồ chưa đổi: topic kiểm toán vẽ thêm khi đã có trong mã.

**Thay đổi 24/12/2026 (v1.2).** Theo [06.23 mục 8](06-thiet-ke-chi-tiet/23-danh-tinh-va-quan-tri.md#8-kiểm-toán-gom-phase-3-đợt-4) đã duyệt (người dùng, 24/12/2026). (1) Topic `audit` chở thêm mốc đầy đủ. (2) Identity & Access ghi bản ghi của mình thẳng vào bản gom, không qua topic. Sửa theo: mục 9.8 bước 14, 12.1. Chưa sửa theo: dòng Hiện trạng của mục 9.8, sửa khi mã xong.

**Thay đổi 24/12/2026 (v1.3).** Nghiệm thu Đợt 4 của [Phase 3](../.scratch/phase-3-phat-hien/spec.md) (ticket 28; người dùng, 24/12/2026: duyệt 06.23 mục 8, code từ ticket 21). (1) Luồng 9.8 đã có đủ 14 bước; không sơ đồ nào có khung nét đứt về kiểm toán. Sửa theo: dòng Hiện trạng của mục 9.8. Chưa sửa theo: không có; việc này đóng phần "Chưa sửa theo" của v1.2.

**Thay đổi 24/12/2026 (v1.4).** Theo [LLD 9.9](06-thiet-ke-chi-tiet/09-09-tra-cuu-nang-cao.md) đã duyệt (người dùng, 24/12/2026). (1) Tra và đếm không chạy nền, chỉ xuất tệp chạy nền (Q28). (2) Event Search gọi Agent Management lấy phạm vi bị chặn khi chạy việc xuất tệp, và giữ tệp xuất trong PostgreSQL của nó 24 giờ. Sửa theo: mục 8, 9.9 bước 6, 12.2, 18. Chưa sửa theo: dòng Hiện trạng của mục 9.9 và mục 8.1, 11.5, sửa khi mã xong (ticket 37). Dòng này giải quyết phần "Chưa sửa theo: 04.3 mục 9.9 bước 6" của kế hoạch.

**Thay đổi 24/12/2026 (v1.5).** Nghiệm thu Đợt 5 của [Phase 3](../.scratch/phase-3-phat-hien/spec.md) (ticket 37; người dùng, 24/12/2026: duyệt [LLD 9.9](06-thiet-ke-chi-tiet/09-09-tra-cuu-nang-cao.md), code từ ticket 29). (1) Luồng 9.9 đã có đủ tám bước ("lưu thành luật" là nút **Tạo luật** trên trang Sự kiện, ticket 30); không sơ đồ nào có khung nét đứt về tra cứu. Sửa theo: dòng của Event Search ở mục 8.1 và 11.5; dòng Hiện trạng của mục 9.9 đã sửa theo từng ticket. Chưa sửa theo: không có; việc này đóng phần "Chưa sửa theo" của v1.4.

**Thay đổi 24/12/2026 (v1.6).** Theo [LLD 17](06-thiet-ke-chi-tiet/17-ioc.md) đã duyệt (người dùng, 24/12/2026). (1) Danh sách IoC đặt ở PostgreSQL của Detection engine và đi kèm câu truy vấn; Detection engine vẫn chỉ đọc kho. (2) Phase 3 nhập tệp CSV; nhập lại cùng tên thì thay trọn danh sách trong một giao dịch, không giữ phiên bản cũ. Sửa theo: mục 9.10 bước 10, 9.11, 18, việc mở 11 và 17. Chưa sửa theo: dòng Hiện trạng của mục 9.11, sửa theo từng ticket của Đợt 6.

**Thay đổi 25/12/2026 (v1.7).** Nghiệm thu Đợt 6 và đóng [Phase 3](../.scratch/phase-3-phat-hien/spec.md) (ticket 44; người dùng, 24/12/2026: duyệt [LLD 17](06-thiet-ke-chi-tiet/17-ioc.md), code từ ticket 38). (1) Các dòng còn ghi việc của Phase 3 là đang làm được sửa theo mã. Sửa theo: mục 1.2, 8.1, dòng Hiện trạng của mục 9.4, 9.10, 9.11, 9.12, và mục 11.4, 11.5, 13. Không sơ đồ nào có khung nét đứt thành thật. Chưa sửa theo: không có; việc này đóng phần "Chưa sửa theo" của v1.6.

**Thay đổi 25/12/2026 (v1.8).** Theo vòng hỏi Phase 4 (người dùng, 25/12/2026; bảng Q1–Q33 ở [kế hoạch](04-ke-hoach-trien-khai-backend-va-console.md#quyết-định-của-phase-4)). (1) Huỷ đăng ký có hiệu lực ngay ở server, bỏ lệnh `UNENROLL` ([ADR 0015](adr/0015-huy-dang-ky-co-hieu-luc-ngay-o-server.md)); bước 1–3 của mục 9.7 đổi nội dung, giữ số. (2) Mã gỡ tự mang giờ hết hạn ([ADR 0016](adr/0016-ma-go-tu-mang-gio-het-han.md)). (3) Lệnh gồm quét và khôi phục tệp cách ly; khôi phục kèm ngoại lệ tệp. (4) Policy có ba mục, gắn vào cây nhóm. (5) Agent gửi bản kê tệp cách ly. Sửa theo: mục 1.3, 9.3 bước 10, 9.4 bước 1 và 5, 9.7, 9.12 bước 6, 11.3, 11.5, sơ đồ vòng đời. Chưa sửa theo: các dòng Hiện trạng và khung nét đứt, sửa khi mã xong; mục 18, sửa khi có LLD.

**Thay đổi 25/12/2026 (v1.9).** Theo [LLD 9.3](06-thiet-ke-chi-tiet/09-03-gui-xuong-agent.md) phần lệnh đã duyệt (người dùng, 25/12/2026); chưa có mã. (1) Agent Gateway lấy lệnh bằng `FetchCommands`. Agent Management ghi lệnh là Đã gửi rồi mới trả nội dung; lệnh chưa được xác nhận thì gửi lại cùng mã khi còn hạn. Sửa theo: mục 9.3 bước 5, 8, 9, 10, mục 11.3. (2) Kết quả lệnh đi trên `STREAM_COMMAND_RESULT` rồi topic `agent.cmdresult`; Agent Management đọc thêm `agent.scan` để giữ lần quét gần nhất. Sửa theo: mục 9.4 bước 1 và 5, 12.1, 12.3. (3) Lệnh giữ 365 ngày. Sửa theo: mục 12.2. (4) Khôi phục database của Agent Management thì phải chọn trước: giữ hay huỷ lệnh đang chờ. Sửa theo: mục 16. (5) Danh sách LLD có thêm LLD 9.3. Sửa theo: mục 18; giải quyết phần lệnh trong "Chưa sửa theo" của v1.8. Chưa sửa theo: dòng Hiện trạng của mục 9.3 và 9.4, cùng các sơ đồ, sửa khi mã xong (ticket 12 của Phase 4).

**Thay đổi 25/12/2026 (v1.10).** Nghiệm thu Đợt 1 của [Phase 4](../.scratch/phase-4-policy-lenh/spec.md) (ticket 12). (1) Lệnh quét chạy từ Console tới Agent và về. Sửa theo: dòng Hiện trạng của mục 9.3, 9.4 và 9.12, cột Hiện trạng ở mục 1, 8.1 và 11.3, mục 12.1, 12.2, 12.3, 16, 18. Sơ đồ của 9.3 đổi dòng ghi phần đã có. Dòng này giải quyết phần "Chưa sửa theo" của v1.9. Chưa sửa theo: không có.

**Thay đổi 25/12/2026 (v1.11).** Theo [LLD 9.3 phần nhóm và policy](06-thiet-ke-chi-tiet/09-03-gui-xuong-agent.md#phần-hai--nhóm-và-policy) đã duyệt (người dùng, 25/12/2026); chưa có mã. (1) Agent khai trong `Hello` các mục policy nó hỗ trợ và chuỗi băm của bản đang dùng. Agent Gateway lấy policy bằng `FetchPolicy`; Agent trả lời bằng `PolicyReport`, không qua `Status` và không qua bus. Sửa theo: mục 9.3 bước 1, 4, 5, 8, 9, mục 12.3. (2) Server tính sẵn policy đích của từng nhóm, phiên bản là SHA-256 của nội dung. Cây nhóm có trần số nhóm. Sửa theo: mục 11.3 dòng Nhóm và Policy. (3) LLD 9.3 có thêm phần nhóm và policy. Sửa theo: mục 18. Chưa sửa theo: dòng Hiện trạng và sơ đồ của mục 9.3, cùng dòng hạn lưu của lịch sử policy ở mục 12.2, sửa khi mã xong (ticket 25 của Phase 4); hợp đồng trong `proto/`, đổi cùng mã ở ticket 14, 16 và 23.

**Thay đổi 26/12/2026 (v1.12).** Nghiệm thu Đợt 2 của [Phase 4](../.scratch/phase-4-policy-lenh/spec.md) (ticket 25). (1) Cây nhóm và policy lịch quét chạy từ Console tới Agent và về; lọc theo nhóm cha gồm nhóm con ở bốn trang. Sửa theo: dòng Hiện trạng của mục 9.3, cột Hiện trạng ở mục 1, 8.1 và 11.3, mục 9.3 bước 1, 4, 5, 8, 9, mục 12.3, 18. Sơ đồ của 9.3 đổi dòng ghi phần đã có. (2) Lịch sử policy giữ 365 ngày. Sửa theo: mục 12.2. Dòng này giải quyết phần "Chưa sửa theo" của v1.11. Chưa sửa theo: không có.

**Thay đổi 26/12/2026 (v1.13).** Theo [LLD 9.4](06-thiet-ke-chi-tiet/09-04-ket-qua-bao-ve-tai-may.md) đã duyệt (người dùng, 26/12/2026); chưa có mã. (1) Bản kê cách ly chia theo khoảng và sửa danh sách theo từng khoảng, không thay trọn; tin trùng bỏ theo vị trí, không theo `event_id`. Sửa theo: mục 9.4 bước 1, 5. (2) Lệnh khôi phục tệp chỉ gửi sau khi Agent báo đã nhận danh sách ngoại lệ. Sửa theo: mục 9.3 bước 8. (3) Loại trừ quét và chặn ứng dụng cộng dồn theo cây nhóm; ngoại lệ tệp là mục policy riêng của từng bản cài. Sửa theo: mục 11.3, 12.2, 18. Chưa sửa theo: dòng Hiện trạng và sơ đồ của mục 9.3, 9.4, cột Hiện trạng ở mục 1, 8.1 và 11.3, sửa khi mã xong (ticket 33 của Phase 4); hợp đồng trong `proto/`, đổi cùng mã.

**Thay đổi 26/12/2026 (v1.14).** Nghiệm thu Đợt 3 của [Phase 4](../.scratch/phase-4-policy-lenh/spec.md) (ticket 33). (1) Loại trừ quét, chặn ứng dụng, danh sách tệp cách ly, khôi phục tệp và ngoại lệ tệp chạy từ Console tới Agent và về. Sửa theo: dòng Hiện trạng của mục 9.3, 9.4 và 9.12, cột Hiện trạng ở mục 1, 8.1 và 11.3, mục 18. Sơ đồ của 9.3 đổi dòng ghi phần đã có. (2) Agent Gateway nhận tối đa 600 bản ghi luồng SCAN mỗi phút từ một Agent, là **đề xuất của người viết, chưa chốt** (LLD 9.4 Đ12). Sửa theo: mục 9.4 bước 2. Dòng này giải quyết phần "Chưa sửa theo" của v1.13. Chưa sửa theo: không có.

**Thay đổi 26/12/2026 (v1.15).** **Đã chốt** (người dùng, 26/12/2026): trần 600 bản ghi luồng SCAN mỗi phút của một Agent (v1.14 điểm 2). Sửa theo: không cần sửa chỗ nào khác. Chưa sửa theo: không có.

**Thay đổi 26/12/2026 (v1.16).** Theo [LLD 9.7](06-thiet-ke-chi-tiet/09-07-vong-doi-agent.md) đã duyệt (người dùng, 26/12/2026); chưa có mã. (1) Agent chỉ dọn danh tính khi server có bằng chứng; nó xoá cả hàng đợi và giữ khu cách ly, policy, bí mật mã gỡ. Sửa theo: mục 9.7 bước 3. (2) Mã gỡ 16 ký tự; server đối chiếu đúng mã đã dùng, thêm mức Trung bình trong 7 ngày sau khôi phục database. Sửa theo: mục 9.7 bước 5–7. (3) Gateway đóng phiên của bản cài đã kết thúc bằng `UNENROLLED`, của chứng chỉ bị thu hồi khẩn cấp bằng `CERT_REVOKED`. Sửa theo: mục 9.7 bước 8. (4) Sau khi khôi phục có bảy hành động phải xem lại. Sửa theo: mục 16. (5) Thêm LLD 9.7 vào danh mục. Sửa theo: mục 11.3, 18. Chưa sửa theo: dòng Hiện trạng và sơ đồ của mục 9.7, cột Hiện trạng ở mục 1, 8.1 và 11.3, sửa khi mã xong (ticket 40 của Phase 4); hợp đồng trong `proto/`, đổi cùng mã.

**Thay đổi 26/12/2026 (v1.17).** Nghiệm thu Đợt 4 của [Phase 4](../.scratch/phase-4-policy-lenh/spec.md) (ticket 40). (1) Huỷ đăng ký, cài lại, mã gỡ, tin gỡ và cấp lại bí mật chạy từ Console tới Agent và về. Sửa theo: dòng Hiện trạng của mục 9.7, cột Hiện trạng ở mục 1, 8.1 và 11.3. Sơ đồ vòng đời của 9.7 không còn khung nét đứt. Dòng này giải quyết phần "Chưa sửa theo" của v1.16. Chưa sửa theo: không có.

**Thay đổi 27/12/2026 (v1.18).** Theo ba vòng hỏi Phase 5 (người dùng, 27/12/2026; bảng Q1–Q40 ở [kế hoạch](04-ke-hoach-trien-khai-backend-va-console.md#quyết-định-của-phase-5)); chưa có mã. (1) Alert sink không còn là container Vector riêng mà là một phần của Integration Service, viết bằng Go ([ADR 0017](adr/0017-gui-siem-bang-go-trong-integration-service.md)). Sửa theo: mục 4, 7, 8.1, 9.10 bước 14, 11.4, 11.7, 12.1, sơ đồ của mục 1 và 9.10. (2) SIEM chỉ nhận cảnh báo, chỉ CEF; nhánh SIEM của Event sink không thuộc Phase 5. Sửa theo: mục 7, 8.1, 11.4. (3) Quy tắc email xét ở mọi bản tin, không chỉ lúc tạo cảnh báo. Sửa theo: mục 9.12 bước 8, 9. (4) Nguồn IoC có kéo thử, trần và bản kéo chờ xác nhận; nhập được tệp STIX. Sửa theo: mục 9.11 bước 1–5. (5) Integration Service gửi cảnh báo hệ thống khi kết nối hỏng. Sửa theo: mục 12.1. (6) Việc mở 11, và việc mở mới 18 về proxy. Sửa theo: mục 17, 18. Chưa sửa theo: các dòng Hiện trạng, khung nét đứt, mục 12.2 và 16, sửa khi mã xong.

**Thay đổi 28/12/2026 (v1.19).** Theo [06.22](06-thiet-ke-chi-tiet/22-integration-service.md) đã duyệt (tự duyệt, 28/12/2026); chưa có mã. (1) Topic `alert` ghi giờ broker nhận thay cho giờ của bên gửi (Đ8). (2) Gửi SIEM chỉ coi một dòng là xong khi SIEM đóng sạch kết nối; EDR đóng và mở lại kết nối định kỳ (Đ2). Sửa theo: mục 11.7, 12.1, 18; [ADR 0017](adr/0017-gui-siem-bang-go-trong-integration-service.md), 06.23 mục 1.2, danh mục LLD. Chưa sửa theo: mã, sửa cùng ticket của Đợt 1.

**Thay đổi 28/12/2026 (v1.20).** Theo ticket 03 của Phase 5: đã có khung Integration Service (container, database, gRPC tình trạng), tuyến `GET /api/v1/integrations` và trang Tích hợp; chưa gửi gì ra ngoài. Sửa theo: mục 1, 8.1, 12.2, 18. Chưa sửa theo: không; sơ đồ giữ nguyên vì chưa luồng nào chạy hết.

**Thay đổi 28/12/2026 (v1.21).** Theo ticket 04 của Phase 5: Administrator khai đích SIEM ở trang Tích hợp và gửi được một bản thử; lab có bộ nhận Filebeat ở mạng `external`. Cảnh báo chưa được gửi. Sửa theo: mục 1, 8.1, 18. Chưa sửa theo: không; sơ đồ giữ nguyên vì luồng gửi cảnh báo chưa có.

**Thay đổi 28/12/2026 (v1.22).** Theo ticket 06 của Phase 5: Administrator bật được SIEM và mỗi bản tin trên `alert` từ lúc đó thành một dòng CEF ở SIEM; `alert` ghi giờ broker nhận. Chưa có gửi lại khi kết nối đứt, khoảng chưa gửi và cảnh báo hệ thống (ticket 07–09). Sửa theo: mục 1, 8.1, 9.10, 18. Chưa sửa theo: không; sơ đồ của mục 9.10 giữ khung nét đứt ở Alert sink vì phần này còn đang làm.

**Thay đổi 28/12/2026 (v1.23).** Theo ticket 07 của Phase 5: SIEM hỏng rồi chạy lại thì phần chưa được xác nhận tự được gửi lại, có thể trùng ID; phần topic đã xoá trước khi gửi được ghi thành khoảng mất. Chưa có khoảng chưa gửi lúc tắt và cảnh báo hệ thống (ticket 08, 09). Sửa theo: mục 8.1, 9.10, 18. Chưa sửa theo: không; sơ đồ của mục 9.10 giữ khung nét đứt ở Alert sink vì phần này còn đang làm.

**Thay đổi 28/12/2026 (v1.24).** Theo ticket 08 của Phase 5: tắt SIEM rồi bật lại thì phần của lúc tắt thành một khoảng chưa gửi trên trang Tích hợp; Administrator gửi lại được đúng khoảng đó hay một khoảng giờ trong 7 ngày gần nhất, cảnh báo giữ nguyên ID. Chưa có cảnh báo hệ thống (ticket 09). Sửa theo: mục 1, 8.1, 9.10, 18. Chưa sửa theo: không; sơ đồ của mục 9.10 giữ khung nét đứt ở Alert sink vì phần này còn đang làm.

**Thay đổi 28/12/2026 (v1.25).** Theo ticket 09 của Phase 5: SIEM hỏng quá 15 phút hay bản tin chờ quá 5 ngày thì có cảnh báo hệ thống cho mọi tài khoản, và trang Tích hợp nói hỏng từ lúc nào, còn bao nhiêu bản chờ. Dòng này giải quyết phần "Chưa có cảnh báo hệ thống" của v1.24. Sửa theo: mục 1, 8.1, 9.10, 11.7, 18. Chưa sửa theo: không; sơ đồ của mục 9.10 vẫn giữ khung nét đứt ở Alert sink tới khi nghiệm thu đợt 1 (ticket 10).

**Thay đổi 28/12/2026 (v1.26).** Theo ticket 10 của Phase 5 (nghiệm thu Đợt 1): (1) Sơ đồ của mục 1 và 9.10 vẽ liền phần đã có của Integration Service; việc này giải quyết phần sơ đồ còn nét đứt của v1.25. (2) Mục 11.7 có dòng Hiện trạng; dòng của mục 9.10, hàng SIEM ở mục 7 và hàng Alert sink ở mục 11.4 ghi theo mã. (3) Chú thích sơ đồ mục 8 nói hình chưa vẽ Integration Service. Không đổi container, topic hay luồng. Sửa theo: mục 1, 7, 8, 9.10, 11.4, 11.7. Chưa sửa theo: không; email (Đợt 2) và nguồn IoC (Đợt 3) vẫn là thiết kế.

**Thay đổi 28/12/2026 (v1.27).** Theo thiết kế email của Phase 5 Đợt 2 đã duyệt (tự duyệt, 28/12/2026; [06.19 mục 16–29](06-thiet-ke-chi-tiet/19-alert-management.md#16-email-mục-tiêu-và-ranh-giới), [06.22 mục 19–32](06-thiet-ke-chi-tiet/22-integration-service.md#19-email-đợt-2-mục-tiêu-và-ranh-giới)); chưa có mã. (1) Thêm hai đường gọi gRPC mTLS: Alert Management → Agent Management lấy cây nhóm, Alert Management → Integration Service giao cảnh báo cần email. Không thêm container, topic hay kho. Sửa theo: câu dưới sơ đồ container, mục 9.12 bước 9, 11.7, 12.2. Chưa sửa theo: các dòng `Hiện trạng` của mục 8.1, 9.12 và 11.7, sửa khi có mã.

**Thay đổi 28/12/2026 (v1.28).** Theo ticket 13 của Phase 5, phần Alert Management: (1) Quy tắc email áp cho mọi nhóm đã có (tạo, sửa, xoá, xét khi nhận, hàng chờ, giao bằng `DeliverEmailMatches`, đối soát, hai cảnh báo hệ thống `integration.service_unreachable` và `integration.email_rejected`, trang Quy tắc email mở từ trang Tích hợp) và Console quay lại đúng liên kết sau khi đăng nhập. Phía Integration Service nhận và gửi thư chưa có, nên chưa email nào đi. Sửa theo: mục 1, 8.1, 9.12, 11. Chưa sửa theo: sơ đồ còn nét đứt của đường Alert Management → Integration Service, vẽ liền khi phía nhận có mã.

**Thay đổi 28/12/2026 (v1.29).** Theo ticket 14 của Phase 5: quy tắc email đặt được cho một nhóm và các nhóm con; Alert Management chép cây nhóm từ Agent Management (`GetGroupDirectory`) mỗi 10 giây, xét lại cảnh báo khi có cây mới, và báo khi nhóm của quy tắc không còn hay cây không đồng bộ được. Không thêm container, topic hay kho ngoài v1.27. Sửa theo: mục 8.1, 9.12, 11. Chưa sửa theo: sơ đồ như v1.28; Integration Service chưa nhận và chưa gửi thư.

**Thay đổi 28/12/2026 (v1.30).** Theo ticket 12 của Phase 5: Integration Service đã khai được máy chủ email, gửi thư thử và báo cảnh báo hệ thống khi máy chủ hỏng. Không thêm container, topic hay kho. Sửa theo: mục 8.1. Chưa sửa theo: sơ đồ như v1.28; gửi email cảnh báo chưa có.

**Thay đổi 28/12/2026 (v1.31).** Theo ticket 13 của Phase 5, phần Integration Service: (1) Nhận cảnh báo cần email từ Alert Management, giữ hàng chờ và gửi thư (gửi ngay, gom, thư báo, thử lại, hạn 24 giờ). Không thêm container, topic hay kho. Sửa theo: mục 1, 8.1, 9.12, 11.7. Sơ đồ giữ nguyên: không hình nào vẽ đường Alert Management → Integration Service (câu dưới sơ đồ container ghi đường này không vẽ), nên phần "nét đứt" ghi ở v1.28 không còn việc gì. Chưa sửa theo: không; lịch sử gửi trên Console và kéo IoC vẫn là thiết kế.

**Thay đổi 28/12/2026 (v1.32).** Theo ticket 17 của Phase 5: lịch sử gửi email 30 ngày, tình trạng gửi theo quy tắc, việc dọn lịch sử cũ và trang `/email-history` đã có. Không thêm container, topic, kho hay sơ đồ. Sửa theo: mục 7 (bảng khối), 8.1, 9.12, 11.7. Chưa sửa theo: không.

**Thay đổi 28/12/2026 (v1.33).** Theo ticket 18 của Phase 5 (nghiệm thu Đợt 2 trên lab): đường email đã kiểm từ đầu tới cuối. Không thêm container, topic hay kho. Sơ đồ giữ nguyên: không hình nào còn nét đứt cho đường email. Sửa theo: mục 1 (bảng khối), 7, 9.12. Chưa sửa theo: không.

**Thay đổi 28/12/2026 (v1.34).** Theo ticket 20 của Phase 5: nhập được tệp STIX 2.1 bằng tay. Không thêm container, topic hay kho. Sơ đồ giữ nguyên. Sửa theo: hàng TIP ở mục 7, dòng Hiện trạng của mục 9.11. Chưa sửa theo: không; kéo từ nguồn TAXII vẫn là thiết kế.

**Thay đổi 28/12/2026 (v1.35).** Theo ticket 21 của Phase 5: khai được nguồn TAXII 2.1, kéo thử, bật và tắt; chưa kéo theo lịch. Không thêm container, topic hay kho. Sơ đồ giữ nguyên: đường Integration Service sang bộ phát hiện chưa chạy. Sửa theo: dòng Hiện trạng của mục 9.11. Chưa sửa theo: không.

**Thay đổi 28/12/2026 (v1.36).** Theo ticket 22 của Phase 5: Integration Service kéo nguồn IoC đang bật theo lịch và giao sang bộ phát hiện; thêm đường gọi gRPC mTLS Integration Service → Detection engine. Không thêm container, topic hay kho. Sơ đồ giữ nguyên: hình container không có hai container này, câu dưới hình ghi đường mới. Sửa theo: bảng khối ở mục 7 và 8.1, câu dưới sơ đồ mục 8, mục 9.11 (dòng Hiện trạng và bước 4), 11.7. Chưa sửa theo: không.

**Thay đổi 29/12/2026 (v1.37).** Theo ticket 23 của Phase 5: bản kéo làm mất quá nửa danh sách hiện ở trang nguồn, Administrator áp hoặc bỏ, và có một cảnh báo hệ thống. Không thêm container, topic, luồng hay kho. Sơ đồ giữ nguyên. Sửa theo: dòng Hiện trạng của mục 9.11. Chưa sửa theo: không.

**Thay đổi 29/12/2026 (v1.38).** Theo ticket 26 của Phase 5: xoá nguồn IoC cùng danh sách của nó, và cảnh báo hệ thống khi nguồn hỏng quá 24 giờ. Không thêm container, topic, luồng hay kho; đường Integration Service → Detection engine đã có nay thêm lời gỡ danh sách. Sơ đồ giữ nguyên. Sửa theo: dòng Hiện trạng của mục 9.11. Chưa sửa theo: không.

**Thay đổi 29/12/2026 (v1.39).** Theo ticket 24 của Phase 5: thu hồi một IoC ở danh sách của nguồn chỉ có tác dụng ở danh sách đó (người dùng, 29/12/2026; [Đ53 của 06.17](06-thiet-ke-chi-tiet/17-ioc.md#23-thu-hồi-ở-danh-sách-của-nguồn-q10-đ53)), và các lần kéo sau không đưa nó trở lại. Không thêm container, topic, luồng hay kho. Sơ đồ giữ nguyên. Sửa theo: dòng Hiện trạng của mục 9.11. Chưa sửa theo: không.

**Thay đổi 29/12/2026 (v1.40).** Theo ticket 27 của Phase 5 (nghiệm thu cả phase, tự duyệt, 29/12/2026): cập nhật hiện trạng cho khớp mã. Không thêm container, topic, luồng hay đổi sơ đồ. Sửa theo: mục 9.11, 9.12, 11.7. Chưa sửa theo: không có.

**Thay đổi 29/12/2026 (v1.41).** Theo ba vòng hỏi Phase 6 (người dùng, 29/12/2026; bảng Q1–Q35 ở [kế hoạch](04-ke-hoach-trien-khai-backend-va-console.md#quyết-định-của-phase-6)); chưa có mã. (1) "Chữ ký" theo nghĩa dữ liệu nhận ra mã độc đổi tên thành **bộ nhận diện mã độc**. Sửa theo: mục 1, 3, 8.1, 9.6, 11.6, 12.2, 17, 18. (2) Gói cập nhật chỉ nhập bằng tệp, không tải theo lịch, nên Integration Service vẫn là nơi duy nhất gọi ra ngoài; khoá ký nằm ngoài server ([ADR 0018](adr/0018-khoa-ky-goi-nam-ngoai-server.md)). Sửa theo: mục 7, 9.5 bước 3, 8, 9.6 bước 1, 2, 11.6. (3) Bỏ `PackageNotice`; phiên bản Agent đích và bộ nhận diện đi qua đường policy ([ADR 0019](adr/0019-ban-cap-nhat-di-qua-duong-policy.md)). Sửa theo: mục 9.5 bước 4–7, 10, 11 và bước mới 12, 9.6 bước 3, 4, 8, 12.3. (4) Thêm container Report Service; dashboard do từng service tự đếm ([ADR 0020](adr/0020-bao-cao-o-report-service-dashboard-khong-service-rieng.md)). Sửa theo: mục 4, 8, 8.1, 11.5, 12.2. (5) Việc mở 3, 4 và 14 đã chốt. Chưa sửa theo: sơ đồ của mục 1 và 8, mục 10.3, 12.1, 16, sửa khi LLD hoặc mã xong.

**Thay đổi 30/12/2026 (v1.42).** Theo [LLD 06.20](06-thiet-ke-chi-tiet/20-update-service.md) đã duyệt (tự duyệt, 30/12/2026; ticket 01 của [Phase 6](../.scratch/phase-6-cap-nhat-bao-cao/spec.md)); chưa có mã. (1) Gói có định dạng riêng, ký bằng ECDSA P-256 ([ADR 0021](adr/0021-dinh-dang-goi-va-thuat-toan-ky.md)). Sửa theo: mục 9.5 bước 1, 7. (2) Update Service báo danh sách gói cho Agent Management và giao gói luật cho Detection engine; Agent Management quyết gói nào xoá được. Sửa theo: mục 8.1, 9.5 bước 3, 11.6. (3) Số gói tối đa của từng loại, gói bị khoá khi gỡ khoá công khai, database `edr_update_service`. Sửa theo: mục 9.6 bước 5, 11.6, 12.2, 18. Mục 12.1 không phải đổi: Update Service chỉ ghi topic `audit` như các service khác. Chưa sửa theo: sơ đồ của mục 1 và 8, mục 10.3, 16, sửa khi mã xong.

**Thay đổi 30/12/2026 (v1.43).** Theo phần gói luật của [LLD 06.16](06-thiet-ke-chi-tiet/16-detection-engine-va-luat.md) (tự duyệt, 30/12/2026; ticket 21 của [Phase 6](../.scratch/phase-6-cap-nhat-bao-cao/spec.md)); chưa có mã. Không đổi container, topic hay luồng. Sửa theo: mục 11.4, 18. Chưa sửa theo: dòng Hiện trạng của mục 9.10, sửa khi có mã.

**Thay đổi 30/12/2026 (v1.44).** Theo ticket 03 của Phase 6: đã có khung Update Service (container, database, gRPC đọc kho, khoá công khai đọc từ tệp), tuyến `GET /api/v1/packages` và trang Gói cập nhật; chưa nhập được gói. Giải quyết phần mục 10.3 và 16 còn nợ ở v1.42. Sửa theo: mục 1, 8, 8.1, 9.5, 9.8, 10.3, 11.6, 12.2, 16, 18. Chưa sửa theo: sơ đồ của mục 1 và 8; khối S7 vẽ liền khi nhập được gói.

**Thay đổi 30/12/2026 (v1.45).** Theo [LLD 06.21](06-thiet-ke-chi-tiet/21-nang-cap-agent.md) (tự duyệt, 30/12/2026; ticket 08 của [Phase 6](../.scratch/phase-6-cap-nhat-bao-cao/spec.md)); chưa có mã. Không thêm container, topic hay kho. (1) Agent hỏi server ngay trước khi tải và ngay trước khi cài ([ADR 0022](adr/0022-agent-hoi-truoc-khi-nang-cap.md)). Sửa theo: mục 9.5 bước 7, 9, 11, 12, mục 12.3. (2) Phiên bản đang ngừng thì mọi lần hỏi đều bị từ chối, nên không cài thêm ở Máy nào, kể cả Máy đã nhận policy. Sửa theo: mục 9.5 bước 12. (3) Quay về bản cũ do bộ khởi động nằm ngoài hai ngăn quyết định; tối đa 32 lượt tải cùng lúc trên một Gateway; hạ phiên bản cần cả server và Agent cùng đồng ý. Sửa theo: mục 9.5 bước 7, 8, 10, mục 18. Chưa sửa theo: sơ đồ của mục 1 và 8, mục 10.3, 16, sửa khi mã xong.

**Thay đổi 30/12/2026 (v1.46).** Theo ticket 04 của Phase 6: Administrator nhập được gói bằng tệp trên trang Gói cập nhật, gói sai bị từ chối kèm lý do và có kiểm toán. Chưa xoá được gói, chưa báo Agent Management, và Agent chưa tải từ kho này. Không đổi container, topic hay luồng. Sửa theo: mục 1 (khối S7 vẽ liền), 7, 8.1, 9.5, 11.6, 18. Chưa sửa theo: mũi tên từ S7 tới S1 trong sơ đồ của mục 1 còn nét đứt tới khi Agent tải được gói từ kho (ticket 37); sơ đồ của mục 8 chưa vẽ Update Service.

**Thay đổi 30/12/2026 (v1.47).** Theo ticket 37 của Phase 6: Agent Gateway đọc kho gói của Update Service thay cho thư mục gói lab, có thêm tuyến `/pkg/content/`; Agent giả lập tải gói đã nhập, kiểm chữ ký số và mã băm. Dòng này giải quyết phần mũi tên từ S7 tới S1 còn nợ ở v1.46. Không đổi container, topic hay luồng. Sửa theo: mục 1 (mũi tên từ S7 tới S1 vẽ liền, dòng S7), 7, dòng Hiện trạng của mục 9.5 và 9.6. Chưa sửa theo: không.

**Thay đổi 30/12/2026 (v1.48).** Theo ticket 05 của Phase 6 (v1.47 dành cho ticket 37): nhập gói bị dừng ở bất cứ bước nào cũng không để lại gói dở, và Update Service soát kho mỗi phút để kho và database tự khớp lại. Không đổi container, topic hay luồng. Sửa theo: mục 8.1, 10.3, 11.6. Chưa sửa theo: không.

**Thay đổi 30/12/2026 (v1.49).** Theo ticket 06 của Phase 6: gỡ một khoá công khai rồi khởi động lại Update Service thì gói chỉ ký bằng khoá đó không nhập được và Agent không tải được nữa; đặt lại khoá, hoặc ký thêm bằng khoá mới rồi nhập lại, thì gói trở về. Phía gói luật mới có danh sách khoá đang tin; việc chặn áp dụng làm ở ticket 22. Không đổi container, topic hay luồng. Sửa theo: mục 8.1, 9.5, 10.3, 11.6. Chưa sửa theo: không.

**Thay đổi 30/12/2026 (v1.50).** Theo ticket 07 của Phase 6: Update Service báo danh sách gói cho Agent Management mỗi phút và sau mỗi thay đổi; Administrator xoá được gói Agent và bộ nhận diện khi Agent Management đồng ý. Không đổi container, topic hay luồng. Sửa theo: mục 1 (dòng S7, S8), 8, 8.1, dòng Hiện trạng của mục 9.5 và 9.6, 10.3, 11.6. Chưa sửa theo: không.

**Thay đổi 30/12/2026 (v1.51).** Theo ticket 22 của Phase 6: Update Service giao gói luật cho Detection engine; Administrator xem trước rồi áp dụng gói ở thẻ Gói luật. Không khoá nào của gói còn được tin thì gói đang chờ không áp dụng được, là phần dòng v1.49 để lại. Chưa gỡ được gói, và bản cũ chưa tự rời kho (ticket 23, 24). Không đổi container, topic hay luồng. Sửa theo: mục 1 (dòng S7, S8), 8, 8.1, dòng Hiện trạng và bước 1 của mục 9.10, 10.3, 11.4, 11.6, 18. Chưa sửa theo: không.

**Thay đổi 30/12/2026 (v1.52).** Theo quyết định Q37 của Phase 6 (người dùng, 30/12/2026) và [06.21 mục 10.1](06-thiet-ke-chi-tiet/21-nang-cap-agent.md#101-khoá-nâng-cấp-sau-khi-khôi-phục-database) (tự duyệt, 30/12/2026); chưa có mã. Khôi phục database của Agent Management xong thì mọi việc nâng cấp Agent bị khoá tới khi Administrator xem lại đích và mở khoá. Không đổi container, topic hay luồng. Sửa theo: đoạn dưới bảng của mục 9.5, mục 16. Chưa sửa theo: không.

**Thay đổi 30/12/2026 (v1.53).** Theo ticket 23 của Phase 6: gói luật bị bản mới hơn thay thì tự rời kho, và Administrator xoá được ở trang Gói cập nhật gói luật còn chờ Detection engine. Chưa gỡ được gói đã giao (ticket 24). Không đổi container, topic hay luồng. Sửa theo: mục 8.1, dòng Hiện trạng của mục 9.10, mục 11.6. Chưa sửa theo: không.

**Thay đổi 30/12/2026 (v1.54).** Theo ticket 24 của Phase 6: Administrator gỡ được gói luật, và tệp gói rời kho của Update Service theo cơ chế của v1.53; trang Luật phân trang, lọc theo gói, tìm theo tên, ghi luật thuộc gói nào và vì sao gói tạm dừng nó. Dòng này giải quyết phần "Chưa gỡ được gói" của v1.51 và v1.53. Không đổi container, topic hay luồng. Sửa theo: mục 1 (dòng S7), 8.1, dòng Hiện trạng của mục 9.10. Chưa sửa theo: không.

**Thay đổi 30/12/2026 (v1.55).** Theo ticket 09 của Phase 6: Administrator đặt phiên bản Agent đích cho nhóm ở trang Nhóm, và Agent Management gửi mục policy này tới Agent đã khai hỗ trợ. Chưa Agent nào nâng cấp thật (ticket 10). Không đổi container, topic hay luồng. Sửa theo: dòng Hiện trạng của mục 9.3 và 9.5. Chưa sửa theo: không.

**Thay đổi 30/12/2026 (v1.56).** Theo ticket 10 của Phase 6: Agent giả lập tự tải, cài và lên phiên bản đích, hỏi Agent Management trước khi tải và trước khi cài; trang Máy hiện từng trạng thái. Không đổi container, topic hay luồng. Sửa theo: dòng Hiện trạng của mục 9.5. Chưa sửa theo: không.

**Thay đổi 30/12/2026 (v1.57).** Theo ticket 11 của Phase 6: Agent Gateway cho tối đa 32 lượt tải gói cùng lúc, mỗi Agent một lượt cho mỗi loại gói. Không đổi container, topic hay luồng. Sửa theo: dòng Hiện trạng của mục 9.5. Chưa sửa theo: không.

**Thay đổi 30/12/2026 (v1.58).** Theo ticket 12 của Phase 6: Agent giả lập tự quay về bản cũ khi bản mới không chạy tốt, Agent Management tính Máy im lặng là lỗi, và Administrator bấm Thử lại được cho từng Máy. Không đổi container, topic hay luồng. Sửa theo: dòng Hiện trạng của mục 9.5. Chưa sửa theo: không.

**Thay đổi 30/12/2026 (v1.59).** Theo [06.20 mục 20 tới 40](06-thiet-ke-chi-tiet/20-update-service.md#phần-hai--phát-hành-bộ-nhận-diện) và [ADR 0023](adr/0023-hoi-truoc-khi-nap-bo-nhan-dien.md) (tự duyệt, 30/12/2026; ticket 15 của Phase 6), gồm quyết định Q39 (người dùng, 30/12/2026); chưa có mã. (1) Khi nào một bản bộ nhận diện được tự ra mọi Máy, và khi nào bị giữ lại. (2) Agent hỏi Agent Management ngay trước khi nạp, giữ hai bản trên đĩa và tự về bản cũ khi bản mới làm Máy chết. (3) Máy chỉ lùi khi có người bỏ hay quay lại một bản, bằng lệnh rút. (4) Sau khi khôi phục database thì bản đang thử bị giữ, bản đang phát hành tạm dừng. Không đổi container hay topic; luồng 9.6 thêm bước 9, số bước cũ giữ nguyên. (5) Agent báo lớp bảo vệ đang bật, bị tắt hay lỗi, và server cảnh báo khi không được bảo vệ đủ 15 phút, theo [LLD 9.4 mục 18 tới 29](06-thiet-ke-chi-tiet/09-04-ket-qua-bao-ve-tai-may.md#phần-hai--tình-trạng-lớp-bảo-vệ) (tự duyệt, 30/12/2026) và Q40–Q43 (người dùng, 30/12/2026); chưa có mã. Luồng 9.4 thêm bước 6. Số v1.57 và v1.58 dành cho ticket 11 và 12. Sửa theo: mục 9.4, 9.6, 11.3, 12.2, 12.3, 16, 18. Chưa sửa theo: không.

**Thay đổi 30/12/2026 (v1.60).** Theo ticket 16 của Phase 6: Administrator phát hành bộ nhận diện khi chưa có nhóm thử, Agent giả lập tải, xin phép, nạp và báo, trang Máy hiện và lọc được bản đang dùng. Không đổi container, topic hay luồng. Sửa theo: dòng Hiện trạng của mục 9.6, đoạn khôi phục ở mục 16, dòng 06.20 ở mục 18. Chưa sửa theo: không.

**Thay đổi 30/12/2026 (v1.61).** Theo bản nháp [LLD 9.14](06-thiet-ke-chi-tiet/09-14-dashboard-va-so-lieu-theo-ngay.md) (ticket 25 của Phase 6), viết từ Q10, Q11, Q15, Q24, Q25, Q29, Q33, Q35 (người dùng, 29/12/2026) và Q45 (người dùng, 30/12/2026); đã sửa theo review độc lập vòng 1 tới 4, chưa duyệt vì còn hai câu chờ người dùng, chưa có mã. (1) Thêm luồng 9.14, dashboard và số liệu theo ngày. (2) Agent Management có thêm một vòng quét mỗi phút ghi mỗi Máy bắt đầu đi sau từ lúc nào (Q45). Không đổi container hay topic. Sửa theo: mục 9.14, 18. Chưa sửa theo: mục 9.12 bước 2, 11.5 (trình duyệt gọi bốn tuyến, không phải API Gateway hỏi song song) và 12.2, chờ duyệt LLD.

**Thay đổi 30/12/2026 (v1.62).** Theo ticket 13 của Phase 6 (v1.60 và v1.61 dành cho ticket khác): Agent Management tự ngừng một phiên bản Agent khi nhiều Máy lỗi và gửi cảnh báo, Administrator xem Máy lỗi rồi cho chạy tiếp, và sau khi khôi phục database thì việc nâng cấp Agent bị khoá tới khi Administrator mở. Không đổi container, topic hay luồng: cảnh báo đi `alert.raw` như các cảnh báo hệ thống khác. Sửa theo: dòng Hiện trạng của mục 9.5 và bảng tài liệu chi tiết. Chưa sửa theo: không.

**Thay đổi 30/12/2026 (v1.63).** Theo ticket 20 của Phase 6: Agent giả lập báo lớp bảo vệ, trang Máy và bộ lọc hiện, Agent Management cộng dồn và gửi cảnh báo riêng hay chung, gồm cảnh báo sau 4 giờ cho Máy chưa từng có bộ nhận diện. Không đổi container, topic hay luồng. Sửa theo: dòng Hiện trạng của mục 9.4, dòng LLD 9.4 ở mục 18. Chưa sửa theo: không.

**Thay đổi 30/12/2026 (v1.64).** Theo ticket 14 của Phase 6 (v1.63 dành cho ticket khác): Administrator xác nhận hạ phiên bản Agent thì Máy của nhóm đó hạ; không xác nhận thì không Máy nào hạ. Không đổi container, topic hay luồng. Sửa theo: dòng Hiện trạng của mục 9.5. Chưa sửa theo: không.

**Thay đổi 30/12/2026 (v1.65).** Theo ticket 17 của Phase 6 (v1.63 và v1.64 dành cho ticket khác): Administrator chọn nhóm thử, và bản mới tự ra mọi Máy khi hết giờ thử mà đủ điều kiện. Không đổi container, topic hay luồng. Sửa theo: dòng Hiện trạng của mục 9.6. Chưa sửa theo: không.

**Thay đổi 30/12/2026 (v1.66).** Theo ticket 18 của Phase 6: server giữ lại bản bộ nhận diện đang thử khi có dấu hiệu xấu, Administrator Cho đi tiếp hoặc Bỏ, Agent Management gửi hai loại cảnh báo hệ thống mới qua `alert.raw`. Không đổi container, topic hay luồng. Sửa theo: dòng Hiện trạng của mục 9.6. Chưa sửa theo: không.

**Thay đổi 30/12/2026 (v1.67).** Theo ticket 19 của Phase 6: Administrator Tạm dừng, Chạy tiếp hoặc Quay lại bản trước của bộ nhận diện; khôi phục database thì server giữ bản đang thử và tạm dừng bản đang phát hành. Không đổi container, topic hay luồng. Sửa theo: dòng Hiện trạng của mục 9.6. Chưa sửa theo: không.

**Thay đổi 02/01/2027 (v1.68).** Theo bản nháp [LLD 9.14](06-thiet-ke-chi-tiet/09-14-dashboard-va-so-lieu-theo-ngay.md) sau khi có Q47 và Q48 (người dùng, 02/01/2027): hạn của bộ nhận diện và phiên bản Agent đứng lại trong lúc server chặn cập nhật; chuyển nhóm không đếm lại. Dòng này giải quyết "còn hai câu chờ người dùng" của v1.61. LLD vẫn chưa duyệt, chờ review độc lập vòng 5; chưa có mã. Sửa theo: mục 9.14 bước 7. Chưa sửa theo: các mục đã nêu ở v1.61, chờ duyệt LLD.

**Thay đổi 02/01/2027 (v1.69).** [LLD 9.14](06-thiet-ke-chi-tiet/09-14-dashboard-va-so-lieu-theo-ngay.md) đã duyệt (tự duyệt, 02/01/2027, sau năm vòng review độc lập), chưa có mã. Dòng này giải quyết "Chưa sửa theo" và "chưa duyệt" của v1.61 và v1.68. (1) Trình duyệt gọi bốn tuyến của dashboard, mỗi tuyến một service, thay cho API Gateway hỏi song song; ý của [ADR 0020](adr/0020-bao-cao-o-report-service-dashboard-khong-service-rieng.md) giữ nguyên. (2) Trang Cảnh báo lọc theo nhóm cha bằng bản chép cây nhóm của Alert Management, và lọc thêm theo đối tượng. (3) Không đổi container hay topic. Sửa theo: mục 9.12 bước 1 và 2, 9.14, 11.5, 12.2, 18. Chưa sửa theo: không có.

**Trích dẫn cũ.** Trang này viết lại từ đầu cho repo này, thay một trang cùng mã 04.3 của dự án trước. Số mục và số bước được giữ nguyên, nên "04.3 mục 9.7 bước 8" trong mã và LLD vẫn trỏ đúng chỗ. "04.3 v0.8" hay "v0.15" là phiên bản của trang trước, không có trong repo. Mục và bước đã bỏ thì để trống số. Bảng ánh xạ các mã cũ khác nằm ở [phụ lục](#phụ-lục-các-mã-cũ-còn-được-dẫn).

## 1. Phạm vi

![Các khối của EDR Server: Console ở trên, luồng sự kiện từ Agent qua tiếp nhận, lưu trữ, phát hiện tới cảnh báo ở giữa, cập nhật và tích hợp ở dưới](images/kien-truc/01-tong-quan.svg)

| Khối | Làm gì | Hiện trạng |
| --- | --- | --- |
| S1 Tiếp nhận, quản lý Agent | Cấp danh tính, giữ kết nối, nhận sự kiện không mất không trùng | Đã có, kể cả lệnh, policy, tệp cách ly, khôi phục tệp, huỷ đăng ký và mã gỡ |
| S2 Lưu trữ, tìm kiếm | Chuẩn hoá theo OCSF, ghi ClickHouse, tra cứu | Đã có, gồm ngôn ngữ truy vấn, xuất tệp và cây tiến trình |
| S3 Phát hiện | Chạy luật trên sự kiện đã lưu, sinh cảnh báo | Luật lọc và luật đếm đã chạy, Console xem, viết, đổi chế độ, chạy thử và quét bù được; đối chiếu IoC với sự kiện mới và đối chiếu lùi 7 ngày đã có |
| S4 Cảnh báo | Gộp, giữ trạng thái xử lý, xuất | Đã có nhận, gộp, xem, lọc, đổi trạng thái, xuất và quy tắc email |
| S5 Quản trị, kiểm toán | Tài khoản, phiên, quyền, kiểm toán | Đã có |
| S6 Báo cáo, tích hợp | Gửi SIEM, email, kéo IoC từ TIP, báo cáo | Đã có trang Tích hợp: tình trạng SIEM, khai đích, gửi bản thử, gửi cảnh báo tới SIEM, gửi lại khi đứt, gửi lại một khoảng theo yêu cầu và cảnh báo hệ thống khi SIEM hỏng. Quy tắc email và hàng chờ đã có ở Alert Management, việc gửi email và lịch sử gửi ở Integration Service; kéo IoC ở Phase 5, báo cáo ở Phase 6 |
| S7 Kho cập nhật | Gói Agent, bộ nhận diện mã độc, gói luật | Đã nhập được gói có ký qua trang Gói cập nhật. Agent giả lập tải được gói đó qua Gateway và tự kiểm. Xoá được gói Agent và bộ nhận diện. Gói luật xem trước, áp dụng và gỡ được ở Detection engine. Phase 6 còn: chọn phiên bản đích, phát hành |
| S8 Web Console | Giao diện của SOC và quản trị viên | Đã có đăng nhập, Cảnh báo, Luật (xem, viết, đổi chế độ, chạy thử, khoảng trống, xem trước và áp dụng gói luật), Máy, Sự kiện, Tình trạng thu thập, Tích hợp (SIEM: tình trạng, khai đích, bản thử, khoảng chưa gửi và gửi lại), Quy tắc email, Gói cập nhật (xem, nhập, xoá), quản trị |

### 1.3 Ngoài phạm vi

- **Agent Windows.** Repo chỉ có Agent giả lập `edr-agent-sim`. Nó nói chuyện với server qua đúng hợp đồng công khai, nên server không biết mình đang gặp bản giả lập.
- **Nhiều máy chủ, tự chuyển khi hỏng.** Bản này chạy trên một máy (mục 10). Thiết kế giữ đường mở rộng (mục 14).
- **Server tự chặn tấn công.** Phát hiện phía server chỉ sinh cảnh báo. Người trực quyết định ra lệnh.
- **Tương quan nhiều Máy, SOAR, cô lập máy từ xa, diệt tiến trình từ xa.**

## 2. Mục tiêu và giới hạn

| # | Mục tiêu | Thiết kế trả lời bằng |
| --- | --- | --- |
| 1 | Server đã báo "đã nhận" thì sự kiện không mất. | `Ack` chỉ gửi sau khi bus ghi bền và mốc nhận đã lưu (9.1). |
| 2 | Mỗi sự kiện chỉ tính một lần, dù gửi lại bao nhiêu lần. | ID suy ra từ số thứ tự của Agent, loại trùng lúc đọc (9.1, 9.9). |
| 3 | Mỗi Agent có danh tính riêng, thu hồi được. | Chứng chỉ riêng từng Agent, khoá sinh tại máy (9.2, 9.7). |
| 4 | Phần chưa quét được phải hiện ra. | Khoảng trống phát hiện có dòng riêng cho người xem (9.10). |
| 5 | Mọi thao tác nhạy cảm truy được người làm. | Kiểm toán nằm trong cùng giao dịch với thao tác (9.8). |
| 6 | Một service bị chiếm thì hại ít nhất có thể. | Database, quyền topic và chứng chỉ riêng cho từng service (mục 16). |

**Khoá CA nằm trong tệp.** Khoá ký chứng chỉ Agent là một tệp ngoài image, chỉ container Agent Management mount được. Ai chiếm được container đó thì cấp được chứng chỉ Agent giả. Đưa khoá vào HSM hay KMS là việc sau bản này.

**Một ổ đĩa.** "Ghi bền" nghĩa là đã nằm trên đĩa của máy chủ này. Hỏng cả đĩa thì mất phần chưa sao lưu.

## 3. Ràng buộc

- **Cài được trong mạng không có Internet.** Mọi thành phần chạy bằng container kéo sẵn, không gọi dịch vụ đám mây.
- **Không phụ thuộc bộ máy quét nào.** Agent dùng bộ máy quét gì là việc của Agent. Server chỉ thấy kết quả quét, phiên bản bộ nhận diện mã độc và gói đã ký.
- **Hợp đồng với Agent thật chưa chốt.** Vì vậy proto nằm trong package `edr.lab.*` ([ADR 0003](adr/0003-hop-dong-lab-trong-buf-module-rieng.md)). Khi có hợp đồng chung, kiểu nghiệp vụ và quy tắc gửi lại giữ được, còn khung truyền có thể đổi (việc mở 1).
- **Agent là bên không tin được.** Máy đã nhiễm mã độc vẫn giữ chứng chỉ hợp lệ. Server lấy danh tính từ chứng chỉ và coi mọi trường Agent khai là dữ liệu cần kiểm.

## 4. Phương án đã cân nhắc

| Quyết định | Đã chọn | Đã bỏ, vì sao |
| --- | --- | --- |
| Chia service | Mỗi container một binary, chung một Go module, ranh giới do linter ép ([ADR 0001](adr/0001-mot-go-module-ranh-gioi-container-do-linter-ep.md)) | Nhiều module: thêm việc đồng bộ phiên bản mà không có người dùng ngoài. Một khối duy nhất: Gateway lộ ra ngoài sẽ nằm chung tiến trình với khoá CA. |
| Dữ liệu nghiệp vụ | Một PostgreSQL, mỗi service một database ([ADR 0002](adr/0002-database-va-role-rieng-cho-tung-service.md)) | Dùng chung database: service này sửa bảng của service kia mà không ai thấy. |
| Kho sự kiện | ClickHouse | Kho tìm kiếm toàn văn như OpenSearch: mạnh ở tìm chữ, còn việc chính ở đây là lọc theo cột, đếm và quét phần mới ghi. |
| Chuẩn hoá, ghi kho | Vector với VRL | Tự viết bằng Go: phải làm lại phần gom lô, thử lại, giữ offset. Đổi lại phải mang một bản vá ([ADR 0012](adr/0012-binary-vector-da-va-qua-ghcr-ghim-digest.md)). |
| Gửi cảnh báo sang SIEM | Go, trong Integration Service ([ADR 0017](adr/0017-gui-siem-bang-go-trong-integration-service.md)) | Vector: bỏ bản ghi đang chờ khi kết nối đứt mà không báo, và đọc đích từ tệp cấu hình nên Console không đổi được. |
| Chỗ chạy luật | Quét kho mỗi giây ([ADR 0013](adr/0013-luat-phat-hien-quet-kho-khong-dung-view.md)) | Luật là materialized view: một luật sai làm hỏng lần ghi của mọi sự kiện. Đọc thẳng bus: phải tự giữ trạng thái cửa sổ. |
| Ai giữ mốc nhận | Agent Management ([ADR 0010](adr/0010-agent-management-so-huu-moc-nhan.md)) | Agent Gateway giữ: hai Gateway có thể cùng dời mốc khi Agent chuyển kết nối. |
| Báo cáo và dashboard | Report Service cho báo cáo; dashboard do từng service tự đếm ([ADR 0020](adr/0020-bao-cao-o-report-service-dashboard-khong-service-rieng.md)) | Một service gom cho cả hai: nó dừng thì mất cả trang. Đặt ở Agent Management: việc dựng tệp nằm chung tiến trình với khoá CA. |

## 5. Bộ công nghệ

| Việc | Dùng | Ghi chú |
| --- | --- | --- |
| Service | Go | Một module, một image cho mỗi binary. |
| Gọi nội bộ | gRPC qua mTLS, TLS 1.3 | Mỗi service một chứng chỉ do Internal CA cấp; nơi nhận chỉ cho đúng danh tính gọi đúng RPC ([ADR 0007](adr/0007-mtls-noi-bo-cho-danh-tinh-va-quan-tri.md)). |
| Bus | Redpanda (giao thức Kafka) | TLS, SCRAM, quyền theo topic và consumer group. |
| Kho sự kiện | ClickHouse | Tài khoản riêng cho migration, ghi, đọc. |
| Dữ liệu nghiệp vụ | PostgreSQL | Role migration tách role chạy ([ADR 0009](adr/0009-tach-role-migration-va-runtime.md)). |
| Chuẩn hoá, ghi kho | Vector đã vá, VRL | Ghim theo digest. |
| Schema sự kiện | OCSF 1.4.0, phần riêng nằm trong trường `edr` | [06.4](06-thiet-ke-chi-tiet/04-luoc-do-su-kien.md) |
| Số đo | Prometheus | Hỏi mỗi 15 giây, giữ 7 ngày. |
| Web Console | React, TypeScript | API Gateway phục vụ tệp tĩnh. |

## 7. System Context

| Bên ngoài | Nối với | Qua | Hiện trạng |
| --- | --- | --- | --- |
| ① Agent | Agent Gateway, cổng 8443 | TLS lúc đăng ký, mTLS cho phiên và tải tệp | Đã có |
| ② Trình duyệt của SOC, quản trị viên | API Gateway, cổng 443 | HTTPS | Đã có |
| ③ SIEM | Integration Service gửi ra (phần Alert sink) | Syslog qua TLS, CEF | Đã có (Phase 5, Đợt 1) |
| ④ Máy chủ email | Integration Service gửi ra | SMTP qua TLS | Đã có (Phase 5, Đợt 2) |
| ⑤ TIP (nguồn IoC) | Integration Service kéo về, hoặc nhập tệp | TAXII 2.1, STIX 2.1 | Nhập tệp CSV (Phase 3), STIX 2.1 và kéo theo lịch từ nguồn TAXII 2.1 (Phase 5) đã có |
| ⑥ Bên phát hành gói cập nhật | Không nối trực tiếp. Administrator nhập tệp qua Console tới Update Service | Tệp có ký ([ADR 0018](adr/0018-khoa-ky-goi-nam-ngoai-server.md)) | Nhập tệp và tải gói đã nhập về Agent đã có (Phase 6) |

Agent luôn là bên mở kết nối. Server không cần mở cổng nào trên máy trạm, nên Agent sau tường lửa hay HTTP proxy vẫn dùng được. Mọi việc của Agent đi vào một cổng duy nhất (kênh ①).

## 8. Container

![Container theo ba tầng: hai cổng vào ở trên, các service ở giữa, bus và kho ở dưới](images/kien-truc/02-container.svg)

Sơ đồ lược bớt các đường giống nhau: Agent Management, Alert Management và Event Search cũng có database riêng trong PostgreSQL, và Identity & Access cũng gửi bản tin lên topic `alert`. Từ Phase 3, Event Search còn gọi Agent Management lấy phạm vi bị chặn khi chạy việc xuất tệp (các lượt tra thì API Gateway lấy rồi gửi kèm); đường này không vẽ. Detection engine chưa có trong hình này: nó đọc ClickHouse, ghi PostgreSQL, gửi topic `alert` và trả lời API Gateway về luật; đường phát hiện vẽ riêng ở mục 9.10. Integration Service cũng chưa có: nó đọc topic `alert`, có database riêng trong PostgreSQL, gửi ra SIEM qua mạng của tổ chức và trả lời API Gateway ở trang Tích hợp; đường gửi vẽ ở mục 9.10. Thiết kế email của Phase 5 thêm hai đường gọi nội bộ cũng không vẽ: Alert Management gọi Agent Management lấy cây nhóm, và gọi Integration Service giao cảnh báo cần email (mục 9.12 bước 9). Đường Integration Service gọi Detection engine để giao danh sách IoC của nguồn (gRPC, mTLS; mục 9.11 bước 3) cũng không vẽ, vì hình không có cả hai. Update Service cũng chưa có trong hình: nó có database riêng trong PostgreSQL, gửi topic `audit`, báo danh sách gói cho Agent Management, giao gói luật cho Detection engine và trả lời API Gateway ở trang Gói cập nhật. Report Service của Phase 6 chưa vẽ.

Hai cổng vào chỉ làm việc biên: kết thúc TLS, giới hạn tần suất, chuyển yêu cầu. Chúng không giữ khoá CA và không giữ dữ liệu nghiệp vụ. Nhờ vậy, chiếm được một cổng vào chưa đủ để cấp danh tính hay đọc kho.

### 8.1 Bảng container

| Container | Trách nhiệm | Giữ dữ liệu ở | Hiện trạng |
| --- | --- | --- | --- |
| Agent Gateway | Giữ kết nối của Agent, ghi sự kiện lên bus, phục vụ tải tệp | Không giữ dữ liệu nghiệp vụ | Đã có |
| Agent Management | Danh tính Agent, Máy, nhóm, phiên, mốc nhận, thu hồi, khoá Agent CA, lệnh, policy | PostgreSQL | Đã có, kể cả lệnh, policy, tệp cách ly, huỷ đăng ký và mã gỡ |
| API Gateway | Cửa vào của Console: REST, cookie, CSRF, chuyển tới service | Không | Đã có |
| Identity & Access | Người dùng, mật khẩu, phiên, quyền, kiểm toán của phần này; giữ bản gom kiểm toán của mọi service | PostgreSQL | Đã có, gồm bản gom kiểm toán |
| Event normalize | Vector: đọc bản gốc, đổi sang OCSF | Offset trên bus | Đã có |
| Event sink | Vector: ghi sự kiện vào ClickHouse; tuỳ chọn chuyển sự kiện sang SIEM, mặc định tắt | Offset trên bus | Ghi kho đã có; nhánh SIEM chưa làm, không thuộc Phase 5 |
| Event Search | Tra cứu sự kiện, đọc số đo cho Tình trạng thu thập; từ Phase 3 xuất tệp, giữ truy vấn đã lưu | PostgreSQL cho kiểm toán, truy vấn đã lưu và tệp xuất; đọc ClickHouse | Đã có |
| Detection engine | Luật, lượt quét, đối chiếu IoC, gộp cảnh báo | PostgreSQL; đọc ClickHouse | Đã chạy luật lọc, luật đếm, gửi cảnh báo, cho xem, viết và đổi chế độ luật, chạy thử trên dữ liệu cũ, quét bù khoảng trống, báo tình trạng phát hiện, đối chiếu IoC với sự kiện mới và đối chiếu lùi 7 ngày, nhận trọn danh sách của một nguồn IoC |
| Alert Management | Hồ sơ cảnh báo, trạng thái, xuất, quy tắc email | PostgreSQL | Đã nhận, loại trùng, gộp; có API và trang xem, lọc, đổi trạng thái, xuất; quy tắc email cho mọi nhóm hay một nhóm (xét trên bản chép cây nhóm) và hàng chờ giao |
| Integration Service | Gửi cảnh báo tới SIEM dạng CEF (phần Alert sink), gửi email, kéo IoC | PostgreSQL; offset của phần Alert sink trên bus | Đã có khung, khai đích SIEM, gửi bản thử, gửi cảnh báo, gửi lại khi kết nối đứt, ghi khoảng chưa gửi lúc tắt, gửi lại bằng tay và cảnh báo hệ thống khi SIEM hỏng. Email: khai máy chủ, gửi thư thử, cảnh báo khi máy chủ hỏng, hàng chờ, gửi thư cảnh báo và lịch sử gửi đã có. IoC: khai nguồn TAXII, kéo thử, kéo theo lịch và giao sang bộ phát hiện |
| Update Service | Kiểm chữ ký số và giữ gói Agent, bộ nhận diện mã độc, gói luật; báo danh sách gói cho Agent Management, giao gói luật cho Detection engine | PostgreSQL; kho tệp trên một volume mà Agent Gateway chỉ đọc | Nhập, kiểm chữ ký số, cất gói vào kho, soát kho, khoá gói khi gỡ khoá công khai, báo danh sách cho Agent Management, xoá gói Agent và bộ nhận diện, giao gói luật, tự xoá gói luật đã bị thay đã có; gỡ gói luật đã giao chưa có ([06.20](06-thiet-ke-chi-tiet/20-update-service.md), Phase 6) |
| Report Service | Dựng báo cáo chạy nền từ số liệu của các service khác, giữ báo cáo 90 ngày | PostgreSQL | Phase 6 |
| Prometheus | Thu số đo nội bộ | Đĩa riêng, 7 ngày | Đã có |
| PostgreSQL, Redpanda, ClickHouse | Kho và bus | | Đã có |

Ngoài các container chạy thường trực còn có công cụ chạy theo lệnh: `edr-dlq` (mục 11.4), lệnh phục hồi của Agent Management (mục 16) và `edr-vector-preflight`, kiểm cấu hình trước khi Vector khởi động.

**Mạng trong lab.** Compose có ba mạng. `ingress` chỉ có API Gateway. `backend` nối các service với nhau và với PostgreSQL. `data` chứa Redpanda, ClickHouse, Vector và Prometheus, không ra được Internet và không mở cổng nào ra máy chủ; service chỉ vào mạng này khi cần bus hoặc kho.

## 9. Các luồng xử lý

### 9.1 Xử lý sự kiện

**Hiện trạng:** đã có. Chi tiết: [06.1](06-thiet-ke-chi-tiet/01-giao-tiep-agent-server.md), [06.4](06-thiet-ke-chi-tiet/04-luoc-do-su-kien.md), [LLD 9.1](06-thiet-ke-chi-tiet/09-01-xu-ly-su-kien.md).

Ví dụ chạy suốt mục này: ai đó gõ sai mật khẩu ba lần trên máy KT-05. Ba sự kiện đăng nhập phải tới được trang Sự kiện, đúng ba dòng, kể cả khi mạng đứt giữa chừng.

![Luồng nhận lô: Agent gửi lô, Gateway giữ chỗ ở Agent Management, ghi bus, lưu mốc rồi mới trả Ack; sau đó Vector chuẩn hoá và ghi ClickHouse](images/kien-truc/03-nhan-lo.svg)

| Bước | Thành phần | Việc |
| --- | --- | --- |
| 1 | Agent | Ghi sự kiện vào hàng đợi trên đĩa, đánh số liên tục cho từng bản ghi, gửi theo lô. Một lô tối đa 256 bản ghi và 256 KiB. |
| 2 | Agent Gateway → Agent Management | `ReserveUplink`: kiểm phiên còn hiệu lực, bỏ phần đã nhận, **giữ chỗ** từng bản ghi còn lại. Giữ chỗ nghĩa là chụp lại nhóm, tên Máy, giờ nhận và mã băm nội dung lúc bản ghi tới lần đầu. |
| 3 | Agent Gateway → Redpanda | Gắn thông tin vừa giữ vào phong bì, ghi `agent.events.raw` (telemetry, cảnh báo tại máy) hoặc `agent.scan` (kết quả quét, cách ly, can thiệp). Chờ bus xác nhận đã ghi. |
| 4 | Agent Gateway → Agent Management | `CommitUplink`: kiểm lại phiên, dời **mốc nhận**, xoá phần giữ chỗ, trong một giao dịch. |
| 5 | Agent Gateway → Agent | `Ack` mang mốc mới. Agent xoá các bản ghi tới mốc đó. |
| 6 | Event normalize | Giải mã, tách lô thành từng sự kiện, tính `event_id`, đổi sang OCSF, ghi `events.norm`. Bản ghi lỗi sang DLQ, bản ghi tốt đi tiếp. |
| 7 | Event sink → ClickHouse | Ghi theo lô vào `events_raw`. View chuyển sang bảng `events`, đặt giờ ghi kho và hạn lưu. |
| 8 | Event Search → Console | Đọc theo hợp đồng ở 9.9. |

**Vì sao phải hai lần gọi.** Ghi bus trước rồi mới lưu mốc thì khi Gateway chết ở giữa, sự kiện bị gửi lại chứ không mất. Lưu mốc trước thì ngược lại: Agent xoá dữ liệu mà bus chưa có. Hệ thống chọn gửi trùng và loại trùng sau.

**Loại trùng nhờ đâu.** `event_id` là SHA-256 của bản cài, hàng đợi, luồng và số thứ tự. Gửi lại bao nhiêu lần, chia lô khác thế nào, ID vẫn như cũ. Kho có thể giữ hai dòng cùng ID; bên đọc chọn dòng ghi đầu tiên.

**Ba mốc giờ.** Mỗi sự kiện mang giờ phát sinh (đồng hồ của Agent), giờ nhận (Agent Management) và giờ ghi kho (ClickHouse). Gửi bù sau ba ngày mất mạng thì giờ phát sinh cũ, hai giờ sau mới. Tra cứu mặc định theo giờ phát sinh, còn luật quét theo giờ ghi kho để không sót phần gửi bù.

**Khi hàng đợi của Agent đầy**, Agent bỏ telemetry cũ nhất rồi gửi `GapNotice` khai khoảng số đã bỏ. Server ghi lại khoảng đó và hiện trên trang Máy, nên người trực biết chỗ nào thiếu dữ liệu. Khoảng có ba loại: Agent đã bỏ, hàng đợi được tạo lại, cần đối soát.

**Khi hàng đợi bị thay**, ví dụ Máy khôi phục ảnh đĩa cũ, hàng đợi cũ nghỉ vĩnh viễn. Agent còn gửi bằng hàng đợi đó thì phiên đóng với `QUEUE_EPOCH_RETIRED` và Agent tạo hàng đợi mới. Nhận lại sẽ làm một sự kiện mang hai nhóm khác nhau ([ADR 0010](adr/0010-agent-management-so-huu-moc-nhan.md)).

**Bản vá Vector.** Vector gốc có thể dời mốc đọc qua một bản ghi mà đích từ chối hẳn, và không để lại dấu. Bản vá ghi toạ độ của bản ghi đó ra log, để người vận hành lùi mốc và đọc lại sau khi sửa đích ([ADR 0012](adr/0012-binary-vector-da-va-qua-ghcr-ghim-digest.md)).

### 9.2 Đăng ký Agent

**Hiện trạng:** đã có. Chi tiết: [06.11](06-thiet-ke-chi-tiet/11-dang-ky-agent.md).

Máy mới chưa có danh tính nào. Nó dùng một **token đăng ký** do quản trị viên tạo để đổi lấy chứng chỉ riêng.

![Trình tự đăng ký: Agent gửi token và CSR, Gateway giới hạn tần suất, Agent Management kiểm token rồi ký chứng chỉ; trùng Máy thì chờ quản trị viên duyệt](images/kien-truc/04-dang-ky.svg)

| Bước | Thành phần | Việc |
| --- | --- | --- |
| 0 | Quản trị viên, Agent Management | Tạo token 32 byte ngẫu nhiên, gắn nhóm, hạn dùng và số lượt. Server chỉ lưu mã băm; token hiện đúng một lần. |
| 1 | Agent | Sinh `install_id` và cặp khoá P-384 tại máy, tạo CSR. Khoá riêng không rời máy. |
| 2 | Agent → Agent Gateway | Nối TLS, chỉ kiểm chứng chỉ của server vì Agent chưa có chứng chỉ. Gọi `Enroll` kèm token, CSR, `install_id`, `machine_guid` và thông tin máy. |
| 3 | Agent Gateway | Giới hạn tần suất theo IP trước, theo tổng sau; kiểm khuôn dạng. Gateway không kiểm token và không có khoá CA. |
| 4 | Agent Management | Kiểm CSR. Rồi trong **một giao dịch**: kiểm token, trừ một lượt, tạo Agent, ký chứng chỉ, ghi kiểm toán và cảnh báo "đăng ký mới" vào outbox. |
| 5 | Agent Gateway → Agent | Trả `EnrollResponse` gồm chứng chỉ, `agent_id` và danh sách địa chỉ Gateway. Lỗi về token (`TOKEN_INVALID`, `TOKEN_EXPIRED`, `TOKEN_EXHAUSTED`) thì Agent dừng, chờ token mới. Lỗi `RATE_LIMITED` hoặc `SERVER_UNAVAILABLE` thì thử lại, chờ lâu dần. |
| 6 | Agent | Cất chứng chỉ, mở kết nối mTLS mới và vào luồng 9.3. |

**Quy tắc:**

- **Trùng Máy thì chờ duyệt.** `machine_guid` trùng với một Agent đang hoạt động nghĩa là máy cài lại, hoặc có kẻ mạo danh. Server không tự quyết: tạo hồ sơ chờ quản trị viên duyệt, tối đa 24 giờ. Agent hỏi lại sau 10, 30 rồi 60 giây. Duyệt thì Agent cũ chuyển sang "đã thay thế" và chứng chỉ cũ bị thu hồi. Token chỉ trừ lượt khi được duyệt.
- **Token không vào log**, cả khi đúng lẫn khi sai.
- **Bí mật mã gỡ không trả ở bước này**, vì TLS lúc đăng ký mới xác thực một phía. Nó đi qua phiên mTLS ở 9.3 ([ADR 0006](adr/0006-cap-bi-mat-ma-go-qua-mtls.md)).
- Gọi lại `Enroll` không tạo Agent thứ hai (mục 10.2).

### 9.3 Mở phiên và gửi xuống

**Hiện trạng:** đã có mọi bước: phiên, trạng thái, lệnh quét, lệnh khôi phục tệp, và policy gồm lịch quét, loại trừ quét, chặn ứng dụng, từ Phase 6 thêm phiên bản Agent đích ([06.21](06-thiet-ke-chi-tiet/21-nang-cap-agent.md)). Chi tiết: [06.1](06-thiet-ke-chi-tiet/01-giao-tiep-agent-server.md), [LLD 9.3](06-thiet-ke-chi-tiet/09-03-gui-xuong-agent.md), [LLD 9.4](06-thiet-ke-chi-tiet/09-04-ket-qua-bao-ve-tai-may.md).

Agent giữ một kết nối gRPC hai chiều. Sự kiện đi lên và thông báo đi xuống cùng trên kết nối đó.

![Trình tự mở phiên và gửi xuống giữa Agent, Agent Gateway, Agent Management và quản trị viên](images/kien-truc/05-phien.svg)

| Bước | Thành phần | Việc |
| --- | --- | --- |
| 1 | Agent → Agent Gateway | Nối mTLS, gửi `Hello`: `install_id`, `machine_guid`, phiên bản, hàng đợi và mốc đã nhận của từng luồng. Gateway lấy `agent_id` từ **chứng chỉ**, không từ nội dung. `Hello` cũng khai từng mục policy Agent hỗ trợ và chuỗi băm của bản đang dùng. |
| 2 | Agent Gateway → Agent Management | `OpenSession`. |
| 3 | Agent Management | Kiểm Agent còn hoạt động, chứng chỉ chưa bị thu hồi, `install_id` và `machine_guid` khớp hồ sơ. Sai thì trả `DUPLICATE_SESSION` và ghi cảnh báo qua outbox, vì chứng chỉ có thể đã bị chép sang máy khác. Đúng thì phiên mới thay phiên cũ và đối chiếu mốc từng luồng. |
| 4 | Agent Gateway → Agent | `HelloResult`: giờ server, chu kỳ nhịp tim, mốc từng luồng. Agent chưa có bí mật mã gỡ thì nhận ở đây và phải xác nhận đã lưu. Mục policy nào lệch với server thì được lấy và đẩy xuống ngay sau đó, theo bước 8. |
| 5 | Quản trị viên, SOC Analyst → Agent Management | Sửa policy hoặc tạo lệnh. Nội dung lưu PostgreSQL trước. Một lần ra lệnh nhận tối đa 100 Máy, mỗi Máy một lệnh, lưu cùng bản ghi kiểm toán trong một giao dịch. SOC Analyst chỉ ra lệnh, không sửa policy. Sửa cây nhóm hoặc policy thì một giao dịch ghi phiên bản mới, tính lại **policy đích** của mọi nhóm bị ảnh hưởng và ghi kiểm toán. Các thay đổi chạy lần lượt; ai lưu theo bản đã cũ thì bị từ chối. Trả lời ngay sau commit, rồi mới phát thông báo ở bước 6. |
| 6 | Agent Management → `agent.downlink` | Ghi thông báo chỉ gồm `agent_id` và loại thay đổi. |
| 7 | Mọi Agent Gateway | Đọc mọi thông báo, bỏ qua Agent mình không giữ. |
| 8 | Agent Gateway ↔ Agent Management | Hỏi lại đúng cặp Agent và phiên, lấy nội dung mới nhất rồi đẩy xuống. Mỗi 60 giây đối chiếu lại toàn bộ phiên đang giữ, phòng khi mất thông báo. Với lệnh, Gateway gọi `FetchCommands`: Agent Management kiểm phiên còn hiện hành, ghi lệnh là Đã gửi, commit rồi mới trả nội dung. Gateway không nhớ lệnh nào đã đẩy; lệnh còn hạn mà Agent chưa xác nhận được đẩy lại cùng mã ở lần đối chiếu sau hoặc ở phiên sau. Với policy, Gateway gọi `FetchPolicy`: Agent Management trả các mục có chuỗi băm khác bản Agent đang dùng, và xoá báo cáo đang lưu của các mục đó trước khi trả, để không tin một báo cáo đã cũ. Mục Agent vừa báo lỗi với đúng bản này thì lần đối chiếu chỉ gửi lại sau 1 giờ. Lệnh khôi phục tệp chỉ được gửi sau khi Agent báo đã dùng danh sách ngoại lệ tệp có tệp đó, nếu không thì lần quét kế tiếp cách ly lại tệp vừa trả ([LLD 9.4 mục 6.1](06-thiet-ke-chi-tiet/09-04-ket-qua-bao-ve-tai-may.md#61-đường-đi)). |
| 9 | Agent → Agent Gateway | Báo `Ack`, `Status` hoặc `CommandResult`. Kết quả lệnh có luồng riêng, giữ chỗ, mốc và `Ack` như 9.1, rồi vào `agent.cmdresult`. Mỗi bản ghi là ảnh chụp đầy đủ của lệnh trên Máy, nên tới trùng hay đảo thứ tự vẫn ra cùng kết quả. Agent trả lời mỗi lần nhận policy bằng `PolicyReport`: từng mục đang dùng bản nào, lỗi gì. Gateway chuyển thẳng bằng `ReportPolicy`, không qua bus. Mất một báo cáo thì server còn thấy lệch nên gửi lại policy, và Agent luôn trả lời ([LLD 9.3 mục 21](06-thiet-ke-chi-tiet/09-03-gui-xuong-agent.md#21-trạng-thái-áp-dụng)). |
| 10 | Agent Management | Lệnh cho Agent đang tắt máy thì chờ tới hạn, mặc định 24 giờ theo giờ server. Quá hạn thì không gửi nữa. Agent ghi mã lệnh xuống đĩa trước khi chạy, nên nhận lại cùng lệnh thì không chạy lần hai. Agent Management đọc `agent.cmdresult` để cập nhật lệnh. Agent đã nhận mà im lặng 24 giờ, hoặc quá 7 ngày chưa xong, thì lệnh thành Không rõ kết quả; lệnh đã gửi mà chưa được xác nhận chỉ xét khi đã quá hạn. Kết quả tới muộn vẫn được ghi. Bảng trạng thái: [LLD 9.3 mục 5](06-thiet-ke-chi-tiet/09-03-gui-xuong-agent.md#5-trạng-thái). |
| 11 | Agent Gateway → `agent.status` | Ghi lúc nối, lúc ngắt và một bản gộp mỗi 60 giây. |
| 12 | Agent Management | Ngắt hợp lệ thì "mất kết nối" ngay. Im lặng 180 giây cũng vậy. Quá 30 ngày thì "mất liên lạc lâu" (9.7). |

**Vì sao thông báo không mang nội dung.** Bus có thể giao trễ hoặc giao hai lần. Thông báo chỉ bảo "có gì đó mới", còn nội dung lấy từ PostgreSQL lúc đẩy, nên Agent luôn nhận bản mới nhất.

**Ngoại lệ `machine_guid`.** Bước 3 chỉ bỏ qua `machine_guid` trong một trường hợp: hồ sơ Máy tạo từ Phase 0, khi server chưa lưu GUID (`identity_status = 'legacy_missing_guid'`). Khi đó Agent, chứng chỉ, số sê-ri và `install_id` vẫn phải khớp. Server không lấy GUID trong `Hello` điền vào hồ sơ, vì đó là dữ liệu tự khai.

**Giới hạn đã biết.** Bản sao có cùng khoá riêng và khai đúng cả `install_id` lẫn `machine_guid` thì server không phân biệt được với bản gốc. Hai bên sẽ thay phiên nhau, nên dấu hiệu là một Agent đổi phiên liên tục.

### 9.4 Kết quả bảo vệ tại máy

**Hiện trạng:** đã có bước 1 tới 5, gồm danh sách tệp đang cách ly dựng từ sự kiện và bản kê. Bước 6 đã chạy với Agent giả lập: trang Máy và bộ lọc hiện lớp bảo vệ, Máy không được bảo vệ đủ 15 phút thì SOC nhận cảnh báo riêng, quá 20 Máy trong một giờ thì một cảnh báo chung. Máy chưa từng có bộ nhận diện mà nối đủ 4 giờ, trong lúc server có bản để giao cho nó, cũng có cảnh báo. Chi tiết: [LLD 9.4](06-thiet-ke-chi-tiet/09-04-ket-qua-bao-ve-tai-may.md).

Agent tự quét và cách ly, không chờ server. Server nhận kết quả để người trực xem.

| Bước | Thành phần | Việc |
| --- | --- | --- |
| 1 | Agent | Gửi `ScanResult`: báo cáo lần quét (từ Phase 4 kèm nguồn là lệnh hay lịch, và mã lệnh nếu có), sự kiện cách ly hoặc khôi phục, sự kiện Agent bị can thiệp. Khi khởi động và mỗi ngày, gửi thêm bản kê đầy đủ các tệp đang cách ly, chia thành nhiều phần khi dài; mỗi phần kể đủ một khoảng mã nên đứng một mình được. |
| 2 | Agent Gateway | Ghi `agent.scan`, cùng quy tắc giữ chỗ, mốc và `Ack` như 9.1. Mỗi Agent tối đa 600 bản ghi một phút, vì bước 5 ghi từng tệp vào PostgreSQL ([LLD 9.4 mục 5.4](06-thiet-ke-chi-tiet/09-04-ket-qua-bao-ve-tai-may.md#54-một-agent-gửi-dồn)). |
| 3 | Event normalize, Event sink | Đổi sang OCSF, lưu ClickHouse 90 ngày làm lịch sử bảo vệ. |
| 4 | Detection engine | Có sự kiện can thiệp Agent thì sinh cảnh báo mức cao (9.10). |
| 5 | Agent Management | Đọc `agent.scan` bằng consumer group riêng để giữ **trạng thái hiện tại**. Lần quét gần nhất (Đợt 1 của Phase 4): chỉ nhận báo cáo mới hơn dòng đang có, so theo giờ nhận rồi số bản ghi, nên bản trùng hay tới muộn không đổi gì ([LLD 9.3 mục 6.4](06-thiet-ke-chi-tiet/09-03-gui-xuong-agent.md#64-topic-và-hai-consumer)). Tệp đang cách ly (Đợt 3): mỗi tệp giữ tin có vị trí mới nhất, cũng so theo giờ nhận rồi số bản ghi. Mỗi phần bản kê sửa đúng khoảng mã của nó, nên mất một sự kiện thì danh sách chỉ sai tới bản kê kế tiếp ([LLD 9.4 mục 5](06-thiet-ke-chi-tiet/09-04-ket-qua-bao-ve-tai-may.md#5-danh-sách-tệp-cách-ly)). |
| 6 | Agent → Agent Management | Báo trong mỗi `Status` lớp bảo vệ đang bật, bị tắt hay lỗi. Agent Management cộng dồn thời gian không được bảo vệ theo giờ của server; đủ 15 phút thì sinh cảnh báo hệ thống mức Cao, quá 20 Máy trong một giờ thì là một cảnh báo chung. Tắt máy bình thường không sinh cảnh báo. Máy chưa từng có bộ nhận diện thì đủ 4 giờ nối server mới báo ([LLD 9.4 mục 18 tới 29](06-thiet-ke-chi-tiet/09-04-ket-qua-bao-ve-tai-may.md#phần-hai--tình-trạng-lớp-bảo-vệ)). |
| 6 | Console | Trạng thái hiện tại lấy từ Agent Management, lịch sử lấy từ Event Search. |

### 9.5 Nâng cấp Agent

**Hiện trạng:** Phase 6. Đã có công cụ `edr-package` của bước 1, bước 2 và bước 3. Agent Management giữ danh mục các phiên bản đang có trong kho; Administrator xoá được một phiên bản khi Agent Management xác nhận không nhóm nào lấy nó làm đích. Bước 4 đã có, gồm xác nhận hạ phiên bản: đặt đích thấp hơn bản đang chạy mà không xác nhận thì Máy giữ nguyên bản cao hơn; phần đó của bước 8 chạy với Agent giả lập. Đã có bước 5 và 6. Bước 7–9 và 11 đã chạy với Agent giả lập: chờ ngẫu nhiên, hỏi trước khi tải và trước khi cài, tải tiếp khi đứt, kiểm chữ ký số và mã băm, cài vào ngăn trống rồi mở phiên bằng bản mới; trang Máy hiện từng trạng thái. Bước 10 cũng vậy: bản mới chạy thử 10 phút, không tốt thì Máy quay về bản cũ và trang ghi lý do. Máy im lặng sau khi được phép cài thành Lỗi sau 30 phút, hoặc 2 giờ khi không chắc Máy khác có nối mới vào được không; Administrator bấm **Thử lại** cho từng Máy. Gateway đã giới hạn số lượt tải ở bước 7. Gỡ khoá công khai thì gói chỉ ký bằng khoá đó không tải được nữa. Đã có bước 12: trang Gói cập nhật báo phiên bản đang ngừng, liệt kê Máy lỗi và lý do, rồi Administrator **Cho chạy tiếp**. Khoá nâng cấp sau khi khôi phục database và nút mở khoá ở đoạn cuối mục này cũng đã có. Chi tiết: [06.21](06-thiet-ke-chi-tiet/21-nang-cap-agent.md).

| Bước | Thành phần | Việc |
| --- | --- | --- |
| 1 | Bên phát hành | Đóng gói bằng công cụ `edr-package`: danh sách tệp kèm mã băm, rồi ký danh sách đó ([06.20 mục 4](06-thiet-ke-chi-tiet/20-update-service.md#4-định-dạng-gói)). Khoá bí mật không nằm trên server ([ADR 0018](adr/0018-khoa-ky-goi-nam-ngoai-server.md)). |
| 2 | Quản trị viên → Update Service | Tải gói lên qua Console. |
| 3 | Update Service | Kiểm chữ ký số bằng khoá công khai do người vận hành đặt trên máy chủ, kiểm phiên bản server tối thiểu và mã băm từng tệp. Sai thì từ chối và ghi kiểm toán. Đúng thì cất vào kho và báo Agent Management; từ đó phiên bản chọn được làm đích. |
| 4 | Quản trị viên → Agent Management | Đặt **phiên bản Agent đích** trong policy của nhóm: kế thừa, ghi đè và khoá như lịch quét. Đặt thấp hơn bản đang chạy thì phải xác nhận hạ phiên bản. |
| 5 | Agent Management | Thông báo cho các Agent bị ảnh hưởng như 9.3 bước 5–6. |
| 6 | Agent Gateway → Agent | `PolicyUpdate` mang mục phiên bản Agent đích, chỉ cho Agent đã khai hỗ trợ ([ADR 0019](adr/0019-ban-cap-nhat-di-qua-duong-policy.md)). |
| 7 | Agent → Agent Gateway | Chờ một khoảng ngẫu nhiên trong 30 phút, hỏi Agent Management qua phiên đang mở xem có được tải không ([ADR 0022](adr/0022-agent-hoi-truoc-khi-nang-cap.md)), rồi `GET /pkg/agent/<phiên bản>/<tệp>` qua mTLS trên **cùng cổng 8443**: `package.manifest` trước, chữ ký số của nó đúng thì mới tải các tệp còn lại. Đứt thì tải tiếp phần còn lại bằng `Range`. Gateway cho tối đa 32 lượt tải cùng lúc, quá thì trả "bận, thử lại sau N giây". |
| 8 | Agent | Kiểm mã băm và chữ ký số trước khi cài. Phiên bản thấp hơn bản đang chạy thì chỉ cài khi nhóm có xác nhận hạ mà Agent chưa dùng lần nào. |
| 9 | Agent | Hỏi lại lần nữa xem có được cài không. Được thì cài vào ngăn trống trong hai ngăn, chuyển ngăn, khởi động lại. |
| 10 | Agent | Bản mới không chạy tốt (tắt ba lần, treo, không nói chuyện được với server) thì bộ khởi động nằm ngoài hai ngăn quay về ngăn cũ. Agent báo lỗi và không tự thử lại phiên bản đó. |
| 11 | Agent → Agent Management | Mỗi lần hỏi ở bước 7 và 9 cũng là một lần báo tiến độ, ghi xuống database rồi mới trả lời. "Đã lên" chỉ khi Agent mở phiên với đúng phiên bản đó. Console hiện Đang chờ, Đang tải, Chờ khởi động lại, Đã lên hoặc Lỗi. |
| 12 | Agent Management | Trong 24 giờ có từ 5 Máy lỗi và hơn 20% số Máy đã thử thì ngừng phiên bản đó: mọi lần hỏi ở bước 7 và 9 đều bị từ chối. Gửi một cảnh báo hệ thống, chờ Administrator cho chạy tiếp. |

Server luôn nâng cấp trước Agent, để server mới hiểu cả Agent cũ lẫn mới.

Khôi phục database của Agent Management thì đích trong đó là đích cũ, nên mọi lần hỏi ở bước 7 và 9 bị từ chối tới khi Administrator xem lại và mở khoá ([06.21 mục 10.1](06-thiet-ke-chi-tiet/21-nang-cap-agent.md#101-khoá-nâng-cấp-sau-khi-khôi-phục-database)).

### 9.6 Cập nhật bộ nhận diện mã độc

**Hiện trạng:** Phase 6. Bộ nhận diện mã độc là dữ liệu mà bộ máy quét trên Agent dùng để nhận ra mã độc; bản cũ của trang này gọi là "chữ ký". Đã có bước 1 tới 8: chọn nhóm thử, bản mới tới nhóm đó trước, tự ra mọi Máy khi hết giờ thử và đủ điều kiện, giữ lại kèm cảnh báo hệ thống khi có dấu hiệu xấu, Cho đi tiếp, Bỏ và Phát hành ngay; cùng lời nhắc khi quá 7 ngày không nhập bản mới. Agent là agent giả lập. Tạm dừng, Chạy tiếp, Quay lại, bước 9 và đoạn khôi phục database ở cuối mục cũng đã có. Thiết kế ở [06.20 mục 20 tới 40](06-thiet-ke-chi-tiet/20-update-service.md#phần-hai--phát-hành-bộ-nhận-diện).

| Bước | Thành phần | Việc |
| --- | --- | --- |
| 1 | Quản trị viên → Update Service | Nhập tệp gói qua Console. Server không tự tải theo lịch. |
| 2 | Update Service | Kiểm chữ ký số. Đạt thì cất vào kho, chờ phát hành. |
| 3 | Quản trị viên | Bấm phát hành. Bản mới tới **nhóm thử** trước, tự ra mọi Agent sau 4 giờ tính từ lúc Máy đầu tiên của nhóm thử nạp xong, khi có ít nhất một Máy thử khoẻ và số Máy **chưa ổn** dưới 2 hoặc không quá 20%. Máy im lặng, Máy treo lúc nạp, và Máy đã chết vì bản này dù đã bật lại, đều là chưa ổn. Bản mới **bị giữ lại** kèm cảnh báo hệ thống khi có Máy nạp lỗi, quá nhiều tệp bị cách ly, 24 giờ chưa Máy nào nạp, hết giờ thử thêm 24 giờ mà vẫn chưa đủ điều kiện, gói không còn trong kho, hoặc database vừa khôi phục. Quản trị viên xem rồi **Cho đi tiếp** hoặc **Bỏ**. Tạm dừng, quay lại bản trước, hoặc phát hành ngay kèm lý do được. |
| 4 | Agent | Nhận bản cần có qua đường policy như 9.5 bước 5–6, lấy danh sách tệp của bản đó và so với bản đang có. Cùng nội dung đó có các lệnh rút (bước 9). |
| 5 | Agent → Agent Gateway | Tải phần khác nhau bằng `GET /pkg/content/<phiên bản>/<tệp>`, cùng cổng và cách tải tiếp như 9.5 bước 7. |
| 6 | Agent | Kiểm chữ ký số của danh sách và mã băm từng tệp, ghi vào thư mục được bảo vệ. Bản đang chạy và bản trước nó cùng nằm trên đĩa. |
| 7 | Agent → Agent Management | Hỏi server ngay trước khi thay bản đang chạy; server ghi lại rồi mới cho ([ADR 0023](adr/0023-hoi-truoc-khi-nap-bo-nhan-dien.md)). Được thì nạp từ thư mục đó. Nạp quá 10 phút chưa xong, hoặc Máy chết đột ngột ba lần trước khi bản mới chạy yên đủ 8 giờ, thì Agent tự về bản cũ và báo lỗi. Agent không gọi thẳng ra Internet. |
| 8 | Agent → Agent Management | Báo trong mỗi `Status` phiên bản đang dùng, số lần chết của nó và lỗi nạp gần nhất. Console chỉ ra Máy còn bản cũ. |
| 9 | Quản trị viên → Agent | Bấm Bỏ hoặc Quay lại sinh một **lệnh rút**: mọi bản cao hơn một phiên bản, được giao trước lúc đó, thì thôi dùng. Máy đang chạy bản đó về bản trước trên đĩa ngay, không cần mạng. Không có lệnh rút thì không Máy nào lùi. |

Khôi phục database của Agent Management thì bản đang thử bị giữ lại và bản đang phát hành tạm dừng, tới khi Administrator xem và cho chạy tiếp ([06.20 mục 27.3](06-thiet-ke-chi-tiet/20-update-service.md#273-khôi-phục-database)). Không Máy nào lùi theo database.

### 9.7 Vòng đời Agent

**Hiện trạng:** đã có mọi bước. Chi tiết: [LLD 9.7](06-thiet-ke-chi-tiet/09-07-vong-doi-agent.md).

![Các trạng thái của Agent: hoạt động, mất liên lạc lâu, đã thay thế, đã huỷ đăng ký, đã gỡ](images/kien-truc/06-vong-doi.svg)

**A. Huỷ đăng ký**

| Bước | Thành phần | Việc |
| --- | --- | --- |
| 1 | Quản trị viên → Agent Management | Bấm huỷ đăng ký, bắt buộc ghi lý do. Máy online hay offline đều như nhau. |
| 2 | Agent Management | Trong một giao dịch: chuyển sang "đã huỷ đăng ký", thu hồi chứng chỉ, huỷ các lệnh đang chờ, ghi kiểm toán và cảnh báo. Gateway đóng phiên theo bước 8. |
| 3 | Agent | Nhận lý do đóng phiên, hoặc nhận ở lần nối lại nếu đang offline. Xoá chứng chỉ, khoá và hàng đợi, thôi nối lại, nhưng giữ bí mật mã gỡ, khu cách ly và policy cuối cùng. Phần bảo vệ tại máy vẫn chạy. Server chỉ trả lý do này khi có bằng chứng: không có hồ sơ của Agent, hoặc thấy chứng chỉ ngoài thời hạn, thì chỉ bảo nối lại sau 5 phút ([LLD 9.7 mục 3.3](06-thiet-ke-chi-tiet/09-07-vong-doi-agent.md#33-agent-nghe-gì-và-dọn-gì)). |
| 4 | Quản trị viên → Agent Management | Nghi lộ khoá riêng thì thu hồi chứng chỉ khẩn cấp, bắt buộc ghi lý do. Agent dọn như ở bước 3, nhưng vẫn là Agent hiện hành nên lần cài lại phải chờ duyệt. Kiểm toán ghi cùng giao dịch; kiểm toán đang hỏng thì vẫn thu hồi được nhưng phải có bằng chứng dự phòng ([06.23](06-thiet-ke-chi-tiet/23-danh-tinh-va-quan-tri.md)). |

**B. Gỡ bằng mã**

| Bước | Thành phần | Việc |
| --- | --- | --- |
| 5 | Quản trị viên → Agent Management | Lấy **mã gỡ** cho một bản cài, ghi lý do. Hạn mặc định 24 giờ, chọn được 1 giờ–7 ngày. Mã có 16 ký tự, mang sẵn giờ hết hạn, xác thực bằng bí mật riêng của Agent ([ADR 0016](adr/0016-ma-go-tu-mang-gio-het-han.md)), hiện một lần, ghi kiểm toán. Agent đã huỷ đăng ký, bị thu hồi hoặc bị thay thế vẫn cấp được mã nếu từng xác nhận đã lưu bí mật và biết kiểm mã. Nghi lộ thì cấp lại bí mật: mọi mã cũ bị huỷ ([LLD 9.7 mục 6](06-thiet-ke-chi-tiet/09-07-vong-doi-agent.md#6-cấp-lại-bí-mật)). |
| 6 | Agent | Tự kiểm mã, không cần mạng. Sai 5 lần thì khoá 15 phút. Đúng thì gửi sự kiện gỡ qua luồng SCAN, chờ tối đa 30 giây rồi gỡ, xoá cả khu cách ly. Không còn chứng chỉ thì gỡ mà không báo được. |
| 7 | Agent Management | Đọc `agent.scan`, chuyển sang "đã gỡ", thu hồi chứng chỉ, ghi cảnh báo. Đúng mã đã cấp và còn hạn thì mức Thấp; mã hết hạn, đã bị huỷ hoặc server không biết thì mức Cao; không đối chiếu được vì database vừa khôi phục thì mức Trung bình ([LLD 9.7 mục 5.3](06-thiet-ke-chi-tiet/09-07-vong-doi-agent.md#53-đối-chiếu-mã-đã-dùng)). Không nhận được tin thì giữ trạng thái đang có và hiện giờ đã cấp mã. |

**C. Phần chung**

| Bước | Thành phần | Việc |
| --- | --- | --- |
| 8 | Agent Management → mọi Agent Gateway | Thông báo có thu hồi qua `agent.downlink`. Gateway nạp phần mới của **danh sách thu hồi**, đóng phiên đang mở với `UNENROLLED` khi bản cài đã kết thúc, `CERT_REVOKED` khi chỉ bị thu hồi. Phòng mất thông báo, Gateway còn hỏi mỗi 10 giây và nạp lại toàn bộ mỗi 5 phút. |
| 9 | Agent Management | Không thấy Agent quá 30 ngày thì chuyển "mất liên lạc lâu". Nối lại thì về "hoạt động". |
| 10 | Agent Management | Mọi thay đổi vòng đời sinh cảnh báo qua outbox ([ADR 0005](adr/0005-outbox-cho-canh-bao-quan-tri-va-dang-ky.md)). |

**Quy tắc:**

- Chứng chỉ Agent hạn 10 năm, Agent CA hạn 20 năm. Không có gia hạn: muốn chấm dứt sớm thì thu hồi.
- Internal CA cấp chứng chỉ cho các service là một CA khác, để chứng chỉ của Agent không gọi được service nội bộ ([ADR 0008](adr/0008-tach-ca-agent-va-ca-noi-bo.md)).
- Bản ghi Agent đã kết thúc không bị xoá, nên sự kiện và cảnh báo cũ vẫn tra ra Máy. Đăng ký lại thì có `agent_id` mới.
- Mã gỡ và bí mật tạo ra nó không vào log.
- Danh sách thu hồi cũ hơn 1 phút thì Gateway báo chưa sẵn sàng và từ chối tải tệp, đăng ký lại. Nó không cho qua một chứng chỉ có thể đã bị thu hồi.

### 9.8 Đăng nhập, phân quyền, kiểm toán

**Hiện trạng:** đã có bước 1–14. Bước 14 làm ở Phase 3: kho gom, topic `audit` và trang `/audit` với bản ghi của cả sáu nơi ghi (bản ghi của công cụ DLQ tới sau mỗi lần chạy lệnh); bốn service gửi mốc đầy đủ, từ Phase 5 thêm Integration Service và từ Phase 6 thêm Update Service, và trang hiện dữ liệu đầy đủ tới lúc nào; Administrator xuất được bộ lọc đang xem ra CSV, và đi từ cảnh báo, luật, Máy, tài khoản tới lịch sử kiểm toán của nó; phiên bỏ không quá hạn được Identity & Access đóng mỗi phút và có bản ghi `session.expire`. Chi tiết: [06.23](06-thiet-ke-chi-tiet/23-danh-tinh-va-quan-tri.md).

| Bước | Thành phần | Việc |
| --- | --- | --- |
| 1 | Người vận hành | Đặt mật khẩu Administrator đầu tiên bằng lệnh tại máy chủ. Không có mật khẩu mặc định. |
| 2 | Console → API Gateway → Identity & Access | Gửi tên và mật khẩu qua HTTPS. |
| 3 | Identity & Access | Kiểm khoá tạm, dải IP được phép, rồi so Argon2id. Sai 5 lần khoá 15 phút và sinh cảnh báo. |
| 4 | API Gateway → Console | Cookie phiên `__Host-edr_session` (`HttpOnly`, `Secure`, `SameSite=Strict`) và token chống CSRF. |
| 5 | Identity & Access | Phiên hết khi đăng xuất, 30 phút không thao tác, đủ 12 giờ, đổi IP, hoặc bị buộc đăng xuất. Mỗi tài khoản tối đa 3 phiên. |
| 6 | API Gateway → Identity & Access | Mỗi yêu cầu đều gọi `Check`: phiên còn sống không, vai trò này có được làm thao tác này không. |
| 7 | API Gateway → service | Kiểm CSRF cho thao tác ghi, bỏ mọi header danh tính do client tự gửi, chuyển danh tính đã kiểm qua mTLS. |
| 8 | Service | Chỉ nhận danh tính từ đúng chứng chỉ của API Gateway. Kiểm phạm vi nhóm, làm việc, ghi kiểm toán cùng giao dịch. |
| 9 | Administrator | Tạo, khoá, đổi vai trò, đặt lại mật khẩu, buộc đăng xuất. |
| 10 | Administrator | Đặt chính sách mật khẩu, thời hạn phiên, dải IP quản trị. |
| 11 | Identity & Access | Ba vai trò cố định: Administrator, SOC Analyst, Read-only. Xoá người dùng chỉ đánh dấu, để kiểm toán cũ còn tra ra tên. |
| 12 | Mọi service | Ghi kiểm toán qua thư viện chung, **cùng giao dịch** với thao tác. Không ghi được kiểm toán thì thao tác nhạy cảm không xảy ra. |
| 13 | PostgreSQL | Role chạy chỉ được thêm vào bảng kiểm toán, không sửa, không xoá. |
| 14 | Mọi service → Identity & Access → Console | Mỗi service khác gửi một bản sao của bản ghi kiểm toán qua hàng chờ và topic `audit`, kèm mốc cho biết bản sao đã đủ tới lúc nào; Identity & Access ghi bản ghi của mình thẳng vào bản gom. Chỉ Administrator tìm, xem, xuất. Bản gốc vẫn nằm tại chỗ ([ADR 0014](adr/0014-gom-ban-ghi-kiem-toan-ve-identity-access.md), Phase 3). |

### 9.9 Tra cứu sự kiện

**Hiện trạng:** đã có tra theo bộ lọc, tìm và đếm bằng câu truy vấn pipe, truy vấn đã lưu (riêng hoặc chia sẻ cho cả đội), xuất tệp CSV hay JSON Lines chạy nền (huỷ được, tệp giữ 24 giờ), cây tiến trình quanh một sự kiện (liên kết chắc chắn khi Agent gửi giờ tạo của tiến trình cha, không thì suy đoán theo PID) và Tình trạng thu thập.

| Bước | Thành phần | Việc |
| --- | --- | --- |
| 1 | Console → API Gateway | Gửi bộ lọc và khoảng thời gian. API Gateway kiểm phiên, quyền và lấy **phạm vi bị chặn sau khôi phục** từ Agent Management (mục 16). |
| 2 | Event Search | Kiểm trường, kiểu giá trị, độ phức tạp. Khoảng tối đa 30 ngày. |
| 3 | Event Search | Sinh SQL. Giá trị luôn đi bằng tham số. Điều kiện nhóm và thời gian do server thêm vào. |
| 4 | ClickHouse | Chạy bằng tài khoản chỉ đọc, tối đa 30 giây và 256 MiB mỗi truy vấn. |
| 5 | Event Search | Ghi kiểm toán người tra và bộ lọc **trước khi** trả kết quả. Ghi lỗi thì không trả. |
| 6 | Event Search | Xuất tệp chạy nền, tệp giữ 24 giờ. Tra và đếm không chạy nền: quá 30 giây thì tra trả phần đã tìm kèm mốc để tìm tiếp, đếm trả lỗi ([LLD 9.9](06-thiet-ke-chi-tiet/09-09-tra-cuu-nang-cao.md) mục 5.2 và 6). |
| 7 | Console, Event Search | Mở chi tiết JSON theo `event_id`, đi từ cảnh báo sang sự kiện, dựng cây tiến trình. |
| 8 | Event Search | Lưu truy vấn, lưu thành luật. |

**Hợp đồng đọc.** Mọi nơi đọc `events` làm đúng thứ tự: bỏ phạm vi bị chặn, bỏ dòng hết hạn, chọn lần ghi đầu của mỗi `event_id` **trên mọi nhóm**, rồi mới lọc nhóm. Lọc nhóm trước thì người chỉ xem được nhóm B có thể thấy bản sao thuộc nhóm B của một sự kiện vốn thuộc nhóm A. Quy tắc này nằm trong thư viện `internal/eventread`, dùng chung cho Event Search và Detection engine.

**Danh sách** có giờ, tên máy, loại, kết quả. Tên máy là tên lúc nhận sự kiện, không phải tên hiện tại.

**Tình trạng thu thập** cho biết dữ liệu đang tới đâu trong từng chặng. Event Search đọc số đo từ Prometheus bằng các truy vấn viết sẵn và trả bốn mức: Bình thường, Chậm (từ 60 giây), Suy giảm (từ 300 giây, hoặc lỗi kéo dài 60 giây), Chưa có số liệu (số đo cũ hơn 90 giây).

### 9.10 Phát hiện và lưu cảnh báo

**Hiện trạng:** đã có. Gói luật có ký của bước 1 đã có từ Phase 6: Administrator nhập gói, xem trước luật nào thêm, đổi, bỏ và luật nào vào Nháp vì hết chỗ, rồi áp dụng một lần trọn gói; luật mới vào Chạy thử. Lên phiên bản mới thì luật đang chạy giữ chế độ, luật bị bỏ khỏi gói thì Tạm dừng, và bản gói cũ rời kho. Gỡ được cả gói: mọi luật của nó Tạm dừng và tệp gói rời kho. Trang Luật đọc từng trang, lọc theo gói, tìm theo tên, và ghi luật thuộc gói nào, phiên bản nào, vì sao gói tạm dừng nó. Alert sink ở bước 14 đã đủ phần của Phase 5 Đợt 1: gửi mỗi bản tin một dòng CEF từ lúc bật, đóng sạch kết nối theo nhịp và gửi lại phần chưa được xác nhận sau khi kết nối đứt. Tắt rồi bật lại thì phần của lúc tắt là một khoảng chưa gửi; Administrator gửi lại được khoảng đó hay một khoảng giờ trong 7 ngày. SIEM hỏng quá 15 phút, hay bản tin chờ quá 5 ngày, thì Integration Service gửi cảnh báo hệ thống lên `alert` và mọi tài khoản thấy nó. Đã có luật lọc (chạy mỗi giây) và luật đếm, chạy từ kho tới hồ sơ cảnh báo (bước 4, 7, 8, 11–13), với ba luật mẫu (`certutil -urlcache`, `schtasks /create`, khoá `mscfile`) do lệnh `seed` tạo. Phát hiện và can thiệp Agent báo lên được hai luật đi kèm server chuyển thành cảnh báo (bước 1 phần luật đi kèm server). Ở bước 9 đã có chia đôi lát, đọc gọn và ghi khoảng trống. Trang Luật trên Console cho mọi vai trò xem luật, chế độ, tình trạng chạy và các phiên bản, qua API Gateway; Administrator và SOC Analyst tạo, sửa và nhân bản luật SOC, mỗi lần sửa một phiên bản, luật mới ở chế độ Nháp (bước 1 phần luật SOC tự viết, bước 2); đổi chế độ giữa Chạy thử, Bật cảnh báo và Tạm dừng cho luật mọi nguồn (bước 3), tạm dừng rồi chạy lại thì có một khoảng trống chờ người quyết. Trước khi bật, họ thử được một phiên bản trên sự kiện đã lưu của 1–7 ngày: thấy tiến độ, số cảnh báo dự kiến và vài kết quả mẫu, huỷ được giữa chừng; lượt thử chạy riêng và không tạo cảnh báo. Khoảng trống phát hiện (bước 15) hiện ở trang chi tiết luật kèm lý do và đoạn giờ, trang Luật nói luật còn bao lâu chưa quét: khoảng do lỗi luật hoặc gỡ chặn tự được quét bù, khoảng do tạm dừng hoặc quá nhiều kết quả chờ người quyết quét bù hay bỏ qua, phần quá hạn lưu hiện là đã mất, và họ yêu cầu quét lại được một đoạn tự chọn. Khi việc phát hiện gặp sự cố (luật bỏ lát hoặc chưa phủ hết, quét chậm, đồng hồ kho lùi, không lấy được phạm vi bị chặn, dữ liệu hết hạn trước khi quét), Detection engine tự gửi cảnh báo "Tình trạng phát hiện" lên topic `alert`, và từ cảnh báo về một luật mở được luật đó. Việc dọn mỗi giờ xoá dữ liệu cũ của Detection engine. Sự kiện mới được đối chiếu với danh sách IoC bằng luật hệ thống "Đối chiếu IoC" trên làn riêng, mỗi IoC mỗi Máy mỗi ngày một cảnh báo; IoC mới còn được đối chiếu lùi với sự kiện của 7 ngày trước (bước 10). Chi tiết: [06.16](06-thiet-ke-chi-tiet/16-detection-engine-va-luat.md), [06.19](06-thiet-ke-chi-tiet/19-alert-management.md).

![Từ sự kiện đã lưu tới cảnh báo: Detection engine quét ClickHouse, ghi kết quả vào PostgreSQL, gửi bản tin lên topic alert, Alert Management nhận và lưu](images/kien-truc/07-phat-hien.svg)

**A. Luật**

| Bước | Thành phần | Việc |
| --- | --- | --- |
| 1 | SOC, gói luật, server | Luật có ba nguồn: SOC tự viết, luật đi kèm server, và gói luật có ký. Luật trong gói chỉ vào hệ thống khi Administrator xem trước rồi áp dụng ([06.16 mục 21, 22](06-thiet-ke-chi-tiet/16-detection-engine-va-luat.md#21-xem-trước)). |
| 2 | Detection engine | Kiểm cú pháp, trường và giới hạn khi lưu. Mỗi lần sửa tạo một phiên bản. |
| 3 | SOC | Chọn chế độ: Nháp, Chạy thử (ghi kết quả, không báo), Bật cảnh báo, Tạm dừng. Luật đi kèm server và luật trong gói chỉ đổi được chế độ; muốn sửa thì nhân bản. |

**B. Luật tức thời**

| Bước | Thành phần | Việc |
| --- | --- | --- |
| 4 | Detection engine | **Luật lọc** hỏi "sự kiện này có đáng ngờ không". Chu kỳ ngắn nhất 1 giây, khi đó gọi là luật tức thời. Tối đa 100 luật đi chung một lượt đọc. Luật mẫu gồm `certutil -urlcache`, `schtasks /create` và ghi khoá `mscfile\shell\open\command`. |

Bước 5 và 6 để trống.

**C. Quét**

| Bước | Thành phần | Việc |
| --- | --- | --- |
| 7 | Detection engine | Nhận việc đến hạn trong PostgreSQL, giữ 120 giây. Nhiều bản chạy song song không giẫm nhau nhờ `SKIP LOCKED`. |
| 8 | Detection engine → ClickHouse | Đọc từ mốc của luật tới **mốc đọc an toàn** do kho trả về, mỗi lát tối đa 5 phút. |
| 9 | Detection engine | Quá nhiều kết quả hoặc quá chậm thì chia đôi lát. Chia hết mức vẫn quá thì **đọc gọn**, đánh dấu cảnh báo "chưa đủ" và để lại khoảng trống phát hiện. |
| 10 | Detection engine | Đối chiếu IoC với sự kiện mới mỗi giây, trên làn riêng, danh sách đi kèm câu truy vấn. Có IoC mới thì **đối chiếu lùi** tối đa 7 ngày và tạo cảnh báo thật ([06.17](06-thiet-ke-chi-tiet/17-ioc.md)). |

**D. Gộp và gửi**

| Bước | Thành phần | Việc |
| --- | --- | --- |
| 11 | Detection engine | Bỏ sự kiện luật này đã khớp. Gộp theo **thực thể** (bản cài, IP, tài khoản) trong cửa sổ 24 giờ. Báo ngay lần đầu, sau đó gom lại 5 phút một lần. |
| 12 | Detection engine | Một giao dịch PostgreSQL ghi kết quả khớp, cảnh báo đang gộp, bản tin chờ gửi và mốc mới của luật. Sau đó gửi bản tin lên topic `alert`. |
| 13 | Alert Management | Nhận bản tin, bỏ bản đã thấy, cộng vào hồ sơ theo `alert_id`. Vị trí đọc nằm cùng giao dịch, nên khôi phục từ bản sao cũ thì tự đọc lại phần thiếu. |
| 14 | Integration Service (Alert sink) | Đọc `alert` bằng consumer group riêng, gửi mỗi bản tin một dòng CEF tới SIEM. Kết nối đứt thì gửi lại 5 phút trước đó, SIEM bỏ trùng theo ID bản tin (Phase 5). |
| 15 | Detection engine | **Khoảng trống phát hiện**: mọi đoạn chưa quét đủ có một dòng cho người xem, kèm lý do, và quét bù được. |

**Luật đếm** hỏi "có quá nhiều sự kiện giống nhau không", ví dụ một IP đăng nhập sai quá 10 lần trong 10 phút. Nó dùng cùng đường đọc, chu kỳ mặc định 60 giây. Cửa sổ trượt theo giờ phát sinh, vì câu hỏi là kẻ tấn công thử bao nhiêu lần trong 10 phút thật.

**Vì sao cần mốc đọc an toàn.** Kho đóng dấu giờ lúc bắt đầu ghi, nhưng dòng chỉ đọc được khi ghi xong. Luật quét tới "bây giờ" sẽ đi qua một lần ghi chậm và bỏ sót vĩnh viễn. View `ingest_horizon` trả giờ bắt đầu của lần ghi cũ nhất còn chạy; luật chỉ đọc tới đó.

### 9.11 Nhập IoC

**Hiện trạng:** đã có nhập danh sách từ tệp CSV, và từ Phase 5 thêm tệp STIX 2.1 nhập tay (IoC chưa hỗ trợ thì bỏ qua và đếm); trang IoC xem, lọc, thu hồi, loại trừ, xoá danh sách và nói rõ khi IoC chưa được đối chiếu; sự kiện mới được đối chiếu và thành cảnh báo, IoC mới được đối chiếu lùi với sự kiện của 7 ngày trước và trang IoC hiện tiến độ theo danh sách, IoC hết hạn thôi được đối chiếu và hết hạn quá 30 ngày thì dọn; trang IoC hiện lần khớp gần nhất, và từ cảnh báo IoC mở được đúng IoC để thu hồi hoặc loại trừ (bước 2, 4, 7, 8, 9). Phase 5 làm phần kéo từ nguồn ngoài (bước 1, 3, 5): đã khai được nguồn TAXII 2.1 và kéo thử, bật, tắt trên trang Tích hợp ([06.22 mục 33–48](06-thiet-ke-chi-tiet/22-integration-service.md#33-nguồn-ioc-đợt-3-mục-tiêu-và-ranh-giới)); Integration Service kéo nguồn đang bật theo chu kỳ đã khai, mỗi đêm kéo lại toàn bộ, và giao trọn danh sách sang bộ phát hiện. Lần giao làm mất quá nửa danh sách đang đối chiếu thì phần gỡ bị giữ còn phần mới vẫn vào; trang nguồn hiện số sẽ mất, Administrator áp hoặc bỏ, và có một cảnh báo hệ thống. IoC đã thu hồi ở danh sách của nguồn không quay lại ở các lần kéo sau, trừ khi nguồn phát hành phiên bản mới hơn. Nguồn tắt thì IoC giữ tới hạn; xoá nguồn thì danh sách của nó bị gỡ còn cảnh báo đã tạo vẫn xem được; nguồn đang bật mà hỏng quá 24 giờ thì có một cảnh báo hệ thống cho riêng nó. Trang nguồn hiện số bỏ vì trần, gồm trần của nguồn và trần chung. Lượt kéo gặp trên 100.000 chỉ dấu hay giá trị thì hỏng chứ không cắt bớt. Chưa chứng minh: server TIP thật, mới thử với server TAXII giả lập. Thiết kế ở [06.17](06-thiet-ke-chi-tiet/17-ioc.md). IoC là dấu hiệu nhận biết đã biết trước, như mã băm của mã độc hay IP của máy điều khiển.

| Bước | Thành phần | Việc |
| --- | --- | --- |
| 1 | Quản trị viên → Integration Service | Khai nguồn TAXII 2.1, lịch kéo, bí mật truy cập (lưu mã hoá). Kéo thử, xem số nhận và số bỏ qua, rồi mới bật nguồn. |
| 2 | Detection engine; Integration Service từ Phase 5 | Nhận tệp do người dùng nhập (CSV, từ Phase 5 thêm STIX 2.1), hoặc phần mới kéo về. Kiểm khuôn dạng, chuẩn hoá. IoC loại chưa hỗ trợ trong STIX thì bỏ qua và đếm. |
| 3 | Integration Service → Detection engine | Gửi theo lô qua gRPC. Mặc định tối đa 20.000 IoC mỗi nguồn; nguồn có nhiều hơn thì giữ phần mới nhất. |
| 4 | Detection engine | Thay trọn danh sách trong một giao dịch. Đứt giữa chừng thì bản cũ vẫn dùng. Bản kéo bị giữ (bước 5) thì phần mới vẫn vào, chỉ phần gỡ chờ. |
| 5 | Integration Service | Mỗi giờ kéo phần mới. Mỗi đêm kéo lại toàn bộ để bắt các IoC đã bị nguồn xoá. Lần kéo làm mất quá nửa danh sách thì giữ bản cũ và chờ quản trị viên xác nhận. |
| 7 | Detection engine | Sự kiện mới được đối chiếu bằng lượt quét mỗi giây. Sự kiện cũ được đối chiếu lùi tối đa 7 ngày (9.10 bước 10). |
| 8 | Detection engine | IoC hết hạn thôi được đối chiếu; hết hạn quá 30 ngày thì dọn. |
| 9 | SOC | Xem và tìm IoC; thu hồi, loại trừ, xoá danh sách. Thêm IoC bằng cách nhập tệp. |

Bước 6 để trống: nó từng làm mới bảng tra mà view ghi dùng để gắn nhãn.

**Quy tắc.** Danh sách IoC không nằm trong đường ghi sự kiện. Gắn nhãn lúc ghi thì bảng tra lỗi sẽ làm mọi lần ghi dừng lại, nên IoC đi cùng đường quét với luật ([ADR 0013](adr/0013-luat-phat-hien-quet-kho-khong-dung-view.md)). Danh sách mới chỉ có hiệu lực sau khi đã kiểm trọn. Danh sách đặt ở PostgreSQL của Detection engine và đi kèm câu truy vấn (việc mở 17).

**Khác với luật mới.** Luật vừa bật không xét dữ liệu cũ. IoC thì có, vì chỉ dấu thường được công bố sau khi cuộc tấn công đã xảy ra.

### 9.12 Xử lý cảnh báo trên Console

**Hiện trạng:** đã có phần của Phase 3: danh sách cảnh báo mới nhận trước, mở sẵn phần chưa đóng, có bộ lọc và ô tìm, kèm số cảnh báo đã xử lý mà còn tiếp diễn (bước 1); đếm theo mức độ và trạng thái ở API (bước 2); trang chi tiết với các Máy kèm IP kết nối, sự kiện mẫu kèm việc Agent đã làm, đối tượng, nhịp xuất hiện và lịch sử trạng thái, cảnh báo IoC có thêm chỉ dấu đã khớp và tên các danh sách (bước 3); mở sự kiện gốc theo ID kèm giờ phát sinh, nói rõ sự kiện đã quá hạn lưu hay chưa đọc được, xem hết sự kiện của cảnh báo, mở cây tiến trình (bước 4); đổi trạng thái một hoặc nhiều cảnh báo (bước 5); xuất cảnh báo đã chọn ra CEF hoặc STIX 2.1, dòng CEF có số Máy, tên Máy và giá trị IoC, dựng bằng hàm dùng chung với phần gửi SIEM (bước 7). Chưa có: người dùng của bước 3. Bước 6 đã có quét và khôi phục tệp bị cách ly. Bước 8 đã có: chọn mọi nhóm hay một nhóm (gồm cả nhóm con) và chọn nguồn; Agent Management trả cây nhóm cho Alert Management. Bước 9 đã có phần của Alert Management (đồng bộ cây nhóm, xếp hàng trong giao dịch nhận, xét lại theo cây mới, giao, đối soát, thư báo nhóm không còn, cảnh báo hệ thống); Integration Service đã nhận và gửi thư: Nghiêm trọng gửi ngay trong trần, còn lại gom, thử lại tới 24 giờ, thư báo nhóm không còn. Trang lịch sử gửi, tình trạng theo quy tắc và việc dọn lịch sử quá 30 ngày đã có. Cả đường đã kiểm trên lab: `lab-smoke` đưa thư về một cảnh báo Nghiêm trọng của KT-05 tới máy chủ thư giả, `lab-console` đi từ khai máy chủ tới mở cảnh báo bằng liên kết trong thư, `lab-upgrade` nâng từ Đợt 1 và lùi về. Chi tiết: [06.19](06-thiet-ke-chi-tiet/19-alert-management.md), [06.22 mục 19–32](06-thiet-ke-chi-tiet/22-integration-service.md#19-email-đợt-2-mục-tiêu-và-ranh-giới).

| Bước | Thành phần | Việc |
| --- | --- | --- |
| 1 | Console → Alert Management | Danh sách, mới nhất trước. Đầu trang luôn hiện số cảnh báo đã xử lý mà còn tiếp diễn. Lọc theo thời gian, mức độ, trạng thái, nguồn, Máy, nhóm, và từ Phase 6 theo đối tượng (mã băm, IP, tài khoản); tìm theo luật, tên máy, mã băm, IP. |
| 2 | Alert Management | Đếm theo mức độ và trạng thái cho dashboard. Từ Phase 6 thêm mười đối tượng ở nhiều Máy nhất và các cảnh báo Mới chờ lâu nhất (mục 9.14). |
| 3 | Alert Management | Chi tiết: luật, mức độ, số lần, lần đầu, lần cuối, lịch sử trạng thái, các Máy kèm tên, IP, nhóm và người dùng. |
| 4 | Console → Event Search | Mở tối đa 50 sự kiện của cảnh báo theo `event_id` kèm giờ phát sinh, xem cây tiến trình. |
| 5 | Console → Alert Management | Đổi trạng thái một hoặc nhiều cảnh báo, tối đa 100, được cả hoặc không cái nào. Chọn "Cảnh báo sai" thì phải ghi lý do, "Đã xử lý" thì tuỳ. Lịch sử và kiểm toán ghi cùng giao dịch. |
| 6 | Console → Agent Management | Ra lệnh trên Máy ngay từ cảnh báo: quét, khôi phục tệp cách ly. Khôi phục kèm ngoại lệ cho đúng nội dung tệp đó trên Máy đó, để lần quét sau không cách ly lại. |
| 7 | Alert Management | Xuất STIX 2.1 hoặc CEF, tối đa 100 cảnh báo và 8 MiB. Từ Phase 5 dùng chung hàm dựng CEF với phần gửi SIEM; bộ mẫu đặt ở `internal/contract/alertcontract/testdata/cef/`. |
| 8 | Quản trị viên | Đặt quy tắc email: mức độ tối thiểu, nhóm (gồm cả nhóm con), nguồn, địa chỉ người nhận. |
| 9 | Alert Management → Integration Service | Lần đầu một cảnh báo khớp quy tắc thì vào hàng chờ, trong cùng giao dịch nhận bản tin, rồi được giao bằng `DeliverEmailMatches` (gRPC, mTLS). Quy tắc theo nhóm xét trên bản chép cây nhóm mà Alert Management đồng bộ từ Agent Management mỗi 10 giây (`GetGroupDirectory`). Mức Nghiêm trọng gửi ngay (tối đa 10 thư mỗi quy tắc và người nhận trong 10 phút), còn lại gom 1–5 phút; mỗi người nhận một thư riêng. Mỗi cảnh báo tối đa một email cho mỗi quy tắc. Chi tiết: [06.19 mục 16–29](06-thiet-ke-chi-tiet/19-alert-management.md#16-email-mục-tiêu-và-ranh-giới), [06.22 mục 19–32](06-thiet-ke-chi-tiet/22-integration-service.md#19-email-đợt-2-mục-tiêu-và-ranh-giới). |

**Trạng thái:** Mới, Đang xử lý, Đã xử lý, Cảnh báo sai. Không có đường về Mới. Cảnh báo đã đóng không tự mở lại khi có bản tin mới, nhưng Console hiện "còn N lần sau khi đóng".

**Hai người cùng sửa** thì người sau được báo và tải lại, nhờ một số thứ tự riêng cho trạng thái. Bản tin mới tới không làm tăng số đó, nên không gây báo nhầm.

**Thời hạn.** Cảnh báo giữ 365 ngày kể từ bản tin gần nhất. Sự kiện gốc hết hạn sớm hơn; Console phải nói rõ là hết hạn, không để trống.

### 9.13 Tóm tắt

| Luồng | Qua đâu | Ghi bền ở | Mất thông báo thì sao |
| --- | --- | --- | --- |
| Sự kiện lên | gRPC, rồi `agent.events.raw`, `agent.scan`, `events.norm` | ClickHouse | Agent gửi lại từ mốc |
| Trạng thái Agent | `agent.status` | PostgreSQL | Bản gộp 60 giây sau sửa lại |
| Gửi xuống | `agent.downlink`, rồi gRPC | PostgreSQL | Gateway đối chiếu mỗi 60 giây |
| Cảnh báo | outbox, rồi `alert` | PostgreSQL | Outbox gửi lại cho tới khi bus nhận |
| Tải tệp | HTTPS `GET /pkg/…` | Kho tệp | Tải tiếp bằng `Range` |
| Thao tác trên Console | REST, rồi gRPC | PostgreSQL của service | Người dùng thấy lỗi và làm lại |

### 9.14 Dashboard và số liệu theo ngày

**Hiện trạng:** chưa có mã; thiết kế đã duyệt ở [LLD 9.14](06-thiet-ke-chi-tiet/09-14-dashboard-va-so-lieu-theo-ngay.md) (tự duyệt, 02/01/2027), làm ở ticket 26 tới 29 của Phase 6. Luồng này trả lời: bao nhiêu Máy đang được bảo vệ đúng quy định, thứ gì đang lan, việc nào bị bỏ quên.

| Bước | Thành phần | Việc |
| --- | --- | --- |
| 1 | Console → API Gateway | Mở trang Dashboard. Mỗi khối hỏi một tuyến riêng, tự làm mới mỗi phút khi thẻ đang hiện. |
| 2 | Agent Management | Chấm từng Máy theo sáu tiêu chí: lớp bảo vệ, kết nối, policy, bộ nhận diện, phiên bản Agent, lần quét. Kết quả là đạt, không đạt hoặc chưa biết. Chấm ngay lúc đọc, không lưu kết quả theo Máy; chỉ lưu lúc Máy bắt đầu đi sau (bước 7). |
| 3 | Alert Management | Đếm cảnh báo theo mức độ và trạng thái, mười đối tượng có ở nhiều Máy nhất, và năm cảnh báo Mới chờ lâu nhất. |
| 4 | Console | Bấm vào một con số thì mở danh sách Máy hoặc cảnh báo với đúng bộ lọc của con số đó. |
| 5 | Agent Management | 03:00 mỗi ngày (giờ Việt Nam) ghi số Máy theo kết quả của từng nhóm, kèm vị trí của nhóm trong cây hôm đó. Lỡ giờ thì ghi bù trong ngày; hết ngày thì để trống. Đồng hồ sai không làm ngày đã ghi thành trống. Giữ 365 ngày. |
| 6 | Administrator → Agent Management | Đổi mốc của các tiêu chí, dùng chung cho cả tổ chức, có hiệu lực ngay. |
| 7 | Agent Management | Mỗi phút ghi Máy nào bắt đầu đi sau policy, bộ nhận diện hay phiên bản Agent, từ lúc nào; Agent báo đã đi kịp thì xoá ngay. Hạn của ba tiêu chí đó đếm từ lúc này tới lần cuối server thấy Máy, không đếm lại khi có bản mới hơn (Q45) hay khi chuyển nhóm (Q48). Server chặn cập nhật (ngừng phiên bản, tạm dừng bộ nhận diện, gói rời kho, khoá sau khôi phục) thì hạn của món đó đứng lại và Máy không hiện không đạt vì nó; hết chặn thì đếm tiếp (Q47). |

**Quy tắc.** Sáu tiêu chí chỉ được định nghĩa một chỗ; dashboard, trang Máy, số liệu theo ngày và báo cáo cùng dùng. Thiếu tin thì là chưa biết, không phải không đạt. Một service dừng thì chỉ khối của nó báo lỗi. Người xem chỉ thấy số của các nhóm được cấp.

## 10. Triển khai

Bản hiện tại chạy trên **một máy Linux, mỗi service một bản**, bằng Docker Compose. Compose dựng ảnh, tạo CA, cấp chứng chỉ nội bộ, chạy migration rồi mới khởi động service. Kubernetes để dành cho lúc cần nhiều máy.

| Cổng công bố | Của | Ghi chú |
| --- | --- | --- |
| 8443 | Agent Gateway | Đăng ký, phiên, tải tệp |
| 443, mặc định chỉ nghe ở `127.0.0.1` | API Gateway | Mở cho máy khác bằng `EDR_API_GATEWAY_PUBLISH` |

PostgreSQL, Redpanda, ClickHouse và Prometheus không công bố cổng nào.

### 10.1 Chia tải khi có nhiều bản

Mục này là hướng cho bản nhiều máy, chưa làm.

| Đoạn | Cách chia | Lưu ý |
| --- | --- | --- |
| Agent → Agent Gateway | Bộ chia tải tầng 4, hoặc Agent tự thử lần lượt danh sách địa chỉ nhận lúc đăng ký | Không giải mã ở bộ chia tải, vì mTLS phải kết thúc ở Gateway. Phải chuyển IP thật bằng PROXY protocol, nếu không giới hạn theo IP tính nhầm mọi máy vào một nguồn. |
| Trình duyệt → API Gateway | Bộ chia tải hoặc địa chỉ ảo | API Gateway không giữ phiên, bản nào cũng phục vụ được. |
| Service → service | gRPC chia theo **từng lời gọi** ở phía gọi | Kết nối gRPC sống lâu. Chia theo kết nối thì mọi lời gọi dồn vào một bản. |
| Service → PostgreSQL | Bản chính và bản dự phòng | Đây mới là điểm yếu thật của cụm, không phải gRPC. |

Agent Gateway đã thử được với hai bản cùng lúc: phiên chuyển bản, thu hồi và thay phiên đều có kiểm thử.

### 10.2 Quy tắc của đường đăng ký và phiên

| Quy tắc | Nội dung |
| --- | --- |
| Không giữ trạng thái | Gateway chỉ giữ kết nối đang mở, bản sao danh sách thu hồi và bộ đếm tần suất. Mọi thứ khác nằm ở PostgreSQL của Agent Management, nên bản nào chết cũng không mất dữ liệu. |
| `Enroll` gọi lại không trùng | Cùng `install_id`, cùng khoá công khai và token thì nhận lại đúng kết quả cũ, kể cả khi token đã hết lượt. Không tạo Agent thứ hai, không trừ thêm lượt. |
| Thời hạn chờ | Mọi lời gọi gRPC có hạn. Có nhiều bản Agent Management thì thử bản khác. Không bản nào trả lời thì báo lỗi tạm thời `SERVER_UNAVAILABLE` kèm thời gian chờ, để Agent thử lại chứ không bỏ cuộc. |
| Giới hạn theo IP | Mỗi IP dùng tối đa một nửa trần tổng của Gateway, và 60 lượt đăng ký mới mỗi phút. Trừ phần của IP trước, trần tổng sau, để một IP gửi rác không khoá mọi máy khác. Nhiều máy chung một proxy thì cần đo lại. |
| Khoá CA | Một bản Agent Management thì khoá nằm trong tệp. Nhiều bản thì chọn chép khoá qua kho bí mật, hay tách CA thành service riêng. Chốt khi làm bản nhiều máy. |
| Kiểm tra sống | Mỗi service có `/healthz` và `/readyz`. Gateway báo chưa sẵn sàng khi chưa nạp được danh sách thu hồi. |

### 10.3 Khi có lỗi

| Hỏng | Điều gì xảy ra |
| --- | --- |
| Agent Gateway dừng | Agent nối lại, đối chiếu mốc rồi gửi tiếp. Dừng có kế hoạch thì Gateway báo `SERVER_SHUTDOWN` trước. |
| Agent Management dừng | Không mở được phiên, không nhận được lô mới. Agent giữ dữ liệu trên đĩa. Đọc sự kiện trên Console cũng lỗi, vì không lấy được phạm vi bị chặn. |
| Redpanda dừng | Gateway trả `RETRY_LATER`, mốc đứng yên. |
| ClickHouse dừng | Nhận sự kiện vẫn chạy. Dữ liệu chờ trên bus tối đa 72 giờ. Tra cứu trả 503, Tình trạng thu thập chuyển Chậm rồi Suy giảm. |
| Vector dừng | Như ClickHouse dừng: chờ trên bus, chạy lại thì đọc tiếp từ mốc của mình. |
| Một bản ghi hỏng | Vào DLQ kèm mã lỗi. Các bản ghi khác đi tiếp. |
| PostgreSQL dừng | Đăng nhập, quản trị, đăng ký, nhận lô đều dừng. Dữ liệu trên bus vẫn được ghi vào kho. |
| Mất kết nối giữa outbox và bus | Cảnh báo nằm chờ trong PostgreSQL, gửi lại cho tới khi được. |
| Update Service dừng | Trang Gói cập nhật báo tạm thời không dùng được, các trang khác vẫn chạy. Agent vẫn tải được gói đã có. |
| Update Service bị giết giữa lúc nhập gói, hoặc đĩa của kho gói đầy | Agent không bao giờ thấy gói dở. Chạy lại thì dịch vụ làm nốt; đĩa đầy thì dọn xong rồi gửi tiếp phần còn lại. Lượt bỏ dở quá 2 giờ tự huỷ. |
| Mất tệp trong kho gói, hoặc khôi phục database của Update Service | Trong khoảng một phút, gói mất tệp thành "Thiếu tệp" và gói còn đủ tệp mà database không biết được kiểm lại rồi nhận về. Không tự xoá thứ không rõ của ai. |
| Khoá công khai của gói hỏng hoặc nằm ở hai loại | Update Service vẫn chạy nhưng không tin khoá đó; log và trang ghi tên tệp. Không có thư mục khoá thì nó không khởi động. |
| Khoá công khai của gói bị gỡ, hoặc thư mục khoá gắn nhầm nên trống | Update Service chạy lại thì khoá mọi gói không còn khoá nào tin: Agent nhận 404, trang ghi "Khoá đã gỡ". Không gói nào bị xoá; đặt lại khoá rồi khởi động lại thì gói trở về. |
| Agent Management dừng lúc nhập hoặc xoá gói | Nhập vẫn được, nhưng gói mới chưa chọn làm đích được. Gói đang xoá đứng ở "Đang xoá" và Agent vẫn tải được nó. Agent Management chạy lại thì trong một phút cả hai tự xong. Quá 5 phút thì trang Gói cập nhật có dòng cảnh báo. |
| Detection engine dừng lúc nhập gói luật, hoặc khôi phục database của nó | Gói đứng ở "Đang chờ Detection engine", chạy lại thì trong một phút gói tới nơi để xem trước. Quá 5 phút thì trang Gói cập nhật có dòng cảnh báo. |
| Detection engine bị giết giữa lúc áp dụng gói luật | Không luật nào đổi, gói vẫn chờ, áp dụng lại được. |

## 11. Bên trong từng phần

### 11.1 Đường dữ liệu

Mỗi loại dữ liệu có đúng một nơi giữ bản gốc:

- **Nghiệp vụ** (Agent, người dùng, luật, cảnh báo): PostgreSQL, trong database của service sở hữu.
- **Sự kiện**: ClickHouse. Bus chỉ là nơi đi qua.
- **Kết nối đang sống**: bộ nhớ của Agent Gateway. Mất thì dựng lại từ việc Agent nối lại.

Service cần dữ liệu của service khác thì gọi gRPC, không đọc thẳng database. Ngoại lệ có chủ đích: Event Search và Detection engine cùng đọc ClickHouse qua một thư viện chung ([ADR 0001](adr/0001-mot-go-module-ranh-gioi-container-do-linter-ep.md)).

### 11.2 Agent Gateway

| Phần | Việc |
| --- | --- |
| TLS | Kết thúc TLS 1.3 ở cổng 8443. Chứng chỉ của Agent phải do Agent CA ký, đúng mục đích và có tên dạng `urn:edr:agent:…`. Chưa có chứng chỉ thì chỉ gọi được `Enroll`. |
| Đăng ký | Giới hạn tần suất, kiểm khuôn dạng, chuyển cho Agent Management. |
| Phiên | Giữ kết nối, đối chiếu phiên, ghi `agent.status`. |
| Nhận dữ liệu | Trình tự giữ chỗ, ghi bus, lưu mốc. Chỉ trả `Ack` sau khi bus ghi bền và mốc đã lưu. Xử lý tối đa 64 lô cùng lúc, quá thì `RETRY_LATER`. |
| Gửi xuống | Đọc `agent.downlink`, lấy nội dung từ Agent Management, đẩy cho Agent. |
| Danh sách thu hồi | Bản sao trong bộ nhớ; nguồn sự thật ở Agent Management (9.7 bước 8). |
| Tải tệp | `GET /pkg/…`, có `Range`, chỉ cho Agent có chứng chỉ hợp lệ. |

### 11.3 Agent Management

| Phần | Việc | Hiện trạng |
| --- | --- | --- |
| Agent, Máy | Danh tính, lịch sử các bản cài của một Máy, trạng thái kết nối và vòng đời | Đã có |
| Mốc nhận | Giữ chỗ, xác nhận, khoảng thiếu, hàng đợi đã nghỉ, phạm vi bị chặn | Đã có |
| Nhóm | Cây nhóm dưới một nhóm gốc, tối đa 5 tầng và 1.000 nhóm đang dùng. Mỗi Máy thuộc đúng một nhóm, lúc đăng ký lấy theo token. Tạo, đổi tên, dời nhóm, xoá nhóm trống, chuyển Máy sang nhóm khác. Nhóm đã xoá giữ lại tên cho dữ liệu cũ ([LLD 9.3 mục 22](06-thiet-ke-chi-tiet/09-03-gui-xuong-agent.md#22-thao-tác-trên-cây-nhóm)) | Đã có |
| Policy | Ba mục: lịch quét, loại trừ quét, chặn ứng dụng. Theo nhóm, có phiên bản, khoá trường. Lịch quét thì nhóm con kế thừa hoặc ghi đè; hai danh sách thì cộng dồn từ nhóm cha xuống, tối đa 500 mục cho mỗi Máy ([LLD 9.4 mục 3–4](06-thiet-ke-chi-tiet/09-04-ket-qua-bao-ve-tai-may.md#4-hai-mục-policy-mới)); lịch sử giữ 365 ngày. Server tính sẵn **policy đích** của từng nhóm. Phiên bản Agent thấy là SHA-256 của nội dung, không phải số đếm, nên khôi phục database về bản cũ thì Agent vẫn về đúng policy của server. Agent báo bản đang dùng; server so với policy đích ra bốn trạng thái: Đã áp dụng, Đang chờ, Lỗi, Agent chưa hỗ trợ ([LLD 9.3 mục 20–21](06-thiet-ke-chi-tiet/09-03-gui-xuong-agent.md#20-dữ-liệu-của-phần-policy)) | Đã có |
| Lệnh | Quét, khôi phục tệp cách ly. Có hạn và hàng chờ cho Agent đang tắt. Mỗi bản cài có tối đa một lệnh quét chưa kết thúc; lệnh chưa gửi thì huỷ được. Thu hồi hoặc thay bản cài thì kết thúc các lệnh của nó trong cùng giao dịch ([LLD 9.3](06-thiet-ke-chi-tiet/09-03-gui-xuong-agent.md)) | Đã có |
| Lần quét gần nhất | Một dòng cho mỗi bản cài, lấy từ `agent.scan`, gồm cả quét theo lệnh, theo lịch và của Agent bản cũ | Đã có |
| Tệp cách ly | Danh sách đang cách ly, tối đa 10.000 tệp mỗi bản cài; ngoại lệ tệp theo SHA-256 trên từng bản cài, tối đa 1.000 ([LLD 9.4 mục 5–6](06-thiet-ke-chi-tiet/09-04-ket-qua-bao-ve-tai-may.md#5-danh-sách-tệp-cách-ly)) | Đã có |
| Mã gỡ | Giữ bí mật (mã hoá trong database), cấp mã có hạn, cấp lại bí mật, đối chiếu mã khi Agent báo đã gỡ ([LLD 9.7](06-thiet-ke-chi-tiet/09-07-vong-doi-agent.md)) | Đã có |
| Phát hành bộ nhận diện | Nhóm thử và giờ thử, tự ra mọi Máy, giữ lại, tạm dừng, quay lại, lệnh rút. Cho từng Máy phép nạp, và nhớ Máy nào đang chạy bản nào ([06.20 mục 20 tới 40](06-thiet-ke-chi-tiet/20-update-service.md#phần-hai--phát-hành-bộ-nhận-diện)) | Phase 6 |
| Tình trạng lớp bảo vệ | Trạng thái mỗi bản cài báo lần cuối, thời gian không được bảo vệ, cảnh báo riêng từng Máy và cảnh báo chung ([LLD 9.4 mục 18 tới 29](06-thiet-ke-chi-tiet/09-04-ket-qua-bao-ve-tai-may.md#phần-hai--tình-trạng-lớp-bảo-vệ)) | Phase 6 |
| Agent CA | Ký chứng chỉ Agent và chứng chỉ của cổng 8443. Khoá nằm trong tệp ngoài image, chỉ container này đọc được | Đã có |

### 11.4 Xử lý log và phát hiện

| Phần | Việc | Hiện trạng |
| --- | --- | --- |
| Event normalize | Giải mã, tách lô, kiểm, ánh xạ sang OCSF | Đã có |
| Event sink | Ghi kho theo lô, chỉ dời mốc đọc sau khi ghi xong | Đã có |
| Detection engine | Luật, lượt quét, gộp, khoảng trống phát hiện | Luật lọc, luật đếm, gộp, gửi, đọc và viết luật, chạy thử, khoảng trống và đối chiếu IoC đã có; gói luật có ký ở Phase 6: nhận, xem trước, áp dụng và gỡ đã có ([06.16 mục 16](06-thiet-ke-chi-tiet/16-detection-engine-va-luat.md#16-gói-luật-phase-6-mục-tiêu-và-ranh-giới)) |
| Danh sách IoC | Phiên bản, loại trừ, đối chiếu khi quét, đối chiếu lùi. Không đẩy xuống Agent | Loại trừ, đối chiếu khi quét và đối chiếu lùi đã có; nguồn ngoài ở Phase 5 |
| Alert sink | Phần của Integration Service: đổi cảnh báo sang CEF, gửi syslog qua TLS (11.7) | Đã có (Phase 5, Đợt 1) |
| Topic lỗi | Bản ghi lỗi vào `*.dlq`. Công cụ `edr-dlq` xem, phát lại và lùi mốc đọc bằng **quyền riêng**, có ghi kiểm toán. Công cụ này không có API, nên không có đường nào từ Console tới nó | Đã có |

### 11.5 Console và các service phía sau

| Phần | Việc | Hiện trạng |
| --- | --- | --- |
| API Gateway | REST, phiên, CSRF, giới hạn đăng nhập, phục vụ tệp tĩnh của Console. Viết bằng Go ([ADR 0004](adr/0004-api-gateway-bang-go.md)) | Đã có |
| Identity & Access | Tài khoản nội bộ, Argon2id, ba vai trò, chính sách | Đã có |
| Alert Management | Danh sách, chi tiết, trạng thái, xuất, quy tắc email | Nhận, lưu, danh sách, chi tiết, trạng thái, xuất, quy tắc email cho mọi nhóm hay một nhóm và hàng chờ giao đã có |
| Event Search | Tra cứu, Tình trạng thu thập | Đã có, gồm tìm và đếm bằng câu truy vấn, truy vấn đã lưu, xuất tệp và cây tiến trình |
| Dashboard | Bốn khối: tình trạng bảo vệ, cài đặt Agent, đối tượng nguy hại, tình hình xử lý. Agent Management và Alert Management tự đếm phần của mình, trình duyệt gọi song song mỗi khối một tuyến; service nào dừng thì chỉ khối đó báo lỗi ([LLD 9.14](06-thiet-ke-chi-tiet/09-14-dashboard-va-so-lieu-theo-ngay.md)) | Phase 6 |
| Báo cáo | Report Service. Năm mẫu: tình trạng bảo vệ, Máy không đạt, phát hiện, phiên bản Agent, bộ nhận diện; xuất PDF và CSV | Phase 6 |

SOC Analyst và Read-only có cùng quyền xem. Từ Phase 3, SOC Analyst được đổi trạng thái cảnh báo và xuất; từ Phase 4 thêm ra lệnh quét và khôi phục tệp. Read-only thì không. Chỉ Administrator sửa nhóm, policy, huỷ đăng ký và lấy mã gỡ.

### 11.6 Update Service

Phase 6. Nhập gói, soát kho, khoá gói khi gỡ khoá công khai, và xoá gói Agent, bộ nhận diện đã có. Gói luật đã nhập, soát kho, giao được, tự rời kho khi bị thay, và xoá được khi còn chờ Detection engine; gỡ gói đã giao thì chưa có mã. Giữ ba loại gói cập nhật: gói Agent, bộ nhận diện mã độc, gói luật. Gói chỉ vào bằng tệp do Administrator nhập và phải qua kiểm chữ ký số trước khi vào kho. Mỗi loại gói một cặp khoá ký riêng; server chỉ có khoá công khai, đọc từ tệp trên máy chủ ([ADR 0018](adr/0018-khoa-ky-goi-nam-ngoai-server.md)).

- **Gói Agent** giữ tới khi Administrator xoá, tối đa 10 phiên bản. Phiên bản đang là đích của một nhóm thì không xoá được.
- **Bộ nhận diện** giữ bản đang phát hành, bản trước, bản đang thử và bản chưa phát hành, tối đa 5 bản. Bản đã bị thay tự rời kho sau một giờ.
- **Gói luật** giao nội dung sang Detection engine, không xuống Agent. Tối đa 20 tên gói, mỗi tên 5 phiên bản. Bản đã bị một bản mới hơn thay thì tự rời kho.

Gỡ một khoá công khai rồi khởi động lại thì gói chỉ ký bằng khoá đó bị khoá lại: Agent không tải được nữa, và gói luật chưa áp dụng thì không áp dụng được. Agent luôn tự kiểm chữ ký số và mã băm, nên kho bị tráo cũng không đưa được gói giả xuống Máy.

Kho là thư mục trên đĩa, còn danh sách gói nằm trong PostgreSQL, nên hai bên có thể lệch nhau khi mất tệp, khôi phục từ bản sao lưu hay dịch vụ bị giết giữa chừng. Update Service so lại lúc khởi động rồi mỗi 60 giây. Nó chỉ nhận lại gói có chữ ký số đúng, đủ tệp và đúng mã băm; thứ còn lại để yên và báo qua log cùng số đo.

Mỗi phút và sau mỗi thay đổi, Update Service gửi toàn bộ danh sách gói Agent và bộ nhận diện dùng được cho Agent Management. Agent Management giữ bản chép đó trong database của mình, nên chọn được phiên bản đích cả khi Update Service dừng, và mất một lượt báo hay khôi phục database bên nào cũng tự khớp lại ở lượt sau. Xoá một gói phải được Agent Management đồng ý. Chưa có câu trả lời thì gói đứng ở "Đang xoá" và được hỏi lại mỗi phút.

Update Service dừng thì Agent vẫn tải được gói đã có, vì Agent Gateway đọc thẳng kho. Thiết kế chi tiết ở [06.20](06-thiet-ke-chi-tiet/20-update-service.md).

Update Service giữ gói. Máy nào nhận bản nào là việc của Agent Management, vì chỉ nơi đó biết nhóm và tình trạng của Máy.

### 11.7 Integration Service

**Hiện trạng:** đã có service, trang Tích hợp và phần Alert sink (Phase 5, Đợt 1): Administrator khai đích SIEM kèm CA của tổ chức và chứng chỉ phía EDR, gửi bản thử, bật và tắt; service chỉ nối bằng TLS tới đích hợp lệ, gửi cảnh báo, gửi lại phần chưa được xác nhận sau khi kết nối đứt, ghi khoảng chưa gửi để gửi lại bằng tay và báo khi SIEM hỏng. Của email (Đợt 2) đã có: Administrator khai SMTP và gửi thư thử, trang Tích hợp hiện tình trạng, máy chủ hỏng quá 15 phút thì có cảnh báo hệ thống; service nhận cảnh báo đã khớp quy tắc từ Alert Management, xếp hàng và gửi thư ngay hoặc gộp, thử lại khi máy chủ hỏng. Console xem được lịch sử gửi 30 ngày và tình trạng gửi theo quy tắc. Của IoC (Đợt 3) đã có: khai nguồn TAXII 2.1, kéo thử, bật, tắt, kéo theo lịch bằng vòng riêng (nhiều nhất hai nguồn cùng lúc), giao danh sách sang Detection engine, áp hoặc bỏ bản kéo bị giữ, xoá nguồn và báo khi nguồn hỏng quá 24 giờ. Ba loại kết nối mới thử với bản giả lập: chưa chứng minh với SIEM, máy chủ thư và server TIP thật (kế hoạch, việc 7.4).

Phase 5. Ba việc: gửi cảnh báo sang SIEM (phần Alert sink, 9.10 bước 14), gửi email theo yêu cầu của Alert Management (9.12 bước 9) và kéo IoC từ nguồn ngoài (9.11 bước 1, 3, 5). Service này là nơi duy nhất chủ động gọi ra ngoài, nên việc mở tường lửa và giữ bí mật kết nối gom về một chỗ. Lý do gửi SIEM cũng nằm ở đây: [ADR 0017](adr/0017-gui-siem-bang-go-trong-integration-service.md).

- **Email (Đợt 2).** Alert Management giữ quy tắc và quyết cảnh báo nào cần email; service này giữ cấu hình SMTP, hàng chờ, việc gửi và lịch sử 30 ngày. Hàng chờ lưu việc còn nợ, một mục cho mỗi cảnh báo và người nhận, còn thư dựng lúc gửi, nên máy chủ thư hỏng rồi chạy lại thì mỗi người nhận một thư gộp cho mỗi quy tắc. Một bản gửi tại một thời điểm ([06.22 mục 19–32](06-thiet-ke-chi-tiet/22-integration-service.md#19-email-đợt-2-mục-tiêu-và-ranh-giới)).
- **Ba việc không kéo nhau hỏng.** Máy chủ email treo thì SIEM vẫn nhận cảnh báo và IoC vẫn được kéo.
- **Bắt buộc TLS** với cả ba, không có lựa chọn bỏ kiểm chứng chỉ. Nạp được CA nội bộ của tổ chức.
- **Địa chỉ đích.** Được nối tới IP nội bộ của tổ chức. Loopback, link-local và mạng container của EDR bị chặn, để tài khoản quản trị bị chiếm không dùng service này dò PostgreSQL hay Redpanda.
- **SIEM hỏng thì phải báo.** Hỏng quá 15 phút, kể cả khi kết nối còn mở mà cảnh báo không đi, hay bản tin chờ quá 5 ngày thì service gửi cảnh báo hệ thống lên `alert` ([06.22 mục 8](06-thiet-ke-chi-tiet/22-integration-service.md#8-cảnh-báo-hệ-thống)). Chính service hay PostgreSQL của nó ngừng thì không có cảnh báo này (06.22 việc mở 6).
- **Syslog không có xác nhận.** Service chỉ biết đã ghi lên kết nối. Console không ghi "SIEM đã nhận". Tín hiệu mạnh nhất là SIEM đóng sạch kết nối khi được yêu cầu, nên service đóng và nối lại định kỳ rồi mới coi các dòng là xong ([06.22 mục 6.3](06-thiet-ke-chi-tiet/22-integration-service.md#63-khi-nào-một-dòng-được-coi-là-xong)).

## 12. Dữ liệu và giao tiếp

### 12.1 Topic trên bus

| Topic | Ghi | Đọc | Nội dung | Giữ |
| --- | --- | --- | --- | --- |
| `agent.events.raw` | Agent Gateway, công cụ DLQ | Event normalize | Telemetry và cảnh báo tại máy, protobuf | 72 giờ |
| `agent.scan` | Agent Gateway, công cụ DLQ | Event normalize; Agent Management từ Phase 4 | Kết quả quét, cách ly, can thiệp, gỡ | 72 giờ |
| `events.norm` | Event normalize | Event sink | Sự kiện OCSF, JSON | 72 giờ |
| `events.raw.dlq`, `agent.scan.dlq` | Event normalize | Công cụ DLQ, lệnh phục hồi | Bản gốc kèm mã lỗi và toạ độ | 7 ngày |
| `events.norm.dlq` | Event sink | Công cụ DLQ, lệnh phục hồi | Sự kiện sai lược đồ kho | 7 ngày |
| `agent.status` | Agent Gateway | Agent Management | Nối, ngắt, bản gộp 60 giây, thông tin máy | Mặc định của broker |
| `agent.downlink` | Agent Management | Mọi Agent Gateway | Chỉ `agent_id` và loại thay đổi | Mặc định của broker |
| `alert` | Agent Management, Identity & Access, Detection engine; Integration Service từ Phase 5 | Alert Management; Integration Service từ Phase 5 | Cảnh báo OCSF 2004, key là `alert_id` | 7 ngày |
| `agent.cmdresult` | Agent Gateway | Agent Management | Kết quả lệnh, key là `agent_id`, 1 partition | 7 ngày |
| `audit` | Mọi service có ghi kiểm toán, trừ Identity & Access | Identity & Access | Bản sao bản ghi kiểm toán (key là ID bản ghi) và mốc đầy đủ (key là tên nơi gửi) ([06.23 mục 8.2](06-thiet-ke-chi-tiet/23-danh-tinh-va-quan-tri.md#82-bản-tin-trên-topic-audit)) | 7 ngày ([ADR 0014](adr/0014-gom-ban-ghi-kiem-toan-ve-identity-access.md)) |

Topic mang sự kiện dùng `agent_id` làm key, nên sự kiện của một Agent giữ đúng thứ tự trong một topic. Mỗi service một tài khoản SCRAM với quyền đúng theo bảng. Tạo topic tự động bị tắt: gõ sai tên thì lỗi ngay chứ không lặng lẽ sinh topic mới.

Agent Management có hai consumer group: `edr-agent-management-cmdresult-v1` đọc `agent.cmdresult` và `edr-agent-management-scan-v1` đọc `agent.scan`. Cả hai thử lại không giới hạn khi PostgreSQL tạm thời không ghi được, còn bản tin hỏng thì đếm và bỏ qua ([LLD 9.3 mục 6.4](06-thiet-ke-chi-tiet/09-03-gui-xuong-agent.md#64-topic-và-hai-consumer)).

Từ Phase 5, topic `alert` ghi giờ broker nhận (`message.timestamp.type=LogAppendTime`), để khoảng giờ gửi lại sang SIEM không phụ thuộc đồng hồ của bên gửi. Consumer group `edr-integration-service-siem-v1` chỉ dùng để xem độ trễ; vị trí đọc nằm ở PostgreSQL của Integration Service ([06.22 mục 6.2](06-thiet-ke-chi-tiet/22-integration-service.md#62-luồng-gửi)).

Mọi bên gửi `alert` theo khuôn chung OCSF 2004, nên cảnh báo về Agent có tên Máy và nhóm như cảnh báo của luật. Alert Management vẫn đọc khuôn cũ của Phase 1, dành cho bản ghi còn trên topic và dòng outbox do bản cũ ghi mà chưa gửi lúc nâng cấp ([06.19 mục 3.2](06-thiet-ke-chi-tiet/19-alert-management.md)).

### 12.2 Kho và thời hạn lưu

| Kho | Dữ liệu | Thời hạn |
| --- | --- | --- |
| ClickHouse, telemetry | Đăng nhập, tiến trình, mạng, tệp, DLL, dịch vụ, tác vụ | 7 ngày |
| ClickHouse, cảnh báo tại máy và lịch sử bảo vệ | Cảnh báo của Agent, quét, cách ly, can thiệp | 90 ngày |
| PostgreSQL, cảnh báo | Hồ sơ, sổ bản tin, lịch sử trạng thái | 365 ngày từ bản tin gần nhất |
| PostgreSQL, email (Phase 5) | Quy tắc và cảnh báo đã khớp ở Alert Management; mục chờ và lịch sử gửi ở Integration Service | Lịch sử gửi 30 ngày; dòng khớp đi theo cảnh báo |
| PostgreSQL, kiểm toán | Bản gốc trong database của từng service; từ Phase 3 thêm bản gom ở Identity & Access | Mục tiêu 365 ngày. Chưa có việc dọn tự động nên hiện giữ mãi (06.23 việc mở 4) |
| PostgreSQL, danh tính | Agent, Máy, người dùng | Không tự xoá |
| PostgreSQL, lệnh | Lệnh và đợt lệnh trong database của Agent Management | 365 ngày từ lúc tạo. Lệnh chưa kết thúc thì chưa xoá. Bản ghi kiểm toán của lệnh giữ theo hạn riêng của nó |
| PostgreSQL, policy | Phiên bản policy của từng nhóm trong database của Agent Management | 365 ngày từ lúc lưu. Phiên bản hiện hành của nhóm đang dùng thì giữ mãi |
| PostgreSQL, phát hành bộ nhận diện (Phase 6) | Các lần phát hành kèm lệnh rút, và dòng của từng Máy trong mỗi lần, ở database của Agent Management | Lần phát hành giữ mãi. Dòng của từng Máy giữ 30 ngày sau khi lần đó kết thúc |
| PostgreSQL, lớp bảo vệ (Phase 6) | Tình trạng hiện tại của từng bản cài và các cảnh báo đã gửi, ở database của Agent Management | Cảnh báo đã gửi giữ 30 ngày; lịch sử lâu hơn nằm ở kho cảnh báo |
| PostgreSQL, tệp cách ly | Danh sách tệp cách ly và ngoại lệ tệp trong database của Agent Management | Tệp đang cách ly và ngoại lệ còn hiệu lực giữ mãi. Dấu của tệp đã rời khu cách ly 30 ngày; ngoại lệ đã gỡ 365 ngày |
| Kho tệp | Gói Agent | Tới khi Administrator xoá, tối đa 10 phiên bản (Phase 6) |
| Kho tệp | Bộ nhận diện mã độc | Bản đang phát hành, bản trước, bản đang thử và bản chưa phát hành, tối đa 5 bản (Phase 6) |
| Kho tệp | Gói luật | Tới khi bị gỡ hoặc có bản mới hơn thay; tối đa 20 tên, mỗi tên 5 phiên bản (Phase 6) |
| PostgreSQL của Update Service | Mọi phiên bản gói từng nhập, kể cả đã xoá | Không tự xoá, vì một số phiên bản chỉ được dùng cho một nội dung. Lượt tải lên: 30 ngày (Phase 6) |
| PostgreSQL, số liệu theo ngày | Số Máy theo tình trạng của từng nhóm trong database của Agent Management | 365 ngày (Phase 6) |
| PostgreSQL, đánh giá Máy (Phase 6) | Lúc từng bản cài bắt đầu đi sau policy, bộ nhận diện hay phiên bản Agent, và năm mốc đánh giá của tổ chức, ở database của Agent Management | Giữ mãi: mỗi bản cài một dòng, và một dòng chung |
| PostgreSQL của Report Service | Báo cáo | 90 ngày (Phase 6) |
| PostgreSQL của Event Search | Tệp xuất sự kiện (Phase 3) | 24 giờ |
| Prometheus | Số đo | 7 ngày |

Hạn của sự kiện tính từ **giờ nhận lần đầu**. Phát lại không gia hạn. Sự kiện hết hạn bị ẩn ngay lúc đọc, dù ClickHouse chưa kịp xoá khỏi đĩa.

PostgreSQL có database riêng cho mỗi service: `edr_agent_management`, `edr_identity_access`, `edr_event_search`, `edr_alert_management`, `edr_dlq`, `edr_integration_service`, `edr_update_service`. `edr_agent_gateway` còn lại từ Phase 0–1 và Gateway không mở nó nữa.

### 12.3 Giao tiếp giữa Agent và server

Hợp đồng nằm ở [`proto/edr/lab/`](../proto/edr/lab/), đặc tả ở [06.1](06-thiet-ke-chi-tiet/01-giao-tiep-agent-server.md) và [06.11](06-thiet-ke-chi-tiet/11-dang-ky-agent.md). Tên có chữ `lab` vì chưa có Agent thật xác nhận.

| Hướng | Tin |
| --- | --- |
| Agent → server | `Enroll`, `Hello`, nhịp tim, `Status`, lô sự kiện, `GapNotice`, xác nhận đã lưu bí mật, `CommandResult`, `PolicyReport`, từ Phase 6 thêm `UpgradeReport`, `ContentLoadRequest` |
| Server → Agent | Kết quả đăng ký, `HelloResult`, `Ack`, `Reject`, `SessionClosed`, bí mật mã gỡ, lệnh, `PolicyUpdate` (từ Phase 6 mang cả phiên bản Agent đích và bộ nhận diện cần có), `UpgradeAck`, `ContentLoadAnswer` (Phase 6) |

Sự kiện đi theo **luồng**. Mỗi luồng có dãy số riêng bắt đầu từ 1 và mốc riêng:

| Luồng | Loại lô | Topic |
| --- | --- | --- |
| `STREAM_TELEMETRY` | `TelemetryBatchV1` | `agent.events.raw` |
| `STREAM_ALERT` | `AlertBatchV1` | `agent.events.raw` |
| `STREAM_SCAN` | `ScanBatchV1` | `agent.scan` |
| `STREAM_STATUS` | `StatusBatchV1` | `agent.status` |
| `STREAM_COMMAND_RESULT` | `CommandResultBatchV1` | `agent.cmdresult` |

Tách luồng để hàng chờ telemetry dài không chặn cảnh báo tại máy.

Agent khai trong `Hello` những loại lệnh nó nhận được; Gateway không gửi lệnh cho Agent chưa khai. Gateway nhận tối đa 600 bản ghi `STREAM_COMMAND_RESULT` mỗi phút cho mỗi Agent, quá thì trả `RETRY_LATER`, để một Agent gửi dồn không làm chậm kết quả của Máy khác ([LLD 9.3 mục 6](06-thiet-ke-chi-tiet/09-03-gui-xuong-agent.md#6-hợp-đồng)).

Agent khai thêm các mục policy nó hỗ trợ; Gateway không gửi policy cho Agent chưa khai, nên Agent bản cũ không gặp frame lạ. `PolicyReport` không thuộc luồng nào ở bảng trên: nó không có số thứ tự và không được `Ack`. Gateway chuyển tối đa 60 báo cáo mỗi phút cho mỗi Agent, quá thì bỏ và đếm ([LLD 9.3 mục 23.1](06-thiet-ke-chi-tiet/09-03-gui-xuong-agent.md#231-agent-và-agent-gateway)).

## 13. Đáp ứng mục tiêu

Số đo dưới đây lấy từ `make lab-load` ngày 20/12/2026, trên máy phát triển dùng chung với việc khác, 100 Agent giả lập, mỗi Agent 2 sự kiện/giây. Chúng cho biết hành vi khi có sự cố, không phải cấu hình cho hệ thống thật. Chi tiết ở [LLD 9.1 mục 6](06-thiet-ke-chi-tiet/09-01-xu-ly-su-kien.md).

| Bài | `Ack` p50 / p95 / p99, tính từ lần gửi đầu | Từ phát sinh tới tra được, p95 | Bắt kịp sau sự cố |
| --- | --- | --- | --- |
| Tải đều 15 phút | 43 / **1.061** / 1.186 ms | 2,7 giây | Không áp dụng |
| Ngắt mạng 99 Agent trong 5 phút | 14 / 56 / 84 ms, đo ở Agent không bị ngắt | 46,9 giây ngay sau phục hồi | 65,2 giây cho 59.666 bản tồn |
| Dừng ClickHouse 5 phút | 38 / 1.044 / 1.176 ms | 2,6 giây sau phục hồi | 13,6 giây cho 60.296 bản tồn |

Cả ba bài không mất và không trùng sự kiện nào.

**Chưa đạt:** `Ack` p95 khi tải đều là 1.061 ms, ngưỡng đặt ra là 500 ms. 100 Agent bắt đầu cùng một thời điểm nên các lô tới gần như cùng lúc và vượt trần 64 lô đồng thời. Khoảng 10% lô phải chờ một giây rồi gửi lại. Việc này để cho đợt tối ưu sau, ngưỡng giữ nguyên.

| Mục tiêu ở mục 2 | Đã chứng minh bằng |
| --- | --- |
| 1, 2: không mất, không đếm hai lần | Ca giết tiến trình ở từng bước, ngắt mạng, dừng kho, phát lại (`make lab-events`, `make lab-load`) |
| 3: danh tính thu hồi được | Ca thu hồi với phiên đang mở, tải tệp và đăng ký lại (`make lab-smoke`) |
| 4: khoảng trống hiện ra | Khoảng thiếu lúc nhận và khoảng trống phát hiện đều hiện ra (`make lab-smoke`, test tích hợp của Detection engine) |
| 5: kiểm toán | Ca làm hỏng kiểm toán, thao tác phải bị huỷ (`test/integration`) |
| 6: chia quyền | Preflight và kiểm thử quyền trên bus, kho và mTLS |

## 14. Mở rộng

| Muốn thêm | Gắn vào đâu |
| --- | --- |
| Nhiều Agent hơn | Thêm bản Agent Gateway; tăng số partition của topic sự kiện; đo lại PostgreSQL vì mỗi lô cần hai giao dịch |
| Nhiều sự kiện hơn | Thêm bản Vector cùng consumer group; ClickHouse nhiều node |
| Chịu lỗi máy chủ | PostgreSQL có dự phòng, Redpanda và ClickHouse có bản sao; chọn cách giữ khoá CA (10.2) |
| Tương quan nhiều Máy | Thêm loại luật trong Detection engine |
| Lệnh phản ứng mới | Thêm loại lệnh ở Agent Management và phần thực thi ở Agent |
| Đăng nhập qua LDAP, MFA | Identity & Access |
| SOAR | API Gateway và Integration Service |

## 15. Giới hạn hiện tại

- Một máy chủ, không tự chuyển khi hỏng.
- Phát hiện chỉ sinh cảnh báo. Máy mất mạng thì cảnh báo trễ theo.
- **Mọi tài khoản thấy mọi nhóm.** Cột nhóm và điều kiện lọc đã có ở mọi đường đọc, nhưng chưa gán được nhóm cho người dùng.
- **Ghi registry chỉ thấy qua dòng lệnh.** Agent chưa gửi sự kiện registry, và mới gửi PID chứ chưa gửi tên của tiến trình cha. Kịch bản vượt UAC bằng khoá `mscfile\shell\open\command` vì vậy chỉ bị phát hiện khi khoá được ghi bằng lệnh như `reg add`. Mã độc gọi thẳng API registry thì không thấy.
- Chưa có Agent Windows thật. Mọi số đo và ca kiểm thử dùng Agent giả lập.
- Chưa phát hiện được máy chưa cài Agent.
- Chưa có bộ cài offline đóng gói sẵn.

## 16. An toàn của chính server

Server EDR là mục tiêu đáng giá: chiếm được nó là thấy mọi máy. Vì vậy mỗi phần chỉ có đúng quyền nó cần.

| Nội dung | Cách làm |
| --- | --- |
| Bí mật | Khoá CA, mật khẩu dịch vụ sinh lúc cài, nằm ngoài image. Bí mật không vào log, thông điệp lỗi hay tham số dòng lệnh. Còn một ngoại lệ chưa sửa: job `redpanda-config` của lab đưa mật khẩu SCRAM qua tham số của `rpk` ([06.4](06-thiet-ke-chi-tiet/04-luoc-do-su-kien.md) việc mở 15). |
| Gọi nội bộ | mTLS bằng Internal CA. Mỗi RPC có danh sách danh tính được gọi. |
| Khoá ký gói cập nhật | Khoá bí mật không nằm trên server. Server đọc khoá công khai từ tệp lúc khởi động, và không tuyến nào thêm được khoá ([ADR 0018](adr/0018-khoa-ky-goi-nam-ngoai-server.md)). |
| PostgreSQL | Mỗi service một database và một role. Role chạy không đổi được lược đồ, không sửa được kiểm toán. |
| Redpanda | TLS, SCRAM, quyền theo topic và consumer group. |
| ClickHouse | TLS. Tài khoản riêng cho migration, ghi, tra cứu, phát hiện, phục hồi, mỗi tài khoản có trần tài nguyên. Migration **chỉ đổi lược đồ trong database của mình**; tài khoản và quyền nằm trong cấu hình máy chủ, nên lộ tài khoản migration cũng không tự cấp thêm quyền được. |
| Container | Service của repo chạy với hệ tệp chỉ đọc, bỏ mọi capability, không leo quyền. Redpanda và ClickHouse cũng bỏ capability nhưng cần ghi đĩa. PostgreSQL của lab chạy nguyên image chính thức, chưa siết. |
| Quét bí mật | gitleaks trên toàn lịch sử, chạy trong CI. |

**Khôi phục PostgreSQL là bảo trì có kế hoạch.** Khôi phục Agent Management từ bản cũ có thể mất phần đang giữ chỗ trong khi sự kiện đã vào kho. Nhận lại lúc đó có thể gán sai nhóm. Quy trình: dừng Agent Gateway, Agent Management, Event Search và Detection engine; khôi phục; chạy lệnh phục hồi để khoanh **phạm vi bị chặn**; rồi mới mở lại. Phần bị chặn không nhận thêm và không hiện khi tra cứu cho tới khi đối soát xong ([ADR 0011](adr/0011-chan-nhan-va-doc-sau-khoi-phuc.md)). Tự phát hiện một lần khôi phục không theo quy trình là việc của Phase 7.

**Từ Phase 4, quy trình trên thêm phần lệnh** ([LLD 9.3 mục 10.3](06-thiet-ke-chi-tiet/09-03-gui-xuong-agent.md#103-khôi-phục-database)). Trước khi dừng dịch vụ, người vận hành phải chọn cách xử lý lệnh đang chờ trong bản sao: huỷ hết, hoặc gửi tiếp lệnh còn hạn, kể cả lệnh đã bị huỷ sau lúc sao lưu. Sau bước khoanh phạm vi bị chặn, khi dịch vụ còn dừng, đưa hai consumer group của lệnh và báo cáo quét về đầu topic, rồi xử lý lệnh theo lựa chọn đó. Mở lại thì Agent Management đọc lại 7 ngày kết quả lệnh và 72 giờ báo cáo quét. Agent bỏ trùng theo mã lệnh nên không quét lần hai.

**Từ Phase 6, chính lệnh đó cũng khoá mọi việc nâng cấp Agent.** Dịch vụ chạy lại rồi, Administrator xem lại phiên bản đích của các nhóm và mở khoá ở trang Gói cập nhật (mục 9.5). Lệnh đó còn giữ lại bản bộ nhận diện đang thử và tạm dừng bản đang phát hành, chờ người xem ở cùng trang (mục 9.6; chưa có mã), và quên những lần lớp bảo vệ bị tắt chưa kịp cảnh báo có trong bản sao ([LLD 9.4 mục 20](06-thiet-ke-chi-tiet/09-04-ket-qua-bao-ve-tai-may.md#20-cộng-dồn-15-phút)). Quên chạy lệnh thì lúc khởi động Agent Management tự nhận ra phần lớn trường hợp, nhưng chỉ làm phần bộ nhận diện ([06.20 mục 27.3](06-thiet-ke-chi-tiet/20-update-service.md#273-khôi-phục-database)).

**Huỷ đăng ký, thu hồi, cấp lại bí mật và thu hồi token** sau lúc sao lưu đều mất, và phải làm lại bằng tay theo trang Kiểm toán: bảy hành động ở [LLD 9.7 mục 11](06-thiet-ke-chi-tiet/09-07-vong-doi-agent.md#11-hành-vi-khi-lỗi).

## 17. Quyết định và việc còn mở

Quyết định có lý do dài nằm ở [`docs/adr/`](adr/). Bảng này chỉ giữ việc còn mở ở mức kiến trúc; việc của từng LLD nằm trong LLD đó. Số được giữ cố định để dẫn. Các số 5–7, 10, 12 và 13 để trống.

| # | Việc | Khi nào |
| --- | --- | --- |
| 1 | Khung truyền giữa Agent và Gateway: giữ gRPC hai chiều hay khung riêng trên TLS, và một Gateway giữ được bao nhiêu kết nối. Cần Agent thật để thử (R9). | Khi có Agent thật |
| 2 | Kho sự kiện. **Đã chốt** ClickHouse. Còn đo tải ở quy mô lớn hơn lab (R7). | Phase 7 |
| 3 | Nguồn bộ nhận diện: bộ tải cập nhật có chạy được trên Linux không, có tải phần thay đổi được không. **Đã chốt** cho lab (người dùng, 29/12/2026, Q2 và Q4 Phase 6): nhập bằng tệp, dùng bộ tệp giả, Agent chỉ tải tệp đã đổi. Bộ tải của nguồn thật xét ở việc 7.4 của kế hoạch. | Khi có nguồn thật |
| 4 | Cách đưa gói có ký (luật, bản cài Agent) tới server: kéo trực tuyến hay chỉ nhập tệp, và ai giữ khoá ký. **Đã chốt** chỉ nhập tệp, bên phát hành giữ khoá (người dùng, 29/12/2026, Q2 và Q3 Phase 6, [ADR 0018](adr/0018-khoa-ky-goi-nam-ngoai-server.md)). | Trước Phase 6 |
| 8 | Nơi cài không cho chạy container thì có làm gói cài thẳng không. | Phase 7 |
| 9 | Ngôn ngữ viết luật. **Đã chốt** ngôn ngữ pipe, dùng chung với tra cứu ([06.16 mục 3.3](06-thiet-ke-chi-tiet/16-detection-engine-va-luat.md)). | Phase 3 |
| 11 | Danh sách IoC thực tế lớn cỡ nào; ảnh hưởng thời gian mỗi lượt quét và thời gian đối chiếu lùi. **Đã chốt một phần** (người dùng, 24/12/2026, Q35): trần 50.000 IoC đang hiệu lực. **Đã chốt** (người dùng, 27/12/2026, Q24 Phase 5): mỗi nguồn mặc định 20.000, tổng các nguồn 40.000. Còn mở: cỡ danh sách của nguồn thật ([06.17 việc mở 2](06-thiet-ke-chi-tiet/17-ioc.md#14-việc-còn-mở)). | Khi có nguồn thật |
| 14 | Báo cáo và dashboard đặt ở service nào: service riêng, hay mỗi service tự trả phần của mình. **Đã chốt** Report Service cho báo cáo, dashboard thì mỗi service tự đếm (người dùng, 29/12/2026, Q15 Phase 6, [ADR 0020](adr/0020-bao-cao-o-report-service-dashboard-khong-service-rieng.md)). | Trước Phase 6 |
| 15 | API Gateway. **Đã chốt** viết bằng Go (người dùng, 19/12/2026, [ADR 0004](adr/0004-api-gateway-bang-go.md)). | Phase 1 |
| 16 | Gắn nhãn IoC lúc ghi kho hay để luật đối chiếu lúc quét. **Đã chốt** đối chiếu lúc quét (người dùng, 23/12/2026, Q13 Phase 3, [ADR 0013](adr/0013-luat-phat-hien-quet-kho-khong-dung-view.md)). | Trước 06.17 |
| 17 | Danh sách IoC đang hiệu lực đặt ở PostgreSQL của Detection engine rồi gửi kèm câu truy vấn, hay đặt ở ClickHouse. Đặt ở ClickHouse thì Detection engine cần quyền ghi vào kho, hiện nó chỉ đọc. Phụ thuộc việc mở 11. **Đã chốt** PostgreSQL, gửi kèm câu truy vấn (người dùng, 24/12/2026, [06.17 mục 1.2](06-thiet-ke-chi-tiet/17-ioc.md#12-các-điểm-duyệt-cùng-lld) Đ1). | Trước 06.17 |
| 18 | Kéo TAXII qua proxy HTTP. Phase 5 chưa hỗ trợ (người dùng, 27/12/2026, Q38). Đi qua proxy thì proxy phân giải địa chỉ, nên cách chặn địa chỉ đích ở mục 11.7 phải thiết kế lại. | Khi có nơi cài bắt buộc dùng proxy |

## 18. Thiết kế chi tiết

| LLD | Nội dung | Luồng |
| --- | --- | --- |
| [06.1](06-thiet-ke-chi-tiet/01-giao-tiep-agent-server.md) | Giao tiếp Agent và server | 9.1, 9.3 |
| [06.4](06-thiet-ke-chi-tiet/04-luoc-do-su-kien.md) | Lược đồ sự kiện, kho, hợp đồng đọc | 9.1, 9.9 |
| [06.11](06-thiet-ke-chi-tiet/11-dang-ky-agent.md) | Đăng ký, CA, thu hồi | 9.2, 9.7 |
| [06.16](06-thiet-ke-chi-tiet/16-detection-engine-va-luat.md) | Detection engine, luật và gói luật | 9.10 |
| [06.17](06-thiet-ke-chi-tiet/17-ioc.md) | IoC: nhập, đối chiếu, cảnh báo | 9.10, 9.11 |
| [06.19](06-thiet-ke-chi-tiet/19-alert-management.md) | Alert Management | 9.10, 9.12 |
| [06.20](06-thiet-ke-chi-tiet/20-update-service.md) | Update Service: định dạng gói, chữ ký số, nhập, kho gói. Đã có công cụ ký, nhập, xoá gói, giao gói luật và trang Gói cập nhật. Phát hành bộ nhận diện: đã duyệt, đã có mã phần không cần nhóm thử | 9.5, 9.6, 9.10 |
| [06.21](06-thiet-ke-chi-tiet/21-nang-cap-agent.md) | Nâng cấp Agent: phiên bản đích theo nhóm, tiến độ, quay về bản cũ, tự ngừng, khoá sau khôi phục, giới hạn lượt tải: đã có mã. Hạ phiên bản: chưa | 9.5 |
| [06.22](06-thiet-ke-chi-tiet/22-integration-service.md) | Integration Service: kết nối ra ngoài, gửi SIEM. Đã có khung, khai đích, bản thử, luồng gửi cảnh báo, gửi lại khi đứt, khoảng chưa gửi, gửi lại bằng tay và cảnh báo hệ thống | 9.10 |
| [06.23](06-thiet-ke-chi-tiet/23-danh-tinh-va-quan-tri.md) | Danh tính, quản trị, API | 9.8 |
| [LLD 9.1](06-thiet-ke-chi-tiet/09-01-xu-ly-su-kien.md) | Xử lý sự kiện từ đầu tới cuối | 9.1 |
| [LLD 9.3](06-thiet-ke-chi-tiet/09-03-gui-xuong-agent.md) | Gửi xuống Agent. Đã có mã: lệnh quét, cây nhóm và policy lịch quét | 9.3, 9.4 |
| [LLD 9.4](06-thiet-ke-chi-tiet/09-04-ket-qua-bao-ve-tai-may.md) | Loại trừ quét, chặn ứng dụng, tệp cách ly, khôi phục và ngoại lệ tệp: đã có mã. Tình trạng lớp bảo vệ: đã có mã | 9.3, 9.4 |
| [LLD 9.7](06-thiet-ke-chi-tiet/09-07-vong-doi-agent.md) | Huỷ đăng ký, mã gỡ, xác nhận đã gỡ, cấp lại bí mật. Đã có mã | 9.7 |
| [LLD 9.9](06-thiet-ke-chi-tiet/09-09-tra-cuu-nang-cao.md) | Tra cứu nâng cao: tìm, đếm, truy vấn đã lưu, xuất tệp, cây tiến trình | 9.9 |
| [LLD 9.14](06-thiet-ke-chi-tiet/09-14-dashboard-va-so-lieu-theo-ngay.md) | Dashboard, Máy không đạt, số liệu theo ngày. Đã duyệt (tự duyệt, 02/01/2027), chưa có mã | 9.14 |

Chưa viết, thuộc Phase 6: báo cáo.

**Quy tắc.** LLD được duyệt trước khi viết mã. LLD cần container, topic hay luồng khác với trang này thì sửa trang này trước, kèm ADR nếu quyết định khó đảo ngược. Mã và trang này lệch nhau thì mã đúng về hiện trạng; sửa trang cho khớp.

## Phụ lục: các mã cũ còn được dẫn

Mã, LLD và kế hoạch còn dẫn các tài liệu của dự án trước. Chúng không có trong repo; bảng này cho biết đọc gì thay.

| Mã | Nghĩa | Đọc thay ở |
| --- | --- | --- |
| 04.1 | Kiến trúc tổng thể | Mục 1, 7, 8 |
| 04.2 | Kiến trúc Agent Windows | Không có. Phần liên quan tới server: mục 9.1 (hàng đợi đầy), 12.3, [06.1](06-thiet-ke-chi-tiet/01-giao-tiep-agent-server.md) |
| 04.2 mục 7.3, kênh ①–⑦ | Các kết nối của Agent | Mục 7; kênh ① là cổng 8443 |
| 04.2 mục 11 | Sự kiện Agent thu và hàng đợi gửi | [06.4](06-thiet-ke-chi-tiet/04-luoc-do-su-kien.md), [06.1](06-thiet-ke-chi-tiet/01-giao-tiep-agent-server.md) |
| S1–S8 | Các khối của server | Bảng ở mục 1. S9 đã bỏ |
| A1–A8 | Các khối của Agent: thu sự kiện, quét, hành vi, phản ứng, tự bảo vệ, kênh truyền, policy và cập nhật, giao diện | Không có |
| L0–L5 | Các luồng: L0 đăng ký và kết nối, L1 sự kiện tới cảnh báo, L2 quét, L3 phản ứng, L4 policy và cập nhật, L5 quản trị và báo cáo | L0: 9.2, 9.3. L1: 9.1, 9.10. L2: 9.4. L3: 9.12. L4: 9.5, 9.6. L5: 9.8 |
| `TS-XXX-NN` | Mã yêu cầu của dự án trước | Không cần. Chỉ còn trong chú thích của vài migration đã có trên `main`, là tệp không sửa |
| R6, R7, R9 | Ba phép thử rủi ro: lượng telemetry, tải kho sự kiện, khung truyền và số kết nối | Mục 13 và 17 |
| Bản 01/04, M1, Mốc | Bản phát hành đầu tiên theo kế hoạch cũ | [Kế hoạch](04-ke-hoach-trien-khai-backend-va-console.md) |
| 03, 03c, 05 | Yêu cầu, rủi ro, lộ trình | Không có |
