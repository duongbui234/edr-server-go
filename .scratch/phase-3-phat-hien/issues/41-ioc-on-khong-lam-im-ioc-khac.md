# 41: Một IoC ồn không làm im các IoC khác

**What to build:** Một IoC khớp hàng trăm nghìn lần trong ngày, như IP của dịch vụ công cộng, vẫn để các IoC khác báo bình thường và không làm nghẽn kho. Xem [spec Phase 3](../spec.md), nhu cầu 79, và [06.17](../../../docs/06-thiet-ke-chi-tiet/17-ioc.md) mục 5.4, 15.

**Blocked by:** [40 · Sự kiện mới khớp IoC thành cảnh báo](40-su-kien-moi-khop-ioc-thanh-canh-bao.md)

**Status:** ready-for-agent

- [ ] Một IoC khớp 200.000 lần cùng một IoC khớp 1 lần trong một ngày: IoC thứ hai có cảnh báo.
- [ ] IoC quá 5.000 kết quả trong ngày thì mỗi cảnh báo của nó chỉ giữ thêm tới 20 kết quả; Máy mới chạm tới IoC đó vẫn có cảnh báo.
- [ ] Các trần chung của luật giữ nguyên; số đếm trên trang Luật không đổi cách tính.
- [ ] Lát quá nặng tự chia nhỏ; mọi Máy có khớp trong lát vẫn được báo.
- [ ] Bộ nhớ của lượt đọc gọn đo lại bằng đúng tài khoản chỉ đọc của Detection engine, còn dưới trần của tài khoản đó; kết quả ghi vào 06.17 mục 15.
- [ ] Số đo cho biết số IoC đang hiệu lực và số lần khớp theo loại, không mang giá trị IoC.
