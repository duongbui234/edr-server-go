# 06: Gỡ khoá bị lộ

**What to build:** Người vận hành xoá tệp khoá công khai và khởi động lại Update Service. Từ lúc đó gói chỉ ký bằng khoá ấy không nhập được, và gói đã ở trong kho cũng không tải được nữa. Xem [spec Phase 6](../spec.md), nhu cầu 9, 10, ca bắt buộc "khoá đã gỡ".

**Blocked by:** [05 · Đứt giữa chừng không để lại gói dở](05-dut-giua-chung-khong-de-lai-goi-do.md), [37 · Agent tải gói từ kho](37-agent-tai-goi-tu-kho.md)

**Status:** ready-for-agent

- [ ] Gói trong kho chỉ có chữ ký số của khoá đã gỡ thì hiện "Khoá đã gỡ", Agent tải nhận 404, có kiểm toán.
- [ ] Gói có thêm chữ ký số của khoá khác còn tin thì không bị ảnh hưởng.
- [ ] Đặt lại khoá, hoặc ký thêm bằng khoá mới rồi nhập lại, thì gói trở lại với đúng phiên bản cũ.
- [ ] Gỡ khoá trong lúc một gói ký bằng khoá đó đang được nhập dở, đang thiếu tệp hoặc đang chờ xoá: gói đó cũng không tới được Agent.
- [ ] Gắn nhầm nên mất cả ba loại khoá thì mọi gói tạm bị khoá và trang nói rõ; gắn lại đúng thư mục là mọi gói trở về.
- [ ] Đổi khoá êm: ký thêm gói đang dùng bằng khoá mới, nhập lại, rồi mới gỡ khoá cũ. Không lúc nào Agent mất gói, và nhóm đang nhắm bản đó không phải đặt lại đích.
- [ ] Gói luật đang chờ xem trước mà khoá bị gỡ thì được báo cho Detection engine là không còn tin; việc chặn áp dụng làm ở ticket 22.
