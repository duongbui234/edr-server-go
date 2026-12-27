# 07: SIEM hỏng rồi chạy lại thì không sót

**What to build:** SIEM ngừng rồi chạy lại thì mọi cảnh báo trong lúc đó tự tới, kể cả những dòng đã ghi lên kết nối nhưng SIEM chưa kịp đọc. Không ai phải làm gì. Xem [spec Phase 5](../spec.md), nhu cầu 16–18, mục SIEM.

**Blocked by:** [06 · Cảnh báo của KT-05 hiện ở SIEM](06-canh-bao-hien-o-siem.md)

**Status:** ready-for-agent

- [ ] Giết bộ nhận, rồi giết Integration Service, giữa 10.000 bản tin: tập ID ở bộ nhận bằng tập ID trên topic. Dòng trùng giữ nguyên ID.
- [ ] Bộ nhận giữ kết nối nhưng ngừng đọc, rồi đứt: các dòng nằm trong bộ đệm được gửi lại.
- [ ] Nối lại thì gửi lại mọi dòng của 5 phút trước lúc đứt, hoặc từ lần đóng sạch gần nhất nếu xa hơn, rồi mới gửi tiếp (Q15, 06.22 mục 6.3).
- [ ] Bộ nhận ngừng tới khi tồn 10.000 bản tin: chạy lại thì hết tồn trong 5 phút.
- [ ] Các lần nối lại giãn dần, không dội vào SIEM vừa khởi động.
- [ ] Dừng Integration Service lúc bộ nhận đang treo thì nó vẫn thoát trong hạn.
- [ ] Ca 10.000 bản tin chạy ở chỗ LLD đã chốt và in số đo.
- [ ] Bộ nhận không đóng khi được yêu cầu, hoặc tự ngắt kết nối sớm: không mất ID nào và bản tin mới vẫn tới (06.22 mục 6.3).
- [ ] Topic bị tạo lại, ngắn lại hay cắt theo hạn khi đang chạy được nhận ra; phần đã mất được ghi thành khoảng (06.22 mục 6.2).
