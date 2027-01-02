# 06.21 · Nâng cấp Agent

| Thuộc tính | Giá trị |
| --- | --- |
| Trạng thái | Đã duyệt (tự duyệt, 30/12/2026); đã có mã phần của ticket 09 tới 14 (mục 20); hai ca ghi `lab-smoke` của ticket 14 chưa có trong script (việc mở 7). Bốn điểm hỏi lại đã có trả lời (người dùng, 30/12/2026, Q36–Q38), không còn chỗ nào chờ người dùng |
| HLD cha | [04.3](../03-kien-truc-backend.md) v1.59, mục 9.5, 11.2, 11.3, 11.6, 16 |
| Căn cứ | [Spec Phase 6](../../.scratch/phase-6-cap-nhat-bao-cao/spec.md) nhu cầu 15–31, [ADR 0019](../adr/0019-ban-cap-nhat-di-qua-duong-policy.md), [ADR 0022](../adr/0022-agent-hoi-truoc-khi-nang-cap.md), [06.20](20-update-service.md), [LLD 9.3](09-03-gui-xuong-agent.md) mục 20–24, [kế hoạch, Q1–Q38 của Phase 6](../04-ke-hoach-trien-khai-backend-va-console.md#quyết-định-của-phase-6) |

**Thay đổi 30/12/2026** **Đã chốt** (người dùng, 30/12/2026; Q36–Q38 của Phase 6). (1) Máy được tự thử lại khi chưa chắc lỗi do bản mới (Q36). Sửa theo: mục 1.1, 1.2 (Đ10), 7.2, 8.4. (2) Máy im lặng thì tính là lỗi sau 30 phút, hoặc 2 giờ khi không Máy nào khác nối mới vào được (Q38). Sửa theo: mục 1.1, 1.2 (Đ4), 9.1, 17. (3) Sau khi khôi phục database, mọi việc nâng cấp Agent bị khoá tới khi Administrator xác nhận (Q37); cách làm do người viết tự duyệt (Đ12). Sửa theo: mục 1, 1.1, 1.2, 2, 3, 4.2, 5.2, 9.5, 10, 10.1 (mới), 12.3, 12.4, 12.5, 13–18, 20, 22, việc mở 2; 04.3 v1.52, LLD 9.3, LLD 9.7 (dòng Thay đổi), 06.23 mục 1.2, thuật ngữ, ticket 08, 09, 12, 13, 14, 35. Dòng này giải quyết phần "Chưa sửa theo: 06.21, ticket 12 và 35" ở dòng cùng ngày của kế hoạch. Chưa sửa theo: tuyến REST ở 06.23 mục 3 và OpenAPI nháp, sửa cùng mã của ticket 13.

**Thay đổi 30/12/2026** Ticket 09 của Phase 6, không đổi quyết định nào ở mục 1. (1) Đã có mã: migration ở mục 14, đặt đích và kế thừa (mục 4, 6), trạng thái suy ra được khi chưa có báo cáo, `ListAgentVersions`, `RetirePackage` và `SyncPackages` đọc bảng đích, mục **Phiên bản Agent đích** ở trang Nhóm. Sửa theo: Trạng thái. (2) Khối proto của `agent_upgrade.proto` tách làm hai: khối đầu là phần đã có mã và được `make proto-sync` so, khối sau chờ ticket 10, 12 và 13. Sửa theo: mục 12.3. (3) Còn thiếu trong thiết kế: dời nhóm đổi được đích mà hộp xác nhận không nói số Máy sẽ nâng cấp. Sửa theo: việc mở 5. Chưa sửa theo: mục 6.2.

**Thay đổi 30/12/2026** Ticket 10 của Phase 6 (tự duyệt, 30/12/2026), không đổi quyết định nào ở mục 1. (1) Đã có mã: báo tiến độ (mục 7), Agent giả lập tự lên bản mới (mục 8.1–8.3, 8.5), trang Máy (mục 15). Sửa theo: Trạng thái, mục 12.3. (2) Dời nhóm trả số Máy sẽ nâng cấp ở hộp xác nhận và kiểm toán; dòng này giải quyết phần "Chưa sửa theo" của dòng trên. Sửa theo: mục 6.2, việc mở 5. (3) Gateway xử lý `UpgradeReport` lần lượt, không giữ báo cáo chờ. Sửa theo: mục 12.2. (4) Ghi rõ hai số đo đếm gì, thêm một số đo của Gateway và một biến của `agent-sim`. Sửa theo: mục 17. (5) Ghi rõ những chỗ thiết kế chưa nói của `agent-sim`, và phần chốt ngăn còn thiếu tới ticket 12. Sửa theo: mục 8.5. (6) "Chờ khởi động lại" chỉ kéo dài khoảng 0,2 giây nên bài thử đọc nó ở tích hợp, không ở `lab-smoke`. Sửa theo: mục 18 ca 9, 11, 12. Chưa sửa theo: không.

**Thay đổi 30/12/2026** Theo [06.20 mục 20 tới 40](20-update-service.md#phần-hai--phát-hành-bộ-nhận-diện) (tự duyệt, 30/12/2026; ticket 15 của Phase 6). Không đổi quyết định nào ở mục 1. (1) Bộ nhận diện vào danh sách gửi, không vào danh sách trạng thái. Sửa theo: mục 1, 4.3. (2) Bộ nhận diện và sổ của nó nằm ngoài hai ngăn; Agent không khởi động lại để nâng cấp giữa lúc nạp bộ nhận diện; hai bên giữ hai sổ và không dùng chung dấu dừng. Sửa theo: mục 8.1, 8.3, 8.4. (3) Bộ nhận diện không dùng chung khoá sau khôi phục, mà có cách riêng. Sửa theo: mục 10.1. Chưa sửa theo: `agent-sim` chưa có điều (2), làm ở ticket 16.

**Thay đổi 30/12/2026** Ticket 11 của Phase 6 (tự duyệt, 30/12/2026), không đổi quyết định nào ở mục 1. (1) Đã có mã: giới hạn lượt tải của Gateway (mục 11) và bài `download` của `lab-load`. Sửa theo: Trạng thái, mục 18 ca 17. (2) Đo lại trên lab: giữ trần 32. `Ack` p95 đạt ngưỡng Q35 ở cả bảy lượt, nhưng phép đo chưa đủ nhạy để kết luận về mức 20%. Sửa theo: mục 11, việc mở 1. (3) Hạn 30 giây trên từng lượt tải không giải phóng được kết nối HTTP/2 đã chết, nên thêm hạn ghi cho cả cổng Agent. Sửa theo: mục 11. (4) Ghi rõ ba chỗ thiết kế chưa nói: mỗi tệp xin chỗ riêng, chỗ được trả ngay lúc hết hạn, đồng hồ bị quên sau 60 giây nghỉ. Sửa theo: mục 11. (5) Số đo lượt bị từ chối có nhãn `reason`. Sửa theo: mục 17. Chưa sửa theo: không.

**Thay đổi 30/12/2026** Ticket 12 của Phase 6 (tự duyệt, 30/12/2026), không đổi quyết định nào ở mục 1. (1) Đã có mã: chạy thử và quay về bản cũ ở Agent giả lập (mục 8.4), tính Máy im lặng (mục 9.1), Thử lại (mục 9.4), và phần của `command restored` đưa tiến độ về "Đang chờ" (mục 10). Sửa theo: Trạng thái, mục 12.3. (2) Ghi rõ những chỗ bảng dấu hiệu chưa nói. Sửa theo: mục 8.4. (3) `agent-sim` có biến rút ngắn thời gian chạy thử; đoạn "Phần chốt ngăn còn thiếu tới ticket 12" đã làm xong nên bỏ. Sửa theo: mục 8.5, 17. (4) Vòng quét coi đồng hồ PostgreSQL nhảy lùi cũng là một vòng sai, có hạn 30 giây, và đếm số đo theo dòng vừa đổi. Sửa theo: mục 9.1. (5) Nói rõ lúc nào Thử lại được nhận, mã trả về, và nút gửi thẳng không hỏi lại. Sửa theo: mục 9.4, 12.4, 15. (6) Việc dọn ở mục 9.5 chưa có ticket nào nhận. Sửa theo: việc mở 6. Chưa sửa theo: không.

**Thay đổi 30/12/2026** Ticket 13 của Phase 6 (tự duyệt, 30/12/2026), không đổi quyết định nào ở mục 1. (1) Đã có mã: tự ngừng và cảnh báo (mục 9.2), Cho chạy tiếp (mục 9.3), danh sách Máy lỗi, khoá và mở khoá sau khôi phục (mục 4.2, 10.1), dọn mỗi ngày (mục 9.5), phần phiên bản của trang Gói cập nhật cùng dải và hộp mở khoá (mục 15), hai chỗ mở khoá của `lab-smoke`. Khối proto ở mục 12.3 gộp làm một, được `make proto-sync` so trọn. Sửa theo: Trạng thái, mục 9, 12.3, 20, việc mở 6; tuyến REST ở [06.23 mục 3](23-danh-tinh-va-quan-tri.md) và OpenAPI nháp, giải quyết phần "Chưa sửa theo" của dòng đầu tiên. (2) `command restored` xoá luôn dấu xác nhận hạ, vì việc đó nằm trong cùng giao dịch với việc khoá (mục 10); ticket 14 chỉ còn bài thử với dấu do server ghi thật. Sửa theo: mục 20. (3) Đồng hồ 30 phút của mục 9.1 chỉ đếm lại khi việc làm nốt khoá hay việc tính im lặng lỗi. Tự ngừng, gửi cảnh báo, số đo hay dọn mà lỗi thì không, vì các việc đó không nói gì về chuyện Máy có vào được server không. Sửa theo: mục 9. (4) Còn một dấu khôi phục chưa khoá thì trang không hiện khoá nào và `UnlockAgentUpgrades` trả `UPGRADES_NOT_LOCKED`, kể cả khi bản sao có sẵn một dòng khoá chưa mở: `lock_id` của dòng đó sắp được thay. Sửa theo: mục 10.1. Chưa sửa theo: không.

**Thay đổi 30/12/2026** Ticket 16 của Phase 6, không đổi quyết định nào. `agent-sim` đã nhận và nạp bộ nhận diện: bộ nhận diện cùng sổ của nó nằm ngoài hai ngăn, Agent chờ bộ nhận diện yên mới khởi động lại để nâng cấp, và lần chết trong lúc chạy thử bản Agent mới không tính vào sổ bộ nhận diện. Dòng này giải quyết phần "Chưa sửa theo" của dòng ticket 15. Sửa theo: không mục nào. Chưa sửa theo: không.

**Thay đổi 30/12/2026** (tự duyệt, 30/12/2026; khi gộp ticket 12 vào ticket 16), không đổi quyết định nào ở mục 1. Mốc chờ trước khi khởi động lại để nâng cấp đổi từ "nạp đủ 1 phút" thành "chạy yên đủ thời gian chạy thử", để bộ nhận diện đang làm Máy chết không bị tính cho bản Agent mới ([06.20 mục 24.4](20-update-service.md#244-xin-phép-thay-và-tự-về-bản-cũ)). Sửa theo: mục 8.3 bước 4. Chưa sửa theo: không.

**Thay đổi 30/12/2026** **Đã chốt** (người dùng, 30/12/2026, Q46). (1) Nhận kết quả đo `Ack` p95 của ticket 11, giữ trần 32. Sửa theo: Việc còn mở dòng 1. Chưa sửa theo: không còn chỗ nào.

**Thay đổi 30/12/2026** Ticket 14 của Phase 6 (tự duyệt, 30/12/2026), không đổi quyết định nào ở mục 1. (1) Đã có mã: dấu xác nhận hạ khi lưu và khi quay về (mục 6), sửa mốc ở tương lai (mục 10), hộp hạ phiên bản và nút **Hạ các Máy này** (mục 15). Sửa theo: Trạng thái, mục 9. (2) Ghi rõ những chỗ thiết kế chưa nói: xác nhận cần chính yêu cầu nêu phiên bản và không được ở dưới ổ khoá; một lần lưu vừa khoá vừa xác nhận thì dấu tới cả nhóm vừa mất thiết đặt riêng; bản xem trước đếm cả khi đích không đổi; lỗi của việc sửa mốc không đếm lại 30 phút; Máy chưa có `group_changed_at` thì xét `enrolled_at`; nút và ô chọn trên trang. Sửa theo: mục 6.1, 6.2, 9, 10, 15. (3) Ca 29 và ca đầu của ca 31 kiểm bằng test tích hợp, chưa có trong `lab-smoke`. Sửa theo: việc mở 7. Chưa sửa theo: mục 18.

**Thay đổi 02/01/2027** **Đã chốt** (người dùng, 02/01/2027, Q49). (1) Một lần lưu vừa khoá vừa xác nhận hạ thì hạ cả nhóm con đang đặt phiên bản riêng, như ticket 14 đã làm. Sửa theo: mục 6.1. Chưa sửa theo: không có.

**Thay đổi 02/01/2027** Theo [LLD 9.14](09-14-dashboard-va-so-lieu-theo-ngay.md) đã duyệt (tự duyệt, 02/01/2027). Thay cách đếm 7 ngày "chưa lên đích": đếm từ lúc Máy bắt đầu đi sau (Q45, người dùng, 30/12/2026), đứng lại khi phiên bản bị ngừng, gói rời kho hay đang khoá sau khôi phục (Q47, người dùng, 02/01/2027), không đếm lại khi chuyển nhóm (Q48). Sửa theo: mục 5.2. Chưa sửa theo: chú thích `upgrade_state` ở khối Protobuf mục 12.3, ticket 26 sửa cùng tệp `.proto`.

## 1. Mục tiêu và ranh giới

Xong phần này, người dùng làm được:

- Administrator đặt phiên bản Agent đích cho một nhóm, thấy trước số Máy sẽ nâng cấp, rồi theo dõi từng Máy tới lúc xong.
- Máy tự tải, tự kiểm, tự cài. Bản mới không chạy được thì Máy tự về bản cũ và nói vì sao.
- Một bản hỏng tự dừng lại lúc nửa đêm, SOC nhận một cảnh báo.
- Không Máy nào tự lùi phiên bản nếu chưa có người xác nhận, kể cả sau khi khôi phục database.
- Khôi phục database xong, không Máy nào nâng hay hạ cho tới khi Administrator xem lại và mở khoá.

**Phần dễ sai nhất** là để tiến độ phụ thuộc vào việc gửi policy (mục 5, 7), và để một dấu xác nhận hay thử lại cũ được dùng lần thứ hai (mục 10).

**Ngoài phần này:**

- Định dạng gói, chữ ký số, kho gói, các bước Agent kiểm gói: [06.20](20-update-service.md).
- Mục policy `bộ nhận diện` và nhóm thử của nó: [06.20 từ mục 20](20-update-service.md#phần-hai--phát-hành-bộ-nhận-diện).
- Con số "chưa lên đích sau 7 ngày" trên dashboard: LLD dashboard; dữ liệu nó cần ở mục 5.2.
- Khung giờ bảo trì theo nhóm, chia theo phần trăm: người dùng không chọn (Q5, Q19).

### 1.1 Quyết định đã chốt

**Đã chốt** (người dùng, 29/12/2026; Q36–Q38 ngày 30/12/2026).

| Q | Nội dung dùng ở đây | Mục |
| --- | --- | --- |
| 5 | Phiên bản đích là mục policy: kế thừa, ghi đè, khoá. Mặc định không tự nâng cấp | 4.1 |
| 13 | Chỉ Administrator đặt đích, thử lại, cho chạy tiếp; cả ba vai trò xem | 13 |
| 16 | Đi qua đường policy; Agent khai mục nó hỗ trợ | 4.2 |
| 17 | Không xoá được gói đang là đích | 6.4 |
| 18, 30 | Hạ phiên bản cần xác nhận nằm trong mục policy, gắn đúng phiên bản. Thiếu thì Agent bỏ qua | 10 |
| 19 | Chờ ngẫu nhiên 30 phút; Gateway giới hạn lượt tải cùng lúc | 8.2, 11 |
| 20 | Lỗi thì về bản cũ, không tự thử lại. Từ 5 Máy lỗi và quá 20% số đã thử trong 24 giờ thì ngừng, báo mức Cao | 8.4, 9 |
| 33 | Năm trạng thái, thêm "Cao hơn đích" và "Agent chưa hỗ trợ"; tách khỏi trạng thái policy chung | 5.2 |
| 35 | 100 Agent, gói 100 MB, chờ 1 phút: xong trong 10 phút, `Ack` p95 chậm thêm không quá 20%; ngừng trong 1 phút | 9.2, 11 |
| 36 | Hỏng mà chưa chắc do bản mới (mạng, chứng chỉ hay server hỏng đúng lúc, Máy tắt giữa chừng) thì được tự thử lại. Hỏng chắc do bản mới vẫn theo Q20 | 7.2, 8.4 |
| 37 | Sau khi khôi phục database, khoá mọi việc nâng cấp Agent tới khi Administrator xác nhận | 10.1 |
| 38 | Im lặng sau khi cài tính là lỗi sau 30 phút. Không Máy nào khác nối mới vào được thì đợi tới 2 giờ | 9.1 |

### 1.2 Các điểm duyệt cùng LLD

**Đã chốt** (tự duyệt, 30/12/2026): cả mười hai điểm theo đề xuất, sau review độc lập (mục 22). Ba điểm có phần do người dùng quyết định, ghi ngay tại dòng đó: Đ4 (Q38), Đ10 (Q36) và Đ12 (Q37).

| # | Đề xuất | Nếu không theo |
| --- | --- | --- |
| Đ1 | Nhóm có ba lựa chọn: kế thừa, **Giữ nguyên bản đang chạy**, hoặc một phiên bản (mục 4.1) | Nhóm cha đã đặt đích thì không cách nào miễn cho một nhóm con mà không phải bịa ra một phiên bản |
| Đ2 | Agent hỏi server ngay trước khi tải và ngay trước khi cài; không được đồng ý thì đứng yên. Giấy phép cài hết hạn sau 10 phút (mục 7.1, 8.3, [ADR 0022](../adr/0022-agent-hoi-truoc-khi-nang-cap.md)) | Máy đã nhận policy mà chưa tải vẫn cài bản vừa bị ngừng. Máy hỏng lúc khởi động không để lại dấu vết nào để đếm |
| Đ3 | Dấu xác nhận hạ và dấu thử lại là giờ PostgreSQL. Agent chỉ dùng mỗi dấu một lần, và lệnh `restored` xoá mọi dấu xác nhận hạ (mục 10) | Khôi phục database đưa một dấu cũ trở lại, Máy tự hạ |
| Đ4 | Quá 30 phút thì Máy bị tính là im lặng, nếu chắc rằng server vẫn chạy và Máy khác vẫn nối mới vào được; không chắc thì đợi tới 2 giờ (mục 9.1). Mốc 30 phút và 2 giờ: **Đã chốt** (người dùng, 30/12/2026, Q38) | Server dừng nửa tiếng, hay chứng chỉ của Gateway hết hạn, thì mọi Máy đang cài thành Lỗi, và server tự ngừng một bản tốt |
| Đ5 | Phiên bản đang ngừng thì không chọn mới cho nhóm nào được, nhưng vẫn **Thử lại** được cho từng Máy (mục 9.3, 9.4) | Không có cách nào thử xem đã sửa xong chưa, ngoài việc mở lại cho mọi Máy |
| Đ6 | Cho chạy tiếp không thử lại các Máy đã lỗi (mục 9.3) | Vừa bấm chạy tiếp là các Máy lỗi cùng cài lại, và bản đó bị ngừng lần nữa |
| Đ7 | Quay về phiên bản policy cũ cũng là đặt đích: gói phải còn trong kho, và muốn hạ thì xác nhận lại lúc đó (mục 6.3) | Bấm khôi phục một lịch quét cũ làm cả nhóm hạ phiên bản |
| Đ8 | Gateway cho tối đa 32 lượt tải cùng lúc, mỗi Agent một lượt cho mỗi loại gói, mỗi lượt giữ tối đa 5 phút (mục 11) | Số nhỏ hơn làm đường truyền trống khi Agent chờ; số lớn hơn không nhanh thêm trong phép đo |
| Đ9 | Quyền mới `agents.retry_upgrade`: Administrator có Máy trong phạm vi. Cho chạy tiếp thì cần `packages.write` phạm vi toàn bộ (mục 13) | Administrator chỉ phụ trách một nhóm không thử lại được Máy của mình, hoặc ngược lại, mở lại được bản lỗi cho cả tổ chức |
| Đ10 | Bản mới chạy thử thêm 10 phút sau khi nối được server rồi mới chốt: người dùng không được hỏi riêng điểm này, **Đã chốt** (tự duyệt, 30/12/2026). Dấu hiệu chưa chắc là do bản mới thì Máy tự thử lại một lần rồi mới tính là lỗi (mục 8.4): **Đã chốt** (người dùng, 30/12/2026, Q36) | Chốt sớm hơn thì bản tắt ngay sau khi nối không quay về được nữa. Kết luận sau một lần thì mạng hay server hỏng đúng lúc đó làm một bản tốt bị ngừng |
| Đ11 | Xác nhận hạ kèm tổng số Máy của các nhóm nhận đích đã cho xem; lúc lưu nhiều hơn thì từ chối (mục 6.1) | Có người vừa chuyển 200 Máy vào nhóm thì 200 Máy đó cũng bị hạ mà không ai biết |
| Đ12 | Có khoá sau khi khôi phục: **Đã chốt** (người dùng, 30/12/2026, Q37). Cách làm: `command restored` khoá chung cho mọi nhóm; Administrator có phạm vi toàn bộ mở một lần; trong lúc khoá vẫn đặt đích và xác nhận hạ được, chỉ là chưa Máy nào đi; đích khác với lúc xem thì không mở (mục 10.1) | Không sửa được đích sai trước khi mở, hoặc Administrator của một nhóm mở cho cả tổ chức |

## 2. Ví dụ xuyên suốt

Ngày 14/01, giờ Việt Nam. Kho có gói Agent 1.0.0 và 1.1.0. Mọi Máy đang chạy 1.0.0.

1. 09:00 `quantri` đặt đích 1.1.0 cho nhóm "Kế toán" (20 Máy). Trước khi lưu, trang ghi "19 Máy sẽ nâng cấp, tải khoảng 1,8 GB. 1 Máy có Agent chưa hỗ trợ". Máy đó hiện "Agent chưa hỗ trợ" và không nhận gì.
2. KT-05 nhận mục policy, tự chọn 09:12 trong khoảng 30 phút, ghi xuống đĩa. Trang Máy hiện **Đang chờ**.
3. 09:12 KT-05 hỏi "tôi tải 1.1.0 được không". Server ghi **Đang tải** rồi trả lời được. 09:12:20 mất mạng ở 40%. 09:14 có mạng, KT-05 hỏi lại rồi tải tiếp từ 40%.
4. 09:15 KT-05 kiểm gói xong, hỏi "tôi cài 1.1.0 được không". Server ghi **Chờ khởi động lại** rồi trả lời được. KT-05 cài vào ngăn trống, chuyển ngăn, khởi động lại. 09:15:30 nó nối lại, `Hello` khai 1.1.0. Trang hiện **Đã lên**.
5. KT-07 cũng làm vậy nhưng 1.1.0 tắt ba lần liền. Nó về ngăn cũ, khai 1.0.0 kèm "1.1.0 không khởi động được". Trang hiện **Lỗi**. KT-07 không tự thử lại.
6. KT-09 chuyển ngăn lúc 09:20 rồi không nối lại. 09:50 server ghi **Lỗi, im lặng quá 30 phút**.
7. 23:40 ngày 15/01, `quantri` đã đặt 1.1.0 cho cả tổ chức. Trong 24 giờ có 40 Máy ra kết quả, 9 Máy lỗi (22,5%). Server ngừng 1.1.0 và gửi một cảnh báo mức Cao. MKT-02 đã nhận policy và đang chờ tới 23:55; lúc 23:55 nó hỏi, server trả lời không, nó đứng yên.
8. 08:00 `quantri` mở **Gói cập nhật**, xem 9 Máy lỗi vì sao. Bấm **Thử lại** cho KT-07; chỉ KT-07 tải lại. KT-07 lên được, `quantri` bấm **Cho chạy tiếp**. Bộ đếm về 0, Máy chưa nâng đi tiếp.
9. 10:00 `quantri` đưa "Kế toán" về 1.0.0. Trang ghi "Đây là hạ phiên bản: 17 Máy đang chạy 1.1.0" và đòi xác nhận riêng. Sau khi xác nhận, 17 Máy về 1.0.0; Máy nhóm khác giữ 1.1.0.
10. 11:00 KD-01 đang chạy 1.1.0 được chuyển vào "Kế toán". Nó giữ 1.1.0, trang hiện **Cao hơn đích**, vì xác nhận lúc 10:00 có trước khi nó vào nhóm.
11. 14:00 database hỏng, người vận hành nạp bản sao lúc 09:00, khi "Kế toán" còn đích 1.1.0. 17 Máy đang chạy 1.0.0 nối lại và đứng yên: mọi việc nâng cấp đang khoá. `quantri` mở **Gói cập nhật**, thấy "mở khoá thì 17 Máy lên 1.1.0", nên đặt lại 1.0.0 cho "Kế toán" rồi mới mở khoá.

## 3. Thành phần và ranh giới mã

Không thêm container, topic hay kho. Đường gửi vẫn là đường policy của [LLD 9.3 mục 22–24](09-03-gui-xuong-agent.md).

| Bên | Phần thêm |
| --- | --- |
| Agent Management | Mục policy `agent_version`, bảng tiến độ `agent_upgrade`, tự ngừng, khoá sau khi khôi phục database, `AgentUpgradeService` |
| Agent Gateway | Chuyển tiếp báo cáo tiến độ, giới hạn lượt tải |
| Alert Management | Nhận loại cảnh báo mới `agent.upgrade_halted` |
| Identity & Access | Thao tác `agents.retry_upgrade` trong bảng quyền |
| API Gateway, Console | Các tuyến ở mục 12.4, các trang ở mục 15 |
| `agent-sim` | Hai ngăn, tải, cài, quay về, các gói giả lỗi (mục 8.5) |

## 4. Đích của từng Agent

### 4.1 Đích của nhóm

Mỗi nhóm có một thiết đặt cho mục này, kế thừa, ghi đè và khoá đúng như lịch quét ([LLD 9.3 mục 20](09-03-gui-xuong-agent.md)):

| Thiết đặt | Đích của Máy trong nhóm |
| --- | --- |
| Kế thừa (mặc định) | Theo nhóm cha. Nhóm gốc kế thừa thì không có đích |
| Giữ nguyên bản đang chạy | Không có đích, dù nhóm cha có |
| Một phiên bản | Phiên bản đó |

Không có đích thì Agent không làm gì. Migration không đặt đích cho nhóm nào, nên nâng cấp server xong không Máy nào tự đổi (nhu cầu 19).

Đích đã tính sẵn nằm ở `agent_group_version_target`, một dòng cho mỗi nhóm đang dùng, ghi trong cùng giao dịch với mọi thao tác trên cây nhóm. Hai cột cần nói rõ:

- `decided_at`: lúc nhóm có đích hiện tại, hoặc lúc bỏ đích. NULL là nhóm chưa từng có quyết định nào. Đích đổi vì bất kỳ thao tác nào (lưu, khoá, quay về, dời nhóm) thì ghi `GREATEST(giờ hiện tại, giá trị cũ + 1 ms)`, để đồng hồ vừa lùi cũng không làm quyết định mới trông cũ hơn quyết định trước. Lùi quá 5 phút thì giờ cũ bị coi là sai và được kéo về trước khi ghi (mục 10). Đích không đổi thì giữ giờ cũ, kể cả khi tính lại lúc khởi động.
- `downgrade_confirmed_at`: lúc Administrator xác nhận hạ **về đúng đích này**. Chỉ thao tác lưu hoặc quay về có kèm xác nhận mới ghi nó, cho mọi nhóm lấy đích từ nhóm được lưu; giá trị là số lớn nhất trong giờ hiện tại, `decided_at`, và dấu cũ + 1 ms. Đích đổi mà không kèm xác nhận thì xoá về NULL.

Máy chuyển vào nhóm thì `group_changed_at` là `GREATEST(statement_timestamp(), <downgrade_confirmed_at của nhóm đó>)`. Máy đăng ký vào nhóm thì để NULL, vì câu ở mục 4.2 dùng `enrolled_at`; chỉ khi dấu của nhóm muộn hơn `enrolled_at` mới ghi `group_changed_at` bằng dấu đó. Chỉ dùng giờ hiện tại thì chưa đủ: đồng hồ PostgreSQL vừa lùi hai giây là Máy vào sau lần xác nhận lại có mốc sớm hơn nó, và Máy tự hạ khi giờ thật tới nơi.

Mọi thao tác trên cây nhóm, trước khi ghi dòng đích, sửa các mốc nằm quá xa ở tương lai (mục 10, **Đồng hồ**). Không sửa trước thì dấu xác nhận mới lấy giờ theo `decided_at` đang sai.

Xoá nhóm thì xoá dòng đích. Lượt sửa cây lúc khởi động (`group_repair.go`) cũng xoá dòng đích của nhóm đã xoá, và nhóm được dựng lại thì `agent_version_rev = 0` như `list_version`: nhóm trở lại không mang theo đích cũ.

### 4.2 Nội dung gửi xuống

Mục mới `POLICY_SECTION_AGENT_VERSION = 5`, nội dung `AgentVersionV1` (mục 12.1). Nội dung khác nhau theo từng Agent, vì có hai phần chỉ đúng với riêng nó:

- dấu xác nhận hạ chỉ gửi khi nó có **sau** lần Agent vào nhóm và sau lúc đăng ký;
- dấu thử lại là của riêng Agent đó.

`version` rỗng nghĩa là "không có việc gì": nhóm không có đích, gói không còn trong danh mục, phiên bản đang ngừng, hoặc mọi việc nâng cấp đang khoá sau khi khôi phục database (mục 10.1). Khi đó `decided_at` vẫn được gửi, để Agent biết đã có một quyết định mới hơn (mục 10). Cả nội dung rỗng nghĩa là nhóm chưa từng có quyết định nào.

Server ghép nội dung ngay trong câu SQL từ các mảnh Protobuf đã mã hoá sẵn. Protobuf cho phép nối các mảnh của cùng một message, kết quả đọc ra như mã hoá một lần. Nhờ vậy câu so chuỗi băm và câu gửi dùng chung một định nghĩa, và đổi một Agent không phải ghi lại dòng của cả nhóm.

```sql
-- Nối sau agent a (có agent_id, group_id, enrolled_at, group_changed_at, agent_version).
-- Đây là định nghĩa duy nhất của "Agent này phải lên bản nào"; gửi policy, trả lời Agent và mọi trang đều dùng nó.
LEFT JOIN agent_group_version_target t ON t.group_id = a.group_id -- Đích của nhóm.
LEFT JOIN package_catalog c ON c.kind = 'agent' AND c.version = t.target -- Vắng khi gói không còn dùng được (06.20 mục 8).
LEFT JOIN agent_version_halt h ON h.version = t.target AND h.resumed_at IS NULL -- Có dòng khi phiên bản đang ngừng.
LEFT JOIN agent_upgrade_lock l ON l.released_at IS NULL -- Có dòng, nhiều nhất một, khi đang khoá sau khôi phục (mục 10.1).
LEFT JOIN agent_upgrade u ON u.agent_id = a.agent_id AND u.version = t.target -- Tiến độ của Agent với đúng đích này.
CROSS JOIN LATERAL (SELECT
  -- Xác nhận có trước khi Agent vào nhóm thì không phải dành cho nó. Đăng ký cũng ghi group_changed_at (mục 4.1); NULL là
  -- bản cài đăng ký từ trước. Dấu ở tương lai thì chưa dùng (mục 10).
  COALESCE(t.downgrade_confirmed_at > COALESCE(a.group_changed_at, a.enrolled_at)
    AND t.downgrade_confirmed_at <= statement_timestamp(), false) AS confirmed,
  -- Vì sao không gửi đích xuống; NULL là gửi bình thường.
  CASE WHEN t.target IS NULL THEN NULL
       WHEN c.version IS NULL THEN 'package_missing'
       -- Lần thử lại bấm sau khi phiên bản bị ngừng vẫn được đi (Đ5).
       WHEN h.halt_id IS NOT NULL AND COALESCE(u.retry_at <= h.halted_at, true) THEN 'halted'
       -- Xét sau cùng: 'restore_locked' nghĩa là mở khoá xong thì đi được ngay.
       WHEN l.lock_id IS NOT NULL
         OR EXISTS (SELECT 1 FROM agent_restore_mark m WHERE NOT m.upgrades_locked) -- Khôi phục bằng lệnh của bản cũ (mục 10.1).
         THEN 'restore_locked' END AS blocked
) AS allow
CROSS JOIN LATERAL (SELECT CASE
  WHEN t.group_id IS NULL THEN NULL -- Nhóm thiếu dòng: chưa biết đích, không gửi gì.
  WHEN t.target IS NULL OR allow.blocked IS NOT NULL THEN t.decided_content -- Chỉ có decided_at.
  ELSE t.decided_content || t.target_content || '\x1220'::bytea || c.manifest_sha256 -- 0x12 0x20: trường số 2, 32 byte.
    || CASE WHEN allow.confirmed THEN t.downgrade_content ELSE ''::bytea END
    || COALESCE(u.retry_content, ''::bytea) END AS content
) AS want
```

Chuỗi băm của mục là `sha256(want.content)`. Agent báo đã áp khi đã ghi nội dung xuống đĩa. "Đã áp" ở mục này chỉ có nghĩa "Agent biết đích", không nói gì về tiến độ.

### 4.3 Tách khỏi trạng thái policy chung

Mục này chỉ tham gia **đường gửi**, không tham gia chỗ nào tính trạng thái. Vì vậy nó không làm Máy thành "Đang chờ áp dụng", "chậm" hay "Agent chưa hỗ trợ" ở phần policy chung (Q33).

Hiện `policySources` sinh ra cả hai phép nối, và `policyTargets` không chỉ dùng để gửi. Ticket 09 tách nó làm hai danh sách:

| Danh sách | Nơi dùng |
| --- | --- |
| Gửi, gồm cả phiên bản Agent đích | `takePolicy`, `openPolicySections`, `CheckSessions` |
| Trạng thái, giữ bốn mục như nay | `machinePolicyJoin`, từng mục ở chi tiết Máy (`machines.go`), thời gian áp policy (`policyApplyWait`), số mục lỗi (`policy_metrics.go`) |

Bộ nhận diện (mục policy 6, [06.20 mục 23.2](20-update-service.md#232-máy-này-phải-dùng-bản-nào)) cũng chỉ vào danh sách thứ nhất, cùng lý do.

`agent_policy` vẫn giữ một dòng cho mục này: `supported` cho biết Agent có hỗ trợ không, `applied_digest` để không gửi lại nội dung cũ. Agent khai mục 5 mà `agent_version` không phải ba số thì coi như chưa hỗ trợ, vì không so được phiên bản.

## 5. Trạng thái

### 5.1 Tiến độ của một Agent với một phiên bản

Bảng `agent_upgrade`, khoá là (Agent, phiên bản). Không có dòng nghĩa là Agent chưa bắt đầu.

| Trạng thái | Nghĩa | Vào từ | Ai ghi |
| --- | --- | --- | --- |
| `waiting` | Đã có lần thử, đang chờ | Agent bỏ việc đang làm; bị từ chối ở mục 7.2; Administrator bấm Thử lại; khôi phục database (mục 10) | Báo cáo, phiên, Thử lại, `command restored` |
| `downloading` | Đã được phép tải | Mọi trạng thái, trừ `failed` đang chặn (mục 7.2) | Báo cáo, phiên |
| `restarting` | Đã được phép cài vào ngăn trống rồi khởi động lại | Như `downloading` | Báo cáo, phiên |
| `upgraded` | Agent đã mở phiên với đúng phiên bản này | Mọi trạng thái | Chỉ phiên |
| `failed` | Có lý do ở `reason` | Mọi trạng thái, trừ khi Agent đang chạy chính bản đó | Báo cáo, phiên, vòng quét im lặng |
| `held` | Agent không chịu hạ (mục 10) | Mọi trạng thái trừ `failed` | Báo cáo, phiên |

Chỉ `upgraded` và `failed` là kết quả, và chỉ hai trạng thái này có `finished_at`. Cột `counted` cho biết kết quả có được tính vào tự ngừng không: có khi nó kết thúc một lần thử mà server đã cho phép, tức dòng đang là `downloading` hay `restarting` ngay trước đó. Lỗi cũ Agent nhắc lại, hay bản được cài tay, thì ghi để xem nhưng không đếm. Cột này còn quyết một Máy lỗi vì im lặng có được tự tải lại không (mục 7.2). Sửa một kết quả đã có thì giữ nguyên `counted`, trừ ca ở mục 7.3 bước 3. Chuyển sang trạng thái không phải kết quả thì luôn xoá cả `finished_at`, `counted`, `reason` và `detail`.

Gửi lại policy, nối lại hay khởi động lại Agent Management không đưa tiến độ về đầu. Đó là cách giải điểm (c) của spec: đường gửi chỉ biết "Agent đã nhận đích chưa", còn tiến độ do Agent báo và phiên bản khai trong `Hello` quyết định.

### 5.2 Trạng thái hiện trên trang

Xét từ trên xuống, dừng ở dòng đúng đầu tiên. Phiên bản so theo từng số, không so theo chữ: 1.10.0 cao hơn 1.9.0.

| Điều kiện | Hiện |
| --- | --- |
| Nhóm không có đích | Để trống |
| Bản đang chạy bằng đích | Đã lên |
| Agent đã mở phiên mà chưa khai mục 5 | Agent chưa hỗ trợ |
| Bản đang chạy cao hơn đích, và chưa có xác nhận áp dụng cho Agent này, hoặc Agent đã báo `held` **sau** lần xác nhận đó | Cao hơn đích |
| Dòng là `failed`, `restarting`, `downloading` | Lỗi, Chờ khởi động lại, Đang tải |
| Còn lại | Đang chờ |

"Đang chờ" và "Đang tải" kèm thêm lý do khi `allow.blocked` khác NULL: "phiên bản đang ngừng", "gói không còn trong kho" hoặc "đang khoá sau khi khôi phục database".

Đồng hồ sai làm một dấu xác nhận chưa dùng được thì Máy ở lại "Cao hơn đích", và trang ghi "đã xác nhận lúc …, chưa áp dụng cho Máy này" từ `MachineUpgrade.downgrade_confirmed_at`.

Hạn 7 ngày của Máy chưa lên đích (Q24) đếm từ lúc Máy bắt đầu đi sau, tới lần cuối server thấy Máy; đặt đích mới hay chuyển nhóm không đếm lại. Khi `allow.blocked` khác NULL thì hạn đứng lại, hết chặn thì đếm tiếp. Cách đếm ở [LLD 9.14 mục 3.5](09-14-dashboard-va-so-lieu-theo-ngay.md#35-máy-nợ-gì-từ-lúc-nào) (Q45, Q47, Q48). `decided_at`, `group_changed_at` và `enrolled_at` không tham gia.

Từ ticket 26, bộ lọc `upgrade_state` của trang Máy nhận thêm `none`: nhóm không đặt đích.

### 5.3 Một phiên bản bị ngừng

| Trạng thái | Nghĩa | Chuyển |
| --- | --- | --- |
| Đang chạy | Không có dòng `agent_version_halt` nào còn mở | Đủ ngưỡng thì thêm một dòng (mục 9.2) |
| Đang ngừng | Có đúng một dòng có `resumed_at` trống | Administrator bấm **Cho chạy tiếp** thì điền `resumed_at` |

Mỗi lần ngừng là một dòng mới, nên bảng này cũng là lịch sử. Cho chạy tiếp thì bỏ `counted` ở mọi dòng của phiên bản đó, nên bộ đếm về 0 mà không phải so giờ.

## 6. Đặt đích

### 6.1 Lưu policy của nhóm

`SaveGroupPolicy` thêm phần `agent_version` và cờ `confirm_downgrade`. Vắng phần này là giữ nguyên, nên Console bản cũ không xoá nhầm. Trong giao dịch đang giữ khoá cây nhóm ([LLD 9.3 mục 20.2](09-03-gui-xuong-agent.md)):

1. Kiểm khuôn phiên bản và `expected_version` như các mục khác.
2. Khi thiết đặt là một phiên bản **khác** với thiết đặt đang có, hoặc có `confirm_downgrade`: `SELECT manifest_sha256 FROM package_catalog WHERE kind = 'agent' AND version = $1 FOR SHARE`. Không có dòng nào thì từ chối `AGENT_VERSION_UNAVAILABLE`. Bản xem trước chạy trong giao dịch chỉ đọc nên không có `FOR SHARE`. Phiên bản không đổi thì không kiểm: gói bị khoá không được chặn việc sửa lịch quét hay ổ khoá, và đích đang dùng thì vốn không xoá được.
3. Phiên bản **khác** với thiết đặt đang có mà đang bị ngừng thì từ chối `AGENT_VERSION_HALTED` (Đ5).
4. Có `confirm_downgrade` thì chính yêu cầu phải nêu một phiên bản (`agent_version` ở chế độ phiên bản; quay về thì bản được chép phải có), nếu không thì `CONFIRM_DOWNGRADE_NOT_ALLOWED`. Nhóm phía trên đang khoá mục này thì `POLICY_SECTION_LOCKED`: lần xác nhận sẽ không tới Máy nào mà vẫn báo thành công. **Đã chốt** (tự duyệt, 30/12/2026). Được phép gửi khi đích không đổi: đó là cách xác nhận hạ cho các Máy đang "Cao hơn đích". Vì vậy `changePolicy` không được thoát sớm vì "thiết đặt không đổi" khi có cờ này, cả ở bản xem trước lẫn lúc lưu.
   Yêu cầu mang theo `confirm_downgrade_machines`: **tổng** số Máy của các nhóm nhận đích mà trang đã cho xem. Lúc lưu, khoá các nhóm đó bằng `SELECT 1 FROM agent_group WHERE group_id = ANY($1) ORDER BY group_id FOR UPDATE`, câu sau mới đếm; tổng đã lớn hơn thì từ chối `DOWNGRADE_COUNT_CHANGED`, vì có Máy mới vào nhóm mà chưa ai đồng ý cho hạ. Chuyển Máy và đăng ký đều giữ `FOR KEY SHARE` trên nhóm đích (`lockLiveGroup`), nên lần đang dở thì được đếm, còn lần tới sau thì có `group_changed_at` muộn hơn dấu.
   So tổng chứ không so số Máy đang chạy bản cao hơn: Máy vốn ở trong nhóm vừa lên bản cao chính là Máy cần hạ, và so số đó thì không lưu được trong lúc cả nhóm còn đang nâng. Một Máy ra và một Máy vào đúng lúc đó thì tổng không đổi và không bị phát hiện; chấp nhận, vì lần xác nhận là cho cả nhóm.
5. Thêm một phiên bản policy, ghi dòng ở `agent_group_policy_agent_version`, trỏ `agent_version_rev` tới nó, tính lại đích của các nhóm bên dưới.
6. Commit rồi phát `POLICY_CHANGED` như lịch quét.

Không có xác nhận mà đích thấp hơn bản đang chạy của một số Máy thì lần lưu vẫn thành công. Các Máy đó giữ nguyên và hiện "Cao hơn đích". Console không để người dùng rơi vào đây mà không biết: mục 15.

Khoá và dời nhóm dùng đúng luật của lịch quét, gồm cả việc báo trước các nhóm mất giá trị riêng (`PolicyLoss`). Dời nhóm không bao giờ mang xác nhận hạ, và ổ khoá tự nó cũng không: chỉ cờ `confirm_downgrade` mới ghi dấu. Một lần lưu vừa khoá vừa xác nhận thì dấu tới mọi nhóm lấy đích từ nhóm được lưu **sau** lần lưu, gồm nhóm vừa mất thiết đặt riêng vì khoá; các Máy đó nằm trong số trang đã cho xem. **Đã chốt** (tự duyệt, 30/12/2026); **Đã chốt** (người dùng, 02/01/2027, Q49).

### 6.2 Số Máy sẽ bị ảnh hưởng

Bản xem trước trả thêm, tính trên Máy hiện hành của mọi nhóm sẽ lấy đích từ nhóm đang lưu:

| Số | Cách đếm |
| --- | --- |
| Sẽ nâng cấp | Agent hỗ trợ, bản đang chạy thấp hơn đích |
| Sẽ hạ nếu xác nhận | Agent hỗ trợ, bản đang chạy cao hơn đích |
| Đã ở đích | Bản đang chạy bằng đích |
| Agent chưa hỗ trợ | Đã mở phiên, chưa khai mục 5 |
| Tổng số Máy | Mọi Máy hiện hành của các nhóm đó, kể cả Máy chưa mở phiên lần nào; trang gửi lại số này khi xác nhận hạ |
| Lượng tải ước tính | Cỡ gói nhân với số Máy sẽ nâng, cộng số sẽ hạ khi có xác nhận |

Bản xem trước của một yêu cầu nêu phiên bản trả các số này cả khi đích không đổi, có hay không có `confirm_downgrade`: hộp **Hạ các Máy này** phải nói số Máy trước khi người dùng đánh dấu.

**Dời nhóm** cũng trả các số này, đếm trên Máy của mọi nhóm có đích đổi; các nhóm đó có thể nhận những đích khác nhau. Không nhóm nào đổi đích thì vắng cả phần này. Hộp xác nhận ghi số Máy sẽ nâng, và dòng kiểm toán của lần dời ghi số Máy sẽ nâng và số Máy có bản cao hơn đích. **Đã chốt** (tự duyệt, 30/12/2026).

### 6.3 Quay về phiên bản policy cũ

Quay về là một lần đặt đích, nên kiểm như mục 6.1 bước 2 và 3, gồm cả luật "không đổi thì không kiểm". Ba điểm riêng:

- Phiên bản policy do Agent Management bản cũ lưu thì không có dòng ở `agent_group_policy_agent_version`. Khi đó giữ nguyên thiết đặt đích hiện tại, như `list_version` đang làm với hai danh sách.
- Cột `downgrade_confirmed` của phiên bản cũ chỉ để xem lại. Muốn hạ thì yêu cầu quay về phải tự mang `confirm_downgrade` và tổng số Máy đã cho xem (Đ7).
- Yêu cầu không có `includes_agent_version` là của Console bản cũ, không cho người dùng thấy đích sẽ đổi. Khi đó giữ nguyên thiết đặt đích hiện tại.

### 6.4 Xoá gói đang là đích

`RetirePackage` của [06.20 mục 8.2](20-update-service.md#82-xoá-đua-với-đặt-đích) hỏi "gói có đang dùng không" bằng câu này, sau khi đã khoá dòng danh mục. Mọi nhóm đang dùng đều có dòng đích, và nhóm tự đặt một phiên bản thì đích của chính nó là phiên bản đó, nên một bảng là đủ.

```sql
-- $1: phiên bản Agent. Có dòng nào trả về thì RetirePackage trả PACKAGE_IN_USE; SyncPackages báo CATALOG_PACKAGE_USE_TARGET.
SELECT count(*) AS groups -- Số nhóm đang lấy phiên bản này làm đích, để Console ghi vào lý do.
FROM agent_group_version_target t
JOIN agent_group g ON g.group_id = t.group_id AND g.deleted_at IS NULL
WHERE t.target = $1
HAVING count(*) > 0;
```

## 7. Báo tiến độ

### 7.1 Agent hỏi trước khi làm

Có hai lúc Agent phải được đồng ý rồi mới đi tiếp: ngay trước lần `GET` đầu tiên, và ngay trước khi cài vào ngăn trống. Agent gửi `UpgradeReport` trong phiên, Gateway gọi `ReportUpgrade`, Agent Management ghi trạng thái **rồi mới** trả `proceed`. Thứ tự đó cho ba bảo đảm:

- Trạng thái `restarting` luôn nằm trong database trước khi Agent bắt đầu cài, nên Máy hỏng lúc cài hay lúc khởi động lại vẫn được đếm.
- Phiên bản vừa bị ngừng thì không Máy nào bắt đầu tải hay cài nữa, kể cả Máy đã nhận policy và Máy lỡ mất thông báo.
- Server không hỗ trợ (bản cũ, hoặc vừa lùi) thì không ai trả lời, và Agent đứng yên với bản đang chạy.

Không có trả lời trong 30 giây, hoặc `proceed = false`: Agent giữ nguyên bản đang chạy, hỏi lại sau 1, 2, rồi mỗi 5 phút, và hỏi ngay khi nhận nội dung mới. Agent chỉ gửi `UpgradeReport` khi `HelloResult.accepts_upgrade_report` là đúng.

Một phiên mới thì Agent hỏi lại, kể cả khi đang tải dở. Phần đã tải giữ nguyên. Riêng giấy phép cài thì còn dùng được qua các phiên, nhưng chỉ trong 10 phút và trong tiến trình vừa nhận nó (mục 8.3).

### 7.2 `ReportUpgrade`

Kiểm phiên như `ReportPolicy`. Trong một giao dịch: khoá dòng `agent_upgrade` nếu có, đọc đích bằng câu ở mục 4.2, rồi xét theo thứ tự:

| Báo cáo | Xử lý | `proceed` |
| --- | --- | --- |
| Phiên bản sai khuôn, trạng thái lạ | Không ghi, tăng số đo | false |
| Phiên bản không phải đích và chưa có dòng | Không ghi | false |
| Phiên bản Agent đang chạy trong phiên này | Không ghi; mở phiên đã xử lý | false |
| `retry_at` nhỏ hơn của dòng | Nói về lần thử cũ, không ghi | false |
| `WAITING`, `HELD` | Ghi, trừ khi dòng là `failed`. `HELD` lấy từ `Hello.upgrade` thì chỉ ghi khi chưa có dòng: đó có thể là câu trả lời cho lần xác nhận trước | false |
| `FAILED` | Ghi `failed` kèm lý do; `counted` theo mục 5.1. Dòng đã `failed` thì chỉ sửa lý do, để báo lại không đếm hai lần | false |
| `RESTARTING` lấy từ `Hello.upgrade` | Agent không hỏi: nó đang cài bằng giấy phép đã nhận và sẽ làm tới cùng, dù đích vừa đổi hay phiên bản vừa bị ngừng (mục 8.3). Dòng `restarting` giữ nguyên; `failed` vì lý do khác `silent` cũng vậy; còn lại ghi `restarting`. Đưa nó về `waiting` thì Máy hỏng lúc cài sẽ hiện "Đang chờ" mãi | false |
| `DOWNLOADING`, `RESTARTING` được phép | Phiên bản là đích; `version` trong nội dung không rỗng; bản đang chạy thấp hơn đích, hoặc có xác nhận áp dụng cho Agent này; dòng không phải là `failed` đang chặn (đoạn dưới). Ghi trạng thái, `from_version`, `reported_at` | true |
| `DOWNLOADING`, `RESTARTING` không được phép | Dòng đang `downloading` hay `restarting` thì về `waiting`, vì Agent còn đang hỏi nên chưa làm bước đó. Còn lại không ghi | false |

Dòng `failed` chặn việc tải là lớp thứ hai của luật "không tự thử lại". Riêng lỗi vì im lặng thì không chặn **chừng nào `counted` còn đúng**: Agent nối lại và hỏi tiếp, nên thường là Máy chỉ tắt giữa chừng và chưa hề chạy bản mới. **Đã chốt** (người dùng, 30/12/2026, Q36).

**Cho chạy tiếp** (mục 9.3) và khôi phục database (mục 10) đều xoá `counted`, nên từ lúc đó lỗi im lặng có trước cũng phải bấm Thử lại như mọi lỗi khác. Thiếu điều kiện này thì bản 1.1.0 làm hỏng mạng của chín Máy, bị ngừng, chín Máy về 1.0.0 sau 2 giờ, Administrator bấm Cho chạy tiếp, và cả chín cài lại đúng bản đó. Dùng `counted` chứ không so `finished_at` với giờ ngừng: nó gồm cả Máy im lặng sau lúc ngừng, và không phụ thuộc đồng hồ.

`retry_at` và `retry_content` của dòng chỉ do **Thử lại** ghi, không bao giờ lấy từ Agent.

`detail` là chữ của Agent, làm sạch và cắt như `detail` của policy.

### 7.3 Mở phiên

Sau khi `OpenSession` ghi `agent_version`, trong cùng giao dịch:

1. Dòng có phiên bản bằng bản vừa khai mà **chưa** là `upgraded` thì thành `upgraded`, `finished_at` là lúc này. Đã là `upgraded` thì không đụng, nếu không mỗi lần nối lại sẽ thành một lần thành công mới và che mất các Máy lỗi. Đây là nơi duy nhất ghi "Đã lên", và cũng là nơi sửa Máy từng bị tính im lặng.
2. `Hello.upgrade` mang việc gần nhất Agent nhớ; xử lý như một báo cáo ở mục 7.2, không trả lời. Nhờ vậy Agent quay về bản cũ báo được lỗi ngay ở phiên đầu.
3. Dòng khác mà `Hello.upgrade` không nhắc tới: `downloading` về `waiting`. Hai trạng thái sau thì chỉ xét khi `OpenSessionRequest.reads_upgrade` là đúng: Gateway bản cũ không chép `Hello.upgrade`, nên thiếu cờ này thì lùi Gateway một cái là mọi Máy đang cài thành lỗi và một bản tốt bị ngừng. Có cờ thì Agent đã quên lần đó, vì đĩa của Máy bị trả về trạng thái cũ sau mỗi lần bật:
   - `restarting`: phiên bản vẫn là đích thì thành `failed`, lý do `other`, có đếm; không còn là đích thì về `waiting`;
   - `upgraded` của đích đang có, `finished_at` muộn hơn `GREATEST(decided_at, COALESCE(group_changed_at, enrolled_at))`, mà bản vừa khai thấp hơn đích: thành `failed`, lý do `other`, `counted = false` vì bản đó đã chạy được trên Máy. Phải so cả lúc vào nhóm: Máy lên 1.1.0 ở "Kế toán", sang nhóm khác và bị hạ ở đó, rồi về lại "Kế toán" thì là một lần nâng mới, không phải đĩa bị trả về.

   Không có hai luật này thì Máy như vậy tải và cài lại sau mỗi lần bật. Chiều hạ thì cố ý không có luật tương ứng (bảng ở mục 10).

Dữ liệu sai trong `Hello.upgrade` không bao giờ làm hỏng việc mở phiên: bỏ qua và tăng số đo. Ba bước trên chạy trong một `SAVEPOINT`; SQLSTATE lớp 22 hay 23 thì lùi về đó, ghi log và mở phiên như thường. Phiên hỏng nghĩa là Máy ngừng gửi sự kiện, nặng hơn nhiều so với sai một trạng thái. `agent_version` cũng vậy, như đang làm.

## 8. Agent phải làm gì

Phần này là hợp đồng cho EDR Agent thật và là việc của `agent-sim`.

### 8.1 Ghi trên đĩa

Hai ngăn chỉ chứa tệp chương trình. Mọi thứ khác nằm ngoài, để bản nào chạy cũng dùng tiếp: danh tính, hàng đợi gửi, mốc đã `Ack`, sổ lệnh, kho cách ly, bí mật mã gỡ, policy đã áp, tệp tiến độ, và bộ nhận diện cùng sổ của nó ([06.20 mục 24.1](20-update-service.md#241-trên-đĩa)). Thiếu sổ lệnh thì bản mới quét lại các lệnh cũ; thiếu kho cách ly thì tệp cách ly không khôi phục được nữa.

Hai luật về khuôn của các tệp đó:

- **Đang chạy thử** (mục 8.4) thì bản mới ghi đúng khuôn đang có trên đĩa, chỉ đổi sang khuôn mới sau khi chốt ngăn. Máy được phép nhảy từ 1.0.0 lên thẳng 1.2.0, nên ngăn cũ có thể cách vài bản phát hành; đổi khuôn sớm thì lúc quay về, bản cũ không đọc được danh tính. Gặp khuôn mình không ghi được thì coi như không đọc được hàng đợi, và quay về.
- **Đã chốt** thì chỉ ghi khuôn mà bản phát hành liền trước còn đọc được, vì Administrator có thể hạ bất cứ lúc nào. Muốn bỏ khuôn cũ thì cần hai bản phát hành. Hạ xuống xa hơn một bản thì ghi chú phát hành phải nói có được không.

| Trong tệp tiến độ | Dùng để |
| --- | --- |
| Nội dung `AgentVersionV1` gần nhất | Làm tiếp khi chưa nối được server |
| `seen_at`: `decided_at` lớn nhất từng thấy, kể cả khi `version` rỗng | Nhận ra đích cũ hơn sau khôi phục database (mục 10) |
| `used_confirm_at`: dấu xác nhận hạ gần nhất đã dùng | Không dùng lại |
| Lịch: phiên bản, `retry_at`, giờ bắt đầu | Nối lại không chọn giờ khác |
| Các phiên bản đã lỗi, tối đa 16, kèm `retry_at` và lý do | Không tự thử lại |
| Việc gần nhất: trạng thái, lỗi, số lần cài dở, số lần chạy thử, mã lần chạy thử | Điền `Hello.upgrade`; quyết khi nào bỏ (mục 8.4) |

Agent tạo tệp này ở phiên đầu tiên nó khai mục 5. Chưa có tệp mà nội dung đầu tiên đã mang dấu xác nhận hạ thì coi dấu đó là đã dùng: dấu có trước khi bản này biết tự nâng cấp, và người cài tay bản đang chạy không muốn nó bị hạ.

Hai tệp nữa để Agent và bộ khởi động (mục 8.4) báo cho nhau, cũng nằm ngoài hai ngăn:

| Tệp | Ai ghi | Có gì |
| --- | --- | --- |
| `active` | Agent, một lần khi chuyển ngăn. Bộ khởi động, khi chốt hoặc quay về | Ngăn đang dùng. Trong lúc chạy thử có thêm ngăn cũ và **mã lần chạy thử**, 16 byte ngẫu nhiên |
| Sổ chạy thử | Chỉ bộ khởi động | Mã lần chạy thử; số lần khởi động mà không có dấu dừng sạch; số phút trong và ngoài phiên; kết luận |

Một phiên bản đã chốt (mục 8.4) thì ra khỏi danh sách đã lỗi. Mọi tệp ở mục này đều ghi tệp tạm, `fsync`, rồi đổi tên. Ghi không được tệp tiến độ thì không bắt đầu, báo `FAILED` với `STORAGE`.

### 8.2 Quyết định

Chạy khi có nội dung mới, và mỗi lần Agent khởi động xong. Trước hết `seen_at` lấy giá trị lớn hơn giữa nó và `decided_at`. Đang cài hay đang chạy thử một bản (mục 8.3, 8.4) thì dừng ở đây, xét tiếp khi đã chốt, đã quay về hoặc giấy phép đã hết hạn. Đang có lịch hay đang tải một phiên bản khác với `version` mới thì bỏ việc đó và báo `WAITING` cho phiên bản cũ. `version` không rỗng thì xoá phần đã tải của mọi phiên bản khác. Rồi xét `version`:

1. Rỗng: đứng yên, giữ phần đã tải để dùng khi phiên bản được chạy tiếp.
2. Bằng bản đang chạy: xong. Có dấu xác nhận hạ thì ghi vào `used_confirm_at`, để dấu đó không còn dùng được khi có người cài tay một bản cao hơn.
3. Thấp hơn bản đang chạy: theo mục 10. Không được hạ thì báo `HELD`.
4. Đã lỗi, và `retry_at` không lớn hơn của lần lỗi: báo lại `FAILED` với lý do đã nhớ. Server có thể đã mất dòng đó, và không có dòng `failed` thì trang không cho bấm Thử lại.
5. Còn lại: đã có lịch cho đúng phiên bản và `retry_at` này thì giữ. Chưa có thì chọn giờ ngẫu nhiên trong `jitter_seconds`; lần thử lại thì bắt đầu ngay. Mỗi lần xem lịch mà còn phải chờ lâu hơn `jitter_seconds` thì chọn lại: đồng hồ của Máy từng chạy trước rồi được chỉnh về, không chọn lại thì Máy "Đang chờ" hàng tháng.

Mỗi lần xem lịch mà giờ bắt đầu đã qua hơn 5 phút và chưa tải gì, Agent chọn lại trong 5 phút tới. Không chỉ xét lúc khởi động: Máy ngủ rồi thức dậy thì tiến trình vẫn là tiến trình cũ. Không có luật này thì cả văn phòng nhận đích lúc 17:55, gập máy, rồi cùng tải lúc 8 giờ sáng.

### 8.3 Tải và cài

1. Hỏi `DOWNLOADING`. Được thì làm các bước kiểm ở [06.20 mục 4.3](20-update-service.md#43-agent-kiểm-gói-thế-nào). `manifest_sha256` là **mã nội dung** của gói: SHA-256 của phần manifest nằm bên trong `package.manifest`, không phải của cả tệp, vì cả tệp còn có các chữ ký số và đổi khi gói được ký thêm.
   Kiểm xong `package.manifest` thì đã biết cỡ các tệp: chỗ trống phải đủ cho phần chưa tải, cho ngăn trống, và cho hàng đợi gửi đầy tới trần của nó. Không đủ thì `STORAGE`. Bản cập nhật không được chiếm chỗ của sự kiện. Tải từng tệp một: Gateway huỷ yêu cầu cũ khi cùng Agent gửi yêu cầu mới cùng loại (mục 11).
2. Mất mạng, 5xx, 404: thử lại, chờ 5 giây rồi tăng dần tới 5 phút, có xê dịch ngẫu nhiên. 503 có `Retry-After`: chờ đúng số đó, **không** nhân đôi (mục 11). Các lỗi này không bao giờ thành `FAILED`; trang vẫn hiện Đang tải.
3. Gói không qua được một bước kiểm nào sau lần tải lại mà 06.20 mục 4.3 cho phép: báo `FAILED` với `PACKAGE_INVALID`. Bản đang chạy không bị đụng tới. Mọi `FAILED`, vì lý do nào cũng vậy, đều xoá phần đã tải.
4. Hỏi `RESTARTING`. Đang quét theo lệnh thì đợi quét xong mới hỏi, tối đa 24 giờ: lần quét bị ngắt không tự chạy lại. Công cụ quét đang nạp dở một bộ nhận diện, hoặc bộ nhận diện đang chạy chưa tin được mà chưa chạy yên đủ 10 phút kể từ lần nạp hay lần chết gần nhất, thì cũng đợi: đổi hai thứ cùng lúc thì không biết thứ nào làm chết Agent ([06.20 mục 24.4](20-update-service.md#244-xin-phép-thay-và-tự-về-bản-cũ)). Được thì ghi tiến độ và làm tới cùng, không xét policy nữa.
5. Ghi số lần cài dở và một mã lần chạy thử mới vào việc gần nhất, cài vào ngăn trống, rồi chuyển ngăn: ghi `active` trỏ sang ngăn mới, kèm mã đó và ngăn cũ. Đó là lần ghi cuối trước khi khởi động lại. Cài không được thì `INSTALL_FAILED`; dở 3 lần (tiến trình chết, mất điện) thì cũng `INSTALL_FAILED`, không cài lại nữa.

**Giấy phép cài chỉ dùng được trong tiến trình vừa nhận nó, và trong 10 phút, tính cả lúc Máy ngủ.** Khởi động lại mà vẫn ở ngăn cũ và sổ chạy thử không có kết luận cho mã của việc gần nhất, hay quá 10 phút mà chưa chuyển ngăn, thì việc trở về `DOWNLOADING` (gói đã tải đủ) và Agent hỏi lại từ bước 1. Không có hạn này thì Máy mất điện ngay sau khi được phép, ba ngày sau bật lên, sẽ cài một bản đã bị ngừng hoặc hạ về một đích đã bị bỏ.

Tới lúc khởi động lại, Agent vẫn thu thập và gửi sự kiện như thường. Trước khi khởi động lại nó ngừng đọc lô mới, đợi ghi xong hàng đợi; lô chưa `Ack` được gửi lại sau, server bỏ trùng như mọi lần nối lại.

### 8.4 Chạy thử bản mới, quay về bản cũ

Bản mới **chạy thử** cho tới khi đủ năm điều. Khi đó bộ khởi động chốt ngăn mới, rồi Agent xoá việc gần nhất.

1. Là đúng phiên bản vừa cài.
2. Đọc được danh tính và hàng đợi.
3. Nhận được `HelloResult`.
4. Ghi được xuống đĩa và báo đã áp một `AgentVersionV1` nhận **trong lúc chạy thử**. Để server luôn gửi, `Hello` khai mục 5 với chuỗi băm rỗng cho tới lúc đó. Chỉ bỏ điều này khi bản mới báo `HelloResult.accepts_upgrade_report` là sai: cờ do Agent Management đặt, nên sai nghĩa là server cũ hay vừa lùi và sẽ không gửi mục 5. Bản hỏng phần này mà gặp đúng server cũ thì vẫn lọt; chấp nhận. Khôi phục database không đổi cờ.
5. Ở trong phiên đủ 10 phút, cộng dồn qua các lần tắt sạch, mà không có dấu hiệu nào ở bảng dưới.

Chốt ngay lúc nhận `HelloResult` thì quá sớm: bản tắt vì policy đầu tiên, hay gửi tin sai khuôn, sẽ không quay về được nữa. Thiếu điều 4 thì một bản đã hỏng phần tự nâng cấp cũng được chốt, và từ đó Máy chỉ còn cách cài tay.

Trang hiện "Đã lên" từ lúc mở phiên. Bản đó quay về sau đó thì dòng đổi theo `Hello` kế tiếp, và vẫn chỉ đếm một lần.

Bộ khởi động nằm ngoài hai ngăn, không đổi khi nâng cấp. Nó quyết định quay về ngăn cũ, vì bản mới có thể hỏng tới mức không tự làm được.

Agent còn đếm lần chết của **bộ nhận diện**, trong một sổ khác do chính Agent ghi ([06.20 mục 24.4](20-update-service.md#244-xin-phép-thay-và-tự-về-bản-cũ)). Hai sổ không dùng chung dấu dừng nào, và bộ khởi động không đụng tới sổ kia: bên khởi động trước mà xoá dấu chung thì bên còn lại thấy lần tắt máy nào cũng là một lần chết. Trong lúc chạy thử, mọi lần chết tính cho bản Agent mới.

Máy có thể mất điện giữa hai lần ghi bất kỳ. Vì vậy mỗi lần chạy thử có một mã riêng (mục 8.1), và mọi kết luận gắn với mã đó:

1. **Bắt đầu.** Mã ở `active` khác mã trong sổ chạy thử thì đây là lần chạy thử mới: bộ khởi động ghi lại sổ từ đầu. Kết luận của lần trước nằm yên tới lúc bị ghi đè như vậy, không ai phải xoá nó, và nó không áp cho lần sau được.
2. **Quay về.** Ghi kết luận vào sổ **trước**, rồi mới trỏ `active` về ngăn cũ. Bật lên thấy `active` còn mã, mà sổ đã có kết luận cho đúng mã đó, thì trỏ nốt. Làm ngược lại thì mất điện giữa hai bước là bản cũ không biết gì và cài lại bản hỏng.
3. **Tính lần đó.** Bản cũ khởi động, thấy sổ có kết luận cho mã của việc gần nhất. Trong **một lần ghi** tệp tiến độ, nó thêm vào danh sách đã lỗi hoặc tăng số lần chạy thử, và bỏ mã khỏi việc đó. Không còn mã thì không tính lần thứ hai được.
4. **Chốt.** Bộ khởi động bỏ mã ở `active` trước, Agent xoá việc gần nhất sau. Mất điện ở giữa thì lần khởi động kế tiếp, Agent thấy việc đó nói về chính bản đang chạy mà `active` không còn mã, nên xoá nốt.

Mã là số ngẫu nhiên, không phải (phiên bản, `retry_at`, số thứ tự): số thứ tự về 1 sau khi chốt, nên có người cài tay bản cũ rồi Máy lên lại thì sổ của lần trước khớp nhầm với lần này, và số lần khởi động bị cộng dồn.

| Dấu hiệu lúc chạy thử | Kết luận | Vì sao |
| --- | --- | --- |
| 3 lần khởi động mà không có dấu dừng sạch | Hỏng | Tiến trình chết, treo rồi bị giết, hoặc làm Windows sập. Dấu dừng sạch được ghi khi dịch vụ được yêu cầu dừng hay Windows tắt bình thường, nên laptop tắt nhiều lần ở nhà không bị tính |
| 2 phút sau khi khởi động mà chưa báo đã đọc xong danh tính và hàng đợi | Hỏng | Bản mới treo, hoặc không đọc được tệp dùng chung. Không phụ thuộc mạng |
| Phiên bản tự khai khác phiên bản vừa cài | Hỏng | Gói dán nhầm số. Không quay về thì Agent cài đi cài lại mãi |
| Server đóng phiên với `PROTOCOL_ERROR`, hoặc từ chối một lô bằng `INVALID_BATCH` mà trước khi nâng chưa bị | Hỏng | Bản mới nói sai giao thức |
| 10 phút liền không ở trong phiên dù nối TCP được, và server không trả `SERVER_UNAVAILABLE` hay `SERVER_SHUTDOWN` | Chưa chắc | Bản mới có thể hỏng TLS hay phần phiên; cũng có thể chứng chỉ của Gateway vừa hết hạn |
| Máy bật tổng cộng 2 giờ mà không ở trong phiên, vì bất kỳ lý do gì | Chưa chắc | Bản mới có thể hỏng DNS, proxy, bộ lọc mạng, hoặc thôi nối lại; cũng có thể Máy đang ở ngoài văn phòng |
| Đã ở trong phiên đủ 10 phút mà điều 4 chưa đạt | Chưa chắc | Bản mới có thể hỏng phần tự nâng cấp; cũng có thể Agent Management vừa dừng, hoặc đĩa đầy |

Hai dòng "không ở trong phiên" đếm từ lúc bắt đầu chạy thử, và **đếm lại từ đầu mỗi khi rời một phiên**, nên bản mất phiên rồi không nối lại được cũng quay về. Bộ khởi động tự đếm theo tin "đang trong phiên" của bản mới; tiến trình đứng im mà không tắt thì cũng hết 2 giờ như vậy.

- **Hỏng:** ghi phiên bản vào danh sách đã lỗi và khai `FAILED`, `START_FAILED` ở `Hello` kế tiếp.
- **Chưa chắc:** từ trên Máy không phân biệt được bản mới hỏng với server hay mạng đang hỏng, nên một lần chưa đủ để kết luận. Agent về ngăn cũ, giữ gói đã tải, việc thành `WAITING`. Bản cũ nối được thì làm lại từ mục 8.3 bước 1 và chạy thử lần nữa. Lần thứ hai vẫn vậy thì coi là hỏng. Số lần này đếm riêng cho mỗi cặp phiên bản và `retry_at`. **Đã chốt** (người dùng, 30/12/2026, Q36) việc tự thử lại; số lần và 10 phút chạy thử là điểm tự duyệt (Đ10).

**Đã chốt** (tự duyệt, 30/12/2026), những chỗ bảng trên chưa nói:

- Bộ khởi động xét số lần khởi động lúc bật, trước khi tăng nó. Vì vậy bản mới sập ba lần, và lần bật thứ tư chạy bản cũ.
- `SEQ_CONFLICT` và `UNSUPPORTED_VERSION` cho một lô cũng tính như `INVALID_BATCH`: gửi lại y hệt thì không bao giờ qua. Có hai ngoại lệ, vì Gateway cũ trả lời một bản tốt đúng như vậy: các luồng mà Agent vốn giữ lại tới phiên sau khi gặp `UNSUPPORTED_VERSION`, và luồng `STATUS` bị `UNSUPPORTED_VERSION`.
- Lô bị từ chối lúc chạy thử thì không ghi "luồng đã dừng" vào tệp dùng chung. Ghi thì bản cũ quay về cũng không gửi được luồng đó nữa.
- Số phút trong phiên chỉ vào sổ khi dừng sạch, vì lần chạy bị sập không được cộng. Số phút ngoài phiên vào sổ mỗi phút.
- Chỉ kết luận "điều 4 chưa đạt" khi chính tiến trình này đã ở trong phiên đủ 1 phút. Không có luật này thì Máy tắt lúc còn thiếu vài giây, bật lại, đủ 10 phút ngay lúc vào phiên và quay về trước khi đích kịp tới.
- Không đọc được chính ngăn vừa cài thì quay về ngay, coi là hỏng.

Bản phát hành đầu tiên cho nâng cấp phải tự có phần này; Agent chưa có thì cài tay (nhu cầu 31).

### 8.5 `agent-sim`

- Phiên bản đọc từ ngăn đang dùng; ngăn đầu tiên lấy từ `EDR_AGENT_SIM_VERSION`, mặc định `1.0.0`, thay hằng số `0.0.0-sim`.
- Ngăn là hai thư mục cạnh hàng đợi. `active` và sổ chạy thử như mục 8.1.
- "Khởi động lại" là đóng phiên, bỏ mọi trạng thái trong bộ nhớ rồi nạp lại từ đĩa, trong cùng tiến trình. Phần đóng vai bộ khởi động chạy trước, chỉ đọc và ghi hai tệp đó.
- Gói lab chứa `behavior.json`: `ok`; `crash` (tắt mỗi lần khởi động); `hang` (không bao giờ báo đã đọc xong); `late_crash` (tắt mỗi lần, một phút sau `HelloResult`); `silent` (chuyển ngăn xong thì không nối lại); `late_silent` (một phút sau `HelloResult` thì bỏ phiên và không nối lại, tiến trình vẫn sống); `no_upgrade` (chạy tốt nhưng không khai mục 5). Nhờ vậy bản lỗi là một gói ký thật, không phải công tắc trong `agent-sim`. Gói không có tệp này thì chạy như `ok`. Trường `version` tuỳ chọn là phiên bản chương trình tự khai, cho ca gói dán nhầm số (ca 19b).

**Đã chốt** (tự duyệt, 30/12/2026), những chỗ mục 8.1–8.4 chưa nói:

- Mọi tệp của mục 8.1, hai ngăn và phần đã tải nằm trong thư mục `<tệp trạng thái>-upgrade`, nên nhiều Máy giả lập dùng chung một volume mà không lẫn nhau. Gỡ Agent thì xoá thư mục này trước tệp trạng thái. Lệnh `upgrade-state` in ngăn đang dùng và việc đang dở.
- Bị từ chối thì việc trong tệp tiến độ về `WAITING`; không có trả lời thì giữ nguyên, vì server có thể đã ghi. Chờ để hỏi lại (mục 7.1) không phải là lỡ giờ bắt đầu, nên không chọn giờ mới. Lỡ giờ thì chọn lại trong khoảng ngắn hơn giữa 5 phút và `jitter_seconds`.
- Đang tải mà phiên đứt thì lượt tải dừng theo. Phiên sau Agent hỏi lại rồi tải tiếp phần còn thiếu.
- Giấy phép cài hết hạn mà chưa chuyển ngăn thì không tính là một lần cài dở.
- Tệp tiến độ hỏng thì bắt đầu lại như Máy chưa từng nhận đích; server xử lý ca này ở mục 7.3. Ghi tệp không được thì giữ kết luận `STORAGE` trong bộ nhớ, xoá phần đã tải, và thử ghi lại mỗi phút.
- Chương trình tự tắt (`crash`, `late_crash`) thì lệnh `session` thoát với mã 3. Bật lại là việc của bên gọi, như bộ quản lý dịch vụ trên Máy thật.
- `EDR_AGENT_SIM_TRIAL_PERIOD` rút ngắn 10 phút của điều 5 ở mục 8.4, để `lab-smoke` không dài thêm 10 phút mỗi lần nâng. Các mốc khác của mục 8.4 không đổi được. Agent thật không có biến này.
- Lệnh `session` thoát vì được bảo dừng, vì server đóng phiên và không cho nối lại, hay vì một lỗi gRPC do mạng hoặc server, thì vẫn là dừng sạch. Bên canh lần chạy thử đã tính các lỗi đó theo thời gian không ở trong phiên.
- Lúc chạy thử, `agent-sim` mở tệp trạng thái mà không chạy migration. Khuôn trên đĩa khác khuôn nó ghi được thì nó đứng yên, và bộ khởi động quay về sau 2 phút như với bản treo.

## 9. Im lặng, tự ngừng, chạy tiếp, thử lại

Một vòng quét trong Agent Management chạy mỗi 15 giây trên mọi bản đang chạy, lần lượt: sửa các mốc nằm ở tương lai (mục 10), tính Máy im lặng, ngừng, gửi cảnh báo. Việc này lỗi không chặn việc sau. Trước bốn việc đó, vòng quét làm nốt khoá của một lần khôi phục nếu còn thiếu (mục 10.1); chưa làm xong thì vòng này bỏ hai việc tính im lặng và ngừng, vì các số đang đếm là của bản sao. Sau bốn việc đó nó cập nhật số đo, và mỗi ngày một lần thì dọn (mục 9.5).

**Đã chốt** (tự duyệt, 30/12/2026): 30 phút ở mục 9.1 chỉ đếm lại khi việc làm nốt khoá hay việc tính im lặng lỗi. Sửa mốc giờ, tự ngừng, gửi cảnh báo, số đo hay dọn mà lỗi thì không, nên Redpanda dừng cả ngày không làm Máy im lặng thôi bị tính. Việc sửa mốc lỗi không nói gì về việc Agent có nối được server hay không, và dòng còn mốc ở tương lai thì việc tính im lặng không chọn, tức lệch về phía không ghi Lỗi.

### 9.1 Máy im lặng

Dòng `restarting` quá 30 phút kể từ lần được phép gần nhất thì thành `failed`, lý do `silent`, nhưng chỉ khi chắc rằng lỗi không ở **phía server** (Đ4).

**Server vẫn chạy.** Mỗi vòng quét kiểm hai điều. Cả hai phải đúng liên tục 30 phút mới bắt đầu tính im lặng; một vòng sai, hay khởi động lại, là đếm lại từ đầu:

- chính bản Agent Management này đã trả lời **thành công** một `ListRevokedCertificates` của Gateway trong 2 phút qua. Gateway hỏi mỗi 10 giây và câu trả lời phải đọc PostgreSQL, nên nó cho thấy cả ba bên đang chạy;
- các câu của vòng quét chạy được, và giờ PostgreSQL ở vòng này lệch vòng trước không quá 2 phút, về phía nào cũng vậy. Xa hơn nghĩa là máy chủ vừa ngủ, hoặc đồng hồ vừa nhảy. Mỗi vòng có hạn 30 giây; quá hạn là một vòng sai.

**Máy khác vẫn nối mới vào được.** Chứng chỉ của Gateway hết hạn, hay tường lửa chặn kết nối mới, thì các phiên cũ vẫn online mà Máy đang khởi động lại không vào được. Vì vậy phải có một phiên mở **sau `reported_at` ít nhất 10 phút** (hết hạn giấy phép cài, Máy này đáng lẽ đang nối lại) và **cách đây ít nhất 10 phút** (Agent nghỉ dài nhất 5 phút giữa hai đợt nối lại, theo [06.1](01-giao-tiep-agent-server.md), nên nó đã kịp thử). Chỉ đòi "có phiên mở sau `reported_at`" thì chưa đủ: lúc cả nhóm đang nâng, luôn có Máy khác vừa lên được ngay trước khi đường nối hỏng.

Không có phiên nào như vậy thì đợi tới **2 giờ** rồi vẫn tính là lỗi: một bản làm im mọi Máy lúc nửa đêm trông giống hệt đường mạng đứt, và ngừng nhầm chỉ tốn một lần bấm **Cho chạy tiếp**, còn không ngừng thì Máy bật sáng hôm sau cũng hỏng theo. **Đã chốt** (người dùng, 30/12/2026, Q38).

Có hai bản Agent Management thì bản nào được Gateway hỏi sẽ làm. Người vận hành đặt chu kỳ hỏi của Gateway quá 2 phút thì việc này không chạy và Máy ở lại "Chờ khởi động lại"; số đo `…_upgrade_silence_watch_seconds` ở mục 17 cho thấy điều đó.

Mạng của một chi nhánh đứt trong lúc nhiều Máy ở đó đang khởi động lại thì vẫn bị tính là lỗi và có thể ngừng nhầm. Chấp nhận: nối lại thì từng Máy được sửa, Administrator cho chạy tiếp.

Máy đã khai đúng phiên bản mới mà dòng chưa đổi (phiên mở qua bản Agent Management cũ lúc đang lùi) thì ghi `upgraded`, và đếm như mọi lần lên được.

```sql
UPDATE agent_upgrade u
SET state = CASE WHEN late.done THEN 'upgraded' ELSE 'failed' END,
    reason = CASE WHEN late.done THEN NULL ELSE 'silent' END,
    detail = NULL, -- Không có lời giải thích nào từ Agent.
    counted = true, -- Server đã cho phép lần này. Chỉ đếm lỗi mà không đếm lần lên được thì một bản tốt bị ngừng nhầm.
    finished_at = statement_timestamp(), changed_at = statement_timestamp()
FROM (SELECT q.agent_id, q.version, a.agent_version = q.version AS done -- Bản cài đã khai đúng phiên bản này chưa.
      FROM agent_upgrade q JOIN agent a ON a.agent_id = q.agent_id
      WHERE q.state = 'restarting' AND q.reported_at < statement_timestamp() - interval '30 minutes'
        AND (a.agent_version = q.version -- Đã lên rồi, chỉ là dòng chưa đổi: không phải đợi gì thêm.
             OR q.reported_at < statement_timestamp() - interval '2 hours' -- Không biết chắc cũng không đợi quá 2 giờ.
             -- Phiên hiện hành mở gần nhất, không kể 10 phút cuối. Mọi giờ ở đây đều do PostgreSQL ghi.
             OR q.reported_at + interval '10 minutes' <= (SELECT max(s.opened_at) FROM agent_session s
               WHERE s.is_current AND s.opened_at <= statement_timestamp() - interval '10 minutes'))
      ORDER BY q.reported_at LIMIT 500 -- Phần còn lại để vòng sau, 15 giây nữa.
      FOR UPDATE OF q SKIP LOCKED) AS late -- Agent đang mở phiên giữ dòng này thì bỏ qua: nó không im lặng.
WHERE u.agent_id = late.agent_id AND u.version = late.version
RETURNING u.state; -- Để đếm upgrade_results_total.
```

### 9.2 Ngừng

Trong một giao dịch, câu đầu là `SELECT pg_advisory_xact_lock($1)` với một hằng số dùng chung với **Cho chạy tiếp**, câu sau mới đếm. Thiếu khoá này thì một vòng quét đã đếm xong trước lúc Administrator bấm chạy tiếp có thể ngừng lại ngay sau đó bằng con số cũ.

```sql
INSERT INTO agent_version_halt (version, failed, tried)
SELECT r.version, r.failed, r.tried
FROM (
  SELECT u.version, count(*) FILTER (WHERE u.state = 'failed') AS failed, count(*) AS tried
  FROM agent_upgrade u
  JOIN agent a ON a.agent_id = u.agent_id AND a.lifecycle IN ('active', 'lost') -- Mỗi Máy chỉ có một bản cài hiện hành.
  WHERE u.finished_at > statement_timestamp() - interval '24 hours' -- Chỉ upgraded và failed có finished_at.
    AND u.counted -- Bỏ lỗi cũ Agent nhắc lại, bản cài tay, và mọi kết quả trước lần cho chạy tiếp gần nhất (mục 5).
  GROUP BY u.version
) AS r
WHERE r.failed >= 5 AND r.failed * 5 > r.tried -- Từ 5 Máy và quá 20% (Q20).
  AND EXISTS (SELECT 1 FROM agent_group_version_target t JOIN agent_group g ON g.group_id = t.group_id
              WHERE t.target = r.version AND g.deleted_at IS NULL) -- Không còn là đích thì không có gì để ngừng.
ON CONFLICT (version) WHERE resumed_at IS NULL DO NOTHING -- Đang ngừng rồi: không thêm dòng, không thêm cảnh báo.
RETURNING halt_id, version, failed, tried;
```

Mỗi dòng trả về có một dòng kiểm toán `agent_version.halt` trong cùng giao dịch. Commit xong thì phát `POLICY_CHANGED` cho tối đa 1.000 Agent đang online có đích là phiên bản đó; số còn lại được bù khi Gateway đối soát phiên mỗi 60 giây. Dù thông báo nào bị mất, từ lúc commit server đã trả `proceed = false`.

Năm Agent bị chiếm có thể báo lỗi giả để chặn một phiên bản. Chấp nhận: hậu quả là một cảnh báo và Administrator mở lại, còn bỏ qua lỗi thật thì hỏng cả tổ chức.

Máy đã được phép cài trong 10 phút trước đó thì đi tới cùng (mục 8.3). Kết quả của chúng vẫn được ghi nhưng không sinh thêm cảnh báo.

**Cảnh báo.** Dòng có `alert_published_at` trống là một cảnh báo chờ gửi. Bộ gửi khoá dòng bằng `FOR UPDATE SKIP LOCKED`, ghi `alert.raw`, đợi broker xác nhận rồi điền cột. Dừng giữa hai bước thì gửi lại với cùng `occurrence_id` là `halt_id`, Alert Management bỏ trùng. Không dùng `agent_alert_outbox` vì bảng đó buộc có Máy, và bản Agent Management cũ gặp dòng không có Máy thì kẹt cả hàng.

Cảnh báo loại `agent.upgrade_halted`, tên "Phiên bản Agent bị ngừng vì nhiều Máy lỗi", mô tả "Từ 5 Máy và hơn 20% số Máy đã thử bị lỗi trong 24 giờ, nên server không đưa phiên bản này xuống nữa. Các Máy lỗi vẫn chạy bản cũ, trừ Máy không nối lại. Mở trang Gói cập nhật để xem lý do của từng Máy rồi mới cho chạy tiếp." Mức Cao, điểm 70, thực thể `edr.agent_version` có giá trị `1.1.0 (ngừng 2027-01-15 16:40 UTC)` lấy từ `halted_at`, không gắn Máy. Phải có giờ: Alert Management gộp cảnh báo cùng luật, cùng thực thể trong 24 giờ, nên lần ngừng thứ hai trong ngày sẽ nhập vào cảnh báo mà SOC đã đóng. Rule ID cố định của nó vào `GlobalRuleIDs()` để tài khoản chỉ có phạm vi một nhóm cũng thấy.

### 9.3 Cho chạy tiếp

`ResumeAgentVersion(version, halt_id)`: lấy khoá ở mục 9.2, điền `resumed_at` cho đúng `halt_id` còn mở, đặt `counted = false` cho mọi dòng `agent_upgrade` của phiên bản đó, ghi kiểm toán, commit rồi phát `POLICY_CHANGED` như lúc ngừng. `halt_id` không còn mở thì trả `VERSION_NOT_HALTED`: hai Administrator cùng bấm, hoặc trang đã cũ và đang có lần ngừng khác, thì người sau không mở nhầm.

Nội dung trở lại như trước khi ngừng. Agent đã bỏ lịch nên chọn giờ ngẫu nhiên mới, không dội vào cùng lúc. Agent đã lỗi vẫn nhớ là đã lỗi (Đ6). Máy bị tính im lặng thì có thể không nhớ gì, nhưng `counted` vừa bị xoá nên server chặn nó tới khi có người bấm Thử lại (mục 7.2). Trong đó có cả Máy chỉ tắt giữa chừng; chấp nhận, vì server không phân biệt được hai ca.

### 9.4 Thử lại một Máy

`RetryUpgrade(machine_id, agent_id, version)`: khoá dòng, đòi trạng thái `failed`, hoặc `waiting` khi phiên bản đang ngừng (bấm Thử lại rồi phiên bản mới bị ngừng thì dấu đó hết tác dụng), và phiên bản vẫn là đích còn trong danh mục. Không đạt thì `UPGRADE_NOT_FAILED` hoặc `AGENT_VERSION_UNAVAILABLE`. Đặt `retry_at` là giờ PostgreSQL cắt tới mili giây, và lớn hơn cả giá trị cũ lẫn `halted_at` đang mở ít nhất 1 ms, phòng khi đồng hồ PostgreSQL vừa lùi; ghi `retry_content`; về `waiting`; xoá `finished_at` và `counted` nên lần lỗi cũ không còn bị đếm. Ghi kiểm toán rồi phát `POLICY_CHANGED` cho đúng Agent đó.

Chỉ nội dung của Agent này đổi, nên Máy khác không nhận gì mới. Thử lại được cả khi phiên bản đang ngừng (Đ5), vì `retry_at` mới muộn hơn `halted_at`.

**Đã chốt** (tự duyệt, 30/12/2026):

- `failed` và `waiting` ở đây là trạng thái **hiện trên trang** (mục 5.2), và nút dùng chung một câu với phép kiểm lúc bấm. Máy đã ở đích, cao hơn đích hay chưa hỗ trợ thì không thử lại được, dù bảng còn dòng `failed` cũ.
- `waiting` chỉ được nhận khi việc ngừng đang chặn chính Máy đó. Hai người cùng bấm thì người sau nhận `UPGRADE_NOT_FAILED`, và Máy chỉ có một lần thử mới.
- Máy ngoài phạm vi, không có, hay bản cài đã kết thúc thì đều trả `NOT_FOUND`, để người bấm không biết được Máy nào có thật.

### 9.5 Dọn

Mỗi ngày xoá dòng `agent_upgrade` đổi lần cuối quá 365 ngày mà phiên bản không phải đích của nhóm chứa Agent, và dòng `agent_version_halt` đã chạy tiếp, dòng `agent_upgrade_lock` đã mở, quá 365 ngày. Dòng `agent_group_policy_agent_version` xoá cùng phiên bản policy của nó, trừ dòng `agent_version_rev` đang trỏ tới, như hai danh sách.

## 10. Hạ phiên bản và khôi phục database

Hạ phiên bản chỉ xảy ra khi **cả hai** bên đồng ý.

**Server** gửi dấu xác nhận khi nó áp dụng cho Agent này (mục 4.2), và chỉ trả `proceed` khi còn đúng như vậy.

**Agent** hạ khi mọi điều sau đều đúng, với `c` là nội dung đang có:

- `c.downgrade_confirmed_at` lớn hơn `used_confirm_at`: dấu này chưa dùng;
- `c.downgrade_confirmed_at` không nhỏ hơn `seen_at` (đã tính cả `c.decided_at`): không có quyết định nào mới hơn dấu này.

**Khôi phục.** Lệnh `command restored` chạy khi dịch vụ còn dừng ([LLD 9.3](09-03-gui-xuong-agent.md)). Nó làm thêm bốn việc trong cùng giao dịch:

- khoá mọi việc nâng cấp (mục 10.1);
- xoá mọi `downgrade_confirmed_at`. Xoá thẳng thay vì so giờ, vì máy chủ mới có thể có đồng hồ khác. Có khoá rồi vẫn phải xoá: mở khoá là đồng ý với các đích, không phải xác nhận hạ;
- đưa mọi dòng `downloading`, `restarting`, `upgraded` về `waiting`. Hai trạng thái đầu thì để Máy đang tắt không bị tính im lặng oan. `upgraded` thì vì bản sao không biết Máy đã bị hạ sau đó: để nguyên thì mục 7.3 bước 3 tưởng đĩa của Máy bị trả về và ghi Lỗi. Máy vẫn chạy bản đó thì thành `upgraded` lại ở phiên kế tiếp, không đếm; trang không đổi, vì "Đã lên" xét theo bản đang chạy (mục 5.2);
- đặt `counted = false` cho mọi dòng, vì bản sao thiếu các Máy đã lên sau đó nên tỉ lệ lỗi trong nó không còn đúng.

| Tình huống | Kết quả |
| --- | --- |
| Xác nhận hạ "Kế toán" về 1.0.0 | Máy của nhóm đó và nhóm con lấy đích từ nó thì hạ. Nhóm khác không đổi |
| Chuyển Máy chạy 1.1.0 vào nhóm có đích 1.0.0 đã xác nhận từ trước | Server không gửi dấu, vì `group_changed_at` muộn hơn. "Cao hơn đích" |
| Dời cả nhóm sang nhóm cha có đích thấp hơn | Đích đổi nên dấu bị xoá. "Cao hơn đích" |
| Đã hạ, rồi có người cài tay 1.1.0 | Agent đã dùng dấu đó. `HELD`, "Cao hơn đích" |
| Khôi phục database về lúc đích là 1.0.0, có chạy lệnh `restored` | Không còn dấu nào. "Cao hơn đích", cả sau khi mở khoá |
| Như trên nhưng quên chạy lệnh, và bản sao có dấu xác nhận cũ | Agent đã thấy một quyết định muộn hơn, kể cả "Giữ nguyên" hay một đích đang ngừng, thì `HELD`. Agent tắt suốt từ lúc xác nhận nên chưa thấy quyết định nào sau đó thì **vẫn hạ**: chỉ lệnh `restored` chặn được |
| Khôi phục lúc một lần hạ đang dở | Máy chưa hạ thì dừng lại, hiện "Cao hơn đích"; Administrator xác nhận lại rồi mở khoá |
| Khôi phục về lúc đích còn là 1.1.0, có chạy lệnh `restored` | Máy đã hạ giữ 1.0.0 trong lúc khoá. Mở khoá mà chưa sửa đích thì lên lại 1.1.0 |
| Như trên nhưng quên chạy lệnh | Máy đã lên trước lúc sao lưu rồi mới bị hạ thì thành Lỗi lúc nối lại; bấm Thử lại thì lên |
| Đĩa của Máy về bản 1.1.0 sau mỗi lần bật, nhóm đã xác nhận hạ về 1.0.0 | Mỗi lần bật Máy lại hạ một lần, vì đĩa đó chưa ghi là đã dùng dấu xác nhận. Chấp nhận: ghi Lỗi thì Máy ở lại đúng bản mà Administrator muốn bỏ. Muốn hết thì thay đĩa gốc. Đĩa gốc chưa có tệp tiến độ thì Máy không hạ (mục 8.1), hiện "Cao hơn đích" |

**Đồng hồ.** Mọi giờ ở đây do PostgreSQL ghi và so, cắt tới mili giây. Đồng hồ sai thì chỉ được dẫn tới **không hạ**:

- Dấu nằm ở tương lai thì câu ở mục 4.2 chưa dùng. Mốc nào quá 5 phút ở tương lai thì phải sửa, không để nó tự có hiệu lực khi giờ thật tới nơi. Xét **từng mốc một**, không đợi mốc khác cũng sai:
  - `downgrade_confirmed_at`: xoá;
  - `decided_at`: kéo về hiện tại, **kể cả khi không có dấu xác nhận**. Để nguyên thì lần xác nhận kế tiếp lấy giờ theo nó (mục 4.1), thành một dấu ở tương lai, và vòng quét xoá dấu đó trong 15 giây mà Administrator không biết;
  - `group_changed_at`: kéo về `GREATEST(giờ hiện tại, dấu còn lại của nhóm)`. Để nguyên thì Máy đó không nhận lần xác nhận nào cho tới khi giờ thật đuổi kịp. Máy đăng ký bởi bản chưa có cột này thì xét `enrolled_at`, vì câu ở mục 4.2 dùng mốc đó thay;
  - `reported_at`, `finished_at`, `changed_at` của `agent_upgrade`: kéo về hiện tại, vì mục 5.2, 7.3 và 9 so chúng với các mốc trên.
- Việc sửa đó chạy trong giao dịch đang giữ khoá cây nhóm, ở ba nơi: vòng quét (chỉ lấy khoá khi thấy có mốc cần sửa), lần tính lại lúc khởi động, và mọi thao tác trên cây nhóm trước khi ghi. "Giờ hiện tại" ở đây là một giá trị `now()` chung cho cả giao dịch, cắt tới mili giây. Nhờ vậy các mốc từng cùng ở tương lai thì bằng nhau sau khi sửa, và mục 7.3 bước 3 so "muộn hơn" nên không ghi Lỗi oan.
- Agent không kéo `seen_at` và `used_confirm_at` theo đồng hồ nào cả. Đồng hồ PostgreSQL từng chạy trước một ngày rồi được chỉnh lại thì Máy nào đã thấy mốc đó sẽ không hạ trong một ngày. Cần gấp thì cài tay.
- Khôi phục sang máy chủ có đồng hồ chậm hơn thì `retry_at` mới có thể không lớn hơn dấu Agent đang nhớ, và lần bấm Thử lại đó không có tác dụng. Chấp nhận: bấm lại sau là được. Server không lấy `retry_at` từ Agent (mục 7.2).

**Khôi phục về lúc đích còn cao hơn** là chiều ngược lại. Hôm qua đích là 1.1.0, 17 Máy đã lên, rồi sao lưu; hôm nay hạ về 1.0.0 rồi khôi phục. Đích lại là 1.1.0. Không có khoá thì 17 Máy nối lại, xin tải rồi lên lại bản vừa bị bỏ. Có khoá thì chúng đứng yên, và hộp mở khoá cho Administrator thấy trước con số 17.

Lần khôi phục cũng làm mất các lần ngừng sau bản sao. Agent lỗi khai lại lỗi ở `Hello` nên trang có lại danh sách và nút Thử lại, nhưng các lỗi đó cũng không được đếm, cùng lý do như trên. Hộp mở khoá ghi số Máy đã lỗi của từng đích, nên Administrator nhận ra bản hỏng trước khi mở; mở nhầm thì bản đó lại bị ngừng sau 5 Máy lỗi mới.

### 10.1 Khoá nâng cấp sau khi khôi phục database

**Đã chốt** (người dùng, 30/12/2026, Q37): sau khi khôi phục database, mọi việc nâng cấp Agent bị khoá tới khi Administrator xác nhận. Cách làm dưới đây: **Đã chốt** (tự duyệt, 30/12/2026, Đ12).

Bản sao mang theo đích, nhóm của Máy và các lần ngừng của lúc sao lưu. Mọi quyết định sau đó đã mất, nên server không biết đích đang ghi có còn đúng ý ai không. Người biết là Administrator.

**Khoá.** `command restored` xoá dòng `agent_upgrade_lock` chưa mở nếu bản sao có sẵn, rồi thêm dòng mới. `lock_id` luôn là số mới, nên trang mở từ trước lần khôi phục này không mở được khoá. Khoá cả khi chưa nhóm nào có đích, để luật không phụ thuộc bản sao có gì. Lệnh vốn đã ghi một dòng `agent_restore_mark`; nay nó đặt `upgrades_locked = true` cho dòng đó và mọi dòng cũ, nghĩa là các lần khôi phục này đã được khoá. Lệnh in thêm một dòng nhắc người vận hành báo Administrator mở trang Gói cập nhật.

Chỗ chặn duy nhất là `allow.blocked` ở mục 4.2. Gửi policy và trả lời Agent đều đọc nó, nên không có đường nào đi vòng.

| Việc, trong lúc khoá | Kết quả |
| --- | --- |
| Agent nhận nội dung mục này | `version` rỗng, vẫn có `decided_at`. Agent bỏ lịch, giữ phần đã tải |
| Agent xin tải hay xin cài, để nâng hoặc hạ, kể cả sau khi bấm Thử lại, và Agent chưa nhận nội dung mới | `proceed = false` |
| Đặt đích, "Giữ nguyên", xác nhận hạ, quay về phiên bản policy, Cho chạy tiếp, Thử lại | Làm được, ghi như thường, chưa Máy nào đi. Phải cho làm: đó là cách sửa đích sai trước khi mở |
| Máy đã được phép cài trước khi dịch vụ dừng | Làm nốt (mục 8.3), vì không ai gọi lại được nó. Kết quả ghi như thường: "Đã lên", hoặc quay về và Lỗi |
| Máy đang chạy thử bản mới | Chốt hay quay về như mục 8.4. Server vẫn gửi nội dung mục 5, nên điều 4 vẫn đạt. Quay về vì chưa chắc thì đợi mở khoá mới thử lần hai |
| Tính Máy im lặng, tự ngừng | Vẫn chạy |
| Nhập, xoá gói; các mục policy khác; bộ nhận diện | Không đổi |

**Mở khoá.** `UnlockAgentUpgrades(lock_id, targets_digest)` đòi `packages.write` và phạm vi toàn bộ, như Cho chạy tiếp, vì một lần bấm có hiệu lực với mọi nhóm. Muốn để riêng một nhóm lại thì đặt "Giữ nguyên bản đang chạy" cho nhóm đó trước. Không có hạn tự mở. Trong một giao dịch:

1. Khoá cây nhóm, rồi lấy khoá của tự ngừng (mục 9.2); không chỗ nào lấy theo chiều ngược lại. Các câu sau mới đọc, nên từ đây không ai đổi được đích, xác nhận hạ hay việc ngừng.
2. `lock_id` không phải của dòng chưa mở: `UPGRADES_NOT_LOCKED`. Hai người cùng bấm thì người sau nhận mã này.
3. Tính lại `targets_digest` bằng câu dưới. Khác với số gửi lên: `UPGRADE_TARGETS_CHANGED`, trang tải lại hộp. Thiếu bước này thì người bấm đồng ý với một bộ đích họ chưa thấy: `quantri` đang đọc "chưa nhóm nào có đích", người khác vừa đặt 1.1.0 cho cả tổ chức và còn định chừa một nhóm lại, và lần bấm của `quantri` đưa cả nhóm đó lên.
4. Đếm các số ở bảng dưới, điền `released_at`, `released_by`, `released_by_name`, ghi kiểm toán.

Commit xong thì phát `POLICY_CHANGED` cho Agent có đích như lúc Cho chạy tiếp. Agent chọn giờ ngẫu nhiên mới, trừ Máy đã bấm Thử lại thì đi ngay.

```sql
-- Chuỗi băm của mọi điều sẽ có hiệu lực khi mở khoá. Lúc cho xem và lúc mở dùng cùng câu này.
SELECT sha256(convert_to(COALESCE(string_agg(
    concat_ws('|', t.group_id, t.target, encode(t.downgrade_content, 'hex'), -- Nhóm nào, về bản nào, có xác nhận hạ nào.
      c.version IS NOT NULL, COALESCE(h.halt_id::text, '')), -- Gói vừa trở lại kho, hay phiên bản vừa được chạy tiếp, thì cũng là đổi.
    E'\n' ORDER BY t.group_id), ''), 'UTF8')) AS targets_digest
FROM agent_group_version_target t
JOIN agent_group g ON g.group_id = t.group_id AND g.deleted_at IS NULL
LEFT JOIN package_catalog c ON c.kind = 'agent' AND c.version = t.target
LEFT JOIN agent_version_halt h ON h.version = t.target AND h.resumed_at IS NULL
WHERE t.target IS NOT NULL;
```

Chuỗi băm không gồm số Máy, vì số đó tự đổi khi Máy nối lại. Chuyển một Máy hay bấm Thử lại một Máy cũng không làm nó đổi: mỗi việc đó là một quyết định riêng, và làm ngay sau khi mở thì kết quả cũng vậy.

**Xem trước khi mở.** `ListAgentVersions` trả thêm `targets_digest`, và cho từng phiên bản đang là đích: các nhóm tự đặt nó và bốn số Máy. Chỉ người mở được khoá mới nhận phần này. Dòng khoá, danh sách đích, các số và chuỗi băm đọc trong cùng một ảnh chụp (`readSnapshot`, đã có trong `group_tree.go`). Đọc bằng hai giao dịch thì một đích vừa đặt ở giữa nằm trong chuỗi băm mà không nằm trong danh sách, và người bấm mở một đích hộp chưa cho xem.

| Số | Máy nào được đếm |
| --- | --- |
| Sẽ nâng cấp | Agent hỗ trợ (mục 4.3), đã nối lại từ lúc khoá, bản đang chạy thấp hơn đích, `allow.blocked` là `restore_locked`, dòng không phải `failed` đang chặn (mục 7.2) |
| Sẽ hạ | Như trên, nhưng bản đang chạy cao hơn đích và xác nhận hạ áp dụng cho Máy đó. Khác 0 chỉ khi có người xác nhận hạ sau lần khôi phục |
| Chưa nối lại | Phiên hiện hành không có, hoặc `opened_at` không nằm giữa `locked_at` và `statement_timestamp()`. Chưa biết Máy đang chạy bản nào, vì `agent_version` còn là của bản sao |
| Đã lỗi | Dòng của đích này đang là `failed`, từ bản sao hoặc do Máy khai lại. Các lần ngừng sau bản sao đã mất, nên đây là chỗ nhận ra một bản hỏng |

Agent chưa hỗ trợ thì không so phiên bản: `agent_version` của nó có thể không phải ba số, và ép kiểu sẽ làm hỏng cả giao dịch mở khoá.

Có số thứ ba vì đúng lúc cần nhất thì hai số đầu sai: 17 Máy đã hạ về 1.0.0 mà bản sao vẫn ghi 1.1.0, nên trước khi chúng nối lại, trang sẽ nói là không Máy nào nâng cấp. Số này chỉ để xem: không phải đợi nó về 0 mới mở được, vì có Máy không bao giờ bật lại; đồng hồ sai cũng chỉ làm sai con số.

**Khôi phục trong lúc Agent Management đang là bản cũ.** `command restored` của bản cũ không biết khoá này, chỉ ghi `agent_restore_mark`, và cột `upgrades_locked` của dòng đó lấy giá trị mặc định là `false`. Từ lúc bản mới chạy lại, câu ở mục 4.2 thấy dòng đó và chặn ngay. Bản mới làm nốt bốn việc của mục 10 rồi đặt `upgrades_locked = true`:

- Lúc khởi động, ngay sau lượt sửa cây (`RepairGroupTree`) và trước khi mở cổng. Đây là một giao dịch riêng: chung giao dịch thì bước này lỗi sẽ huỷ luôn việc sửa cây, mà việc đó chỉ được làm lại ở lần khởi động sau.
- Giao dịch lấy khoá cây nhóm rồi mới tìm dấu chưa khoá. Hai bản cùng khởi động thì bản sau không thấy dấu nào, nên không thay `lock_id`.
- `locked_at` lấy `restored_at` của dấu mới nhất, không lấy giờ làm nốt. Gateway không khởi động lại theo Agent Management, nên lấy giờ làm nốt thì mọi Máy đã nối lại từ lâu bị ghi là chưa nối lại.
- Bước này lỗi thì dịch vụ vẫn chạy, và vòng quét ở mục 9 làm lại trước mọi việc khác. Trong lúc chờ, không Máy nào đi vì mục 4.2 vẫn chặn. Trang chưa có dải báo vì chưa có dòng khoá; `edr_agent_management_agent_upgrades_locked` đã bằng 1 và nhật ký có cảnh báo. Xác nhận hạ bấm trong lúc chờ cũng bị xoá, phải bấm lại. Bản sao có sẵn một dòng khoá chưa mở thì trang cũng không hiện nó và `UnlockAgentUpgrades` trả `UPGRADES_NOT_LOCKED`, vì `lock_id` đó sắp được thay (**Đã chốt**, tự duyệt, 30/12/2026).

**Quên chạy lệnh.** Không có dấu nào nên không có khoá, và các dòng "quên chạy lệnh" ở bảng trên là kết quả. Nhớ ra thì dừng cả bốn dịch vụ như lúc khôi phục ([LLD 9.3 mục 10.3](09-03-gui-xuong-agent.md#103-khôi-phục-database)) rồi chạy `command restored keep`: từ lúc đó mọi thứ như trên, còn Máy đã đổi bản thì giữ bản đó. Phải dừng cả Gateway để Máy mở phiên mới, nếu không thì hộp mở khoá ghi mọi Máy là chưa nối lại. Dùng `keep`, vì `cancel` huỷ cả các lệnh quét tạo sau lần khôi phục. Lệnh báo lỗi thì không có gì đổi, và `scripts/lab-restore.sh` dừng trước khi mở dịch vụ.

**Không gồm bộ nhận diện mã độc.** Q37 chỉ nói nâng cấp Agent, và chặn cả bộ nhận diện thì Máy thiếu bản mới trong lúc chờ người bấm. Bộ nhận diện vì vậy không dùng chung khoá này. Nó có cách riêng: bản đang thử bị giữ lại, bản đang phát hành tạm dừng, và không Máy nào lùi theo database ([06.20 mục 27.3](20-update-service.md#273-khôi-phục-database)). **Đã chốt** (tự duyệt, 30/12/2026). Khôi phục database của dịch vụ khác cũng không khoá, vì đích nằm ở Agent Management.

## 11. Giới hạn lượt tải của Gateway

`EDR_AGENT_GATEWAY_MAX_DOWNLOADS`, mặc định **32**, tính chung cho gói Agent và bộ nhận diện trên một Gateway.

- Chỗ đếm sau khi đã kiểm chứng chỉ và đường dẫn, ngay trước khi gửi tệp. `HEAD` và 404 không tính. `package.manifest` và từng tệp là các yêu cầu riêng, mỗi yêu cầu xin chỗ riêng.
- Hết chỗ thì 503 kèm `Retry-After` ngẫu nhiên 10–30 giây. Ngẫu nhiên ở phía server để cả Agent bản sau không phải nhớ tự làm; Agent chờ đúng số đó.
- Mỗi Agent một chỗ cho mỗi loại gói. Yêu cầu mới của cùng Agent và cùng loại huỷ yêu cầu cũ và nhận chỗ của nó: kết nối cũ thường đã chết mà Gateway chưa biết.
- Mỗi lần ghi có hạn 30 giây, gia hạn khi ghi được. Agent mất mạng thì chỗ được trả sau tối đa 30 giây: Gateway trả chỗ ngay lúc hết hạn rồi mới cắt, không đợi hàm đang gửi tệp thoát ra.
- Hạn 30 giây có hai lớp. Hạn trên từng lượt tải chỉ khiến Gateway gửi một khung `RST_STREAM` qua chính kết nối đó; kết nối đã chết thì khung này kẹt lại, và hàm gửi tệp treo tới khi TCP bỏ cuộc, khoảng 15 phút. Vì vậy cổng Agent đặt thêm `http.HTTP2Config.WriteByteTimeout` 30 giây: 30 giây không ghi thêm được byte nào thì đóng cả kết nối. Hạn này áp cho cả phiên gRPC trên cổng đó; Agent bị đóng thì nối lại và gửi bù như khi mất mạng.
- Mỗi Agent, với mỗi loại gói, giữ chỗ tối đa 5 phút liền rồi Gateway cắt. Yêu cầu kế tiếp nhận 503 kèm `Retry-After` như khi hết chỗ, rồi đồng hồ về 0 và Agent tải tiếp bằng `Range`. Thiếu 503 đó thì Máy vừa bị cắt nối lại ngay và luôn lấy lại chỗ trước các Máy đang chờ 10–30 giây, nên 32 Máy có đường truyền rất chậm vẫn chặn mọi Máy khác.
- Đồng hồ 5 phút là của Agent, không phải của từng yêu cầu: yêu cầu thay chỗ, hay yêu cầu tới chưa quá 60 giây sau khi yêu cầu trước kết thúc, dùng tiếp đồng hồ cũ. Tính theo yêu cầu thì Máy cứ đứt rồi nối lại mỗi 4 phút sẽ giữ chỗ mãi. Quá 60 giây không tải thì đồng hồ bị quên, kể cả đồng hồ đã hết 5 phút: Agent đó đã nhường chỗ đủ lâu nên không phải nhận thêm 503.
- Trả chỗ bằng `defer`, cả khi `http.ServeContent` hỏng giữa chừng.

**Vì sao là 32.** Đo ngày 30/12/2026 bằng chương trình tạm: máy chủ Go 1.26 nói TLS 1.3 và HTTP/2, gửi tệp bằng `http.ServeContent`, hai nhân CPU, đường ra bóp ở 1 Gbit/s với hàng đợi 1 MB. 100 Agent tải trong lúc mỗi Agent gửi 2 yêu cầu 8 KiB mỗi giây thay cho lô sự kiện, máy chủ ngủ 40 ms thay cho Redpanda.

| Giới hạn | 100 × 40 MB, chờ 5 giây: xong sau | p95 của yêu cầu nhỏ |
| --- | --- | --- |
| Không tải | | 42 ms |
| 8 | 55 giây | 64 ms |
| 16 | 57 giây | 64 ms |
| 32 | 38 giây | 65 ms |
| 64 | 36 giây | 65 ms |
| 100 | 37 giây | 65 ms |

- Mức nhanh nhất có thể ở 1 Gbit/s là 34 giây. Dưới 32 thì đường truyền có lúc trống vì Agent đang chờ `Retry-After`; trên 32 không nhanh thêm.
- p95 tăng khoảng 23 ms ở mọi mức. Nó do đường truyền đầy, không do số lượt tải, nên giảm giới hạn không cứu được `Ack`.
- 100 × 100 MB, chờ 60 giây, giới hạn 32: xong sau 113 giây. Đường 200 Mbit/s thì ước lượng khoảng 7 phút, vẫn dưới 10 phút.
- Cho Agent nhân đôi thời gian chờ sau mỗi 503 thì giới hạn 16 chưa xong sau 90 giây.
- Một giây CPU gửi được khoảng 240–390 MB, tính cả các yêu cầu nhỏ. Ở 1 Gbit/s máy chủ dùng chưa tới nửa nhân; TLS không phải chỗ nghẽn.

Phép đo này không có Gateway thật, Redpanda hay PostgreSQL, nên ticket 11 đo lại trên lab.

**Đo lại trên lab** (30/12/2026, ticket 11). Chạy bằng `EDR_LOAD_TESTS=download make lab-load`: 100 Agent, mỗi Agent 2 sự kiện mỗi giây. Ba phút đầu tải đều để làm nền, rồi cả nhóm được giao gói 100 MB và mỗi Agent chờ ngẫu nhiên tới 60 giây. Đường ra của cổng Agent bóp ở 1 Gbit/s, hàng đợi 1 MB, sự kiện và gói chung một hàng. Nền và lúc tải lấy trong cùng một lượt. Mọi lượt đã chạy đều có trong bảng; mỗi ô có mũi tên là "tải đều → cả nhóm tải".

| Trần | Lượt | Agent cuối xong sau | Lượt bị 503 | `Ack` p95 từ lần gửi đầu | Tỉ lệ | Lô phải gửi lại | `Ack` p95 của lần gửi được nhận | CPU bận của cả máy |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 16 | 1 | 90 giây | 35 | 1.128 → 1.182 ms | 1,05 | 17% → 13% | 115 → 296 ms | 46% → 83% |
| 16 | 2 | 92 giây | 37 | 1.146 → 333 ms | 0,29 | 15% → 4% | 171 → 272 ms | 63% → 95% |
| 32 | 1 | 87 giây | 16 | 1.146 → 1.217 ms | 1,06 | 11% → 11% | 195 → 412 ms | 90% → 97% |
| 32 | 2 | 89 giây | 25 | 1.133 → 1.055 ms | 0,93 | 16% → 7% | 114 → 152 ms | 33% → 54% |
| 32 | 3 | 88 giây | 21 | 1.076 → 1.016 ms | 0,94 | 10% → 5% | 110 → 313 ms | 27% → 24% |
| 64 | 1 | 84 giây | 0 | 1.107 → 95 ms | 0,09 | 12% → 2% | 166 → 86 ms | 46% → 37% |
| 64 | 2 | 92 giây | 0 | 1.080 → 1.145 ms | 1,06 | 10% → 5% | 138 → 563 ms | 34% → 96% |

Điều kiện máy: i7-12700H, 20 CPU, 39 GB RAM, dùng chung với các container và bài thử khác. Lượt 32 đầu tiên chạy lúc máy bận nhất; sáu lượt sau chỉ bắt đầu khi tải máy dưới 10, nhưng việc khác vẫn chen vào giữa lượt. Không lượt nào mất hay trùng sự kiện, và không lượt nào Gateway cho quá trần.

- **Xong trong 10 phút: đạt**, 84–92 giây ở mọi trần. Chỗ nghẽn là đường truyền: tốc độ chung 867–950 Mbit/s trên đường 1 Gbit/s. Ở đường 200 Mbit/s thì ước lượng khoảng 7 phút.
- **`Ack` p95 không chậm quá 20%: đạt theo đúng định nghĩa, nhưng chưa chứng minh được gì nhiều.** Ngưỡng tính từ lần gửi đầu của lô (kế hoạch, Q33). 100 Agent bắt đầu cùng lúc nên 10–17% số lô lúc tải đều gặp trần 64 lô đồng thời, nhận `RETRY_LATER` và chờ một giây ([04.3 mục 13](../03-kien-truc-backend.md#13-đáp-ứng-mục-tiêu)). Tỉ lệ đó quá 5% nên p95 của nền là một giây chờ này, và phần chậm vài trăm mili giây do tải gói không hiện ra.
- **Chỉ tính lần gửi được nhận thì sáu trong bảy lượt chậm hơn quá 20%**, từ 1,3 tới 4,1 lần, còn một lượt nhanh hơn. Không quy hết cho việc tải gói được: hai quãng 75 giây liền nhau trong cùng lượt, đều không tải gì, đã lệch nhau từ 0,5 tới 2,9 lần. Lượt 64 đầu tiên giữ đường truyền đầy suốt 84 giây mà p95 chỉ 86 ms, nên đường truyền đầy tự nó không làm `Ack` chậm. Ở lượt 32 thứ ba, các lô chậm dồn thành từng đợt và trúng cả Agent không tải; nguyên nhân chưa tìm ra.
- **Giữ 32.** Ba mức không khác nhau ngoài mức dao động. Ở trần 64 không yêu cầu nào bị từ chối, cao nhất đếm được 53 lượt cùng lúc (mẫu mỗi 2 giây), tức trần không có tác dụng; ở 16 thì số lượt bị 503 nhiều hơn mà không nhanh hơn. Trần vẫn cần cho lúc nhiều Agent có đường truyền chậm giữ chỗ lâu.
- Muốn kết luận về mức 20% thì phải đo trên máy không chạy việc khác, và sau khi bớt được `RETRY_LATER` lúc tải đều (việc mở 1).

Agent của bài này băm gói ngay khi nhận và không ghi xuống đĩa. Đĩa của 100 Agent trong lab chính là đĩa của Redpanda và PostgreSQL, nên ghi 10 GB xuống đó là đo cái đĩa chung, điều không có ở nơi mỗi Agent là một máy riêng. Bài `download` không nằm trong danh sách mặc định của `make lab-load`: nó đo một trần đã chọn xong, và chỉ cần chạy lại khi đổi trần, cách Gateway gửi gói hay đường ghi sự kiện.

## 12. Hợp đồng

### 12.1 Với Agent: `uplink.proto`

Bản gốc của tệp này vẫn là [06.1](01-giao-tiep-agent-server.md); ticket 09 và 10 chép phần dưới sang đó, vào `proto/` và `lab/mtls/` cùng lúc.

```protobuf
// Thêm vào message Hello:
  // Lần nâng cấp gần nhất chưa kết thúc tốt đẹp mà Agent còn nhớ; vắng là không có (06.21 mục 7.3).
  UpgradeStatus upgrade = 13;

// Thêm vào message HelloResult:
  // Server trả lời được UpgradeReport trong phiên này. Vắng thì Agent không gửi và không bắt đầu nâng cấp.
  bool accepts_upgrade_report = 7;

// Thêm vào enum PolicySection:
  POLICY_SECTION_AGENT_VERSION = 5; // Phiên bản Agent đích, nội dung là AgentVersionV1.

// Thêm vào oneof body của AgentFrame; dòng reserved đổi thành 12 to 19:
    // Hỏi hoặc báo về việc nâng cấp. Chỉ gửi khi HelloResult.accepts_upgrade_report.
    UpgradeReport upgrade_report = 11;

// Thêm vào oneof body của GatewayFrame; dòng reserved đổi thành 14 to 19:
    // Trả lời một UpgradeReport của chính stream này.
    UpgradeAck upgrade_ack = 13;

// Các khai báo mới:

// Nội dung của POLICY_SECTION_AGENT_VERSION. Rỗng cả nội dung là nhóm chưa từng có quyết định nào.
message AgentVersionV1 {
  string version = 1; // Phiên bản phải chạy, ba số "1.1.0". Rỗng là không có việc gì; khi đó chỉ có decided_at_unix_ms.
  bytes manifest_sha256 = 2; // Mã nội dung của gói (06.20 mục 4.1), 32 byte: băm phần manifest bên trong package.manifest, không băm cả tệp.
  uint32 jitter_seconds = 3; // Agent chọn giờ bắt đầu ngẫu nhiên trong khoảng này; 0 là bắt đầu ngay.
  int64 decided_at_unix_ms = 4; // Lúc nhóm có đích này hoặc bỏ đích, giờ server. Agent nhớ giá trị lớn nhất từng thấy.
  int64 downgrade_confirmed_at_unix_ms = 5; // Dấu xác nhận hạ về đúng version này; 0 là chưa ai xác nhận cho Agent này.
  int64 retry_at_unix_ms = 6; // Lần Thử lại gần nhất của riêng Agent này; 0 là chưa có.
}

// Agent đang ở đâu trong một lần nâng cấp.
enum UpgradeState {
  UPGRADE_STATE_UNSPECIFIED = 0; // Mặc định của proto3, server bỏ qua.
  UPGRADE_STATE_WAITING = 1; // Vừa bỏ việc đang làm, chờ nội dung mới.
  UPGRADE_STATE_DOWNLOADING = 2; // Xin tải, hoặc đang tải.
  UPGRADE_STATE_RESTARTING = 3; // Đã kiểm xong gói, xin cài vào ngăn trống rồi khởi động lại.
  UPGRADE_STATE_FAILED = 4; // Đã bỏ phiên bản này; failure nói vì sao.
  UPGRADE_STATE_HELD = 5; // Đích thấp hơn bản đang chạy mà không có dấu xác nhận dùng được.
}

// Vì sao Agent bỏ một phiên bản. Lỗi mạng không nằm ở đây: Agent tự thử lại.
enum UpgradeFailure {
  UPGRADE_FAILURE_UNSPECIFIED = 0; // Không lỗi.
  UPGRADE_FAILURE_PACKAGE_INVALID = 1; // Sai chữ ký số, sai mã băm hoặc không khớp manifest_sha256.
  UPGRADE_FAILURE_STORAGE = 2; // Hết chỗ hoặc không ghi được đĩa.
  UPGRADE_FAILURE_INSTALL = 3; // Không cài được vào ngăn trống.
  UPGRADE_FAILURE_START = 4; // Bản mới không chạy tốt, đã quay về bản cũ.
}

// Một lần nâng cấp, như Agent thấy.
message UpgradeStatus {
  string version = 1; // Phiên bản đang nói tới, chép từ AgentVersionV1.
  UpgradeState state = 2; // Đang ở bước nào.
  UpgradeFailure failure = 3; // Chỉ có khi state là FAILED.
  bytes detail = 4; // Lời giải thích UTF-8, tối đa 1.000 ký tự; server làm sạch và cắt. Kiểu bytes: một chuỗi sai UTF-8 làm Gateway không đọc được cả Hello, và Máy không mở phiên được nữa.
  int64 retry_at_unix_ms = 5; // Chép từ AgentVersionV1 của lần này, để server nhận ra báo cáo cũ.
}

// Agent hỏi hoặc báo. Mỗi lúc chỉ có một tin chờ trả lời.
message UpgradeReport {
  uint32 seq = 1; // Agent đếm từ 1 trong mỗi stream.
  UpgradeStatus status = 2; // Việc Agent muốn làm hoặc vừa làm.
}

// Server đã ghi báo cáo. Vắng tin này thì Agent coi như chưa được phép.
message UpgradeAck {
  uint32 seq = 1; // Chép từ UpgradeReport đang trả lời.
  bool proceed = 2; // true: được làm bước vừa xin. Luôn false với WAITING, FAILED và HELD.
}
```

### 12.2 Gateway với Agent Management: `agent_management.proto`

```protobuf
// Thêm vào message OpenSessionRequest:
  edr.lab.uplink.v1.UpgradeStatus upgrade = 14; // Chép từ Hello.upgrade; vắng khi Agent không khai.
  bool reads_upgrade = 15; // Gateway luôn đặt true: nó có chép Hello.upgrade, nên vắng upgrade nghĩa là Agent không khai. Gateway bản cũ để false.

// Thêm vào message OpenSessionResponse:
  bool accepts_upgrade_report = 6; // Gateway chép vào HelloResult. Bản cũ không có trường này nên Agent không nâng cấp.
```

Gateway chỉ chuyển tiếp, lần lượt từng báo cáo trong vòng đọc của phiên như `PolicyReport`: nó đợi Agent Management trả lời rồi mới đọc frame kế tiếp. Agent chỉ có một tin chờ trả lời nên không cần giữ hay thay báo cáo nào. **Đã chốt** (tự duyệt, 30/12/2026). Tối đa 60 báo cáo mỗi phút mỗi Agent, quá thì bỏ và tăng số đo. Lỗi từ Agent Management thì không trả `UpgradeAck`, không đóng phiên.

### 12.3 Dịch vụ mới: `agent_upgrade.proto`

Tệp `proto/edr/internal/agentmanagement/v1/agent_upgrade.proto`, bản gốc ở đây. Phân quyền theo danh tính mTLS của bên gọi như các dịch vụ khác của Agent Management. `make proto-sync` so khối này với `proto/`.

```protobuf
// 06.21: phiên bản Agent đích, tiến độ nâng cấp, tự ngừng và khoá sau khi khôi phục database. Bản gốc ở 06.21 mục 12.3.
// Phân quyền theo danh tính mTLS của bên gọi như các dịch vụ khác của Agent Management.
syntax = "proto3";

package edr.internal.agentmanagement.v1;

import "edr/internal/agentmanagement/v1/agent_administration.proto";
import "edr/internal/agentmanagement/v1/agent_policy.proto";
import "edr/internal/agentmanagement/v1/agent_presence.proto";
import "edr/lab/uplink/v1/uplink.proto";
import "google/protobuf/timestamp.proto";

// ReportUpgrade chỉ cho Agent Gateway; phần còn lại chỉ cho API Gateway.
service AgentUpgradeService {
  // Ghi một báo cáo của Agent và trả lời được đi tiếp hay không (mục 7.2). Lỗi: như ReportPolicy.
  rpc ReportUpgrade(ReportUpgradeRequest) returns (ReportUpgradeResponse);
  // Các phiên bản Agent trong danh mục hoặc đang ngừng. Cả ba vai trò.
  rpc ListAgentVersions(ListAgentVersionsRequest) returns (ListAgentVersionsResponse);
  // Thử lại một Máy đang lỗi, hoặc đang chờ ở một phiên bản đang ngừng (mục 9.4). Administrator có Máy trong phạm vi. Lỗi:
  // NOT_FOUND khi không có Máy, Máy đã đổi bản cài hoặc ngoài phạm vi; FAILED_PRECONDITION (UPGRADE_NOT_FAILED,
  // AGENT_VERSION_UNAVAILABLE).
  rpc RetryUpgrade(RetryUpgradeRequest) returns (RetryUpgradeResponse);
  // Các Máy đang lỗi ở một phiên bản, mới nhất trước. Cả ba vai trò, chỉ Máy trong phạm vi.
  rpc ListVersionFailures(ListVersionFailuresRequest) returns (ListVersionFailuresResponse);
  // Cho chạy tiếp một phiên bản đang ngừng. Administrator có phạm vi toàn bộ. Lỗi: FAILED_PRECONDITION
  // (VERSION_NOT_HALTED) khi halt_id không còn mở.
  rpc ResumeAgentVersion(ResumeAgentVersionRequest) returns (ResumeAgentVersionResponse);
  // Mở khoá sau khi khôi phục database (mục 10.1). Administrator có phạm vi toàn bộ. Lỗi: FAILED_PRECONDITION
  // (UPGRADES_NOT_LOCKED) khi lock_id đã được mở hoặc không phải của lần khôi phục gần nhất; (UPGRADE_TARGETS_CHANGED)
  // khi đích, xác nhận hạ, việc ngừng hoặc gói đã khác với lúc xem.
  rpc UnlockAgentUpgrades(UnlockAgentUpgradesRequest) returns (UnlockAgentUpgradesResponse);
}

message ReportUpgradeRequest {
  string gateway_instance_id = 1; // Như ReportPolicyRequest.
  SessionRef session = 2; // Phiên đã nhận UpgradeReport.
  edr.lab.uplink.v1.UpgradeStatus status = 3; // Chép nguyên từ UpgradeReport.
}

message ReportUpgradeResponse {
  bool proceed = 1; // Chép vào UpgradeAck.
}

message ListAgentVersionsRequest {
  AdminActor actor = 1; // Danh tính và phạm vi.
}

message ListAgentVersionsResponse {
  repeated AgentVersionSummary versions = 1; // Phiên bản cao nhất trước. Tối đa 10 bản trong kho cộng các bản đang ngừng.
  AgentUpgradeLock lock = 2; // Khoá sau khi khôi phục database (mục 10.1); vắng khi không khoá.
}

// Khoá chung cho mọi việc nâng cấp Agent. Hai trường cuối chỉ có khi người xem mở được khoá.
message AgentUpgradeLock {
  string lock_id = 1; // Gửi lại khi mở, để không mở nhầm khoá của một lần khôi phục sau.
  google.protobuf.Timestamp locked_at = 2; // Lúc chạy command restored.
  repeated UnlockTarget targets = 3; // Mỗi đích đang có một dòng, cao nhất trước. Rỗng khi không nhóm nào có đích.
  bytes targets_digest = 4; // Gửi lại khi mở, để không mở một bộ đích chưa ai xem (mục 10.1). 32 byte, kể cả khi targets rỗng.
}

// Việc sẽ xảy ra với một phiên bản đích nếu mở khoá lúc này.
message UnlockTarget {
  string version = 1; // Đích đang ghi: của bản sao, hoặc vừa đặt lại.
  repeated GroupRef groups = 2; // Các nhóm tự đặt phiên bản này.
  uint32 upgrade = 3; // Máy sẽ nâng cấp.
  uint32 downgrade = 4; // Máy sẽ hạ, theo một xác nhận có sau lần khôi phục.
  uint32 unseen = 5; // Máy chưa nối lại từ lúc khoá, chưa biết đang chạy bản nào.
  uint32 failed = 6; // Máy đang lỗi ở phiên bản này.
  string blocked = 7; // halted hoặc package_missing: mở khoá rồi phiên bản này vẫn chưa đi, trừ Máy vừa bấm Thử lại. Rỗng khi không vướng gì khác.
}

// Tình hình của một phiên bản Agent.
message AgentVersionSummary {
  string version = 1; // Ba số.
  bool available = 2; // Còn trong danh mục, tức chọn làm đích được.
  uint32 groups = 3; // Số nhóm trong phạm vi đang lấy làm đích.
  UpgradeCounts counts = 4; // Máy trong phạm vi có đích là phiên bản này.
  uint32 recent_failed = 5; // Bộ đếm tự ngừng: Máy lỗi trong 24 giờ, trên mọi nhóm.
  uint32 recent_tried = 6; // Bộ đếm tự ngừng: Máy đã có kết quả trong 24 giờ, trên mọi nhóm.
  AgentVersionHalt halt = 7; // Vắng khi không đang ngừng.
  google.protobuf.Timestamp resumed_at = 8; // Lần cho chạy tiếp gần nhất; vắng khi chưa có.
  string resumed_by_name = 9; // Người cho chạy tiếp lần đó.
}

// Lần ngừng đang mở.
message AgentVersionHalt {
  string halt_id = 1; // Gửi lại khi cho chạy tiếp, để không mở nhầm lần khác.
  google.protobuf.Timestamp halted_at = 2; // Lúc ngừng.
  uint32 failed = 3; // Số Máy lỗi lúc ngừng.
  uint32 tried = 4; // Số Máy đã có kết quả lúc ngừng.
}

message RetryUpgradeRequest {
  AdminActor actor = 1; // Administrator có Máy trong phạm vi.
  string machine_id = 2; // Máy đang xem.
  string agent_id = 3; // Bản cài đang xem; Máy đã đổi bản cài thì NOT_FOUND.
  string version = 4; // Phiên bản đang thấy lỗi; đích đã đổi thì UPGRADE_NOT_FAILED.
}

message RetryUpgradeResponse {}

message ListVersionFailuresRequest {
  AdminActor actor = 1; // Danh tính và phạm vi.
  string version = 2; // Phiên bản cần xem.
  int32 limit = 3; // 1–100, mặc định 50.
  string cursor = 4; // Chép từ next_cursor của trang trước; rỗng là trang đầu.
}

message ListVersionFailuresResponse {
  repeated VersionFailure items = 1; // Mới nhất trước.
  string next_cursor = 2; // Rỗng khi hết.
  uint32 outside_scope = 3; // Số Máy lỗi ngoài phạm vi người xem; chỉ có số, không có tên.
}

// Một Máy lỗi.
message VersionFailure {
  string machine_id = 1; // Để mở trang Máy.
  string agent_id = 2; // Bản cài đã lỗi; cần khi Thử lại.
  string hostname = 3; // Tên Máy.
  GroupRef group = 4; // Nhóm hiện tại.
  string from_version = 5; // Bản đang chạy lúc bắt đầu; rỗng khi không biết.
  string reason = 6; // package_invalid, storage, install_failed, start_failed, silent hoặc other.
  string detail = 7; // Lời của Agent, đã làm sạch.
  google.protobuf.Timestamp failed_at = 8; // Lúc có kết quả lỗi đầu tiên của lần thử này.
  bool retryable = 9; // Phiên bản vẫn là đích của Máy và còn trong danh mục.
}

message ResumeAgentVersionRequest {
  AdminActor actor = 1; // Administrator có phạm vi toàn bộ.
  string version = 2; // Phiên bản đang ngừng.
  string halt_id = 3; // Lần ngừng đang xem.
}

message ResumeAgentVersionResponse {}

message UnlockAgentUpgradesRequest {
  AdminActor actor = 1; // Administrator có phạm vi toàn bộ.
  string lock_id = 2; // Khoá đang xem.
  bytes targets_digest = 3; // Chép từ AgentUpgradeLock đang xem.
}

message UnlockAgentUpgradesResponse {}
```

Thêm vào hai tệp có sẵn (bản gốc: `agent_policy.proto` ở [LLD 9.3 mục 23.2](09-03-gui-xuong-agent.md), `agent_administration.proto` ở 06.11):

```protobuf
// agent_policy.proto, khai báo mới:

// Nhóm nói gì về phiên bản Agent đích.
enum AgentVersionMode {
  AGENT_VERSION_MODE_UNSPECIFIED = 0; // Không hợp lệ: INVALID_ARGUMENT.
  AGENT_VERSION_MODE_INHERIT = 1; // Theo nhóm cha.
  AGENT_VERSION_MODE_KEEP = 2; // Giữ nguyên bản đang chạy, dù nhóm cha có đích.
  AGENT_VERSION_MODE_VERSION = 3; // Đúng phiên bản ở trường version.
}

// Phần của riêng một nhóm.
message AgentVersionSetting {
  AgentVersionMode mode = 1; // Ba lựa chọn của mục 4.1.
  string version = 2; // Chỉ có khi mode là VERSION.
  bool locked = 3; // Nhóm bên dưới không đặt riêng được.
  bool downgrade_confirmed = 4; // Chỉ chiều trả về: lần lưu đó có kèm xác nhận hạ. Server bỏ qua ở chiều gửi lên.
}

// Đích đang có hiệu lực ở một nhóm.
message EffectiveAgentVersion {
  string version = 1; // Rỗng là không có đích.
  GroupRef source = 2; // Nhóm đã đặt; vắng khi chưa nhóm nào đặt.
  GroupRef locked_by = 3; // Nhóm đang khoá; vắng khi không khoá.
  bool available = 4; // Gói còn trong danh mục. false thì trang nói Máy chưa nhận được.
  bool halted = 5; // Phiên bản đang ngừng.
  google.protobuf.Timestamp downgrade_confirmed_at = 6; // Lần xác nhận hạ còn hiệu lực; vắng khi không có.
}

// Số Máy theo trạng thái nâng cấp (mục 5.2). Máy của nhóm không có đích không nằm trong số nào.
message UpgradeCounts {
  uint32 on_target = 1; // Đã lên.
  uint32 waiting = 2; // Đang chờ.
  uint32 downloading = 3; // Đang tải.
  uint32 restarting = 4; // Chờ khởi động lại.
  uint32 failed = 5; // Lỗi.
  uint32 higher = 6; // Cao hơn đích.
  uint32 unsupported = 7; // Agent chưa hỗ trợ.
}

// Ảnh hưởng của một lần đặt đích, tính trên mọi nhóm lấy đích từ nhóm đang lưu (mục 6.2).
message UpgradeImpact {
  uint32 upgrade = 1; // Máy sẽ nâng cấp.
  uint32 downgrade = 2; // Máy đang chạy bản cao hơn; chỉ hạ khi có xác nhận.
  uint32 on_target = 3; // Máy đã ở đích.
  uint32 unsupported = 4; // Máy có Agent chưa hỗ trợ.
  int64 download_bytes = 5; // Lượng tải ước tính.
  uint32 machines = 6; // Tổng số Máy hiện hành của các nhóm đó; gửi lại ở confirm_downgrade_machines.
}

// Thêm vào message GetGroupPolicyResponse:
  AgentVersionSetting agent_version = 11; // Phần của riêng nhóm này.
  EffectiveAgentVersion effective_agent_version = 12; // Đích đang có hiệu lực.

// Thêm vào message SaveGroupPolicyRequest:
  AgentVersionSetting agent_version = 9; // Vắng là giữ nguyên.
  bool confirm_downgrade = 10; // Xác nhận hạ về đúng agent_version.version của yêu cầu này.
  uint32 confirm_downgrade_machines = 11; // UpgradeImpact.machines mà người dùng đã thấy; lúc lưu nhiều hơn thì từ chối. Bản xem trước không kiểm.

// Thêm vào message PolicyImpact:
  UpgradeImpact upgrade = 6; // Vắng khi lần lưu không đụng phiên bản Agent đích.

// Thêm vào message PolicyLoss:
  AgentVersionSetting agent_version = 5; // Giá trị sẽ mất; vắng khi không mất mục này.

// Thêm vào message GroupNode:
  UpgradeCounts upgrade = 9; // Máy nằm thẳng trong nhóm.

// Thêm vào message GetPolicyVersionResponse:
  AgentVersionSetting agent_version = 8; // Vắng khi phiên bản do bản cũ lưu.
  AgentVersionSetting previous_agent_version = 9; // Của phiên bản gần nhất trước đó có mục này.

// Thêm vào message RestorePolicyVersionRequest:
  bool confirm_downgrade = 7; // Như SaveGroupPolicyRequest (Đ7).
  bool includes_agent_version = 8; // Bên gọi biết và đã cho người dùng xem phiên bản Agent đích. false: giữ nguyên thiết đặt đích hiện tại.
  uint32 confirm_downgrade_machines = 9; // Như SaveGroupPolicyRequest.

// agent_administration.proto, khai báo mới:

// Việc nâng cấp của một Máy.
message MachineUpgrade {
  string state = 1; // on_target, waiting, downloading, restarting, failed, higher hoặc unsupported.
  string target = 2; // Phiên bản đích.
  string reason = 3; // Lý do lỗi, như VersionFailure.reason.
  string detail = 4; // Lời của Agent, đã làm sạch.
  string blocked = 5; // halted, package_missing hoặc restore_locked khi server chưa cho cài; rỗng khi không bị chặn.
  google.protobuf.Timestamp changed_at = 6; // Lần đổi trạng thái gần nhất; vắng khi Agent chưa bắt đầu.
  bool retryable = 7; // Có thể bấm Thử lại (mục 9.4).
  google.protobuf.Timestamp downgrade_confirmed_at = 8; // Lần xác nhận hạ của nhóm khi Máy vẫn là higher; vắng khi chưa ai xác nhận.
}

// Thêm vào message Machine:
  MachineUpgrade upgrade = 12; // Vắng khi nhóm không có đích.

// Thêm vào message ListMachinesRequest:
  string upgrade_state = 10; // Lọc theo MachineUpgrade.state; rỗng là không lọc.
```

### 12.4 REST của API Gateway

| Tuyến | Thêm |
| --- | --- |
| `GET`, `PUT /agent-groups/{id}/policy` | `agent_version: {"mode": "inherit" \| "keep" \| "version", "version", "locked"}`; `PUT` thêm `confirm_downgrade` và `confirm_downgrade_machines`. Phản hồi thêm `effective_agent_version` và `impact.upgrade` |
| Lịch sử, xem và quay về phiên bản policy | Cùng các trường đó |
| `GET /agent-groups/tree`, `GET /machines`, `GET /machines/{id}` | `upgrade`; bộ lọc `upgrade_state` |
| `GET /agent-versions` | `ListAgentVersions`, gồm `lock` khi đang khoá |
| `GET /agent-versions/{version}/failures` | `ListVersionFailures` |
| `POST /agent-versions/{version}/resume` | `{"halt_id"}`; 409 `VERSION_NOT_HALTED` |
| `POST /agent-upgrades/unlock` | `{"lock_id", "targets_digest"}`, chuỗi băm viết bằng hex; 409 `UPGRADES_NOT_LOCKED`, `UPGRADE_TARGETS_CHANGED` |
| `POST /machines/{machine_id}/agents/{agent_id}/retry-upgrade` | `{"version"}`; 204 khi đã ghi; 404 khi không có Máy hoặc ngoài phạm vi; 409 `UPGRADE_NOT_FAILED`, `AGENT_VERSION_UNAVAILABLE` |

`PUT` trả 409 cho `AGENT_VERSION_UNAVAILABLE`, `AGENT_VERSION_HALTED`, `DOWNGRADE_COUNT_CHANGED`; 400 cho `CONFIRM_DOWNGRADE_NOT_ALLOWED`.

### 12.5 Bản cũ gặp bản mới

| Tình huống | Kết quả |
| --- | --- |
| Agent cũ, server mới | Agent không khai mục 5 nên không nhận nội dung. Trang hiện "Agent chưa hỗ trợ". Các mục policy khác như trước |
| Agent mới, Gateway cũ | `HelloResult` không có cờ, nên Agent không gửi `UpgradeReport`; gửi thì Gateway cũ đóng phiên vì gặp frame lạ. Gateway cũ vẫn chép mục 5, nên với Agent Management mới Agent nhận được đích và trang hiện "Đang chờ" cho tới khi nâng Gateway. `Hello.upgrade` bị bỏ và `reads_upgrade` là sai, nên không Máy nào bị tính là đã quên việc |
| Agent mới, Gateway mới, Agent Management cũ | `OpenSessionResponse` không có cờ, Gateway truyền nguyên là không |
| Server vừa lùi, Agent còn nhớ đích | Agent không được trả lời nên không bắt đầu. Máy vừa được phép cài thì làm nốt |
| Console và API Gateway cũ, Agent Management mới | `PUT` không có `agent_version`, quay về không có `includes_agent_version`: mục này giữ nguyên |
| Console hoặc API Gateway cũ, đang khoá sau khôi phục | Khoá vẫn giữ, chưa có nút mở. Nâng Console rồi mở |
| Agent Management cũ và mới cùng chạy lúc nâng cấp | Bản cũ lưu policy thì chỉ tăng `policy_version`; `agent_version_rev` đứng yên nên không mất thiết đặt. Nhóm do bản cũ tạo hay dời thiếu hoặc sai dòng đích tới khi bản mới khởi động và tính lại cả cây; trong lúc đó Máy của nhóm mới tạo không nhận mục này |

## 13. Quyền và kiểm toán

| Việc | Thao tác | Ai |
| --- | --- | --- |
| Xem đích, tiến độ của nhóm và Máy | `policies.read`, `machines.read` | Cả ba, trong phạm vi |
| Xem phiên bản, Máy lỗi | `packages.read` | Cả ba. Tên Máy chỉ trong phạm vi; ngoài phạm vi chỉ có số |
| Đặt đích, xác nhận hạ, quay về | `policies.write` | Administrator, phạm vi toàn bộ |
| Cho chạy tiếp; mở khoá sau khi khôi phục database | `packages.write` | Administrator, phạm vi toàn bộ |
| Thử lại một Máy | `agents.retry_upgrade`, **mới** | Administrator, Máy trong phạm vi |

Như mọi thao tác ghi, API Gateway hỏi Identity & Access rồi Agent Management tự kiểm vai trò và phạm vi lần nữa.

| Kiểm toán | Khi nào | Ghi gì |
| --- | --- | --- |
| `agent_policy.save`, `.restore`, `.clear` | Có sẵn | Thêm thiết đặt trước và sau của `agent_version`, `confirm_downgrade`, số Máy sẽ nâng và sẽ hạ |
| `agent_version.halt` | Server tự ngừng; `actor_type` là `system` | Phiên bản, `halt_id`, số lỗi, số đã thử |
| `agent_version.resume` | Cho chạy tiếp | Phiên bản, `halt_id` |
| `agent_upgrade.lock` | `command restored`: người thực hiện là người chạy lệnh. Bản mới làm nốt cho lệnh của bản cũ: là `system` | `lock_id`, số dấu xác nhận hạ đã xoá, số dòng đưa về "Đang chờ" |
| `agent_upgrade.unlock` | Mở khoá | `lock_id`, `locked_at`, và với mỗi đích: số Máy sẽ nâng, sẽ hạ, chưa nối lại, đã lỗi |
| `agent_upgrade.retry` | Thử lại | Máy, Agent, phiên bản, lý do lỗi trước đó |

Từng bước tiến độ của Máy không vào kiểm toán: đó là việc của máy, xem ở trang Máy.

## 14. Dữ liệu

Migration kế tiếp của Agent Management sau `danh_muc_goi.sql` (06.20 mục 11.2), `nang_cap_agent.sql`.

```sql
-- +goose Up
SET LOCAL lock_timeout = '5s'; -- Không chờ khoá lâu hơn 5 giây; lỗi thì chạy lại migration.

ALTER TABLE agent_group
  -- Phiên bản policy đang giữ thiết đặt đích của nhóm; 0 là kế thừa, không khoá. Tách khỏi policy_version như
  -- list_version: Agent Management bản cũ lưu lịch quét thì chỉ tăng policy_version, và thiết đặt đích không mất.
  ADD COLUMN agent_version_rev integer NOT NULL DEFAULT 0;

-- Thiết đặt đích của từng phiên bản policy. Không sửa lại. Thiếu dòng: phiên bản do bản cũ lưu, không nói gì về đích.
CREATE TABLE agent_group_policy_agent_version (
  group_id            uuid NOT NULL REFERENCES agent_group(group_id), -- Nhóm sở hữu.
  version             integer NOT NULL CHECK (version >= 1), -- Phiên bản policy, cùng số với agent_group_policy.
  target              text CHECK (target = 'keep' OR target ~ '^(0|[1-9][0-9]{0,5})(\.(0|[1-9][0-9]{0,5})){2}$'), -- NULL: kế thừa. keep: giữ nguyên bản đang chạy.
  locked              boolean NOT NULL DEFAULT false, -- Nhóm bên dưới không đặt riêng được.
  downgrade_confirmed boolean NOT NULL DEFAULT false, -- Lần lưu đó có kèm xác nhận hạ. Chỉ để xem lại, không bao giờ được dùng lại.
  PRIMARY KEY (group_id, version),
  CHECK (NOT downgrade_confirmed OR (target IS NOT NULL AND target <> 'keep')) -- Chỉ xác nhận hạ về một phiên bản cụ thể.
);

-- Đích đã tính sẵn: đúng một dòng cho mỗi nhóm đang dùng.
CREATE TABLE agent_group_version_target (
  group_id               uuid PRIMARY KEY REFERENCES agent_group(group_id), -- Nhóm chứa Máy.
  target                 text CHECK (target ~ '^(0|[1-9][0-9]{0,5})(\.(0|[1-9][0-9]{0,5})){2}$'), -- NULL: không có đích.
  decided_at             timestamptz, -- Lúc có đích này hoặc bỏ đích (mục 4.1); NULL khi chưa từng có quyết định nào.
  decided_content        bytea NOT NULL DEFAULT '', -- Mảnh AgentVersionV1: decided_at. Gửi cả khi không có đích.
  target_content         bytea NOT NULL DEFAULT '', -- Mảnh AgentVersionV1: version, jitter_seconds.
  downgrade_confirmed_at timestamptz, -- Lần xác nhận hạ về đúng đích này; NULL khi chưa có.
  downgrade_content      bytea NOT NULL DEFAULT '', -- Mảnh AgentVersionV1: downgrade_confirmed_at.
  source_group_id        uuid REFERENCES agent_group(group_id), -- Nhóm đã đặt; NULL khi chưa nhóm nào đặt.
  locked_by              uuid REFERENCES agent_group(group_id), -- Nhóm đang khoá mục này; NULL khi không khoá.
  CHECK (target IS NULL OR decided_at IS NOT NULL), -- Có đích thì phải biết có từ lúc nào.
  CHECK ((decided_at IS NULL) = (decided_content = '')), -- Mảnh và cột gốc luôn đi cùng nhau.
  CHECK ((target IS NULL) = (target_content = '')),
  CHECK ((downgrade_confirmed_at IS NULL) = (downgrade_content = '')),
  CHECK (downgrade_confirmed_at IS NULL OR target IS NOT NULL)
);
CREATE INDEX agent_group_version_target_in_use ON agent_group_version_target (target) WHERE target IS NOT NULL; -- Xoá gói, tự ngừng.
INSERT INTO agent_group_version_target (group_id) SELECT group_id FROM agent_group WHERE deleted_at IS NULL; -- Chưa nhóm nào có đích.

-- Tiến độ của từng bản cài với từng phiên bản (mục 5.1).
CREATE TABLE agent_upgrade (
  agent_id      uuid NOT NULL REFERENCES agent(agent_id), -- Bản cài.
  version       text NOT NULL CHECK (version ~ '^(0|[1-9][0-9]{0,5})(\.(0|[1-9][0-9]{0,5})){2}$'), -- Phiên bản đang lên hoặc đang hạ tới.
  state         text NOT NULL CHECK (state IN ('waiting', 'downloading', 'restarting', 'upgraded', 'failed', 'held')),
  reason        text CHECK (reason IN ('package_invalid', 'storage', 'install_failed', 'start_failed', 'silent', 'other')), -- Chỉ khi failed.
  detail        text CHECK (char_length(detail) <= 1000), -- Lời của Agent, đã làm sạch.
  from_version  text CHECK (char_length(from_version) <= 64), -- Bản đang chạy khi được phép tải; để trang nói "từ 1.0.0".
  retry_at      timestamptz, -- Lần Thử lại gần nhất; NULL là chưa có. Cũng là số thứ tự của lần thử.
  retry_content bytea NOT NULL DEFAULT '', -- Mảnh AgentVersionV1: retry_at. Rỗng khi chưa thử lại.
  reported_at   timestamptz NOT NULL DEFAULT statement_timestamp(), -- Báo cáo gần nhất; mốc tính im lặng.
  finished_at   timestamptz, -- Lúc có kết quả; mốc đếm của tự ngừng.
  counted       boolean NOT NULL DEFAULT false, -- Kết quả của một lần thử server đã cho phép; chỉ những dòng này vào bộ đếm tự ngừng.
  changed_at    timestamptz NOT NULL DEFAULT statement_timestamp(), -- Lần đổi trạng thái gần nhất.
  PRIMARY KEY (agent_id, version),
  CHECK ((state IN ('upgraded', 'failed')) = (finished_at IS NOT NULL)),
  CHECK (NOT counted OR finished_at IS NOT NULL), -- Chưa có kết quả thì không có gì để đếm.
  CHECK ((state = 'failed') = (reason IS NOT NULL)),
  CHECK ((retry_at IS NULL) = (retry_content = ''))
);
CREATE INDEX agent_upgrade_finished ON agent_upgrade (finished_at) WHERE counted; -- Đếm kết quả 24 giờ.
CREATE INDEX agent_upgrade_restarting ON agent_upgrade (reported_at) WHERE state = 'restarting'; -- Tìm Máy im lặng.
CREATE INDEX agent_upgrade_failed ON agent_upgrade (version, finished_at DESC, agent_id) WHERE state = 'failed'; -- Danh sách Máy lỗi.

-- Mỗi lần server ngừng một phiên bản. Dòng này cũng là cảnh báo chờ gửi và là lịch sử.
CREATE TABLE agent_version_halt (
  halt_id            uuid PRIMARY KEY DEFAULT gen_random_uuid(), -- Cũng là occurrence_id của cảnh báo.
  version            text NOT NULL CHECK (version ~ '^(0|[1-9][0-9]{0,5})(\.(0|[1-9][0-9]{0,5})){2}$'), -- Phiên bản bị ngừng.
  halted_at          timestamptz NOT NULL DEFAULT statement_timestamp(), -- Lúc ngừng.
  failed             integer NOT NULL CHECK (failed >= 5), -- Số Máy lỗi lúc đó.
  tried              integer NOT NULL CHECK (tried >= failed), -- Số Máy đã có kết quả lúc đó.
  alert_published_at timestamptz, -- Broker đã nhận cảnh báo; NULL là còn phải gửi.
  resumed_at         timestamptz, -- Lúc cho chạy tiếp; NULL là đang ngừng. Chỉ để xem, không dùng để so giờ.
  resumed_by         uuid, -- Administrator cho chạy tiếp.
  resumed_by_name    text, -- Tên đăng nhập lúc đó.
  CHECK ((resumed_at IS NULL) = (resumed_by IS NULL) AND (resumed_at IS NULL) = (resumed_by_name IS NULL))
);
CREATE UNIQUE INDEX agent_version_halt_open ON agent_version_halt (version) WHERE resumed_at IS NULL; -- Mỗi phiên bản chỉ ngừng một lần cùng lúc.
CREATE INDEX agent_version_halt_unsent ON agent_version_halt (halted_at) WHERE alert_published_at IS NULL;

-- Lần khôi phục nào đã được khoá nâng cấp (mục 10.1). Bảng của LLD 9.7.
ALTER TABLE agent_restore_mark ADD COLUMN upgrades_locked boolean NOT NULL DEFAULT true; -- Các lần khôi phục trước migration này: chưa có đích nào, không phải khoá.
ALTER TABLE agent_restore_mark ALTER COLUMN upgrades_locked SET DEFAULT false; -- Lệnh của bản cũ không ghi cột này, nên dòng của nó là chưa khoá.

-- Khoá mọi việc nâng cấp sau khi khôi phục database (mục 10.1). Còn dòng chưa mở là đang khoá.
CREATE TABLE agent_upgrade_lock (
  lock_id          uuid PRIMARY KEY DEFAULT gen_random_uuid(), -- Console gửi lại khi mở, để trang cũ không mở nhầm khoá của lần khôi phục sau.
  locked_at        timestamptz NOT NULL DEFAULT statement_timestamp(), -- Lúc chạy command restored, kể cả khi bản mới làm nốt cho lệnh của bản cũ. Chỉ để xem, và để biết Máy nào đã nối lại.
  released_at      timestamptz, -- Lúc mở; NULL là đang khoá.
  released_by      uuid, -- Administrator đã mở.
  released_by_name text, -- Tên đăng nhập lúc đó.
  CHECK ((released_at IS NULL) = (released_by IS NULL) AND (released_at IS NULL) = (released_by_name IS NULL))
);
CREATE UNIQUE INDEX agent_upgrade_lock_open ON agent_upgrade_lock ((true)) WHERE released_at IS NULL; -- Nhiều nhất một khoá: câu ở mục 4.2 không bị nhân dòng.

ALTER TABLE agent_policy
  DROP CONSTRAINT agent_policy_section_check,
  ADD CONSTRAINT agent_policy_section_check
    CHECK (section IN ('scan_schedule', 'scan_exclusions', 'app_blocks', 'file_exceptions', 'agent_version'));

GRANT UPDATE (agent_version_rev) ON agent_group TO agent_management_runtime;
GRANT SELECT, INSERT, DELETE ON agent_group_policy_agent_version TO agent_management_runtime; -- Không UPDATE: lịch sử không sửa được.
GRANT SELECT, INSERT, UPDATE, DELETE ON agent_group_version_target, agent_upgrade TO agent_management_runtime;
GRANT SELECT, INSERT, DELETE ON agent_version_halt TO agent_management_runtime;
GRANT UPDATE (alert_published_at, resumed_at, resumed_by, resumed_by_name) ON agent_version_halt TO agent_management_runtime;
GRANT SELECT, INSERT, DELETE ON agent_upgrade_lock TO agent_management_runtime; -- command restored cũng chạy bằng role này.
GRANT UPDATE (released_at, released_by, released_by_name) ON agent_upgrade_lock TO agent_management_runtime;
GRANT UPDATE (upgrades_locked) ON agent_restore_mark TO agent_management_runtime;

-- +goose Down
SET LOCAL lock_timeout = '5s';
DELETE FROM agent_policy WHERE section = 'agent_version'; -- Phiên sau Agent khai lại.
ALTER TABLE agent_policy DROP CONSTRAINT agent_policy_section_check,
  ADD CONSTRAINT agent_policy_section_check CHECK (section IN ('scan_schedule', 'scan_exclusions', 'app_blocks', 'file_exceptions'));
DROP TABLE agent_upgrade_lock, agent_version_halt, agent_upgrade, agent_group_version_target, agent_group_policy_agent_version; -- Mất đích và tiến độ. Agent giữ bản đang chạy.
ALTER TABLE agent_restore_mark DROP COLUMN upgrades_locked; -- Quyền trên cột mất theo.
REVOKE UPDATE (agent_version_rev) ON agent_group FROM agent_management_runtime;
ALTER TABLE agent_group DROP COLUMN agent_version_rev;
```

`agent_policy` có tối đa năm dòng mỗi Agent, nên `ADD CONSTRAINT` quét bảng trong chưa tới một giây ở 10.000 Máy.

## 15. Trang

**Nhóm.** Phần policy thêm mục **Phiên bản Agent đích**: ba lựa chọn của mục 4.1, danh sách phiên bản lấy từ `GET /agent-versions` (chỉ bản dùng được; bản đang ngừng mờ đi, ghi "đang ngừng"), ổ khoá như lịch quét. Trên cây, mỗi nhóm có đích thì hiện "17/20 đã lên", thêm số Lỗi khi khác 0.

- Trước khi lưu: "19 Máy sẽ nâng cấp lên 1.1.0, tải khoảng 1,8 GB. 1 Máy có Agent chưa hỗ trợ."
- Có Máy chạy bản cao hơn: hộp riêng "**Đây là hạ phiên bản.** 17 trên 20 Máy đang chạy bản cao hơn 1.0.0", ô chọn "Hạ các Máy này về 1.0.0" để trống sẵn. Server trả `DOWNGRADE_COUNT_CHANGED` thì trang tính lại cả hai số, bỏ chọn ô đó và ghi "Nhóm vừa có thêm Máy, xem lại trước khi hạ". Không chọn mà lưu thì trang nói rõ các Máy đó giữ nguyên.
- Nhóm có Máy "Cao hơn đích": nút **Hạ các Máy này**, mở cùng hộp đó với đích không đổi. Đích kế thừa từ nhóm cha thì trang chỉ sang nhóm cha, hoặc đặt đích riêng cho nhóm này.
- **Đã chốt** (tự duyệt, 30/12/2026): đánh dấu ô hạ thì trang tính lại bản xem trước kèm `confirm_downgrade`, để lượng tải gồm cả Máy sẽ hạ. Hộp mở từ nút **Hạ các Máy này** thì nút **Xác nhận hạ** tắt tới khi đánh dấu; nút **Hạ các Máy này** tắt khi biểu mẫu còn phần chưa lưu. Số "Cao hơn đích" trên trang gồm cả nhóm con có đích riêng, còn hộp chỉ đếm các nhóm nhận đích từ nhóm này, nên có thể ít hơn, hoặc nói không Máy nào của nhóm này cần hạ. Hộp quay về một phiên bản policy cũ có cùng ô đó; không đánh dấu vẫn quay về được.
- Đích không còn trong kho: "Gói 1.0.0 không còn trong kho nên Máy chưa nhận được. Nhập lại gói hoặc chọn bản khác."

**Máy.** Danh sách thêm cột **Nâng cấp** và bộ lọc. Ngăn chi tiết hiện bản đang chạy, đích, trạng thái, giờ đổi gần nhất, lý do lỗi bằng tiếng Việt kèm lời của Agent, và nút **Thử lại** khi `retryable`. Nút gửi thẳng, không có hộp xác nhận: nó chỉ chạm một Máy, và Máy đó tự quay về được. Bị từ chối thì trang nói lý do rồi đọc lại. "Agent chưa hỗ trợ" kèm câu "Cần cài tay bản mới một lần".

| `reason` | Chữ trên trang |
| --- | --- |
| `package_invalid` | Gói không qua được kiểm tra trên Máy |
| `storage` | Máy hết chỗ hoặc không ghi được đĩa |
| `install_failed` | Không cài được bản mới; bản cũ vẫn chạy |
| `start_failed` | Bản mới không chạy được, đã quay về bản cũ |
| `silent` | Quá 30 phút mà không nối lại sau khi khởi động lại |
| `other` | Máy không giữ được bản vừa cài, hoặc Agent báo một lỗi mà server chưa biết |

**Gói cập nhật.** Mỗi dòng ở bảng Gói Agent thêm số Đã lên, Lỗi và nhãn "Đang ngừng". Mở một dòng thì có:

- Khi đang ngừng: dải cảnh báo "Server đã ngừng 1.1.0 lúc 23:40: 9 trên 40 Máy lỗi trong 24 giờ", nút **Cho chạy tiếp**, hộp xác nhận ghi "Máy chưa nâng sẽ tiếp tục. 9 Máy đã lỗi không tự thử lại."
- Danh sách Máy lỗi: Máy, nhóm, từ bản nào, lý do, lời của Agent, giờ, nút **Thử lại**. Dòng cuối "và 3 Máy ngoài phạm vi của bạn".
- Trống: "Chưa Máy nào lỗi ở bản này."

**Đang khoá sau khi khôi phục database.** Trang Gói cập nhật và trang Nhóm có dải cảnh báo trên cùng: "Mọi việc nâng cấp Agent đang khoá từ 14:05, vì database vừa được khôi phục từ bản sao. Không Máy nào đổi phiên bản cho tới khi Administrator mở khoá." Người mở được thì có nút **Xem lại và mở khoá**; người khác thấy "Cần Administrator có phạm vi toàn bộ". Lưu đích lúc này thì trang nói thêm "Có hiệu lực sau khi mở khoá". Cả hai trang đọc `lock` của `GET /agent-versions`. Hộp mở khoá có:

- Câu đầu: "Đích, nhóm của Máy và các lần ngừng bên dưới là của bản sao. Thay đổi sau lúc sao lưu đã mất; tra lại ở trang Kiểm toán."
- Mỗi đích một dòng: các nhóm đặt nó, số Máy sẽ nâng cấp, sẽ hạ, chưa nối lại, đã lỗi ở bản đó, và "đang ngừng" hay "gói không còn trong kho" nếu có. Còn Máy chưa nối lại thì ghi "Đợi các Máy này nối lại rồi xem, số sẽ đúng hơn".
- Không nhóm nào có đích: "Chưa nhóm nào có phiên bản đích. Mở khoá không làm Máy nào đổi phiên bản."
- Nút **Mở khoá**. Server trả `UPGRADE_TARGETS_CHANGED` thì hộp tải lại và ghi "Đích vừa được đổi, xem lại trước khi mở". Trả `UPGRADES_NOT_LOCKED` thì ghi "Khoá này đã được mở, hoặc database vừa được khôi phục thêm lần nữa" rồi tải lại.

Phiên bản đang ngừng mà gói đã bị khoá hoặc xoá thì vẫn có một dòng ở bảng, ghi "không còn trong kho". Mọi trang lỗi tải thì có nút thử lại như các trang khác; Update Service dừng thì phần này vẫn chạy, vì dữ liệu nằm ở Agent Management.

## 16. Hành vi khi lỗi

| Tình huống | Hệ thống làm gì | Người dùng thấy |
| --- | --- | --- |
| Agent Management dừng | Không ai trả `proceed`. Máy đang tải thì tải nốt rồi chờ trước khi cài. Máy đã được phép cài thì làm nốt và nối lại sau | Trang lỗi; tiến độ đứng yên |
| Agent Management, PostgreSQL hoặc Gateway dừng hơn 30 phút rồi chạy lại | Vòng quét đợi đủ 30 phút yên ổn mới tính im lặng (mục 9.1) | Không có Lỗi giả |
| Chứng chỉ của Gateway hết hạn, hay đường tới Gateway đứt, trong lúc nhiều Máy khởi động lại | Dưới 2 giờ thì chưa tính là im lặng. Quá 2 giờ thì tính, và có thể ngừng nhầm một bản tốt (mục 9.1) | Lỗi (im lặng); Máy nối lại thì được sửa |
| Gateway dừng giữa lúc tải | Agent nối lại, hỏi lại, tải tiếp bằng `Range` | Đang tải |
| `UpgradeAck` bị mất | Agent hỏi lại sau 30 giây; server ghi lại cùng trạng thái, không đếm thêm | Không đổi |
| Redpanda dừng | Vẫn ngừng được phiên bản; cảnh báo nằm ở `agent_version_halt`, gửi khi có lại. Thông báo mất thì bù trong 60 giây | Cảnh báo tới muộn |
| PostgreSQL dừng | Như Agent Management dừng | Như trên |
| Alert Management bản cũ | Cảnh báo loại lạ vẫn được nhận nhưng tài khoản chỉ có phạm vi một nhóm không thấy; vì vậy nâng nó trước (mục 17) | Như mô tả |
| Update Service dừng | Không ảnh hưởng: danh mục ở Agent Management, tệp ở volume của Gateway | Không đổi |
| Gói đang là đích bị khoá vì gỡ khoá công khai | `version` thành rỗng, Agent dừng tải. Trở lại khi nhập gói ký lại | "Gói không còn trong kho" |
| Tệp trong kho bị tráo | Agent từ chối, `PACKAGE_INVALID`. Đủ 5 Máy và quá 20% thì tự ngừng | Lỗi, kèm lý do |
| Đĩa của Máy đầy | `STORAGE`, không tự thử lại | Lỗi; dọn đĩa rồi bấm Thử lại |
| Máy tắt nguồn giữa lúc ghi ngăn trống | Ngăn đang dùng không bị đụng. Bật lại thì Agent hỏi lại rồi cài từ phần đã tải; dở 3 lần thì thôi | Đang tải, rồi đi tiếp hoặc Lỗi |
| Máy tắt ngay sau khi được phép cài, bật lại hôm sau | Lỗi (im lặng) sau 30 phút tới 2 giờ. Đã chuyển ngăn thì nối lại là Đã lên; chưa chuyển thì Agent hỏi lại và được trả lời theo mục 7.2 | Lỗi, rồi theo kết quả thật |
| Bản mới không nối được mạng, còn bản cũ thì được | Quay về sau 10 phút hoặc 2 giờ, rồi theo mục 8.4 | Lỗi (im lặng); sau đó là lý do thật |
| Khôi phục database của Agent Management | `command restored` khoá mọi việc nâng cấp tới khi Administrator mở (mục 10.1) | Dải cảnh báo; Máy "Đang chờ, đang khoá sau khi khôi phục database" |
| Hai bản Agent Management | Một dòng ngừng, một cảnh báo; im lặng do bản được Gateway hỏi xử lý | Không khác |
| Máy bị huỷ đăng ký giữa lúc nâng | Không nối lại được. Dòng còn lại nhưng không bị đếm vì `lifecycle` đã kết thúc | Máy đã kết thúc |

Những gì mất không lấy lại được: không có dữ liệu sự kiện nào. Khôi phục database thì mất đích, tiến độ, các lần ngừng và các dấu sau bản sao; mục 10 nói Agent bù lại phần nào, và vì sao phải khoá.

## 17. Cấu hình, số đo, triển khai

| Biến | Mặc định | Ý nghĩa |
| --- | --- | --- |
| `EDR_AGENT_MANAGEMENT_UPGRADE_JITTER` | `30m` | Khoảng chờ ngẫu nhiên, 0 tới 24 giờ; ngoài khoảng thì không khởi động. Lab đặt `5s`. Đổi thì lần khởi động kế tiếp ghi lại nội dung của mọi nhóm, giữ nguyên `decided_at` |
| `EDR_AGENT_GATEWAY_MAX_DOWNLOADS` | `32` | Số lượt tải cùng lúc của một Gateway; phải dương |
| `EDR_AGENT_SIM_VERSION` | `1.0.0` | Phiên bản của ngăn đầu tiên |
| `EDR_AGENT_SIM_SUPPORTS_UPGRADE` | `true` | `false` thì đóng vai Agent chưa biết tự nâng cấp: không khai mục 5, không báo tiến độ |
| `EDR_AGENT_SIM_TRIAL_PERIOD` | `10m` | Bản mới phải ở trong phiên bao lâu thì được chốt (mục 8.4); phải dương. `lab-smoke` đặt `20s` |

Các hằng số 5 Máy, 20% và 24 giờ (Q20), 30 phút và 2 giờ im lặng (Q38) là quyết định của người dùng, nên nằm trong mã, không thành biến.

| Số đo | Cần chú ý khi |
| --- | --- |
| `edr_agent_management_upgrade_results_total{result}` | `failed` tăng nhanh. Chỉ đếm kết quả của lần server đã cho phép, như cột `counted` |
| `edr_agent_management_agent_versions_halted` | Khác 0 |
| `edr_agent_management_agent_upgrades_locked` | Bằng 1 quá một ngày: chưa ai xem lại đích sau khi khôi phục database (mục 10.1). Bằng 1 khi có dòng khoá chưa mở, hoặc còn dấu khôi phục chưa khoá |
| `edr_agent_management_upgrade_silence_watch_seconds` | Dưới 1.800 suốt một giờ: chưa tính được Máy im lặng (mục 9.1) |
| `edr_agent_management_upgrade_reports_ignored_total{reason}` | Tăng đều: Agent và server hiểu khác nhau. Chỉ đếm báo cáo sai khuôn; báo cáo đúng khuôn mà bị từ chối thì không |
| `edr_agent_gateway_upgrade_report_throttled_total` | Tăng: có Agent gửi quá 60 báo cáo mỗi phút (mục 12.2) |
| `edr_agent_gateway_downloads_running` | Bằng trần liên tục quá một giờ |
| `edr_agent_gateway_downloads_rejected_total{reason}` | `full` (hết chỗ) tăng khi `downloads_running` thấp hơn trần: chỗ bị rò. `turn_over` (vừa giữ đủ 5 phút, mục 11) tăng đều: có Agent đường truyền rất chậm |

Không số đo nào có nhãn phiên bản hay Agent.

**Thứ tự nâng cấp.** Identity & Access (thao tác mới) → Alert Management (rule ID mới trong `GlobalRuleIDs`) → Agent Management (migration) → Agent Gateway → API Gateway và Console → Agent. Sai thứ tự giữa Gateway và Agent Management thì cờ `accepts_upgrade_report` vắng, và chỉ là chưa Agent nào nâng cấp.

`AgentUpgradeService` phải được thêm vào danh sách lời gọi được phép của Agent Management: `ReportUpgrade` cho `agent-gateway`, phần còn lại cho `api-gateway`. Không topic hay quyền Redpanda nào đổi.

**Đường lùi.** Trả từng bản về theo chiều ngược lại; bảng mới giữ nguyên vì bản cũ không đọc. Từ lúc Agent Management lùi, không Agent nào bắt đầu tải hay cài. Agent đã lên bản mới thì ở lại bản mới. Nâng lại thì đích, tiến độ, các lần ngừng và khoá sau khôi phục vẫn còn; khôi phục database trong lúc đang lùi thì bản mới tự khoá khi chạy lại (mục 10.1); Máy đang `restarting` được xử lý ở mục 9.1. Nâng Agent Management lại xong thì khởi động lại Gateway: phiên mở qua bản cũ không có cờ `accepts_upgrade_report`, và bản cũ đã ghi mục 5 là không hỗ trợ, nên tới khi nối lại Máy đó hiện nhầm "Agent chưa hỗ trợ".

**Khôi phục database.** `scripts/lab-restore.sh` đã chạy `command restored` khi dịch vụ còn dừng; lệnh này làm thêm bốn việc ở mục 10, không cần thêm bước. Khôi phục bằng tay thì lệnh đó là bước **bắt buộc**, sau migration. Dịch vụ chạy lại rồi, Administrator mở trang Gói cập nhật, xem lại đích và mở khoá (mục 10.1); trước lúc đó không Máy nào nâng hay hạ.

## 18. Kiểm thử

| # | Ca | Cách thử |
| --- | --- | --- |
| 1 | Kế thừa, ghi đè, khoá, mở khoá, dời nhóm, xoá nhóm cho mục đích; "Giữ nguyên" chặn đích của nhóm cha (Đ1) | Tích hợp PostgreSQL |
| 2 | Sau migration không nhóm nào có đích; Agent hỗ trợ nhận nội dung rỗng và không làm gì | Tích hợp |
| 3 | Gói đang là đích bị khoá: vẫn lưu được lịch quét và ổ khoá. Đặt phiên bản không có trong danh mục, phiên bản đang ngừng, khuôn sai, xác nhận hạ với "Giữ nguyên": đúng mã lỗi | Tích hợp |
| 4 | Lưu lịch quét, và lưu bằng Console cũ, không đổi đích, không đổi `decided_at`, không mất dấu xác nhận | Tích hợp |
| 5 | Bản cũ lưu một phiên bản policy rồi bản mới chạy lại: đích còn nguyên; quay về phiên bản đó cũng không đổi đích. Bản cũ xoá nhóm, bản mới dựng lại: nhóm không có đích. Yêu cầu quay về thiếu `includes_agent_version`: đích giữ nguyên | Tích hợp |
| 6 | Các mảnh nối trong SQL giải mã giống hệt mã hoá một lần, cho mọi tổ hợp có/không đích, xác nhận, thử lại | Go |
| 7 | Agent chưa khai mục 5: không nhận, "Agent chưa hỗ trợ". Khai mục 5 với phiên bản sai khuôn: như chưa hỗ trợ. Trạng thái policy chung và cờ chậm không đổi trong cả hai ca | Tích hợp |
| 8 | Xoá gói đang là đích, trực tiếp hoặc do nhóm con kế thừa: `PACKAGE_IN_USE`. Đặt đích và xoá cùng lúc, 200 lượt: đúng một bên thắng | Tích hợp |
| 9 | KT-05 từ 1.0.0 lên 1.1.0: đủ bốn trạng thái, danh tính và `queue_epoch` không đổi, không mất hay trùng sự kiện | `lab-smoke`; "Chờ khởi động lại" trên trang Máy: tích hợp, `agent-sim` |
| 10 | Gửi lại policy, đứt phiên, khởi động lại Agent Management ở từng trạng thái: tiến độ không lùi, giờ bắt đầu không đổi | Go, `agent-sim` |
| 11 | Đứt mạng và giết Gateway giữa lúc tải: tải tiếp bằng `Range`, mã băm đúng | `lab-smoke`; giết Gateway: thêm tích hợp, `agent-sim` |
| 12 | Tráo một tệp trong kho: `package_invalid`, bản đang chạy còn nguyên. Gói được ký thêm một chữ ký số sau khi đặt đích: Agent vẫn nhận. Chỗ trống không đủ cho gói và cho hàng đợi gửi, hoặc đĩa đầy lúc ghi tệp tiến độ: `storage`, phần đã tải bị xoá, sự kiện vẫn vào hàng đợi, không tự thử lại | `lab-smoke`, tích hợp, Go |
| 13 | Mất `UpgradeAck`; Gateway trả lời chậm hơn 30 giây; `proceed = false` rồi true (Đ2) | Go, đồng hồ giả |
| 14 | Mỗi dòng của bảng mục 7.2, gồm báo cáo có `retry_at` cũ, xin tải khi dòng là `failed`, khi lỗi vì im lặng còn `counted` và đã mất `counted`, xin mà bị từ chối thì dòng về `waiting` | Go, bảng ca |
| 14b | Mọi cặp (trạng thái đang có, báo cáo) của mục 7.2 ghi được vào PostgreSQL thật, không vi phạm ràng buộc nào; ép một lỗi lớp 23 trong phần nâng cấp của `OpenSession`: phiên vẫn mở | Tích hợp |
| 14c | Đang tải 1.1.0 thì đích đổi sang 1.2.0 rồi về 1.1.0: dòng 1.1.0 về `waiting`, trang không ghi Đang tải khi Agent đang chờ. Gói đang là đích bị khoá giữa lúc tải: Agent dừng, trang ghi "gói không còn trong kho"; nhập lại gói thì tải tiếp phần còn lại | Go, `agent-sim` |
| 14a | Mỗi bước của mục 7.3: 1.000 Máy đã lên nối lại không đổi `finished_at`; `restarting` mà Agent quên thì thành lỗi, không lặp; cùng ca đó qua Gateway bản cũ (không có `reads_upgrade`) thì dòng đứng yên, không ngừng | Tích hợp |
| 14f | Đĩa của Máy về bản 1.0.0 sau mỗi lần bật, đã "Đã lên" 1.1.0: lần bật sau thành Lỗi, không đếm, không tải lại; bật thêm 5 lần cũng vậy. Bấm Thử lại thì tải đúng một lần nữa. Máy thường: đích 1.1.0 rồi hạ về 1.0.0 rồi lại 1.1.0 thì vẫn nâng; lên ở nhóm A, sang nhóm B bị hạ, về lại A lúc đang tắt thì bật lên cũng nâng | Tích hợp, `agent-sim` |
| 14d | Được phép cài, phiên bản bị ngừng, đứt phiên rồi nối lại khi đang cài: dòng vẫn `restarting`. Máy không bao giờ bật lại: thành Lỗi theo mục 9.1 | Tích hợp |
| 14e | Được phép cài rồi mất điện, bật lại ở ngăn cũ sau khi phiên bản bị ngừng, đích bị đổi, hoặc đích hạ bị bỏ: Agent hỏi lại và không cài. Máy ngủ 3 ngày giữa lúc cài: cũng vậy | Go, `agent-sim`, đồng hồ giả |
| 15 | `Hello.upgrade` sai mọi kiểu, gồm `detail` không phải UTF-8: phiên vẫn mở | Go |
| 16 | Agent cũ với server mới, Agent mới với Gateway cũ, Gateway mới với Agent Management cũ | Go, bufconn |
| 17 | 100 Agent, gói 100 MB, chờ 1 phút: xong trong 10 phút; `Ack` p95 so với tải đều; đo ở 16, 32, 64 (Đ8) | `lab-load`, bài `download` (chỉ chạy khi gọi tên); số đo ở mục 11 |
| 18 | Quá trần thì 503 và `Retry-After` 10–30; `HEAD` không tính; yêu cầu thứ hai cùng Agent, cùng loại thay chỗ, khác loại thì không; 32 client rất chậm và 68 client nhanh: client nhanh xong mà không phải đợi client chậm; 32 client chậm cứ đứt rồi nối lại mỗi 4 phút, cả khi đóng tử tế lẫn khi Gateway chưa biết: client nhanh vẫn xong; kết nối chết trả chỗ trong 30 giây; huỷ giữa chừng 1.000 lần không rò chỗ | Go, đồng hồ giả |
| 19 | Gói `crash`: về bản cũ, gửi tiếp sự kiện, "Lỗi" kèm lý do; khởi động lại Agent vẫn không thử lại | `lab-smoke` |
| 19a | Bản mới chưa gặp server mà Máy tắt bình thường 5 lần: không quay về. Ba lần không có dấu dừng sạch: quay về. Gói `hang`: quay về sau 2 phút, kể cả khi không có mạng. Gói `late_crash`: Đã lên, quay về, Lỗi, đếm một lần; chạy yên 10 phút thì chốt | Go, đồng hồ giả |
| 19b | Gói dán số 1.1.0 mà chương trình khai 1.0.0: quay về, Lỗi, không cài lại. Cài dở 3 lần: `INSTALL_FAILED` | Go |
| 19c | (Đ10) Chứng chỉ Gateway hết hạn 10, 15 và 40 phút lúc chạy thử, trước và sau khi đã vào phiên: quay về, không Lỗi, thử lại và lên được. Bản mới hỏng TLS thật: Lỗi ở lần thứ hai. Bản mới không nối được TCP: quay về sau 2 giờ, Lỗi ở lần thứ hai | Go, đồng hồ giả |
| 19f | Gói `late_silent`: "Đã lên", rồi quay về sau 2 giờ Máy bật, trang thôi ghi "Đã lên"; lần thứ hai thì Lỗi, đếm một lần (Đ10). Bản mất phiên rồi nối TCP được mà không vào lại được phiên: quay về sau 10 phút | Go, `agent-sim`, đồng hồ giả |
| 19h | Mất điện sau **từng** lần ghi đĩa, từ lúc được phép cài tới lúc chốt hoặc đã tính xong lần quay về, và hai lần mất điện liền nhau: kết cục như khi không mất điện, mỗi lần chạy thử tính đúng một lần. Kết luận của lần trước còn trong sổ: lần chạy thử thứ hai và lần Thử lại vẫn chạy bản mới thật. Chốt 1.1.0, cài tay 1.0.0, lên lại 1.1.0: số lần khởi động đếm từ 0 | Go, `agent-sim`. Lần mất điện thứ hai xét trong 12 lần ghi sau lần thứ nhất, để bài thử xong trong vài chục giây; bản xét mọi cặp đã chạy một lượt ngày 30/12/2026 và đạt |
| 19g | Gói `no_upgrade`, và bản nhận `AgentVersionV1` mà không ghi được: không chốt, quay về, Lỗi ở lần thứ hai (Đ10). Bản tốt với Agent Management cũ, với Agent Management vừa lùi giữa lúc chạy thử, và với database vừa khôi phục: vẫn chốt, không Lỗi. Agent Management dừng 15 phút mà phiên vẫn mở: không Lỗi, lên được | Go, `agent-sim`, đồng hồ giả |
| 19d | Nhảy từ 1.0.0 lên 1.2.0 đổi khuôn tệp rồi quay về lúc chạy thử: 1.0.0 đọc được danh tính và hàng đợi. Sau khi nâng, lệnh cũ không chạy lại, tệp cách ly khôi phục được, mã gỡ còn đúng | Go, `agent-sim` |
| 19e | Đang quét theo lệnh: đợi quét xong mới xin cài | Go, `agent-sim` |
| 20 | Server đóng phiên `SERVER_UNAVAILABLE` suốt 10 phút lúc chạy thử bản mới: không quay về. `PROTOCOL_ERROR`: quay về | Go, đồng hồ giả |
| 21 | Gói `silent`, có Máy khác vừa mở phiên: Lỗi sau 30 phút; nối lại với bản mới thì Đã lên, với bản cũ thì giữ Lỗi kèm lý do thật | Tích hợp cho phía server; Go, đồng hồ giả cho phía Agent |
| 22 | Lần lượt Gateway không hỏi, PostgreSQL trả lỗi trong 35 phút, hai vòng quét cách nhau 3 phút, đồng hồ PostgreSQL nhảy tới 40 phút: không Máy nào bị tính im lặng trước khi đủ 30 phút mới (Đ4) | Go, đồng hồ giả; hai ca đầu thêm tích hợp |
| 22b | (Đ4) 26 Máy đang nâng, chứng chỉ Gateway hết hạn 40 phút, các phiên cũ vẫn online, có Máy vừa lên được ngay trước đó: không Máy nào bị tính im lặng, không ngừng. Nửa đêm, bản làm im mọi Máy, không ai mở phiên: Lỗi sau 2 giờ và ngừng. Tổ chức chỉ có một Máy: Lỗi sau 2 giờ | Tích hợp |
| 22a | Lùi rồi nâng lại Agent Management khi 6 Máy đang `restarting` và lên được trong lúc lùi: không Máy nào thành Lỗi. 45 Máy, 40 lên được và 5 không: đếm 5 trên 45, không ngừng | Tích hợp |
| 23 | Thử lại KT-07: chỉ nội dung của KT-07 đổi; thử lại khi không lỗi, khi đang chờ ở phiên bản vừa bị ngừng (được), khi đích đã đổi, khi ngoài phạm vi; có kiểm toán (Đ9) | Tích hợp |
| 24 | Ngưỡng: 4 trên 4 không ngừng; 5 trên 25 không ngừng; 5 trên 24 ngừng; kết quả quá 24 giờ, Máy đã kết thúc, phiên bản không còn là đích và dòng không `counted` thì không tính | Tích hợp |
| 24a | 200 Máy, 195 lên, 5 lỗi; khôi phục về trước lúc nâng: năm Máy khai lại lỗi, trang có đủ, phiên bản không bị ngừng; Máy đang tắt không bị tính im lặng; bản sao có sẵn 4 lỗi trên 14, mở khoá, rồi thêm một lỗi mới có đếm: cũng không ngừng | Tích hợp |
| 24b | Lỗi 1.1.0, cài tay 1.1.0, hạ về 1.0.0, đặt lại 1.1.0: Agent nâng cấp. Server mất dòng lỗi: Agent báo lại, nút Thử lại dùng được | Go, `agent-sim` |
| 25 | Hai vòng quét cùng lúc, 100 lượt: một dòng ngừng. Giết giữa lúc ngừng và lúc gửi cảnh báo, hoặc Redpanda dừng lúc đó: một cảnh báo ở Alert Management. Ngừng, SOC đóng cảnh báo, chạy tiếp, ngừng lại trong ngày: một cảnh báo mới | Tích hợp |
| 26 | Ngừng rồi: Máy đang chờ, Máy đã nhận policy mà chưa tải và Máy tải xong đều nhận `proceed = false`; không Máy nào **được phép cài** sau lúc commit. Máy được phép trước đó thì vẫn chuyển ngăn | Go, `agent-sim` |
| 27 | Cho chạy tiếp: đếm lại từ 0, Máy lỗi không tự thử lại (Đ6), gồm chín Máy im lặng trước lúc ngừng và một Máy im lặng sau lúc ngừng; cả mười xin tải đúng lúc bấm, 200 lượt, cũng không lọt; bấm Thử lại thì đi. `halt_id` cũ bị từ chối; cùng lúc với vòng quét không bị ngừng lại bằng số cũ | Tích hợp |
| 28 | Thử lại lúc đang ngừng: chỉ Máy đó đi (Đ5) | Tích hợp |
| 29 | Xác nhận hạ "Kế toán": nhóm đó và nhóm con kế thừa hạ, nhóm khác không | `lab-smoke` |
| 30 | Mỗi dòng của bảng mục 10, gồm Máy có đĩa về 1.1.0 sau mỗi lần bật: hạ lại mỗi lần, không bao giờ Lỗi | Go và tích hợp |
| 31 | Khôi phục database về lúc đích là 1.0.0: có chạy `restored` thì không Máy nào hạ, cả trong lúc khoá lẫn sau khi mở khoá, khi bản sao có dấu xác nhận hạ. Không chạy, bản sao có dấu cũ, quyết định sau đó là 1.1.0, "Giữ nguyên" hay một đích đang ngừng: Máy đã thấy quyết định sau không hạ (Đ3) | `lab-smoke` cho ca đầu, Go cho phần còn lại |
| 31a | Đồng hồ PostgreSQL chạy trước một ngày rồi chỉnh lại, có và không kèm khôi phục (có thì mở khoá rồi mới xét): dấu ở tương lai bị xoá, không Máy nào hạ, kể cả khi giờ thật tới mốc đó. Đồng hồ lùi 2 giây ngay sau lần xác nhận, rồi một Máy chuyển vào hoặc đăng ký vào nhóm: không hạ. Máy vào nhóm lúc đồng hồ còn chạy trước một ngày: đồng hồ đúng lại thì lần xác nhận kế tiếp có hiệu lực. Đồng hồ lùi giữa hai quyết định: `decided_at` vẫn tăng. `decided_at` ở tương lai mà không có dấu nào, bấm xác nhận hạ trước lần quét kế tiếp: dấu còn nguyên sau lần quét và Máy hạ. `decided_at`, `group_changed_at`, `finished_at` cùng ở tương lai: sửa xong không Máy nào thành Lỗi | Tích hợp, Go |
| 31b | Agent chưa có tệp tiến độ gặp dấu xác nhận có sẵn; Agent hạ xong rồi được cài tay bản cao hơn: không hạ | Go |
| 31c | Đang "Cao hơn đích", xác nhận hạ: trang chuyển sang Đang chờ ngay, kể cả khi Agent nối lại sau đó và `Hello` còn nhắc `HELD` | Tích hợp |
| 31e | (Đ11) Trang cho xem 17 trên 20 Máy sẽ hạ, có người chuyển thêm 200 Máy vào nhóm rồi mới bấm lưu: `DOWNGRADE_COUNT_CHANGED`, không Máy nào hạ. Trong lúc đang đọc hộp, 3 Máy sẵn trong nhóm lên bản cao: lưu được. Xác nhận hạ khi đích không đổi: bản xem trước đếm đúng, lưu có hiệu lực | Tích hợp |
| 31g | (Đ11) Lưu có xác nhận hạ cùng lúc với chuyển KT-40 vào nhóm, và với đăng ký vào nhóm, 200 lượt mỗi loại, commit xen kẽ mọi kiểu: hoặc bị từ chối, hoặc KT-40 không hạ | Tích hợp |
| 31f | Đồng hồ của Máy chạy trước 60 ngày lúc chọn giờ rồi được chỉnh lại: bắt đầu trong `jitter_seconds` | Go, đồng hồ giả |
| 31d | Hạ mà 1.0.0 không khởi động được, về lại 1.1.0, bấm Thử lại: hạ tiếp được, không phải xác nhận lại | Go |
| 31h | 17 Máy đã lên 1.1.0, sao lưu, hạ cả nhóm về 1.0.0, khôi phục có chạy `restored`: cả 17 giữ 1.0.0 trong lúc khoá. Đặt lại 1.0.0 rồi mở khoá: không Máy nào lên. Mở khoá mà không sửa đích: cả 17 lên lại 1.1.0, không Máy nào Lỗi; Máy vẫn chạy 1.1.0 thì "Đã lên", không đếm. Quên chạy lệnh: Lỗi, bấm Thử lại thì lên | Tích hợp, `agent-sim` |
| 31i | (Đ12) Đang khoá: Máy nhận `version` rỗng; Máy đã có nội dung cũ xin tải, xin cài, Máy vừa bấm Thử lại, vừa được xác nhận hạ, vừa được Cho chạy tiếp, Máy mới đăng ký: đều `proceed = false`. Mở khoá: đi, theo giờ ngẫu nhiên mới. Lịch quét và danh sách vẫn xuống như thường | Tích hợp, `agent-sim` |
| 31j | (Đ12) Hai người cùng mở, 200 lượt: một lần thành công, một dòng kiểm toán. `lock_id` của lần khôi phục trước; Administrator chỉ có một nhóm; hai vai trò kia: bị từ chối, vẫn khoá. Khôi phục từ bản sao chụp lúc đang khoá, lúc đã mở, lúc chưa từng khoá, và chạy lệnh hai lần liền: luôn đúng một khoá, `lock_id` mới. Lệnh lỗi giữa chừng: không có gì đổi | Tích hợp |
| 31k | (Đ12) Máy được phép cài ngay trước khi dịch vụ dừng, và Máy đang chạy thử lúc khôi phục: vẫn lên và chốt trong lúc khoá; bản hỏng vẫn quay về | Go, `agent-sim` |
| 31l | (Đ12) Số ở hộp mở khoá: trước khi Máy nối lại thì vào "chưa nối lại"; nối lại rồi thì đúng số sẽ nâng và sẽ hạ; Máy đã lỗi vào "đã lỗi" và không vào hai số đó; phiên bản đang ngừng, gói không còn cũng không vào. Agent cũ khai `0.0.0-sim` không vào hai số đó, và không làm hỏng việc mở. Người không mở được khoá không nhận danh sách đích và chuỗi băm | Tích hợp |
| 31m | (Đ12) Trong lúc hộp mở khoá đang mở, người khác đặt đích, bỏ đích, dời nhóm, xác nhận hạ, Cho chạy tiếp, hay nhập lại gói đã mất: `UPGRADE_TARGETS_CHANGED`, vẫn khoá; đặt đích và mở khoá cùng lúc, 200 lượt: hoặc bị từ chối, hoặc đích mới có sau lúc mở. Đích đặt xen vào giữa các câu đọc của `ListAgentVersions`: danh sách và chuỗi băm vẫn khớp nhau. Máy nối lại, chuyển nhóm hay bấm Thử lại: mở được | Tích hợp |
| 31n | (Đ12) Lùi Agent Management, khôi phục bằng lệnh của bản cũ từ bản sao có dấu xác nhận hạ, nâng lại: khoá trước khi mở cổng, dấu bị xoá, không Máy nào nâng hay hạ; ép bước lúc khởi động lỗi thì cây vẫn được sửa, Agent vẫn bị chặn, số đo bằng 1, vòng quét không ngừng phiên bản nào theo số của bản sao rồi làm nốt. Hai bản cùng khởi động, hay khởi động thêm lần nữa: `lock_id` không đổi. Máy đã nối lại trước khi nâng Agent Management không bị ghi là chưa nối lại. Nâng từ bản trước 06.21 với `agent_restore_mark` có sẵn dòng: không khoá | Tích hợp |
| 32 | Quay về phiên bản policy có đích thấp hơn, không kèm xác nhận: không Máy nào hạ (Đ7) | Tích hợp |
| 33 | Quyền: từng thao tác của mục 13 với ba vai trò, phạm vi toàn bộ và một nhóm; tên Máy ngoài phạm vi không lộ; tài khoản chỉ có một nhóm vẫn thấy cảnh báo ngừng. Mỗi thao tác ghi, và lần server tự ngừng, có đúng một dòng kiểm toán ở bảng mục 13 | Tích hợp |
| 34 | Trang: ba lựa chọn, hộp hạ phiên bản, mọi trạng thái, lý do, đang ngừng, dải và hộp mở khoá, trống, lỗi tải; Update Service dừng thì phần phiên bản vẫn hiện; bàn phím và nhãn | vitest, Playwright |
| 35 | Nhận đích, tắt máy hoặc cho ngủ trước giờ bắt đầu, bật lại sau giờ đó: bắt đầu trong 5 phút, không phải ngay | Go, đồng hồ giả |
| 36 | Mỗi truy vấn của danh sách Máy, cây nhóm và vòng quét ở 10.000 Máy dưới 1 giây | Tích hợp |

## 19. Tài liệu sửa sau khi duyệt

Phần không cần mã đã sửa ngày 30/12/2026. Phần còn lại sửa cùng mã của ticket ghi trong bảng.

| Tài liệu | Mục |
| --- | --- |
| [04.3](../03-kien-truc-backend.md) | 9.5 bước 7–12 và đoạn dưới bảng, 10, 16 (khôi phục PostgreSQL), 18 |
| [06.1](01-giao-tiep-agent-server.md) | Dòng Thay đổi; việc mở 11. Ba bản proto: ticket 09 (mục policy) và 10 (báo cáo) |
| [LLD 9.3](09-03-gui-xuong-agent.md) | Dòng Thay đổi. Proto ở mục 23.2: ticket 09 |
| [LLD 9.7](09-07-vong-doi-agent.md) | Dòng Thay đổi: cột mới của `agent_restore_mark` |
| [06.20](20-update-service.md) | Việc mở 4 |
| [06.23](23-danh-tinh-va-quan-tri.md) | 1.2: thêm `agents.retry_upgrade`, và mở khoá sau khôi phục vào dòng `packages.write`. Mục 3: tuyến Thử lại ở ticket 12, ba tuyến còn lại ở ticket 13 |
| [06.19](19-alert-management.md) | Loại cảnh báo mới: ticket 13 |
| [ADR 0022](../adr/0022-agent-hoi-truoc-khi-nang-cap.md) | Mới |
| README của thư mục | Thêm dòng 06.21 |

## 20. Thứ tự làm

| [Ticket](../../.scratch/phase-6-cap-nhat-bao-cao/issues/) | Phần | Ca kiểm thử |
| --- | --- | --- |
| 09 | Migration; mục policy và đích của nhóm; câu ở mục 4.2; trạng thái suy ra được mà chưa cần báo cáo (Đã lên, Đang chờ, Cao hơn đích, Agent chưa hỗ trợ); `RetirePackage`, `SyncPackages`; trang Nhóm | 1–8, 32 (từ chối), 33 (đặt đích), 34 (Nhóm), 36 |
| 10 | `UpgradeReport`, `UpgradeAck`, `ReportUpgrade`, phần mở phiên; hai ngăn của `agent-sim`; trang Máy | 9–16, 14a–14f, 19e, 31f, 34 (Máy), 35 |
| 11 | Giới hạn lượt tải; đo `Ack` | 17, 18 |
| 12 | Quay về bản cũ; im lặng, gồm ngoại lệ của nó ở mục 7.2; Thử lại; thao tác quyền mới; `command restored` đưa các dòng về `waiting` và đặt `counted = false` | 19–23, 19a–19d, 19f–19h, 22a, 22b, 33 (thử lại), 34 (Thử lại) |
| 13 | Tự ngừng, cảnh báo, cho chạy tiếp; phần phiên bản của trang Gói cập nhật; khoá sau khôi phục: `restore_locked` ở mục 4.2, `command restored` khoá, làm nốt cho lệnh của bản cũ, mở khoá, dải và hộp trên trang | 3 (đang ngừng), 24, 24a, 25–28, 31i–31n, 33 (chạy tiếp, mở khoá), 34 (Gói cập nhật) |
| 14 | Dấu xác nhận hạ ở server và Agent; sửa mốc ở tương lai; hộp xác nhận | 3 (xác nhận hạ), 24b, 29–32, 31a–31e, 31g, 31h, phần xác nhận hạ của 31i, 31l–31n, 34 (hộp hạ) |

Ticket 14 làm sau ticket 12, vì ca 24b và 31d cần quay về bản cũ và Thử lại, và sau ticket 13, vì ca 31, 31a và 31h cần mở khoá. Trước ticket 12 chưa có lỗi vì im lặng, nên phần đó của ca 14 cũng thuộc ticket 12. Ticket 09 tạo mọi bảng và cột trong một migration, gồm `agent_upgrade_lock` và `agent_restore_mark.upgrades_locked`, nên các ticket sau không đụng lược đồ. Riêng phần đọc hai chỗ đó trong câu ở mục 4.2 (`restore_locked`) thì ticket 13 mới thêm, cùng lúc với lệnh khoá và nút mở: `command restored` trước ticket 13 ghi dấu chưa khoá, nên đọc sớm hơn thì sau một lần khôi phục lab không ai mở được. Lab đã khôi phục trong lúc làm ticket 09–12 thì bị khoá ngay khi bản của ticket 13 chạy lên. Từ ticket 13, `lab-smoke` phải mở khoá ở hai chỗ: trước bước nâng cấp đầu tiên nếu lab đang khoá (vì lý do vừa nêu, hoặc vì lượt trước chết giữa chừng), và sau bước khôi phục Agent Management. Ticket 35 diễn tập khôi phục cả lab, gồm ca 31, 31h, 31i và 31n. Trước ticket 14, server không nhận `confirm_downgrade`, nên đích thấp hơn luôn là "Cao hơn đích". Việc `command restored` xoá dấu xác nhận hạ đã làm ở ticket 13, cùng giao dịch với việc khoá; ticket 14 chỉ còn bài thử với dấu do server ghi thật (ca 31, 31n).

## 21. Việc còn mở

| # | Việc | Căn cứ | Ai quyết | Khi nào |
| --- | --- | --- | --- | --- |
| 1 | `Ack` p95 lúc cả nhóm tải có chậm quá 20% không, và 32 có còn đúng không. **Đã chốt một phần** (tự duyệt, 30/12/2026, ticket 11): giữ 32; `Ack` p95 đạt theo định nghĩa của Q33 ở cả bảy lượt. Còn mở: nền dính `RETRY_LATER` và máy đo dùng chung nên số đo chưa đủ nhạy với mức 20%. **Đã chốt** (người dùng, 30/12/2026, Q46): nhận kết quả này cho ticket 11; lượt đo lại các ngưỡng Q35 của ticket 36 phải chạy trên máy rảnh | Q35, mục 11 | Người dùng | Ticket 36 |
| 2 | Khôi phục database về lúc đích còn **cao hơn** thì Máy lên lại bản vừa bị hạ. Có cần khoá mọi việc nâng cấp sau khôi phục cho tới khi Administrator xác nhận không | **Đã chốt** (người dùng, 30/12/2026, Q37): có khoá, thiết kế ở mục 10.1 | Người dùng | Ticket 13 |
| 3 | Đối chiếu mục 8 với EDR Agent Windows: hai ngăn, khởi động lại dịch vụ, khuôn tệp dùng chung | Agent thật chưa có trong repo | Người dùng | Việc 7.4 |
| 4 | Nhiều Gateway: giới hạn 32 tính riêng từng Gateway, còn đường truyền có thể dùng chung | Mới có một Gateway | Người viết | Khi có nhiều Gateway |
| 5 | Dời nhóm xuống dưới một nhóm có đích khác làm Máy nâng cấp, mà hộp xác nhận và kiểm toán của lần dời không nói số Máy sẽ nâng. **Đã chốt** (tự duyệt, 30/12/2026, ticket 10): dời nhóm trả `impact.upgrade` như quay về phiên bản (mục 6.2) | Mục 6.2 chỉ nói bản xem trước của lần lưu | Người viết | Trước khi bật tự nâng cấp ở ticket 10 |
| 6 | Không ticket nào ở mục 20 nhận việc dọn mỗi ngày của mục 9.5. **Đã chốt** (tự duyệt, 30/12/2026): làm cùng ticket 13, ngay trong vòng quét; đã có mã | Mục 9.5, 20 | Người viết | Ticket 13 |
| 7 | Mục 18 ghi `lab-smoke` cho ca 29 và ca đầu của ca 31, mà ticket 14 kiểm chúng bằng test tích hợp với PostgreSQL; script chưa có bước hạ phiên bản. Đề xuất của người viết, chưa chốt: thêm bước đó vào lượt diễn tập trên lab của ticket 35 | Mục 18 | Người viết | Ticket 35 |

## 22. Kiểm tra bản nháp

Ngày 30/12/2026, bằng container tạm. SQL và Protobuf trích thẳng từ tài liệu này.

- **SQL, PostgreSQL 16.16.** Chạy 28 migration đang có, gồm `package_catalog` của 06.20, rồi migration ở mục 14: lên, xuống, lên lại. 58 ca ràng buộc và quyền chạy bằng role runtime đều đạt.
- **Nội dung ghép trong SQL (mục 4.2).** Bốn tổ hợp có hoặc không có xác nhận và thử lại, giải mã bằng descriptor của chính các khối Protobuf trên: giống hệt mã hoá một lần. 11 ca điều kiện đạt: xác nhận áp dụng được; vào nhóm và đăng ký sau xác nhận; dấu ở tương lai; gói không còn; đang ngừng; thử lại trước và sau khi ngừng; bỏ đích; chưa từng có quyết định; nhóm thiếu dòng.
- **Tự ngừng (mục 9.2).** 11 ca ngưỡng đạt, gồm lỗi không `counted` và Máy đã kết thúc. 100 lượt hai vòng quét cùng lúc: luôn đúng một dòng. 200 lượt chạy tiếp cùng lúc với vòng quét: không lần nào bị ngừng lại; bỏ khoá chung thì hơn 170 lần bị ngừng lại bằng số cũ.
- **Im lặng rồi chạy tiếp (mục 7.2, 9.3).** Chín Máy im lặng, phiên bản bị ngừng, Máy thứ mười im lặng sau đó, rồi Cho chạy tiếp: không Máy nào được tải lại, bấm Thử lại thì được; luật ở vòng bốn cho cả mười tải lại. Im lặng mà phiên bản chưa từng bị ngừng: được tải. Xin tải đúng lúc Cho chạy tiếp, 200 lượt: không lọt lượt nào.
- **Im lặng (mục 9.1).** Đua với mở phiên 200 lượt, luôn kết thúc ở `upgraded`. 6 Máy đã khai đúng phiên bản mới mà dòng còn `restarting`: thành `upgraded`. 11 ca về giờ mở phiên của Máy khác đạt. Chứng chỉ Gateway hết hạn lúc 6 trên 26 Máy đang khởi động lại: không ngừng; đối chứng chỉ đòi "có phiên mở sau `reported_at`" thì ngừng nhầm. Nửa đêm, cả 26 Máy im, không ai mở phiên: ngừng sau 2 giờ. Một Máy: Lỗi sau 2 giờ.
- **Xác nhận hạ đua với vào nhóm (mục 6.1).** 200 lượt chuyển Máy và 200 lượt đăng ký: hoặc bị từ chối, hoặc Máy mới vào không hạ. Bỏ câu khoá nhóm thì mỗi loại có 92–166 lượt hạ nhầm.
- **Agent quên bản đã lên (mục 7.3 bước 3).** 4 ca, mỗi ca hai lần bật: chỉ đúng ca đĩa bị trả về thành Lỗi, và chỉ một lần. Thêm 3 ca chuyển nhóm: lên ở nhóm này, sang nhóm khác rồi về thì không Lỗi; chỉ so `decided_at` thì Lỗi.
- **Khôi phục về lúc đích còn cao hơn (mục 10).** 17 Máy đã lên trước lúc sao lưu rồi bị hạ: cả 17 được tải 1.1.0. Đối chứng để nguyên dòng `upgraded`: cả 17 thành Lỗi. Máy vẫn chạy 1.1.0: `upgraded` lại, không đếm.
- **Mốc ở tương lai (mục 4.1, 10).** Mốc vào nhóm được kéo về: dấu cũ không sống lại, lần xác nhận kế tiếp có hiệu lực. `decided_at` chạy trước một ngày mà không có dấu, bấm xác nhận rồi mới tới lượt quét, 50 lượt: dấu luôn còn; bỏ việc sửa trước khi ghi thì cả 50 lần đều bị xoá mất. Ba mốc cùng ở tương lai: sửa xong không thành Lỗi.
- **Chuyển trạng thái (mục 5.1).** Cả 36 cặp trạng thái ghi được theo luật xoá cột của mục 5.1, không vi phạm ràng buộc nào.
- **Đặt đích đua với xoá gói (mục 6.4).** 200 lượt, luôn đúng một bên thắng.
- **10.000 Agent, 41 nhóm:** tính đích và chuỗi băm của mọi Agent dưới 40 ms; đếm theo nhóm dưới 40 ms; vòng quét ngừng dưới 10 ms; vòng quét im lặng với 500 Máy đang chờ và 500.000 phiên dưới 10 ms; tìm mốc ở tương lai dưới 10 ms.
- **Khoá sau khôi phục (mục 10.1).** Trong lúc khoá: nội dung chỉ còn `decided_at`; Agent thường, Agent lỗi vì im lặng, Agent vừa bấm Thử lại và Agent vừa được xác nhận hạ đều bị từ chối; Cho chạy tiếp cũng không làm Máy nào đi. Gói không còn hay phiên bản đang ngừng thì lý do đó hiện trước. Khôi phục nhiều lần: luôn đúng một khoá, `lock_id` cũ không mở được. Hai người cùng mở và sáu Agent cùng xin, 200 lượt: luôn đúng một người thắng, không Agent nào được phép trước lúc mở. Đặt đích, bỏ đích, xác nhận hạ, ngừng hay mất gói trong lúc người kia đang xem: không mở được; chuyển nhóm hay Thử lại một Máy: mở được. Đặt đích đúng lúc mở, 200 lượt: 185 lượt bị từ chối, 15 lượt mở xong trước, không lượt nào mở một đích chưa ai xem. Lệnh khôi phục của bản cũ, chỉ ghi dấu: chặn ngay, làm nốt xong thì không còn dấu nào chưa khoá. Hộp mở khoá trên ca 17 Máy đã hạ: trước khi nối lại là "sẽ nâng 0, chưa nối lại 246", nối lại xong là "sẽ nâng 17"; Máy đã lỗi, phiên bản đang ngừng và Agent khai `0.0.0-sim` không bị đếm. Có khoá, tính đích của 10.000 Agent vẫn dưới 40 ms.
- **Khoá sau khôi phục, phần sửa sau vòng bảy (mục 9, 10.1), mỗi ca có một lần chạy đối chứng.** Một đích đặt xen giữa câu đọc danh sách và câu đọc chuỗi băm, 20 lượt: đọc trong một ảnh chụp thì lần mở nào cũng bị từ chối; hai ảnh chụp thì cả 20 lượt mở một đích không có trong danh sách. Hai bản cùng làm nốt, 100 lượt: luôn đúng một bản làm, `lock_id` không đổi sau đó. Bản sao có 5 lỗi trên 15 và bước làm nốt vừa lỗi: vòng quét không ngừng; không bỏ việc đếm thì ngừng nhầm. 17 Máy nối lại nửa giờ trước khi nâng Agent Management: hộp ghi "sẽ nâng 17"; lấy giờ làm nốt thì ghi 0. Dấu khôi phục có trước migration được coi là đã khoá, dấu do lệnh cũ ghi sau migration thì chưa.
- **Protobuf.** Bốn khối ghép vào bản chép của `proto/`: `buf lint`, `buf build` và `buf breaking` với hợp đồng hiện có đều đạt. Thu hẹp dải `reserved` của `AgentFrame` và `GatewayFrame` là loại `buf.yaml` đã miễn cho `uplink.proto`.
- **Giới hạn lượt tải:** mục 11.

- **Khôi phục và đồng hồ (mục 9.1, 10, 4.1), mỗi ca có một lần chạy đối chứng bằng luật trước khi sửa.** Lùi rồi nâng lại Agent Management khi 45 Máy đang cài, 40 lên và 5 không: không ngừng; luật cũ thì ngừng. Khôi phục bản sao có 4 lỗi trên 14 rồi thêm một lỗi mới: không ngừng; luật cũ thì ngừng. Đồng hồ lùi 2 giây rồi chuyển Máy vào nhóm vừa xác nhận hạ: Máy không hạ; luật cũ thì hạ.
- **Mô hình Agent và server (Python, viết theo câu chữ của mục 4.2, 7, 8, 9, 10).** 12.000 lượt, mỗi lượt 1.000 phút lỗi ngẫu nhiên: tắt sạch, mất điện (kể cả giữa hai bước quay về), ngủ, đứt mạng, chứng chỉ hỏng, Agent Management dừng hay lùi về bản cũ, đổi đích, chuyển nhóm, ngừng, chạy tiếp, thử lại, khôi phục, đĩa về bản cũ mỗi lần bật; bản mới tốt, tắt, tắt muộn, hỏng TLS, hỏng mạng, `late_silent` hoặc `no_upgrade`. 12.073 lần chuyển ngăn, 252 lần hạ. Không lượt nào kẹt, ở lại bản hỏng, chốt bản không tự nâng cấp được nữa khi server có hỗ trợ, cài lại bản đã kết luận là hỏng, ghi Lỗi cho Máy bị hạ hay đổi nhóm, hay tự cài lại sau Cho chạy tiếp. Thêm 4.000 lượt dồn vào khôi phục, chuyển nhóm và im lặng rồi chạy tiếp: cũng vậy; luật ở vòng bốn sai 7 trên 2.000 lượt như thế. Luật trước vòng bốn, 1.500 lượt: 105 lần đứng mãi ở `late_silent`, 114 lần chốt `no_upgrade`, 55 lần cài lại bản hỏng. Mô hình không có đĩa đầy, đồng hồ sai và khuôn tệp.
- **Mô hình trên, thêm khoá sau khôi phục.** 9.000 lượt, trong đó 3.000 lượt dồn vào khôi phục; 15.000 lần khôi phục, mở khoá sau một khoảng ngẫu nhiên. Không Agent nào được tải hay cài trong lúc khoá, không lượt nào kẹt sau khi mở, 34 bản đang chạy thử vẫn chốt trong lúc khoá. Đối chứng không có khoá, 1.000 lượt: 106 lượt có Agent đi theo đích của bản sao trước khi ai xem lại.
- **Mô hình đĩa của một lần chạy thử (mục 8.1, 8.3, 8.4).** Vét cạn mọi cách mất điện một, hai và ba lần, mỗi lần sau một lần ghi bất kỳ, trong sáu kịch bản có thử lần hai, Thử lại, hạ rồi lên lại, và cài tay: 50.681 lượt. Mỗi lần chạy thử luôn được tính đúng một lần, không lần nào quay về khi bản mới chưa chạy, kết cục như lượt không mất điện. Ngoại lệ duy nhất là mất điện ba lần liền đúng lúc khởi động bản mới: Máy quay về, đúng dòng đầu của bảng mục 8.4. Đối chứng, tối đa hai lần mất điện: kết luận không gắn mã thì sai ở gần hết 3.437 lượt; cho Agent tự xoá kết luận sau khi đếm thì 174 lượt đếm một lần chạy thành hai. Gắn (phiên bản, `retry_at`, số thứ tự) thì 69 trên 50.681 lượt quay về khi bản mới chưa chạy.
- **Mô hình cả tổ chức (mục 9.1).** 60 lượt mỗi ca, 26 và 200 Máy. Bản tốt, kết nối mới bị chặn 40 hoặc 90 phút: không lượt nào ngừng; luật cũ ngừng nhầm 29–35 lượt, chỉ đòi "có phiên mở sau `reported_at`" thì vẫn 19–28 lượt. Bản làm im 35% số Máy: ngừng cùng lúc như luật cũ, khoảng phút 49. Bản làm im mọi Máy nửa đêm: luôn ngừng, khoảng phút 129; luật cũ để 37 trên 60 lượt không bao giờ ngừng.
- **Mô hình giới hạn lượt tải (mục 11).** 32 Agent rất chậm cứ đứt rồi nối lại mỗi 20, 240 hoặc 1.000 giây, 68 Agent nhanh: cả 68 luôn xong, muộn nhất phút 15,5. Đồng hồ tính theo từng yêu cầu thì có ca không Agent nhanh nào xong trong một giờ.

**Review độc lập.** Mỗi vòng là agent mới, đối chiếu với mã. Mọi điểm đã sửa và có ca ở mục 18.

| Vòng | Lỗi chặn | Lỗi khác | Sửa nhiều nhất ở |
| --- | --- | --- | --- |
| Một | 4 | 14 | 4.2, 5.1, 9.2, 10 |
| Hai | 1 | 15 | 8.4, 10, 11 |
| Ba, hai người chia phần server và phần Agent | 6 | 16 | 7.2, 8.3, 8.4, 11 |
| Bốn | 2 | 4 vừa, 9 nhỏ | 6.1, 7.3, 8.4, 9.1 |
| Năm | 0 | 6 | 7.2, 7.3, 8.4, 10 |
| Sáu, chỉ phần khoá sau khôi phục | 1 | 4 vừa, 5 nhỏ | 10.1, 12.3, 17, 18 |
| Bảy, soát lại phần sửa của vòng sáu | 0 | 2 vừa, 1 nhỏ | 9, 10.1, 20 |

Vòng năm không còn lỗi chặn, nên LLD đạt điều kiện ở bước 4 của [hướng dẫn](../agents/lld-guide.md#4-review-độc-lập). Phần khoá sau khôi phục thêm vào sau đó có hai vòng riêng, sáu và bảy, và vòng bảy cũng không còn lỗi chặn. Phần sửa sau vòng năm và vòng bảy do người viết tự kiểm bằng các phép ở trên; mỗi lỗi có một lần chạy đối chứng bằng luật cũ và lỗi hiện lại đúng như người soát mô tả.

Chưa thử bằng mã thật: mọi hành vi của Agent (mục 8), `Ack` thật lúc cả nhóm tải, trang, và khôi phục database. Các ca này ở mục 18.
