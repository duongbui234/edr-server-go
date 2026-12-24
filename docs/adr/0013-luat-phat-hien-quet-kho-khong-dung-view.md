# Luật phát hiện quét kho sự kiện, không gắn vào lần ghi

Status: accepted (người dùng, 22/12/2026, khi duyệt [LLD 06.16](../06-thiet-ke-chi-tiet/16-detection-engine-va-luat.md)). Thay thiết kế luật tức thời của 04.3 mục 9.10 trước v0.14.

04.3 từng cho mỗi luật tức thời là một materialized view trên `events`, ghi dòng khớp sang bảng `signals`. View chạy bên trong lần `INSERT` của Event sink. Thử trên ClickHouse 26.3: view của luật gặp dữ liệu không ép kiểu được thì `INSERT` trả HTTP 400 dù dòng đã vào `events`. Một luật sai vì vậy làm hỏng đường ghi của mọi sự kiện.

Từ 04.3 v0.14, luật chỉ đọc. Detection engine quét phần mới của `events` theo giờ ghi kho, luật tức thời mỗi giây, luật theo lịch theo chu kỳ của nó. Cả hai đi chung một đường đọc: tới mốc đọc an toàn do ClickHouse trả về, bỏ phạm vi bị chặn sau khôi phục, bỏ dòng hết hạn và bản sao. Kết quả khớp, cảnh báo đang gộp, bản tin chờ gửi và mốc của luật nằm trong một giao dịch PostgreSQL của Detection engine. Nhờ vậy lượt quét dừng giữa chừng không làm mất và cũng không đếm lặp.

**Mở rộng 23/12/2026** (người dùng, grill Phase 3, Q13): IoC cũng đối chiếu bằng lượt quét, không gắn nhãn trong lần ghi. Lý do như trên: bảng tra IoC nằm trong view ghi mà lỗi thì mọi lần ghi sự kiện dừng theo.

**Mở rộng 24/12/2026** (người dùng, duyệt [LLD 06.17](../06-thiet-ke-chi-tiet/17-ioc.md) Đ1): danh sách IoC đang hiệu lực nằm ở PostgreSQL của Detection engine và đi kèm câu truy vấn dưới dạng bảng tạm của lượt hỏi đó. Đặt ở ClickHouse thì Detection engine phải có quyền ghi vào kho, điều mục Considered Options bên dưới đã tránh. Đổi lại, mỗi giây một lượng khoá đi qua mạng, tới 400 KB khi danh sách đầy.

## Considered Options

- **Giữ view, bật thiết lập bỏ qua lỗi của view.** Thiết lập này áp cho mọi view của lần `INSERT`, kể cả view ghi chính. Sự kiện hỏng sẽ mất mà không ai biết.
- **Giữ view, chạy thử luật trước rồi tự gỡ view gây lỗi.** Chạy thử chỉ thấy dữ liệu cũ. Dữ liệu lạ tới sau vẫn làm hỏng lần ghi cho tới khi view được gỡ. View còn chạy trước khi loại bản sao và phạm vi bị chặn, nên engine vẫn phải đọc lại kho trước khi cảnh báo.
- **Đọc thẳng topic `events.norm`.** Không cần kho, nhưng luật đếm phải tự giữ trạng thái cửa sổ trong tiến trình, còn bỏ trùng, phạm vi bị chặn và ngữ cảnh cũ vẫn nằm ở kho. PO đã chọn chạy luật trên kho (02/12/2026).
- **Ghi kết quả khớp trở lại ClickHouse.** ClickHouse không có khoá duy nhất và giao dịch để bỏ trùng. Giữ thêm bản thứ hai ở PostgreSQL thì hai nơi có thể lệch nhau, và Detection engine phải có quyền ghi kho sự kiện.

## Consequences

- Luật tức thời trễ thêm tối đa một vòng quét. Mục tiêu là dưới 3 giây từ lúc vào kho tới lúc lên topic `alert` (06.16 mục 12).
- Tải đọc của ClickHouse tăng theo số luật đang chạy. Trên máy phát triển, một lượt quét của 50 luật lọc mất khoảng 0,1 giây (06.16 mục 4.7). Đo lại ở R7.
- Event Search không tìm được sự kiện theo luật đã khớp bằng một câu truy vấn. Console lấy danh sách ID từ Detection engine rồi mở nội dung ở Event Search.
- Lần ghi treo của Event sink giữ mốc đọc an toàn đứng yên và làm mọi luật trễ theo, nên phải có số đo và cảnh báo cho độ trễ của mốc này.
