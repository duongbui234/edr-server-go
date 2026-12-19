# 15: Danh sách và chi tiết Máy

**What to build:** Sau khi KT-05 đăng ký nhưng chưa mở phiên, người dùng nhìn thấy Máy trong nhóm Kế toán và chọn dòng để kiểm tra danh tính bản cài trong ngăn bên phải ngay cạnh bảng. Xem [spec Phase 1](../spec.md), nhu cầu 8, 15, 18, Q5, Q43, Q46 và ca 3.

**Blocked by:** [08 · Đăng nhập và đăng xuất Web Console](08-dang-nhap-va-dang-xuat-console.md), [14 · Đăng ký Agent an toàn khi mất phản hồi](14-dang-ky-lai-khi-mat-phan-hoi.md)

**Status:** resolved

- [x] Cả ba vai trò xem được danh sách và chi tiết qua API Gateway. Agent Management kiểm nhóm thật cho cả hai đường đọc, từ chối truy cập ngoài phạm vi kể cả khi người dùng biết Agent ID.
- [x] Tìm kiếm, lọc nhóm và trạng thái trên dữ liệu thật. Một Máy có một dòng cho Agent hiện hành. Hai GUID khác nhau cùng hostname vẫn là hai Máy riêng.
- [x] Dừng KT-05 sau Enroll. Hiển thị “Chờ phiên đầu tiên”, chưa có lần thấy cuối. Kiểm cùng kết quả trong danh sách và chi tiết, không suy đoán online từ việc đã cấp chứng chỉ.
- [x] Chi tiết có Tổng quan, Kết nối, Danh tính, Lịch sử bản cài và Trạng thái mã gỡ. Xem được hostname, hệ điều hành, nhóm, phiên bản, Agent ID, chứng chỉ, hạn và từng bản cài. Không trả bí mật qua API.
- [x] Dùng dữ liệu nâng cấp để kiểm nhãn “Thiếu thông tin định danh Máy” và các trường hợp trùng GUID cần xác minh. Không tự điền GUID, gộp Máy hoặc thay chứng chỉ.
- [x] Kiểm bằng trình duyệt và API sau đăng nhập, tải lại trang và mở từng bản cài theo ID. Các trạng thái phát sinh từ phiên thật được kiểm tiếp ở ticket 20–23.
- [x] Mặc định dùng bảng A toàn chiều rộng với tên Máy, nhóm, kết nối, vòng đời Agent, phiên bản và lần thấy cuối. Hai trạng thái có nhãn chữ riêng. Xem phương án A và B trong [prototype](../prototype-console.html).
- [x] Chọn dòng bằng chuột hoặc bàn phím để mở ngăn B bên phải, đánh dấu dòng đang xem. Bảng bên trái vẫn cho phép đổi Máy trong cùng ngăn, không cần chuyển trang.
- [x] Thử lọc nhóm, cuộn rồi chọn nhanh hai Máy trùng hostname. Chỉ hiện chi tiết của Máy chọn cuối dù phản hồi đầu về muộn. Phân biệt đang tải, kết quả trống và lỗi tải.
- [x] Đóng bằng nút hoặc Escape trả tiêu điểm về dòng đã chọn, giữ từ khoá, bộ lọc và vị trí cuộn. Kiểm cả ngăn phủ bảng trên màn hình hẹp.
- [x] Dùng TanStack Table cho bảng và lựa chọn theo định danh Máy. Dùng TanStack Query để tải danh sách và chi tiết theo Máy đang chọn. Kiểm trường hợp hai Máy cùng hostname và phản hồi về sai thứ tự.

## Comments

**19/12/2026 (triển khai trên `main`, chưa commit).** `checkMachinesHTTPS` trong `TestEnrollmentTokenHTTPS` (ba vai trò đọc danh sách và chi tiết, phạm vi nhóm hẹp bị chặn kể cả khi biết ID, lọc theo từ khoá, nhóm, kết nối, cursor, hai GUID cùng hostname là hai Máy, “Chờ phiên đầu tiên” chưa có lần thấy cuối ở cả hai đường, không có `uninstall_secret` trong JSON) đạt. `machines.spec.ts` kiểm sáu cột, năm mục của ngăn chi tiết, nhóm, phiên bản, hạn chứng chỉ, chọn bằng chuột và bàn phím, phản hồi muộn, trạng thái tải/trống/lỗi, Escape trả tiêu điểm, ngăn phủ trên màn hình hẹp và nhãn định danh GUID. `phase1.spec.ts` bước 03 kiểm A + B sáng/tối ở 1366×768, 1920×1080 và màn hình hẹp; bước 08 tải lại trang trên lab thật rồi mở từng bản cài theo Agent ID. Giới hạn: nhãn “Thiếu thông tin định danh Máy” trên dữ liệu nâng cấp được kiểm bằng ghép hai bằng chứng (cờ do migration đặt trong `TestEnrollMigrationPreservesLegacyGUIDs`, cách hiển thị cờ trong `machines.spec.ts`), chưa có bước trình duyệt trên volume nâng cấp.
