# Spec Phase 1 — Danh tính, phiên và quản trị cơ bản

Status: ready-for-agent

**Phạm vi đã thống nhất ngày 19/12/2026** theo Q1–Q47 trong [kế hoạch triển khai, Phase 1, việc 1.1–1.5](../../docs/04-ke-hoach-trien-khai-backend-va-console.md). Dùng [thuật ngữ EDR Server](../../GLOSSARY.md). Các số Q bên dưới dẫn về quyết định trong kế hoạch.

**Duyệt thiết kế Phase 1 ngày 19/12/2026.** Người dùng chấp thuận các tài liệu nháp để triển khai backend, Web Console và Agent giả lập. Quyết định ở [04.3 v0.8, mục 17–18](../../docs/03-kien-truc-backend-ban-01-04.html) và bộ LLD [06.23](../../docs/06-thiet-ke-chi-tiet/23-danh-tinh-va-quan-tri.md), [bổ sung 06.11](ban-nhap-06-11-dang-ky-agent.md), [bổ sung 06.1](ban-nhap-06-1-phien-agent.md). Đợt triển khai trước hoàn thành đến ticket 12. Đợt tiếp theo triển khai các ticket 13–27 trên checkout `main`. Hợp đồng sản phẩm, đối chiếu TCVN và nghiệm thu EDR Agent Windows vẫn mở.

## Problem Statement

Administrator cần đưa KT-05 vào nhóm Kế toán và biết bản cài nào đang bảo vệ Máy. [Lab Phase 0](../phase-0-lab/spec.md) đã cho Agent giả lập đăng ký, mở phiên và gửi lô dữ liệu. Người quản trị vẫn phải dùng dòng lệnh và chưa có nơi xem KT-05 đã đăng ký nhưng chưa kết nối, đang online hay đã mất liên lạc.

Nếu KT-05 dùng lượt token cuối rồi mất phản hồi, người cài cần lấy lại chứng chỉ đã cấp. Nếu KT-05 được cài lại, Administrator cần xác minh trước khi thay thế bản cài cũ. Nếu một kết nối khác dùng chứng chỉ của KT-05 với thông tin bản cài không khớp, đội SOC cần biết có dấu hiệu nhân bản và phiên hợp lệ phải được giữ nguyên.

## Solution

Administrator đăng nhập Web Console, tạo nhóm Kế toán và cấp token một lượt. Sau khi đăng ký, KT-05 xuất hiện trên trang **Máy** ở trạng thái “Chờ phiên đầu tiên”. Khi Agent Management chấp nhận phiên mTLS, KT-05 chuyển sang online. Người vận hành xem được lần thấy cuối, chứng chỉ, lịch sử bản cài và tình trạng lưu bí mật mã gỡ.

Mỗi Máy có một dòng. Khi nối lại, Agent giữ nguyên danh tính. Bản cài mới trùng GUID với Agent hiện hành phải chờ duyệt. Phiên người dùng độc lập với phiên Agent. Khi người dùng đăng xuất, KT-05 vẫn kết nối. Khi Agent ngắt kết nối, người dùng vẫn xem được KT-05 chuyển sang offline.

## User Stories

### Đăng nhập và quản trị

1. Là người triển khai, tôi muốn khởi tạo Administrator một lần với mật khẩu do mình đặt để tránh dùng tài khoản mặc định.
2. Là người dùng, tôi muốn đăng nhập, đổi mật khẩu tạm trước khi làm việc và tự đổi mật khẩu về sau để kiểm soát tài khoản của mình.
3. Là người dùng, tôi muốn biết khi nào cần đăng nhập lại và khi nào chỉ thiếu quyền để xử lý đúng lỗi.
4. Là Administrator, tôi muốn tạo tài khoản, gán vai trò, khoá, mở khoá, đặt lại mật khẩu, buộc đăng xuất và xoá mềm để quản lý nhân sự mà vẫn giữ lịch sử.
5. Là Administrator, tôi muốn cấu hình chính sách mật khẩu, IP được phép, khoá tạm và giới hạn phiên để kiểm soát truy cập.
6. Là Administrator, tôi muốn hệ thống ngăn việc vô tình loại bỏ quản trị viên cuối cùng hoặc chặn chính IP mình đang dùng để duy trì quyền quản trị.
7. Là người vận hành được uỷ quyền trên máy chủ, tôi muốn khôi phục quyền quản trị tại chỗ có kiểm toán để xử lý trường hợp không còn ai đăng nhập được.
8. Là SOC Analyst hoặc Read-only, tôi muốn xem Máy và đổi mật khẩu của mình, với cùng giới hạn quyền trên giao diện và khi gọi API trực tiếp, để tránh thay đổi cấu hình ngoài thẩm quyền.

### Đăng ký và cài lại

9. Là Administrator, tôi muốn tạo nhóm trước khi cấp token để mỗi bản cài vào đúng nhóm đã chọn.
10. Là Administrator, tôi muốn sao chép token lúc tạo, theo dõi hạn và lượt dùng, rồi thu hồi theo ID để chặn đăng ký mới mà vẫn giữ các chứng chỉ đã cấp.
11. Là người cài, tôi muốn nhận lại kết quả sau khi mất kết nối để không cần token thứ hai cho lần cài đã thành công.
12. Là Administrator, tôi muốn xem bản cài cũ, bản cài mới, nhóm của mỗi bên và lý do xung đột để quyết định duyệt hay từ chối.
13. Là người cài, tôi muốn Agent tự hỏi lại theo nhịp server chỉ dẫn và báo khi phải dừng để tránh tạo nhiều yêu cầu cho một lần cài.
14. Là Administrator, tôi muốn mỗi lần duyệt chỉ thay được đúng Agent đã xem để hai người duyệt cùng lúc không vô tình thay luôn bản cài vừa được chấp nhận.
15. Là SOC Analyst, tôi muốn xem lịch sử các lần cài trên cùng Máy và phân biệt hai Máy cùng hostname để tra đúng bản cài cần điều tra.
16. Là người cài, tôi muốn Agent chỉ nhận bí mật mã gỡ sau khi chứng minh giữ khoá riêng để việc gửi lại yêu cầu đăng ký không làm lộ bí mật.
17. Là Administrator, tôi muốn biết Agent chưa hỗ trợ, đã lưu hay báo mất bí mật để nhận ra Máy cần xử lý mà không phải xem giá trị bí mật.

### Theo dõi Máy và vận hành

18. Là SOC Analyst, tôi muốn tìm Máy, lọc theo nhóm và trạng thái, đối chiếu phiên bản, chứng chỉ và lần thấy cuối trong ngăn chi tiết mà vẫn giữ kết quả tìm kiếm.
19. Là SOC Analyst, tôi muốn phân biệt mất kết nối tạm thời với mất liên lạc lâu để đánh giá đúng tình trạng từng bản cài.
20. Là người dùng, tôi muốn thấy thời điểm cập nhật gần nhất và tự làm mới khi cần để biết dữ liệu hiển thị còn mới đến đâu.
21. Là Administrator, tôi muốn tab mở lâu tự hết phiên dù danh sách vẫn tải nền để hạn chế truy cập khi tôi rời máy.
22. Là người vận hành, tôi muốn KT-05 nối lại qua Gateway khác mà thông báo trễ của phiên cũ không làm gián đoạn phiên mới.
23. Là SOC Analyst, tôi muốn hệ thống từ chối kết nối nghi nhân bản và ghi nhận cảnh báo để bảo vệ phiên hợp lệ.
24. Là Administrator, tôi muốn thu hồi khẩn cấp chứng chỉ có nguy cơ lộ khoá và để lại bằng chứng kể cả khi nơi ghi kiểm toán gặp lỗi.
25. Là người vận hành, tôi muốn hệ thống ghi lại người thực hiện, kết quả và lý do thất bại để phục vụ kiểm toán mà vẫn giữ kín thông tin xác thực.
26. Là người vận hành, tôi muốn hệ thống gửi bù cảnh báo khi Redpanda hoạt động lại để sự cố truyền tin không làm mất dấu quyết định đã lưu.
27. Là người triển khai tại mạng chỉ cho phép đi qua proxy, tôi muốn Agent đăng ký, tải tiếp gói và gửi bù sau gián đoạn mà vẫn xác thực đúng Gateway.
28. Là người nâng cấp lab, tôi muốn giữ dữ liệu và cho Agent cũ tiếp tục chạy để có thể nâng cấp server và Agent ở hai thời điểm khác nhau.

## Implementation Decisions

### Ranh giới và hợp đồng (Q1, Q2, Q10, Q25, Q32, Q33, Q38)

| Thành phần | Trách nhiệm trong Phase 1 |
| --- | --- |
| Web Console | Ứng dụng React, TypeScript và Vite tại `web/console/` trong repo `edr-server-go`. Trình duyệt gọi REST/JSON qua HTTPS theo OpenAPI. |
| API Gateway | Viết bằng Go, phục vụ console và API trên 443. Lấy IP từ kết nối tin cậy, loại header danh tính do trình duyệt gửi, hỏi Identity & Access rồi mới chuyển yêu cầu cần phiên. |
| Identity & Access | Sở hữu tài khoản, chính sách bảo mật, phiên người dùng và bảng quyền. Nhận yêu cầu đăng nhập, kiểm phiên và quản trị người dùng từ API Gateway. |
| Agent Gateway | Nhận đăng ký qua TLS xác thực server, phiên gRPC và tải gói HTTP qua mTLS trên 8443. Giữ kết nối, mốc nhận theo luồng và danh sách thu hồi. |
| Agent Management | Sở hữu nhóm, token, Máy, Agent, chứng chỉ, yêu cầu chờ duyệt và phiên Agent hiện hành. Nhận quản trị từ API Gateway, nhận đăng ký và xử lý phiên từ Agent Gateway. Tính trạng thái cho cả danh sách và chi tiết Máy. |

Lab chỉ công bố 443 và 8443. Giữ cổng vận hành và kho dữ liệu trong mạng riêng. Các lời gọi nội bộ trong bảng dùng gRPC/Protobuf qua mTLS. Bên nhận kiểm danh tính dịch vụ và quyền gọi từng thao tác. Duy trì ranh giới container, kiểm tương thích bằng Buf và đồng bộ hợp đồng lab với LLD, mã sinh và lab mTLS theo [ADR 0001](../../docs/adr/0001-mot-go-module-ranh-gioi-container-do-linter-ep.md), [ADR 0003](../../docs/adr/0003-hop-dong-lab-trong-buf-module-rieng.md) và [ADR 0004](../../docs/adr/0004-api-gateway-bang-go.md).

Giữ Agent CA cho Agent và đầu nhận 8443. Internal CA cấp chứng chỉ riêng cho bốn dịch vụ. Agent Gateway dùng hai cặp khoá riêng biệt. Chỉ bước cấp và thay chứng chỉ được dùng khoá ký Internal CA. Chứng chỉ nội bộ lab có hạn một năm. Khi khởi động, cấp lại nếu còn dưới 30 ngày, đã hết hạn hoặc sai CA. Khi chạy liên tục, cảnh báo trước hạn để vận hành thay. Xem [ADR 0007](../../docs/adr/0007-mtls-noi-bo-cho-danh-tinh-va-quan-tri.md) và [ADR 0008](../../docs/adr/0008-tach-ca-agent-va-ca-noi-bo.md).

### 1.1 · Phiên người dùng và quyền (Q3, Q4, Q11, Q12, Q36, Q45, Q46)

- Lệnh `admin init` của Identity & Access nhận tên và mật khẩu nhập ẩn hoặc đọc mật khẩu từ tệp bí mật trong lab tự động. Chạy lại hoặc chạy đồng thời chỉ tạo được một Administrator đầu tiên, giữ nguyên mật khẩu đã đặt.
- `Login` kiểm IP, trạng thái tài khoản, mật khẩu bằng Argon2id và giới hạn phiên. Lỗi đăng nhập dùng thông báo chung. Thành công sinh mã phiên ngẫu nhiên 32 byte, server chỉ lưu hash của mã. API Gateway trả cookie `HttpOnly`, `Secure`, `SameSite=Strict` và token chống giả mạo yêu cầu (CSRF).
- Mỗi yêu cầu cần đăng nhập đi qua `Check` với mã phiên, IP, phương thức và đường dẫn đã chuẩn hoá. Kiểm cùng IP, hai hạn phiên và quyền. Mọi thao tác ghi dùng cookie cần kiểm CSRF. Đề xuất kiểm token gắn với phiên ngay tại `Check`. Nếu không gọi được `Check`, trả lỗi tạm thời và dừng chuyển tiếp.
- Chỉ chuyển danh tính đã kiểm gồm ID người dùng, vai trò, phạm vi nhóm và IP. Agent Management kiểm nhóm thực của đối tượng khi đọc và ghi. M1 cấp phạm vi toàn bộ nhóm. Ba vai trò cố định đều được xem Máy và đổi mật khẩu của mình. Chỉ Administrator được quản trị. SOC Analyst và Read-only có cùng quyền nghiệp vụ trong Phase 1.
- Mật khẩu tạm chỉ mở quyền đổi mật khẩu. Tự đổi phải nhập mật khẩu cũ. Đăng xuất, buộc đăng xuất, khoá, xoá mềm, đổi mật khẩu hoặc vai trò làm mất hiệu lực phiên liên quan ngay ở yêu cầu tiếp theo. Console nhận `401` thì báo hết phiên và đưa về đăng nhập. Với `403`, giữ phiên, báo thiếu quyền và ghi kiểm toán ở server.
- Mặc định lab yêu cầu tối thiểu 12 ký tự, hỗ trợ mật khẩu dài ít nhất 64 ký tự. Sai liên tiếp 5 lần thì khoá 15 phút và tạo cảnh báo. Giới hạn 3 phiên mỗi tài khoản, 30 phút không hoạt động, tối đa 12 giờ mỗi phiên. Cho cấu hình các ngưỡng, loại ký tự, hạn, lịch sử mật khẩu và danh sách IP.
- Chặn xoá, khoá thủ công hoặc hạ quyền Administrator cuối cùng kể cả khi thao tác đồng thời. Khoá tạm vẫn áp dụng. Từ chối danh sách IP loại chính IP đã xác thực của người đang sửa. Lệnh khôi phục tại máy chủ kiểm quyền người vận hành, ghi người thực hiện, đối tượng và kết quả. Giữ `admin init` chỉ cho lần đầu.

| Màn hình | Hành vi cần bàn giao |
| --- | --- |
| Đăng nhập | Đăng nhập, buộc đổi mật khẩu tạm, đăng nhập lại sau khi đổi, báo hết phiên. Người dùng có thể đổi mật khẩu và đăng xuất trong console. |
| Máy | Trang đầu sau đăng nhập. Tìm kiếm, lọc nhóm và trạng thái, chọn một dòng để xem chi tiết bên phải. Administrator có mục **Chờ xác nhận**. |
| Token đăng ký | Tạo và liệt kê nhóm phẳng, cấp, liệt kê và thu hồi token. |
| Người dùng | Quản lý tài khoản, vai trò, mật khẩu, phiên và cấu hình bảo mật. |

#### Bảng Máy và ngăn chi tiết (A + B)

**Đã chốt với người dùng sau Q47.** Trang Máy kết hợp bảng của phương án A và ngăn chi tiết bên phải của phương án B trong [prototype Web Console](prototype-console.html). Đây là một bố cục duy nhất. Thanh chuyển phương án, dữ liệu mẫu và công cụ mô phỏng lỗi chỉ dùng trong prototype.

- **Xem danh sách.** Khi mới vào trang, bảng dùng toàn bộ chiều rộng. Mỗi dòng đại diện một Máy, hiển thị tên Máy, nhóm, kết nối, vòng đời Agent, phiên bản và lần thấy cuối. Hai cột trạng thái có nhãn chữ riêng.
- **Đối chiếu.** Chọn KT-05 bằng chuột hoặc bàn phím để đánh dấu dòng và mở ngăn bên phải. Bảng bên trái vẫn dùng được. Chọn Máy khác sẽ đổi nội dung trong cùng ngăn. Giữ lựa chọn theo định danh Máy, dùng Agent ID để phân biệt bản cài.
- **Quay lại.** Nút đóng hoặc phím Escape đưa tiêu điểm về dòng đã chọn. Giữ từ khoá, bộ lọc và vị trí cuộn. Khi không đủ chỗ cho hai vùng, ngăn có thể phủ lên bảng.
- **Làm mới.** Nếu Máy vẫn thuộc kết quả, giữ ngăn mở và cập nhật cả dòng lẫn chi tiết. Nếu Máy rời bộ lọc, bỏ lựa chọn, đóng ngăn và báo lý do. Bỏ qua phản hồi muộn của Máy đã bỏ chọn. Khi mất quyền, xoá chi tiết bị hạn chế.
- **Quản trị.** Từ ngăn chi tiết, Administrator mở yêu cầu liên quan trong **Chờ xác nhận** rồi quay lại bảng đã lọc. Sau khi thay thế, cùng Máy hiển thị Agent mới và giữ bản cài cũ trong lịch sử. Hộp xác nhận thu hồi khẩn cấp nêu rõ Máy, Agent ID và chứng chỉ bị tác động.

Dùng mục **Design system** trong prototype làm mẫu cho màu theo chức năng, kiểu chữ, khoảng cách, nhãn trạng thái và tiêu điểm bàn phím trên nền sáng và tối.

Ngăn chi tiết Máy gồm **Tổng quan** (hostname, hệ điều hành, nhóm, phiên bản Agent), **Kết nối** (tình trạng, lần thấy cuối, lúc mở phiên), **Danh tính** (Agent ID, chứng chỉ và hạn), **Lịch sử bản cài** và **Trạng thái mã gỡ**. Chỉ hiển thị trạng thái của bí mật. Danh sách tự tải mỗi 30 giây khi tab hiển thị, dừng khi ẩn, có nút làm mới và giờ cập nhật thành công gần nhất. Lượt tải nền vẫn kiểm phiên và quyền. Chỉ thao tác của người dùng mới cập nhật lần hoạt động cuối.

#### Thư viện Web Console

**Đã chốt với người dùng ngày 19/12/2026.** Dùng React, TypeScript và Vite làm nền, áp dụng Design System cho bố cục A + B.

| Phần việc | Thư viện và cách dùng |
| --- | --- |
| Kiểu dáng | Tailwind CSS cho bố cục, khoảng cách và màu theo Design System trên hai nền sáng và tối. |
| Thành phần giao diện | shadcn/ui cho nút, trường nhập, hộp thoại và thành phần dùng chung. Chọn thành phần theo nhu cầu của từng màn hình. |
| Bảng dữ liệu | TanStack Table cho cột, hàng và lựa chọn Máy. Dùng định danh Máy để liên kết dòng được chọn với ngăn chi tiết. |
| Dữ liệu API | TanStack Query cho tải và làm mới dữ liệu từ server, trạng thái đang tải và lỗi. Giữ hành vi làm mới của Q45 và xử lý phản hồi muộn theo Máy đang chọn. |
| Điều hướng | React Router cho các màn hình đăng nhập, Máy, Token đăng ký và Người dùng. |
| Biểu mẫu | React Hook Form quản lý trường nhập, Zod kiểm dữ liệu ở trình duyệt. Server vẫn thực thi quy tắc nghiệp vụ và trả lỗi theo hợp đồng API. |
| Biểu tượng | Lucide cho điều hướng và thao tác. Trạng thái có nhãn chữ, nút chỉ có biểu tượng có tên truy cập. |
| Kiểm thử | Vitest cho logic frontend, Playwright cho 12 ca nghiệm thu Q47 trên trình duyệt thật. |

#### Repo, build và đóng gói Web Console

**Đã chốt dùng chung repo `edr-server-go`.** Đặt mã nguồn Web Console tại `web/console/` với `package.json`, tệp khoá phụ thuộc và cấu hình Vite riêng. Một PR có thể cập nhật giao diện, hợp đồng API và các ca Playwright cần thiết cho cùng một thay đổi.

Khi phát triển, có thể chạy Vite để sửa giao diện và chuyển lời gọi API tới API Gateway của lab. Khi đóng gói, Vite build JavaScript, CSS, biểu tượng và các tài nguyên cục bộ. Bản phát hành API Gateway mang theo các tệp đã build và phục vụ chúng cùng API quản trị qua một địa chỉ HTTPS trên cổng 443. Môi trường triển khai chạy bằng bản phát hành đó, không cần chạy Vite hay tải tài nguyên từ Internet.

CI build frontend và API Gateway từ cùng commit, rồi dùng bản đã đóng gói để chạy Playwright. Ticket 08 phụ trách khởi tạo project và đóng gói. Ticket 27 kiểm bản bàn giao trên lab.

### Kiểm toán và cảnh báo từ việc 1.1 (Q8, Q9, Q34, Q35, Q44)

Mỗi dịch vụ dùng thư viện ghi kiểm toán chung trong database của mình. Ghi các thao tác thay đổi dữ liệu, đăng nhập, kết thúc phiên, từ chối quyền, bật và tắt kiểm toán khi khởi động và tắt có kiểm soát. Theo TS-AUD-02, bản ghi có ID, giờ server tới giây, dịch vụ, loại sự kiện, người dùng, hệ thống hoặc Agent thực hiện, IP hoặc `agent_id`, hành động, đối tượng, kết quả và lý do thất bại. Chỉ ghi các trường cho phép. Loại mật khẩu, mã phiên, token, khoá và bí mật mã gỡ khỏi log và kiểm toán.

| Tình huống | Kết quả bắt buộc |
| --- | --- |
| Ghi thành công | Ghi kiểm toán cùng giao dịch nghiệp vụ trước khi xác nhận thành công. |
| Không thể ghi kiểm toán cho thao tác nhạy cảm | Huỷ thay đổi, không cấp phiên, token, chứng chỉ hay bí mật. Báo lỗi qua log và metric. |
| Nghiệp vụ thất bại | Huỷ giao dịch và ghi lý do bằng giao dịch riêng. Khi kiểm toán lỗi, vẫn từ chối yêu cầu trái quyền, giữ bộ đếm đăng nhập sai và khoá tạm, báo lỗi vận hành. |
| Thu hồi chứng chỉ khẩn cấp khi kiểm toán lỗi | Chỉ Administrator đã xác thực, đủ quyền và có lý do. Lưu bền người thực hiện, thời điểm, chứng chỉ, lý do và kết quả cùng giao dịch thu hồi. Nếu lưu thất bại thì huỷ thu hồi. Báo lỗi và bổ sung kiểm toán đúng một lần khi phục hồi. Ngoại lệ này cần duyệt trong 06.23 và không áp dụng khi duyệt thay thế Agent. |

Mỗi database giữ chủ sở hữu riêng theo [ADR 0002](../../docs/adr/0002-database-va-role-rieng-cho-tung-service.md). [ADR 0009](../../docs/adr/0009-tach-role-migration-va-runtime.md) thay phần dùng chung role. Role migration sở hữu đối tượng và cấp quyền trước khi chạy ứng dụng. Tiến trình phục vụ và lệnh quản trị thông thường chỉ dùng role runtime, không nhận mật khẩu migration. Role runtime có quyền nghiệp vụ cần thiết, chỉ được thêm vào bảng kiểm toán, không được thay cấu trúc hay chuyển sang role migration.

Identity & Access ghi cảnh báo khoá tài khoản, Agent Management ghi cảnh báo đăng ký mới, thay thế và nghi nhân bản. Theo [ADR 0005](../../docs/adr/0005-outbox-cho-canh-bao-quan-tri-va-dang-ky.md), mỗi nơi lưu dòng chờ gửi cùng giao dịch với quyết định, kể cả quyết định từ chối phiên nghi nhân bản. Sau commit, gửi lên `alert` và chỉ đánh dấu đã gửi khi Redpanda xác nhận. Gửi lại giữ nguyên ID lần phát sinh. Một `alert_id` có thể gộp nhiều lần phát sinh.

### 1.2 · Nhóm Máy và token đăng ký (Q13)

Administrator chọn nhóm đã tồn tại, hạn trong tương lai và số lượt dương. Lấy người tạo từ kết quả kiểm phiên. Agent Management lưu hash token và chỉ trả bí mật khi tạo. Danh sách trả ID, nhóm, hạn, lượt đã dùng, giới hạn và trạng thái. Thu hồi theo ID chặn lần đăng ký mới. Chứng chỉ đã cấp có vòng đời riêng.

### 1.3 · Quyết định đăng ký (Q5, Q14, Q19, Q20, Q21, Q22, Q23, Q28, Q29, Q30)

Agent giữ khoá và `install_id` trước lần gọi đầu. Agent Gateway kiểm khuôn dạng và chuyển `Enroll` kèm token và yêu cầu ký chứng chỉ (CSR). Agent Management quyết định theo thứ tự sau.

1. **Kiểm yêu cầu gửi lại trước khi xét lượt.** CSR phải có chữ ký hợp lệ, cùng `install_id`, khoá công khai và token ban đầu đối chiếu qua hash và liên kết đến token. Chấp nhận CSR mới thoả các điều kiện này. Nếu đang chờ, trả trạng thái của chính yêu cầu đó. Nếu đã commit, trả cùng `agent_id`, chứng chỉ còn hiệu lực và chuỗi CA của Agent hiện hành kể cả khi token đã hết lượt, hết hạn hoặc bị thu hồi sau commit. Không trừ thêm lượt, tạo Agent hay phát sinh cảnh báo mới. Chặn lấy lại khi chứng chỉ hết hạn, bị thu hồi hoặc bản cài đã kết thúc vòng đời. Trùng `install_id` của Agent hiện hành nhưng khác khoá trả `INSTALL_ID_CONFLICT`.
2. **Kiểm đăng ký mới.** Từ chối `machine_guid` thiếu hoặc trống trước khi trừ lượt hay lập yêu cầu. Kiểm token và nhóm. Token sai hoặc bị thu hồi trả `TOKEN_INVALID`, quá hạn trả `TOKEN_EXPIRED`, hết lượt trả `TOKEN_EXHAUSTED`. Hai Máy chỉ trùng hostname có lịch sử riêng.
3. **Không xung đột.** Trong một giao dịch, kiểm và trừ lượt, cấp danh tính, ký chứng chỉ, sinh bí mật mã gỡ, lưu kết quả đăng ký, ghi kiểm toán và cảnh báo chờ gửi. Chỉ trả thành công sau commit. Hai lần cài khác nhau tranh lượt cuối chỉ có một lần thành công.
4. **Trùng GUID của Agent hiện hành.** Q19 mở rộng Q14 cho mọi bản cài mới trùng GUID với Agent đang hoạt động hoặc mất liên lạc lâu, kể cả offline cùng nhóm. Tạo một yêu cầu gắn với đúng `agent_id` cũ, mặc định hết hạn sau 24 giờ. Giữ nguyên Agent, nhóm và chứng chỉ cũ. Trong lúc chờ chưa cấp danh tính, chưa giữ hay trừ lượt.
5. **Xử lý tại Máy → Chờ xác nhận.** Administrator xem hai bản cài, hai nhóm và lý do xung đột. Khi duyệt, cùng giao dịch kiểm lại yêu cầu còn chờ, còn hạn, đúng Agent hiện hành và đúng nhóm. Token phải còn hạn, chưa bị thu hồi và còn lượt. Thực hiện cấp mới như bước 3, đánh dấu Agent cũ đã thay thế, thu hồi chứng chỉ cũ và làm lỗi thời các yêu cầu khác cùng nhắm Agent đó. Ghi kiểm toán quyết định. Nếu token mất hiệu lực, giữ Agent cũ và yêu cầu token mới. Từ chối, hết hạn hay lỗi thời đều không mất lượt.
6. **Nhận kết quả.** Agent gọi lại `Enroll`. Đã duyệt thì nhận kết quả đã lưu và mở phiên mTLS. Bị từ chối thì dừng và báo người cài. Hết hạn hoặc lỗi thời thì dừng và yêu cầu đăng ký mới. Tên mã trên đường truyền còn chờ duyệt trong 06.11.

**Nhịp hỏi và giới hạn theo IP (Q39, Q40).** Khi chờ, server trả `RetryInfo`. Agent đợi tối thiểu 10 giây trong phút đầu, 30 giây từ phút thứ nhất đến trước phút thứ năm, sau đó 60 giây, cộng thêm khoảng ngẫu nhiên nhỏ. Tính từ lúc tạo, hỏi lại không kéo dài hạn. Mỗi bản Gateway trong lab cho phép 60 đăng ký mới mỗi phút trên một IP, cấu hình được. Chỉ lượt hỏi khớp hồ sơ đang chờ mới tính riêng theo hồ sơ và vẫn chịu giới hạn tổng thể. Vượt ngưỡng trả `RATE_LIMITED` kèm `RetryInfo`.

### Chuyển bí mật mã gỡ (Q15, Q24, Q37, Q41)

Theo [ADR 0006](../../docs/adr/0006-cap-bi-mat-ma-go-qua-mtls.md), cả kết quả lưu và mọi phản hồi `Enroll` đều để trống `uninstall_secret`. Giữ số trường 4 trong hợp đồng lab khi chờ duyệt. Chỉ chuyển bí mật của Agent đã xác thực sau khi chấp nhận phiên mTLS.

| Điều server biết | Hành vi |
| --- | --- |
| `Hello` chưa báo khả năng nhận và xác nhận lưu | Giữ luồng cũ, hiển thị “Chưa hỗ trợ mã gỡ”. Đợi phiên hợp lệ đầu tiên có hỗ trợ. |
| Agent hỗ trợ, server chưa nhận xác nhận | Gửi bí mật qua phiên. Agent lưu an toàn rồi xác nhận. Nếu đứt trước khi lưu hoặc mất xác nhận, gửi lại cùng bí mật ở phiên hợp lệ tiếp theo có hỗ trợ. Agent đã lưu thì xác nhận lại. |
| Server đã nhận xác nhận | Hiển thị đã lưu và dừng gửi tự động. Xác nhận này độc lập với `Ack` của lô telemetry. |
| Agent báo mất sau khi đã xác nhận | Hiển thị “Cần xử lý”. Việc 4.3 mới cho phép Administrator khởi tạo lại có kiểm toán, chuyển bí mật mới qua mTLS và đợi xác nhận lưu. |

### 1.4 · Phiên Agent và trạng thái Máy (Q6, Q7, Q16, Q17, Q26, Q27, Q31, Q42)

Agent Gateway lấy `agent_id` và số sê-ri từ chứng chỉ mTLS, chuyển cùng định danh Gateway, `install_id`, `machine_guid` và phiên bản Agent trong `Hello` tới `OpenSession`. Agent Management kiểm hồ sơ cấp phát, số sê-ri, thu hồi, vòng đời và cặp định danh bản cài ở mọi lần mở, kể cả lần đầu và sau thời gian offline. Ngoại lệ hồ sơ cũ thiếu GUID nêu ở Q43.

- Cùng bản cài hợp lệ nối lại thành phiên B thì B thay A. Gateway trả `HelloResult` gồm chu kỳ heartbeat và mốc nhận theo luồng. Đăng ký xử lý ngắt ngay sau khi mở phiên thành công để lỗi đọc mốc hoặc gửi phản hồi cũng kết thúc phiên.
- Chứng chỉ hợp lệ nhưng sai một trong hai định danh bản cài thì từ chối bằng `DUPLICATE_SESSION`, ghi cảnh báo nghi nhân bản, giữ nguyên phiên và trạng thái hiện có, không cấp bí mật. Phép kiểm này không phân biệt được bản sao có cùng khoá riêng và toàn bộ thông tin định danh.
- Chứng chỉ hết hạn bị chặn tại TLS. Chứng chỉ còn hạn đã thu hồi bị từ chối với `CERT_REVOKED`. Gateway đóng phiên đang chạy khi nhận tin thu hồi.
- Thông báo `agent.downlink` chỉ mang `agent_id` và loại thay đổi. Gateway hỏi Agent Management về cặp `(agent_id, session_id)` đang giữ, chỉ đóng đúng phiên được xác nhận hết hiệu lực. Khi B thay A, phiên A nhận `REPLACED`. Mỗi 60 giây đối chiếu theo lô để xử lý thông báo thất lạc. Kết quả muộn về A không được đóng B.

**Tình trạng kết nối** và **trạng thái vòng đời Agent** là hai cột riêng. Heartbeat mặc định 60 giây. Gateway ghi từng lần nối và ngắt lên `agent.status`, đồng thời gửi bản gộp mỗi 60 giây, kèm Agent, phiên và giờ Gateway quan sát bản tin gần nhất.

| Dữ kiện | Trạng thái trên Máy |
| --- | --- |
| Đã đăng ký, chưa mở phiên | Chờ phiên đầu tiên, chưa có lần thấy cuối. |
| Phiên được chấp nhận | Online, đang hoạt động. Cập nhật lần thấy cuối theo giờ quan sát. |
| Ngắt hợp lệ của phiên hiện hành hoặc im lặng 180 giây | Offline ngay khi nhận ngắt hoặc khi đủ 180 giây. Vòng đời vẫn đang hoạt động. |
| Offline quá ngưỡng cấu hình, mặc định 30 ngày | Mất liên lạc lâu. Mở lại phiên hợp lệ thì trở về online, đang hoạt động. |
| Đã thay thế, đã gỡ hoặc đã huỷ đăng ký | Chỉ giữ bản cài trong lịch sử. |

Nếu chỉ offline do im lặng, bản gộp đến muộn có thể khôi phục online khi đúng phiên hiện hành còn hiệu lực, giờ quan sát mới hơn lần thấy cuối và cách hiện tại dưới 180 giây. Bỏ qua tin của phiên đã đóng, bị thay hoặc bị thu hồi chứng chỉ.

### 1.5 · Kết nối trực tiếp và qua HTTP proxy

Theo TS-COM-09, chạy cùng kịch bản trên hai lần cài độc lập, lần đầu trực tiếp và lần sau chỉ qua HTTP proxy lab bằng `CONNECT`. Kiểm riêng gRPC và HTTP tải gói với `Range`. Giữ kiểm tra tên Gateway, CA và chứng chỉ. Khi proxy ngắt, giữ hàng đợi, không nối thẳng dự phòng. Khi proxy trở lại, dùng cùng danh tính, đối chiếu mốc rồi gửi bù.

### Nâng cấp lab từ Phase 0 (Q18, Q29, Q32, Q35, Q37, Q43)

- Hỗ trợ cả volume mới và volume Phase 0 đã có dữ liệu. Bước khởi tạo PostgreSQL trên volume trống không chạy lại trên volume cũ. Phải bổ sung database Identity & Access, chuyển quyền sở hữu bảng cũ, tách role và chạy migration trước tiến trình ứng dụng. Giữ Agent CA, chứng chỉ, Agent ID, nhóm, token và lượt đã dùng. Bổ sung Internal CA độc lập.
- Chỉ hồ sơ có trước nâng cấp thiếu GUID được mở phiên khi Agent còn hợp lệ, chứng chỉ, số sê-ri và `install_id` khớp. Hiện “Thiếu thông tin định danh Máy”, yêu cầu Administrator xác minh trước khi bổ sung GUID. Nếu nhiều Agent cũ trùng GUID, đánh dấu cần kiểm tra, không tự gộp Máy, thay Agent hay thu hồi chứng chỉ.

## Testing Decisions

Vitest kiểm các quy tắc chạy riêng được ở frontend, như kiểm dữ liệu biểu mẫu, giữ lựa chọn Máy và loại phản hồi muộn. Các ca có phiên người dùng, API Gateway và Agent giả lập dùng Playwright.

### Nghiệm thu qua Web Console và Agent giả lập (Q47)

Dùng Playwright trên trình duyệt thật với Web Console, hai loại Gateway, Identity & Access, Agent Management và Agent giả lập trong lab. Compose thông thường chạy một bản Agent Gateway. Quan sát kết quả từ trình duyệt, phản hồi API, bản tin Agent và dữ liệu còn lại sau khi nối lại. Đưa đủ 12 ca vào `make check` và CI khi triển khai. Số ca trùng với mục **Nghiệm thu Phase 1** của kế hoạch.

| Ca | Thao tác | Dấu hiệu đạt |
| --- | --- | --- |
| 1 | Đăng nhập Administrator. | Trang Máy mở với bảng toàn chiều rộng, ngăn chi tiết đang đóng. |
| 2 | Tạo nhóm Kế toán, cấp token một lượt rồi tải lại. | Chỉ lần tạo cho xem bí mật. Danh sách có nhóm, hạn và lượt. |
| 3 | Dừng KT-05 sau đăng ký. Lọc nhóm Kế toán và chọn KT-05. | Bảng đánh dấu đúng dòng. Ngăn bên phải hiện KT-05, “Chờ phiên đầu tiên”, chưa có lần thấy cuối. |
| 4 | Mở phiên mTLS bằng chứng chỉ vừa cấp. | Bảng và ngăn đang mở cùng báo KT-05 online, đúng Agent ID và lần thấy cuối. |
| 5 | Lần lượt ngắt có thông báo và để Gateway dừng đột ngột. | Server báo offline ngay khi nhận ngắt hợp lệ hoặc sau 180 giây im lặng. Console cập nhật ở lần tải thành công tiếp theo. |
| 6 | Nối lại bằng chứng chỉ cũ. | Online, giữ Agent ID và số lượt token đã dùng. |
| 7 | Cài mới với token mới, cùng GUID KT-05. | Một yêu cầu chờ duyệt, chứng chỉ cũ vẫn dùng được, token mới chưa mất lượt. |
| 8 | Duyệt rồi hỏi lại kết quả, mở phiên mới và quay lại bảng đã lọc. | KT-05 có một dòng và hai bản cài trong ngăn chi tiết. Agent mới online, chứng chỉ cũ bị chặn. |
| 9 | Dùng phiên Read-only và CSRF hợp lệ gọi thẳng API tạo token. | Nhận `403`, Administrator kiểm danh sách token vẫn như cũ. |
| 10 | Để trang Máy tự tải nền, không thao tác trong 30 phút theo cấu hình lab. | Yêu cầu tiếp theo nhận `401`, console báo hết phiên và mở đăng nhập. |
| 11 | Chỉ cho đi qua proxy, đăng ký, mở phiên, ngắt và bật lại proxy. | Agent gửi bù từ mốc đã nhận, KT-05 online lại, không có kết nối trực tiếp. |
| 12 | Nâng cấp lab có dữ liệu, chạy Agent Phase 0 rồi nâng cấp chính Agent đó. | Giữ CA, danh tính, nhóm và lượt token. Agent cũ gửi lô và nhận `Ack`. Agent mới nhận và xác nhận lưu bí mật trên cùng danh tính. |

### Kiểm thử tích hợp và ca lỗi

Mở rộng các bài thử Phase 0 về tranh lượt token cuối, danh tính lấy từ chứng chỉ, thu hồi khi phiên đang mở, gửi lại phần chưa nhận `Ack` sau restart và tải tiếp gói. Dùng PostgreSQL và Redpanda thật cho các luồng liên quan. Dùng đồng hồ điều khiển được cho hạn phiên, chứng chỉ và ngưỡng trạng thái. Kiểm kết quả quan sát được qua hợp đồng. Chỉ kiểm trực tiếp quyền PostgreSQL bằng chính role bị giới hạn khi cần chứng minh quyền đó.

| Điểm kiểm | Ca cần chứng minh thêm ngoài 12 ca trên |
| --- | --- |
| HTTPS và tài khoản | Chạy đồng thời hai lần khởi tạo và hai thao tác có thể loại Administrator cuối cùng. Thử khôi phục có và thiếu quyền. Kiểm mật khẩu tạm, mật khẩu 64 ký tự, đổi IP, hết hạn tuyệt đối, phiên thứ tư và cookie cũ sau đổi quyền. Thử tự chặn IP hiện tại. |
| Kiểm quyền | SOC Analyst và Read-only giả header Administrator, Administrator thiếu CSRF, yêu cầu ngoài phạm vi nhóm và lỗi gọi `Check` đều không thay đổi dữ liệu. Tab ẩn ngừng tải. Tab mở lại và nút làm mới cho thấy giờ cập nhật thành công. Đăng xuất không ngắt Agent và ngược lại. |
| Giao dịch và kiểm toán | Gây lỗi ghi khi đăng nhập, tạo tài khoản, tạo token, đăng ký và duyệt thay thế. Kiểm dữ liệu, lượt và chứng chỉ cũ. Thử sai 5 lần khi kiểm toán lỗi. Thử thu hồi khẩn cấp có và thiếu bằng chứng dự phòng, phục hồi hai lần vẫn chỉ thêm một bản ghi. Kiểm log và kiểm toán không lộ bí mật. |
| Cảnh báo | Dừng sau commit trước khi gửi, rồi dừng sau khi broker nhận trước khi đánh dấu. Kiểm gửi bù và cùng ID khi phát lại trên `alert`. Phân biệt hai lần phát sinh thật thuộc cùng cảnh báo. |
| Token và gửi lại | Nhóm không tồn tại không được tự tạo. Thử CSR hỏng, GUID trống, token sai, hết hạn, bị thu hồi và hai lần cài tranh lượt cuối. Gửi lại cùng lần cài đồng thời, đổi CSR cùng khoá, mất phản hồi rồi thu hồi token. Không trả lại chứng chỉ đã hết hạn hoặc bị thu hồi. |
| Duyệt thay thế | Thử khác nhóm, offline cùng nhóm và mất liên lạc lâu. Hỏi lại giữ một hồ sơ và hạn ban đầu. Thử từ chối, quá 24 giờ, Máy khác lấy lượt cuối. Duyệt đồng thời B và C thay A, chỉ một yêu cầu thắng, yêu cầu còn lại lỗi thời. Cài KT-05 ba lần vẫn một Máy có ba Agent ID. Hai GUID khác nhau cùng hostname vẫn là hai Máy. |
| Bí mật mã gỡ | Phát lại CSR thiếu khoá riêng không lấy được bí mật. Ngắt trước khi lưu và sau khi lưu nhưng mất xác nhận, cả hai lần đều nhận lại cùng bí mật mà không đăng ký lại. Mất bí mật sau xác nhận chỉ hiện “Cần xử lý”. |
| Hai bản Agent Gateway | B thay A ở Gateway khác. Bỏ thông báo, đối chiếu thành công lần kế tiếp phải đóng A. Phát lại tin cũ hoặc trả kết quả kiểm A sau khi đã có B cũng không được đóng B. Thử sai từng định danh khi online, offline và mất liên lạc lâu. Kiểm lý do đóng ở Agent và trạng thái Máy qua API. |
| Thời gian và thu hồi | Thấy lúc 09:00:00, offline lúc 09:03:00, nhận lúc 09:03:10 bản gộp quan sát lúc 09:02:50. Chỉ phiên chưa đóng được online lại với lần thấy cuối 09:02:50. Thử mốc 180 giây, 30 ngày, chứng chỉ ngắn hạn, hết hạn và thu hồi giữa phiên. |
| Proxy và nhịp hỏi | Kiểm đường hầm, từ chối CA sai, tải tiếp bằng `Range`. Thử 61 lần đăng ký mới trong một phút cùng IP trên một Gateway, xen lượt hỏi hợp lệ. Lần mới thứ 61 bị giới hạn. Kiểm nhịp trước và sau mốc 1 phút, 5 phút và hết hạn. |
| Compose và quyền | Chỉ mở 443 và 8443. Không quản trị qua 8443. Từ chối thiếu chứng chỉ nội bộ, dùng chứng chỉ Agent hoặc gọi quản trị bằng danh tính Agent Gateway. Giữ chứng chỉ nội bộ còn đúng 30 ngày, cấp lại khi dưới 30 ngày, hết hạn hoặc sai CA. |
| Nâng cấp | Chạy nâng cấp hai lần, đối chiếu dữ liệu và Administrator. Kiểm hồ sơ thiếu, trùng GUID, quyền trên bảng cũ và mới. Role runtime ghi nghiệp vụ và thêm kiểm toán được, bị chặn khi đọc, sửa, xoá, làm trống hoặc đổi cấu trúc bảng kiểm toán, đổi sang role migration hay truy cập database khác. |

Với hàng đợi mới của KT-05, gửi bản ghi 1–3, ngắt, giữ 4–6 rồi nối lại để gửi bù. Chỉ dùng ví dụ 42–44 khi đã gửi 1–41 và kiểm mốc 41. Các ca này chứng minh hành vi nối lại của lab. Cam kết ghi bền telemetry trước `Ack` thuộc việc 2.1.

## Out of Scope

- Việc 2.1 kiểm phiên hiện hành trong giao dịch giữ chỗ lô và ghi bền trước `Ack`. Phase 1 đã xử lý thay phiên và nghi nhân bản, sớm hơn mốc ghi trong spec Phase 0.
- Việc 3.2 xử lý cảnh báo, loại trùng ở bên nhận và cho SOC Analyst đổi trạng thái. Việc 3.5 cho xem, tìm và xuất kiểm toán.
- Việc 4.1 làm cây nhóm và kế thừa policy. Việc 4.2 cho SOC Analyst ra lệnh quét. Việc 4.3 xử lý cấp lại bí mật đã mất sau xác nhận, cấp mã gỡ và thao tác gỡ, huỷ đăng ký. Dashboard thuộc việc 6.3.
- Chưa triển khai phân quyền riêng theo nhóm, MFA, LDAP, cụm nhiều Gateway trong Compose hay tích hợp EDR Agent Windows. Thử proxy lab chưa quyết định giao thức sản phẩm ở R9.

## Further Notes

[Hồ sơ cập nhật 04.3](de-xuat-thay-doi-04-3.md) ghi quyết định và các phần cần đối chiếu sau khi duyệt. [Danh mục LLD](../../docs/06-thiet-ke-chi-tiet/README.md) dẫn các tài liệu áp dụng cho Phase 1.

| Mốc đối chiếu | Nội dung còn mở |
| --- | --- |
| Đối chiếu TCVN và doc 03 | So quyền từng thao tác, mặc định lab, phiên, kiểm toán và yêu cầu bằng chứng với tài liệu đúng phiên bản. Xem [06.23 mục 6](../../docs/06-thiet-ke-chi-tiet/23-danh-tinh-va-quan-tri.md#6-việc-còn-mở). |
| Hợp đồng dùng chung | Đối chiếu [04.2](../../docs/02-kien-truc-agent-windows-ban-01-04.html) với đội Agent về nguồn GUID Windows, mã kết quả, nhịp hỏi, số trường Protobuf, lưu bí mật, xác nhận và báo mất, thay phiên và hành vi proxy. |
| R9 và các việc sau | Đo tải khi nhiều Máy dùng cùng IP proxy. Chốt hợp đồng ID lần phát sinh trước việc 3.2 và quyền đọc, xoá kiểm toán giữa các database trước việc 3.5. |

Theo dõi tiếp ở mục 7 của kế hoạch, các việc mở 1–3, 8, 10–12 và 15–20. Các con số mặc định trong spec dùng cho lab.
