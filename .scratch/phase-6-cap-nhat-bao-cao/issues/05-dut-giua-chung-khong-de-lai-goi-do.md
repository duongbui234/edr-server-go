# 05: Đứt giữa chừng không để lại gói dở

**What to build:** Mạng đứt, trình duyệt tắt, đĩa đầy hay Update Service bị giết giữa lúc nhập: Administrator chọn lại tệp là gửi tiếp, và kho không bao giờ có gói dở. Kho và database lệch nhau thì tự khớp lại. Xem [spec Phase 6](../spec.md), nhu cầu 1, 5, ca bắt buộc "Đứt giữa lúc tải lên; đĩa đầy; giết Update Service".

**Blocked by:** [04 · Nhập gói bằng tệp](04-nhap-goi-bang-tep.md)

**Status:** ready-for-agent

- [ ] Gửi tiếp từ chỗ dừng sau khi mất mạng, và sau khi hết phiên rồi đăng nhập lại.
- [ ] Lượt bỏ dở quá 2 giờ tự huỷ và trả lại chỗ trên đĩa.
- [ ] Giết Update Service ở từng bước nhận, kiểm, đưa vào kho: xong đúng một gói, đúng một bản ghi kiểm toán.
- [ ] Đĩa đầy thì báo rõ; dọn xong gửi tiếp được. Nhập không làm đĩa của các service khác cạn.
- [ ] Mất tệp trong kho thì gói hiện "Thiếu tệp", nhập lại đúng tệp cũ là dùng được.
- [ ] Khôi phục database của Update Service về trước lúc nhập và về trước lúc xoá: kho và database khớp lại, không mất gói nào còn tệp.
- [ ] Chép bản sao lưu vào kho khi service đang chạy: không tệp nào bị xoá hay dời khi mới chép dở, đủ tệp thì gói trở lại.
- [ ] Một thư mục lạ hoặc không đọc được trong kho không làm kẹt việc nhập gói cùng phiên bản.
