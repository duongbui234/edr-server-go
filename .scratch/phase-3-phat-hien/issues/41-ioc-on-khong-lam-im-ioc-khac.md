# 41: Một IoC ồn không làm im các IoC khác

**What to build:** Một IoC khớp hàng trăm nghìn lần trong ngày, như IP của dịch vụ công cộng, vẫn để các IoC khác báo bình thường và không làm nghẽn kho. Xem [spec Phase 3](../spec.md), nhu cầu 79, và [06.17](../../../docs/06-thiet-ke-chi-tiet/17-ioc.md) mục 5.4, 15.

**Blocked by:** [40 · Sự kiện mới khớp IoC thành cảnh báo](40-su-kien-moi-khop-ioc-thanh-canh-bao.md)

**Status:** resolved

- [x] Một IoC khớp 200.000 lần cùng một IoC khớp 1 lần trong một ngày: IoC thứ hai có cảnh báo.
- [x] IoC quá 5.000 kết quả trong ngày thì mỗi cảnh báo của nó chỉ giữ thêm tới 20 kết quả; Máy mới chạm tới IoC đó vẫn có cảnh báo.
- [x] Các trần chung của luật giữ nguyên; số đếm trên trang Luật không đổi cách tính.
- [x] Lát quá nặng tự chia nhỏ; mọi Máy có khớp trong lát vẫn được báo.
- [x] Bộ nhớ của lượt đọc gọn đo lại bằng đúng tài khoản chỉ đọc của Detection engine, còn dưới trần của tài khoản đó; kết quả ghi vào 06.17 mục 15.
- [x] Số đo cho biết số IoC đang hiệu lực và số lần khớp theo loại, không mang giá trị IoC.

## Comments

24/12/2026, xong. Bằng chứng:

- `test/integration/detection_ioc_test.go`: một IoC khớp 200.000 sự kiện và một IoC khớp một sự kiện trong cùng một lát, cả hai có cảnh báo; luật chạy tiếp, phần bị cắt thành khoảng trống `overflow`.
- `test/integration/detectionengine/ioc_test.go`: IoC quá 5.000 kết quả chỉ giữ thêm 20 mỗi cảnh báo, Máy mới vẫn có cảnh báo; kết quả đầu của mỗi cảnh báo qua được trần ngày; lượt dọn xoá số đếm cũ của từng IoC; số IoC đang hiệu lực đếm đúng.
- `test/integration/ioc_scan_test.go`: đọc gọn giữ 5 sự kiện mỗi cặp (IoC, bản cài), và đo bộ nhớ bằng tài khoản `edr_detection`; số đo ở 06.17 mục 15.

Giới hạn của ô thứ tư: một lần đọc gọn giữ tối đa 5.000 sự kiện. Nhiều hơn 5.000 cặp (IoC, bản cài) trong đoạn tối đa 5 phút thì có cặp không được báo ngay; khoảng trống `overflow` phủ đoạn đó và chờ người quyết quét bù. Cùng trần với đọc gọn của luật lọc (06.16 mục 4.2).

Sửa thêm ngoài phạm vi: `TestPreviewContinuesAfterTheEngineRestarts` thỉnh thoảng đỏ khi kho dùng chung có phát hiện của Agent do test khác ghi; test nay tạm dừng luật chuyển thẳng.

25/12/2026, **đã chốt** (người dùng, 25/12/2026) cả hai đề xuất của ticket này ở 06.17: đọc gọn chọn sự kiện theo cặp (bộ khoá khớp, bản cài), và lượt dọn xoá số đếm ngày cũ của từng IoC.
