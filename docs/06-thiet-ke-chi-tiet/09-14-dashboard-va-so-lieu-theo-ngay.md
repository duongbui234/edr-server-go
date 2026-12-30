# LLD luồng 9.14 · Dashboard, Máy không đạt và số liệu theo ngày

**Trạng thái** Bản nháp, chờ review độc lập. Chưa có mã. HLD cha là [04.3 mục 9.14](../03-kien-truc-backend.md#914-dashboard-và-số-liệu-theo-ngày). Ticket 25 của [Phase 6](../../.scratch/phase-6-cap-nhat-bao-cao/spec.md), dùng cho ticket 26–29; báo cáo (ticket 30) đọc lại định nghĩa ở mục 3 và số liệu ở mục 5.

**Thay đổi 30/12/2026** Bản đầu, viết theo Q10, Q11, Q15, Q24, Q25, Q29, Q33, Q35 (người dùng, 29/12/2026) và [ADR 0020](../adr/0020-bao-cao-o-report-service-dashboard-khong-service-rieng.md). Sửa theo: tài liệu này, 04.3 v1.61, README của thư mục. Chưa sửa theo: các tài liệu ở mục 15, chờ duyệt.

## 1. Mục tiêu và ranh giới

Người quản lý mở một trang và trả lời được ngay: bao nhiêu Máy đang được bảo vệ đúng quy định, Máy nào chưa và vì sao, thứ gì đang lan, việc nào bị bỏ quên.

| Phần | Người dùng làm được gì | Mục | Ticket |
| --- | --- | --- | --- |
| Máy đạt, không đạt, chưa biết | Lọc trang Máy theo từng tiêu chí, chỉnh mốc thời gian | 3, 8 | 26 |
| Khối Tình trạng bảo vệ, khối Cài đặt Agent | Đếm Máy, bấm vào số thì mở đúng danh sách | 4, 7 | 27 |
| Khối Đối tượng nguy hại, khối Tình hình xử lý | Thấy thứ gì ở nhiều Máy nhất, cảnh báo nào chờ lâu nhất | 6, 7 | 28 |
| Xu hướng | Xem 30 ngày qua tốt lên hay xấu đi | 5 | 29 |

Phần dễ sai nhất là **một Máy được đếm khác nhau ở hai chỗ**: dashboard nói 41 Máy không đạt mà danh sách mở ra 38. Vì vậy sáu tiêu chí chỉ viết một lần (mục 3), và mỗi con số có sẵn bộ lọc của nó (mục 7). Phần dễ sai thứ hai là số liệu 03:00: ghi hai lần, ghi nhầm ngày, hoặc hiện ngày thiếu thành số 0 (mục 5).

Không có container, topic hay kho mới. Ngoài phạm vi: mẫu báo cáo và tệp PDF, CSV (ticket 30–34); dashboard tự sắp xếp hay chọn khối; tính lại số liệu của ngày đã qua; gửi cảnh báo khi số Máy không đạt tăng.

### 1.1 Đã chốt

**Đã chốt** (người dùng, 29/12/2026).

| Q | Nội dung dùng ở đây | Mục |
| --- | --- | --- |
| 10 | Một dashboard chung cho ba vai trò, lọc theo nhóm và khoảng thời gian, bấm vào số thì mở danh sách đã lọc. Trang mở đầu vẫn là Cảnh báo | 7, 11 |
| 11 | Mỗi ngày ghi một lần số Máy theo từng tình trạng của mỗi nhóm, giữ 365 ngày | 5 |
| 15 | Mỗi service tự đếm phần của mình; không có service dashboard | 4, 6 |
| 24 | Sáu tiêu chí và mốc của chúng; Administrator chỉnh, dùng chung cả tổ chức; thiếu tin thì là chưa biết | 3, 8 |
| 25 | 10 đối tượng ở nhiều Máy nhất trong khoảng đang chọn, bỏ cảnh báo đã đánh dấu sai | 6.2 |
| 29 | Số liệu theo ngày tính theo cây nhóm của đúng ngày đó, dời hay xoá nhóm không đổi số cũ | 5 |
| 33 | Chỉ đếm Máy còn Agent hiện hành; ghi lúc 03:00; mặc định 24 giờ, chọn được 7 và 30 ngày; làm mới mỗi phút | 4, 5, 11 |
| 35 | 10.000 Máy, 1 triệu cảnh báo: p95 trong 2 giây; tắt một service chỉ mất khối của nó | 12, 18 |

### 1.2 Các điểm duyệt cùng LLD

Đề xuất của người viết, chưa chốt. Đ3 là điểm duy nhất hỏi lại một điều người dùng đã chốt (Q24).

| # | Đề xuất | Nếu không theo |
| --- | --- | --- |
| Đ1 | Tính sáu tiêu chí ngay lúc đọc, từ một chuỗi phép nối SQL. Không lưu kết quả của từng Máy, không có bộ nhớ đệm (mục 3) | Lưu kết quả thì phải cập nhật khi thời gian trôi qua, không chỉ khi Máy có tin: Máy im lặng tới ngày thứ bảy không sinh sự kiện nào. Đổi một mốc phải ghi lại 10.000 dòng. Đo được 0,3 giây cho 10.000 Máy nên chưa cần đổi lấy hai rủi ro đó |
| Đ2 | Không chê Máy về việc server đang không cho nó làm: phiên bản Agent đang bị ngừng, gói không còn trong kho, đang khoá sau khi khôi phục, bộ nhận diện đang tạm dừng. Mở lại thì bắt đầu đếm từ lúc mở (mục 3.4) | Administrator ngừng một bản lỗi thì bảy ngày sau cả tổ chức thành không đạt, vì một quyết định đúng |
| Đ3 | Bộ nhận diện: đếm 3 ngày từ lúc Máy **bắt đầu đi sau**, không đếm lại mỗi khi có bản mới (mục 3.5). Đây là cách hiểu khác chữ của Q24, **chờ người dùng chốt** | Phát hành mỗi ngày thì không Máy nào từng vi phạm tiêu chí này, kể cả Máy online hỏng bộ cập nhật cả tháng |
| Đ4 | Lưu số **riêng** của từng nhóm kèm đường đi từ gốc tới nhóm trong đúng ngày đó; số gồm nhóm con được cộng lúc đọc (mục 5.1). Spec viết "cả số riêng và số gồm nhóm con"; cách này trả lời được cả hai | Lưu hai số thì người chỉ được cấp vài nhóm con vẫn không dùng được số gộp sẵn, vì số đó có cả nhóm họ không được xem |
| Đ5 | Đồng hồ sai làm sinh một dòng ở ngày tương lai thì trang không hiện nó, và dòng đó được thay lúc 03:00 của ngày ấy. Chỉ xoá khi ghi lại được ngay, nên đồng hồ lùi không làm ngày nào mất số liệu; có một ca hẹp mà ngày mới nhất bị thay bằng số muộn hơn. Không ai phải xoá tay (mục 5.3) | Đồng hồ nhảy tới một lần là một ngày trong tương lai mang số cũ mãi, hoặc phải có người xoá tay trong database |
| Đ6 | Bốn tuyến REST, trình duyệt gọi song song. Hai khối về Máy dùng chung một lần đếm (mục 9.3) | Một tuyến gom cả bốn thì khối chậm nhất giữ cả trang, hoặc phải trả nửa kết quả trong một phản hồi 200 |
| Đ7 | Hai khối về cảnh báo và trang Cảnh báo bung nhóm bằng bản chép cây nhóm có sẵn ở Alert Management, không hỏi Agent Management (mục 6.1). Nhóm vừa tạo hay vừa dời có hiệu lực ở đây sau tối đa 10 giây | Agent Management dừng thì hai khối này cũng mất khi đang chọn nhóm, trái Q35 |
| Đ8 | Xếp hạng đối tượng chỉ gồm mã băm, địa chỉ IP và tài khoản; bỏ tên tệp, đường dẫn, ba tài khoản hệ thống của Windows ở mọi cách viết, và địa chỉ chỉ chính máy đó như `127.0.0.1` (mục 6.2) | `svchost.exe`, `C:\Windows\System32\…` và `NT AUTHORITY\SYSTEM` luôn đứng đầu, vì Máy nào cũng có |
| Đ9 | Xếp hạng đọc tối đa 100.000 cảnh báo mới nhất trong khoảng. Nhiều hơn thì khối tự rút ngắn khoảng và ghi rõ "từ 14:20 ngày 12/01" (mục 6.2) | 541.000 cảnh báo trong 30 ngày thì câu đếm mất 5 giây rồi bị huỷ, đúng lúc tổ chức đang có chuyện |
| Đ10 | Danh sách "Mới chờ lâu nhất" không theo khoảng đang chọn, chỉ theo nhóm (mục 6.3) | Chọn 24 giờ thì cảnh báo bị quên 20 ngày biến mất khỏi đúng chỗ dùng để tìm nó |
| Đ11 | Mỗi service chạy tối đa hai câu đếm dashboard cùng lúc, còn lại xếp hàng (mục 13) | Mỗi service có 10 kết nối tới PostgreSQL. Mười người cùng mở dashboard là đủ chặn việc nhận tin của Agent |

## 2. Ví dụ xuyên suốt

Ngày 14/01, giờ Việt Nam. Tổ chức có nhóm "Kế toán" (20 Máy) với nhóm con "Kho" (6 Máy). Mốc đang dùng là mốc mặc định ở Q24.

1. 09:00 `quantri` mở **Dashboard**. Khối Tình trạng bảo vệ, số liệu lúc 09:00:12: 26 Máy, 21 đạt, 3 không đạt, 2 chưa biết.
2. Ba Máy không đạt: KT-05 bị tắt lớp bảo vệ từ 08:40; KT-07 không thấy từ 06/01; KT-09 online mà bộ nhận diện vẫn là bản của 09/01, dù ngày nào cũng có bản mới. KT-07 cũng 8 ngày chưa lên bộ nhận diện mới nên bị tính ở cả hai tiêu chí: tổng của sáu số vi phạm có thể lớn hơn số Máy không đạt, và khối ghi rõ điều đó.
3. `quantri` bấm vào số 2 ở dòng Bộ nhận diện. Trang Máy mở với bộ lọc "Không đạt: Bộ nhận diện", đúng hai dòng: KT-07, KT-09.
4. Hai Máy chưa biết là KHO-01 và KHO-02: Agent bản cũ, không báo lớp bảo vệ. Chúng không bị gọi là không đạt.
5. `quantri` mở **Mốc đánh giá Máy**, đổi "không thấy Agent quá" từ 7 thành 14 ngày. Lần làm mới sau, tiêu chí kết nối còn 0 Máy. KT-07 vẫn không đạt vì bộ nhận diện.
6. `an` là SOC Analyst, chỉ được cấp nhóm "Kế toán", không được cấp "Kho". `an` thấy 20 Máy: 17 đạt, 3 không đạt. Không có gì cho `an` biết "Kho" có 6 Máy.
7. 11:00 người vận hành dừng Agent Management để nâng cấp. Hai khối về Máy và xu hướng ghi "Chưa đọc được. Thử lại sau". Hai khối về cảnh báo vẫn hiện, kể cả khi đang chọn nhóm "Kế toán".
8. Khối Đối tượng nguy hại, 7 ngày: mã băm `9f86…` ở 12 Máy, 40 cảnh báo. Bấm vào thì trang Cảnh báo mở đúng 40 cảnh báo đó.
9. 03:00 ngày 15/01 máy chủ đang tắt để bảo trì, 07:30 chạy lại. 07:31 số liệu của ngày 15/01 được ghi, biểu đồ nói rõ "ghi lúc 07:31". Ngày 11/01 máy chủ tắt cả ngày: cột ngày đó để trống, có chữ "Không có số liệu".
10. 10:00 ngày 16/01 nhóm "Kho" được dời sang "Hậu cần". Xu hướng của "Kế toán" từ 15/01 về trước vẫn gồm 6 Máy của "Kho".

## 3. Sáu tiêu chí

### 3.1 Bảng kết quả

Mỗi tiêu chí cho `ok` (đạt), `violated` (vi phạm) hoặc `unknown` (chưa biết). Máy là **không đạt** khi có một tiêu chí vi phạm; không có vi phạm mà có tiêu chí chưa biết thì là **chưa biết**; còn lại là **đạt**. Máy vừa vi phạm vừa chưa biết là không đạt, và vẫn được đếm ở cả hai dòng tiêu chí.

| Tiêu chí | Vi phạm khi | Chưa biết khi | Mốc, giới hạn chỉnh |
| --- | --- | --- | --- |
| `protection` Lớp bảo vệ | Bị tắt hoặc lỗi, theo bảng ở [LLD 9.4 mục 24](09-04-ket-qua-bao-ve-tai-may.md#24-trang-bộ-lọc-quyền-máy-không-đạt) | Agent không báo, hoặc đang nối mà quá 3 phút không báo | Không có |
| `connection` Kết nối | Không thấy Agent quá mốc. Chưa mở phiên nào thì đếm từ lúc đăng ký | Không bao giờ | 7 ngày, 1–90 |
| `policy` Policy | Áp dụng lỗi, hoặc chờ quá mốc | Agent chưa hỗ trợ một mục | 24 giờ, 1–720 |
| `content` Bộ nhận diện | Đi sau bản để so quá mốc (mục 3.5), gồm cả Máy nạp lỗi và Máy đang giữ bản đã bị rút | Agent chưa hỗ trợ hoặc chưa báo | 3 ngày, 1–30 |
| `agent_version` Phiên bản Agent | Dưới đích của nhóm quá mốc, gồm cả Máy nâng cấp lỗi | Agent chưa hỗ trợ | 7 ngày, 1–90 |
| `scan` Quét | Lần quét gần nhất đã quá mốc. Chưa quét lần nào thì đếm từ lúc đăng ký | Agent chưa hỗ trợ lệnh quét và chưa từng báo lần quét nào | 30 ngày, 1–365 |

Không áp dụng thì là đạt: nhóm không đặt phiên bản đích, tổ chức chưa phát hành bộ nhận diện nào, Máy chạy phiên bản cao hơn đích.

### 3.2 Một chuỗi phép nối, bốn nơi dùng

Định nghĩa là một hằng SQL trong Agent Management, nối theo đúng thứ tự dưới đây. Dashboard, bộ lọc và cột của trang Máy, số liệu theo ngày, và danh sách Máy mà Report Service sẽ đọc đều ghép hằng này. Không nơi nào viết lại một tiêu chí bằng Go, TypeScript hay một câu SQL khác.

| Thứ tự | Mảnh | Nguồn |
| --- | --- | --- |
| 1 | `presence_clock`, phiên và chứng chỉ (`s`, `c`, `state`) | `machinePresenceClock`, `machineConnectionJoin` đang có |
| 2 | Policy (`ps`) | `machinePolicyJoin` đang có |
| 3 | Phiên bản Agent (`vt`, `va`, `up`) | `upgradeStateJoin` đang có ([06.21 mục 5.2](21-nang-cap-agent.md#52-trạng-thái-hiện-trên-trang)) |
| 4 | Bản đang phát hành và bản trước (`re`, `pr`) | Hai dòng `LEFT JOIN content_release` của [06.20 mục 23.2](20-update-service.md). Không cần phần tìm nhóm thử |
| 5 | Bộ nhận diện (`ref`, `lag`, `content`) | 06.20 mục 28, viết lại ở mục 3.3 |
| 6 | Lớp bảo vệ (`p`, `protection`) | LLD 9.4 mục 24 |
| 7 | Sáu tiêu chí (`rule`, `verdict`) | Mục 3.4 |

Hai quy tắc bắt buộc với mọi câu dùng chuỗi này:

- **Một mốc giờ.** Mọi phép so dùng `presence_clock.as_of`, là một giá trị truyền vào, không gọi `now()` ở từng tiêu chí. Khối trên trang ghi đúng giờ này.
- **Tắt JIT và kế hoạch dùng chung** trong giao dịch đọc: `SET LOCAL jit = off` và `SET LOCAL plan_cache_mode = force_custom_plan`. JIT là việc PostgreSQL dịch câu truy vấn ra mã máy trước khi chạy. Câu này có hàng trăm biểu thức, nên để JIT như mặc định thì mất 2,7 giây, tắt đi còn 0,3 giây (mục 18.2).

### 3.3 Đoạn bộ nhận diện, viết lại để chạy nhanh

Thay cho khối SQL ở 06.20 mục 28; nghĩa của `content.state` không đổi. Khi duyệt LLD này thì khối dưới đây chuyển về 06.20 mục 28 và mục này chỉ còn lời giải thích. Bốn chỗ khác:

1. Bí danh `s`, `ap`, `l` đổi thành `cs`, `cp`, `cl`. `s` đã là phiên ở mảnh 1, nên nối nguyên văn thì PostgreSQL báo trùng tên.
2. Phép `EXISTS` tìm lệnh rút chạy lại cho từng Máy. Có 1.900 lần phát hành và mọi Máy ở bản cũ thì riêng nó mất hơn 2 giây. Phép nối `lag` tính một lần cho mỗi bộ nhận diện khác nhau đang chạy, thường chỉ vài chục.
3. `lag` cũng trả lời "Máy đi sau từ bao giờ" (mục 3.5).
4. `OFFSET 0` ở cuối `content`: không có nó, PostgreSQL chép cả biểu thức vào từng chỗ đọc `content.state` rồi tính lại mỗi chỗ một lần.

```sql
-- Nối tiếp sau re và pr. Định nghĩa duy nhất của "bộ nhận diện của Máy này ra sao".
LEFT JOIN agent_status_report cs ON cs.agent_id = a.agent_id -- Bản Máy đang chạy, theo Status gần nhất.
LEFT JOIN agent_policy cp ON cp.agent_id = a.agent_id AND cp.section = 'content' -- Agent có hỗ trợ mục này không.
-- Bản để so: bản đang phát hành; nó đang tạm dừng thì so với bản trước, vì server không cho Máy lên nó. Không có bản trước thì vẫn so với nó.
LEFT JOIN content_release ref ON ref.release_id = CASE WHEN re.paused_at IS NOT NULL AND pr.release_id IS NOT NULL THEN pr.release_id ELSE re.release_id END
LEFT JOIN content_load cl ON cl.release_id = ref.release_id AND cl.agent_id = a.agent_id AND cl.state = 'failed' -- Kể cả lỗi mang dấu trước: Máy đã chết vì bản này thì không thử lại chỉ vì có dấu mới.
LEFT JOIN (
  WITH releases AS MATERIALIZED ( -- Đổi phiên bản từ chữ sang mảng số một lần cho mỗi lần phát hành, không phải một lần cho mỗi cặp.
    SELECT string_to_array(version, '.')::int[] AS version, effective_from, withdraw_mark, string_to_array(withdraw_above, '.')::int[] AS withdraw_above,
           effective_from IS NOT NULL AND bad_at IS NULL AND paused_at IS NULL AS counts -- Đã ra mọi Máy, không bị đánh dấu lỗi, không đang tạm dừng: Máy đáng lẽ phải lên được.
    FROM content_release
  ), running AS MATERIALIZED ( -- Các cặp (bản, dấu) khác nhau mà Máy đang chạy.
    SELECT DISTINCT content_version, COALESCE(content_mark, 0) AS mark, string_to_array(NULLIF(content_version, ''), '.')::int[] AS version
    FROM agent_status_report WHERE content_version IS NOT NULL
  )
  SELECT v.content_version, v.mark,
         -- Lần đầu có một bản cao hơn bản Máy đang chạy. Máy chưa có bản nào thì mọi bản đều cao hơn.
         min(r.effective_from) FILTER (WHERE r.counts AND (v.version IS NULL OR r.version > v.version)) AS since,
         -- Còn một lệnh rút mà Máy chưa làm theo: dấu của lệnh mới hơn dấu của Máy, và bản của Máy nằm trong phần bị rút.
         COALESCE(bool_or(r.withdraw_mark > v.mark AND v.version IS NOT NULL AND (r.withdraw_above IS NULL OR v.version > r.withdraw_above)), false) AS withdrawn
  FROM running v CROSS JOIN releases r GROUP BY v.content_version, v.mark
) lag ON lag.content_version = cs.content_version AND lag.mark = COALESCE(cs.content_mark, 0)
CROSS JOIN LATERAL (SELECT CASE
  WHEN ref.release_id IS NULL THEN 'none' -- Chưa phát hành bản nào: không áp dụng.
  WHEN cs.content_version IS NULL THEN CASE WHEN cp.supported IS FALSE THEN 'unsupported' ELSE 'unknown' END
  WHEN cs.content_version = ref.version THEN 'current'
  WHEN lag.withdrawn THEN 'withdrawn' -- Có lệnh rút mà Máy chưa làm theo. Xét trước 'failed': Máy ở bản xấu là chuyện gấp hơn chuyện nó từng nạp hỏng bản khác.
  WHEN cl.agent_id IS NOT NULL THEN 'failed' -- Nạp bản này bị lỗi, vẫn dùng bản cũ.
  WHEN cs.content_version = '' OR string_to_array(cs.content_version, '.')::int[] < string_to_array(ref.version, '.')::int[] THEN 'behind'
  ELSE 'ahead' END AS state -- Cao hơn mà không ai bảo rời: đang thử, hoặc vừa rời nhóm thử.
  OFFSET 0 -- Rào: tính state một lần cho mỗi Máy.
) AS content
```

### 3.4 Sáu tiêu chí

```sql
-- Nối cuối chuỗi. Định nghĩa duy nhất của Máy đạt, không đạt, chưa biết (Q24). k là các mốc đang dùng.
LEFT JOIN agent_last_scan ls ON ls.agent_id = a.agent_id -- Lần quét gần nhất Agent đã báo.
LEFT JOIN ( -- Lần gần nhất phiên bản đích được mở lại sau khi bị ngừng.
  SELECT version, max(resumed_at) AS at FROM agent_version_halt WHERE resumed_at IS NOT NULL GROUP BY version
) resumed ON resumed.version = vt.target
CROSS JOIN compliance_threshold k -- Bảng một dòng (mục 8). Lúc ghi số liệu theo ngày thì thay bằng dòng compliance_day vừa ghi (mục 5.2), cùng tên cột.
CROSS JOIN LATERAL (SELECT
  CASE WHEN protection.state = 'on' THEN 'ok'
       WHEN protection.state = 'unknown' THEN 'unknown'
       WHEN protection.state = 'error' AND p.reason = 'no_content' AND content.state = 'none' THEN 'ok' -- Chưa phát hành bộ nhận diện nào: thiếu nó không phải lỗi của Máy.
       ELSE 'violated' END AS protection,
  -- Máy chưa mở phiên nào không có dòng s: đếm từ lúc đăng ký.
  CASE WHEN presence_clock.as_of > COALESCE(s.last_seen_at, s.opened_at, a.enrolled_at) + make_interval(days => k.connection_days)
       THEN 'violated' ELSE 'ok' END AS connection,
  CASE ps.policy_state
       WHEN 'applied' THEN 'ok' WHEN 'failed' THEN 'violated' WHEN 'unsupported' THEN 'unknown'
       -- Đang chờ. waiting_since là mục chờ lâu nhất. GREATEST bỏ qua NULL, nên Máy chưa có mốc nào vẫn đếm từ lúc đăng ký.
       ELSE CASE WHEN presence_clock.as_of > GREATEST(ps.waiting_since, a.group_changed_at, a.enrolled_at) + make_interval(hours => k.policy_hours)
                 THEN 'violated' ELSE 'ok' END END AS policy,
  CASE WHEN content.state IN ('unsupported', 'unknown') THEN 'unknown'
       WHEN content.state IN ('behind', 'withdrawn', 'failed')
         AND ref.paused_at IS NULL -- Bản để so đang tạm dừng: server không cho Máy lên, nên không chê Máy.
         AND presence_clock.as_of > GREATEST(COALESCE(lag.since, ref.effective_from), a.enrolled_at) + make_interval(days => k.content_days)
       THEN 'violated' ELSE 'ok' END AS content,
  CASE WHEN up.state IS NULL OR up.state IN ('on_target', 'higher') THEN 'ok' -- NULL: nhóm không đặt đích.
       WHEN up.state = 'unsupported' THEN 'unknown'
       WHEN va.blocked IS NULL -- Đang ngừng, thiếu gói hoặc đang khoá sau khi khôi phục: Máy có muốn cũng không lên được (Đ2).
         -- Đếm từ mốc muộn nhất: lúc đặt đích, lúc Máy vào nhóm, lúc đăng ký, lúc mở lại phiên bản, lúc mở khoá sau khi khôi phục.
         AND presence_clock.as_of > GREATEST(vt.decided_at, a.group_changed_at, a.enrolled_at, resumed.at,
           (SELECT max(released_at) FROM agent_upgrade_lock)) + make_interval(days => k.agent_version_days)
       THEN 'violated' ELSE 'ok' END AS agent_version,
  CASE WHEN ls.agent_id IS NULL AND NOT 1 = ANY(a.supported_commands) THEN 'unknown' -- 1 là lệnh quét. Agent cũ không báo lần quét nào.
       WHEN presence_clock.as_of > GREATEST(ls.finished_at, a.enrolled_at) + make_interval(days => k.scan_days)
       THEN 'violated' ELSE 'ok' END AS scan
  OFFSET 0 -- Rào: mỗi tiêu chí tính một lần cho mỗi Máy, dù bên ngoài đọc nó mười lần.
) AS rule
CROSS JOIN LATERAL (SELECT CASE
  WHEN 'violated' IN (rule.protection, rule.connection, rule.policy, rule.content, rule.agent_version, rule.scan) THEN 'violated'
  WHEN 'unknown' IN (rule.protection, rule.connection, rule.policy, rule.content, rule.agent_version, rule.scan) THEN 'unknown'
  ELSE 'ok' END AS result
) AS verdict
```

- **Bỏ `OFFSET 0` là câu đếm chậm bốn lần** mà không test đúng sai nào bắt được. Chú thích ở mã phải nói vậy, và bài đo ở mục 14 có trần thời gian.
- `va.blocked` hiện trong mã có hai giá trị `halted`, `package_missing`. Giá trị thứ ba, `restore_locked`, vào cùng ticket làm khoá sau khôi phục (06.21 mục 10.1); câu trên không phải sửa.
- Quét dùng `finished_at` là giờ Máy, kẹp không vượt giờ server nhận. Đây cũng là giờ trang Máy đang hiện, nên hai chỗ không cãi nhau. Đồng hồ Máy chạy chậm 40 ngày thì tiêu chí quét sai; Máy đó đã có dấu lệch đồng hồ ở trang Tình trạng thu thập.
- Đặt policy mới chiều thứ Sáu rồi mọi người tắt máy: sáng thứ Hai các Máy đó vi phạm tiêu chí policy tới khi bật lên. Đúng chữ của Q24. Administrator nới mốc lên 72 giờ được.

### 3.5 Mốc 3 ngày khi ngày nào cũng có bản mới

Đây là [việc mở 8 của 06.20](20-update-service.md). Q24 viết "sau 3 ngày chưa lên bản đang phát hành". Hiểu theo từng chữ thì đếm từ lúc bản **đang phát hành** ra mọi Máy. Phát hành mỗi ngày một bản thì mốc đó không bao giờ quá 1 ngày tuổi, nên không Máy nào vi phạm.

| Máy KT-09 dừng ở bản của 09/01, từ 10/01 mỗi ngày một bản | Đếm từ bản mới nhất | Đếm từ lúc bắt đầu đi sau (Đ3) |
| --- | --- | --- |
| 11/01 | Đạt | Đạt, mới 1 ngày |
| 14/01 | Đạt, bản mới nhất mới ra hôm nay | **Vi phạm**, đã đi sau 4 ngày |
| 14/02 | Vẫn đạt | Vi phạm |

Máy online mà bộ cập nhật hỏng chính là thứ tiêu chí này sinh ra để tìm. Tắt máy lâu thì tiêu chí kết nối bắt được sau 7 ngày, còn hỏng cập nhật thì không tiêu chí nào khác thấy.

`lag.since` là lúc sớm nhất có một bản **cao hơn** bản Máy đang chạy mà Máy đáng lẽ phải lên được: đã ra mọi Máy, không bị đánh dấu lỗi, không đang tạm dừng. Máy mỗi ngày lên một bản thì `since` cũng dời mỗi ngày, nên không bao giờ bị chê oan.

Nếu người dùng giữ cách đếm theo chữ, đổi đúng một biểu thức ở mục 3.4: `COALESCE(lag.since, ref.effective_from)` thành `ref.effective_from`. Không bảng nào đổi. **Đã đưa vào bản nháp, chưa chốt** (việc mở 1).

## 4. Đếm Máy cho hai khối

Khối Tình trạng bảo vệ và khối Cài đặt Agent đọc từ **một** câu, trong một ảnh chụp của database, nên tổng của hai khối luôn bằng nhau. `GROUPING SETS` cho phép một lần quét trả nhiều cách nhóm: toàn bộ, theo phiên bản, theo kết nối, theo trạng thái nâng cấp, theo bộ nhận diện.

```sql
-- $1 giờ của số liệu; $2 180 giây im lặng thì coi là mất kết nối; $3 30 ngày thì coi là mất; $4 true khi người xem có mọi nhóm;
-- $5 các nhóm được cấp; $6 nhóm đang chọn, NULL khi không lọc hoặc khi chọn nhóm gốc.
WITH presence_clock AS (
  SELECT $1::timestamptz AS as_of, make_interval(secs => $2) AS silence, make_interval(secs => $3) AS lost_after
), classified AS MATERIALIZED ( -- Mỗi Máy một dòng, đã có đủ kết quả.
  SELECT a.agent_version AS version, state.connection AS link, COALESCE(up.state, 'none') AS upgrade_state, content.state AS content_state,
         verdict.result, rule.* -- Sáu cột cùng tên tiêu chí: protection, connection, policy, content, agent_version, scan.
  FROM agent a
  /* chuỗi phép nối ở mục 3.2 */
  WHERE a.lifecycle IN ('active', 'lost') -- Máy còn Agent hiện hành (Q33). Tối đa một dòng một Máy.
    AND ($4 OR a.group_id = ANY($5::uuid[])) -- Phạm vi của người xem, luôn có mặt.
    AND ($6::uuid IS NULL OR a.group_id IN (/* groupsUnder(6): nhóm đó và mọi nhóm bên dưới */))
)
SELECT GROUPING(version, link, upgrade_state, content_state) AS cut, -- 15: toàn bộ. 7: theo phiên bản. 11: theo kết nối. 13: theo nâng cấp. 14: theo bộ nhận diện.
  COALESCE(version, link, upgrade_state, content_state, '') AS value, -- Giá trị của cách nhóm đó; rỗng ở dòng toàn bộ.
  count(*) AS machines,
  count(*) FILTER (WHERE result = 'ok') AS ok, count(*) FILTER (WHERE result = 'violated') AS violated, count(*) FILTER (WHERE result = 'unknown') AS unknown,
  count(*) FILTER (WHERE protection = 'violated') AS protection_violated, count(*) FILTER (WHERE connection = 'violated') AS connection_violated,
  count(*) FILTER (WHERE policy = 'violated') AS policy_violated, count(*) FILTER (WHERE content = 'violated') AS content_violated,
  count(*) FILTER (WHERE agent_version = 'violated') AS agent_version_violated, count(*) FILTER (WHERE scan = 'violated') AS scan_violated,
  count(*) FILTER (WHERE protection = 'unknown') AS protection_unknown, count(*) FILTER (WHERE connection = 'unknown') AS connection_unknown,
  count(*) FILTER (WHERE policy = 'unknown') AS policy_unknown, count(*) FILTER (WHERE content = 'unknown') AS content_unknown,
  count(*) FILTER (WHERE agent_version = 'unknown') AS agent_version_unknown, count(*) FILTER (WHERE scan = 'unknown') AS scan_unknown
FROM classified
GROUP BY GROUPING SETS ((), (version), (link), (upgrade_state), (content_state))
```

- `$1` là đồng hồ của Agent Management, đúng giá trị mà danh sách Máy đang dùng (`presenceNow`).
- Không có Máy nào thì chỉ có dòng toàn bộ với mọi số bằng 0; trang ghi "Chưa có Máy nào trong nhóm này".
- Phiên bản Agent là chữ do Agent khai, nên có thể có rất nhiều giá trị. Service trả 50 phiên bản nhiều Máy nhất, phần còn lại gộp vào một số "phiên bản khác". Đây là số duy nhất không bấm được.
- Trong khối Cài đặt Agent chỉ dùng cột `machines` của bốn cách nhóm.

## 5. Số liệu theo ngày

### 5.1 Hai bảng

```sql
-- +goose Up
-- Mỗi ngày một dòng: ngày đó đã có số liệu, ghi lúc nào, theo mốc nào (LLD 9.14 mục 5).
CREATE TABLE compliance_day (
  day date PRIMARY KEY, -- Ngày theo giờ Việt Nam. Khoá này là thứ giữ cho mỗi ngày chỉ có một bản, dù nhiều tiến trình cùng ghi.
  recorded_at timestamptz NOT NULL, -- Giờ PostgreSQL lúc ghi, cũng là mốc giờ mà mọi tiêu chí so với. Khác 03:00 khi phải ghi bù.
  seq bigint NOT NULL GENERATED ALWAYS AS IDENTITY, -- Thứ tự ghi thật, không phụ thuộc đồng hồ: nhờ nó nhận ra dòng do đồng hồ chạy sai sinh ra.
  -- Năm mốc đang dùng lúc đó, cùng tên cột với compliance_threshold: xu hướng nhảy vì đổi mốc thì biểu đồ nói được.
  connection_days smallint NOT NULL,
  policy_hours smallint NOT NULL,
  content_days smallint NOT NULL,
  agent_version_days smallint NOT NULL,
  scan_days smallint NOT NULL
);

-- Mỗi ngày mỗi nhóm một dòng, kể cả nhóm không có Máy. Số là số RIÊNG của nhóm, chưa gồm nhóm con.
CREATE TABLE compliance_day_group (
  day date NOT NULL REFERENCES compliance_day (day) ON DELETE CASCADE, -- Xoá một ngày là xoá cả phần của các nhóm.
  group_id uuid NOT NULL, -- Không có khoá ngoại tới agent_group: số cũ phải còn khi nhóm không còn.
  path uuid[] NOT NULL, -- Đường từ nhóm gốc tới chính nhóm này theo cây của đúng ngày đó (Q29).
  machines integer NOT NULL, -- Máy còn Agent hiện hành trong nhóm.
  ok integer NOT NULL,
  violated integer NOT NULL,
  unknown integer NOT NULL,
  -- Số Máy vi phạm, rồi số Máy chưa biết, của từng tiêu chí.
  protection_violated integer NOT NULL, connection_violated integer NOT NULL, policy_violated integer NOT NULL,
  content_violated integer NOT NULL, agent_version_violated integer NOT NULL, scan_violated integer NOT NULL,
  protection_unknown integer NOT NULL, connection_unknown integer NOT NULL, policy_unknown integer NOT NULL,
  content_unknown integer NOT NULL, agent_version_unknown integer NOT NULL, scan_unknown integer NOT NULL,
  PRIMARY KEY (day, group_id),
  CHECK (machines = ok + violated + unknown), -- Mỗi Máy thuộc đúng một trong ba kết quả.
  CHECK (path[cardinality(path)] = group_id) -- Đường đi phải kết thúc ở chính nhóm này, không thì phép cộng theo nhóm cha đếm sai.
);

-- Không có quyền UPDATE: số đã ghi không sửa được. DELETE chỉ trên bảng ngày; dòng của nhóm bị xoá theo.
GRANT SELECT, INSERT, DELETE ON compliance_day TO agent_management_runtime;
GRANT SELECT, INSERT ON compliance_day_group TO agent_management_runtime;

-- +goose Down
DROP TABLE compliance_day_group, compliance_day; -- Mất lịch sử; không dựng lại được.
```

Vì sao lưu số riêng cùng đường đi, thay vì lưu thêm số gộp (Đ4): người chỉ được cấp vài nhóm phải cộng đúng các nhóm đó. Số gộp sẵn của nhóm cha có cả nhóm họ không được xem, nên không dùng cho họ được. Có đường đi thì một câu cộng đúng cho cả hai loại người xem (mục 5.4). Cỡ dữ liệu: 1.000 nhóm trong 365 ngày là 365.000 dòng (đo ở mục 18.2).

### 5.2 Ghi

Mỗi tiến trình Agent Management chạy một lượt mỗi phút, suốt ngày. Một lượt là một giao dịch `READ COMMITTED`. Câu đầu tiên là `SELECT clock_timestamp()`; giá trị đó đi vào ba câu dưới, để cả lượt dùng một giờ và để test đặt được giờ tuỳ ý. Câu 2 không trả dòng nào thì commit luôn, không chạy câu 3. Câu 1 có cùng hai điều kiện với câu 2 (đã qua 03:00, không vừa khôi phục), nên **chỉ xoá khi ghi lại được ngay trong cùng giao dịch**: không ngày nào mất số cũ mà chưa có số mới.

```sql
-- $1 ở câu 1 và 2: giờ PostgreSQL vừa đọc. Đặt trong giao dịch trước ba câu: JIT và kế hoạch như mục 3.2; statement_timeout 60 giây; idle_in_transaction_session_timeout 60 giây,
-- để tiến trình mất điện giữa giao dịch không giữ ngày này mãi.

-- Câu 1. Bỏ dòng của hôm nay nếu nó do một đồng hồ chạy sai sinh ra (Đ5), để câu 2 ghi lại. Hai dấu hiệu, mỗi cái đủ một mình.
DELETE FROM compliance_day t
WHERE t.day = ($1::timestamptz AT TIME ZONE INTERVAL '+07:00')::date
  -- Hai điều kiện của câu 2. Thiếu chúng thì đồng hồ lùi về 01:00 của ngày mới nhất làm mất số đúng của ngày đó: xoá lúc 01:00, và nếu giờ
  -- được sửa trước khi đồng hồ sai tới 03:00 thì không bao giờ có gì thay.
  AND ($1::timestamptz AT TIME ZONE INTERVAL '+07:00')::time >= '03:00'
  AND NOT EXISTS (SELECT 1 FROM agent_restore_mark WHERE restored_at > $1::timestamptz - interval '1 hour')
  AND (EXISTS (SELECT 1 FROM compliance_day e WHERE e.day < t.day AND e.seq > t.seq) -- Một ngày trước hôm nay lại được ghi sau nó.
    -- Giờ ghi còn ở tương lai, và chưa ngày nào sau nó được ghi sau nó. Vế sau để đồng hồ lùi về 05:00 của một ngày cũ, từng ghi bù lúc 07:31,
    -- không xoá số đúng của ngày đó: các ngày kế tiếp đã được ghi sau nó.
    -- 2 phút là dung sai, để đồng hồ lùi vài giây không ghi lại cho mất công.
    OR t.recorded_at > $1::timestamptz + interval '2 minutes' AND NOT EXISTS (SELECT 1 FROM compliance_day e WHERE e.day > t.day AND e.seq > t.seq));

-- Câu 2. Giành ngày hôm nay. Không trả dòng nào thì dừng: chưa tới giờ, vừa khôi phục, hoặc đã có bản ghi.
INSERT INTO compliance_day (day, recorded_at, connection_days, policy_hours, content_days, agent_version_days, scan_days)
SELECT ($1::timestamptz AT TIME ZONE INTERVAL '+07:00')::date, $1::timestamptz,
       k.connection_days, k.policy_hours, k.content_days, k.agent_version_days, k.scan_days
FROM compliance_threshold k
WHERE ($1::timestamptz AT TIME ZONE INTERVAL '+07:00')::time >= '03:00' -- Q33. Sau 24:00 là ngày khác, nên hết ngày thì thôi, không ghi bù cho hôm qua.
  -- Vừa nạp lại một bản sao thì tình trạng của Máy là của lúc sao lưu. Đợi một giờ cho Agent nối lại và báo.
  AND NOT EXISTS (SELECT 1 FROM agent_restore_mark WHERE restored_at > $1::timestamptz - interval '1 hour')
ON CONFLICT (day) DO NOTHING -- Tiến trình khác đang ghi thì câu này chờ nó: nó commit thì bỏ qua, nó hỏng thì ghi thay.
RETURNING day, recorded_at;

-- Câu 3. Đếm và ghi mọi nhóm bằng một ảnh chụp. $1: recorded_at của câu 2; $2, $3 như mục 4; $4: day của câu 2.
INSERT INTO compliance_day_group (day, group_id, path, machines, ok, violated, unknown,
  protection_violated, connection_violated, policy_violated, content_violated, agent_version_violated, scan_violated,
  protection_unknown, connection_unknown, policy_unknown, content_unknown, agent_version_unknown, scan_unknown)
WITH RECURSIVE tree AS ( -- Đường đi của từng nhóm theo cây lúc này.
  SELECT group_id, ARRAY[group_id] AS path FROM agent_group WHERE group_id = '00000000-0000-4000-8000-000000000001' -- Nhóm gốc.
  UNION ALL
  SELECT g.group_id, t.path || g.group_id FROM agent_group g JOIN tree t ON g.parent_id = t.group_id
  WHERE NOT g.group_id = ANY(t.path) -- Dữ liệu hỏng có vòng thì vẫn dừng.
), presence_clock AS (
  SELECT $1::timestamptz AS as_of, make_interval(secs => $2) AS silence, make_interval(secs => $3) AS lost_after
), classified AS MATERIALIZED (
  SELECT a.group_id, verdict.result, rule.*
  FROM agent a
  /* chuỗi phép nối ở mục 3.2, với k là compliance_day của ngày $4 */
  WHERE a.lifecycle IN ('active', 'lost')
), counted AS (
  SELECT group_id, count(*) AS machines,
    count(*) FILTER (WHERE result = 'ok') AS ok, count(*) FILTER (WHERE result = 'violated') AS violated, count(*) FILTER (WHERE result = 'unknown') AS unknown,
    count(*) FILTER (WHERE protection = 'violated') AS pv, count(*) FILTER (WHERE connection = 'violated') AS cv, count(*) FILTER (WHERE policy = 'violated') AS lv,
    count(*) FILTER (WHERE content = 'violated') AS tv, count(*) FILTER (WHERE agent_version = 'violated') AS av, count(*) FILTER (WHERE scan = 'violated') AS sv,
    count(*) FILTER (WHERE protection = 'unknown') AS pu, count(*) FILTER (WHERE connection = 'unknown') AS cu, count(*) FILTER (WHERE policy = 'unknown') AS lu,
    count(*) FILTER (WHERE content = 'unknown') AS tu, count(*) FILTER (WHERE agent_version = 'unknown') AS au, count(*) FILTER (WHERE scan = 'unknown') AS su
  FROM classified GROUP BY group_id
)
SELECT $4::date, g.group_id,
  COALESCE(t.path, ARRAY['00000000-0000-4000-8000-000000000001'::uuid, g.group_id]), -- Nhóm không nối được tới gốc: đặt ngay dưới gốc, để tổng của cả tổ chức vẫn đủ.
  COALESCE(c.machines, 0), COALESCE(c.ok, 0), COALESCE(c.violated, 0), COALESCE(c.unknown, 0),
  COALESCE(c.pv, 0), COALESCE(c.cv, 0), COALESCE(c.lv, 0), COALESCE(c.tv, 0), COALESCE(c.av, 0), COALESCE(c.sv, 0),
  COALESCE(c.pu, 0), COALESCE(c.cu, 0), COALESCE(c.lu, 0), COALESCE(c.tu, 0), COALESCE(c.au, 0), COALESCE(c.su, 0)
FROM agent_group g LEFT JOIN tree t USING (group_id) LEFT JOIN counted c USING (group_id)
WHERE g.deleted_at IS NULL OR c.group_id IS NOT NULL; -- Nhóm đang dùng, và nhóm đã xoá mà vì lỗi nào đó còn Máy: không để Máy nào rơi khỏi tổng.
```

Giờ vừa đọc được so với đồng hồ của chính tiến trình. Lệch quá 2 phút thì huỷ giao dịch, bỏ lượt, ghi log và tăng số đo: một trong hai đồng hồ đang sai mà không biết cái nào, nên chưa ghi thì hơn. Lệch được sửa trong ngày thì vẫn ghi bù kịp.

### 5.3 Khi có nhiều tiến trình, khi dừng, khi đồng hồ sai

| Tình huống | Kết quả |
| --- | --- |
| Hai tiến trình cùng tới 03:00 | Câu 2 của tiến trình sau chờ khoá của khoá chính. Tiến trình trước commit thì câu sau không ghi gì. Mỗi ngày đúng một bản |
| Tiến trình chết sau câu 2, trước khi commit | Cả ba câu mất. Tiến trình khác, hoặc chính nó phút sau, ghi lại từ đầu. Không có ngày nào chỉ có dòng ngày mà thiếu dòng nhóm |
| Máy chủ của tiến trình mất điện giữa giao dịch | PostgreSQL chưa biết bên kia đã mất. Sau 60 giây nó tự huỷ giao dịch, lượt kế tiếp ghi được |
| Service dừng lúc 03:00, chạy lại 07:30 | Ghi lúc 07:31 với `recorded_at` thật. Trang ghi "ghi lúc 07:31" |
| Service dừng hết ngày | Ngày đó không có dòng. Trang để trống (Q11 không yêu cầu dựng lại, và không có gì để dựng) |
| Lượt ghi bắt đầu 23:59:59, xong 00:00:03 | Vẫn là số của ngày cũ: `day`, `recorded_at` lấy từ câu 2 và câu 3 dùng lại |
| Đồng hồ PostgreSQL lùi về một ngày đã có số liệu | Khoá chính chặn, câu 1 không xoá vì các ngày kế tiếp đã được ghi sau nó. Số cũ giữ nguyên |
| Đồng hồ lùi về trước 03:00 của ngày mới nhất đã ghi | Không xoá gì. Số của ngày đó còn nguyên, dù giờ được sửa trước hay sau nửa đêm |
| Đồng hồ lùi về sau 03:00 của ngày mới nhất, mà ngày đó được ghi muộn hơn giờ ấy | Dòng của ngày đó bị thay bằng số lúc này. Lùi trong cùng một ngày thì vẫn là số của ngày đó. Ghi bù lúc 07:31 rồi hôm sau đồng hồ lùi về 05:00 của hôm trước thì ngày hôm trước mang số của hôm sau: số mới muộn hơn số cũ nhiều nhất bằng quãng đồng hồ lùi. **Giới hạn đã biết**, xem dưới bảng |
| Đồng hồ lùi về một ngày từng bị bỏ trống | Ngày đó nhận số của hôm nay. Phép so với đồng hồ của tiến trình chặn được khi hai bên ở hai máy; cùng một máy thì không. Giới hạn đã biết: cần đồng hồ sai trúng đúng một ngày trống |
| Đồng hồ nhảy tới rồi được sửa về | Có một hoặc nhiều dòng ở ngày tương lai. Trang không đọc ngày sau hôm nay nên không thấy chúng. 03:00 của từng ngày ấy tới thật thì câu 1 thấy hôm qua được ghi sau nó, xoá nó, và câu 2 ghi lại bằng số đúng |
| Đồng hồ nhảy tới vài giờ, qua nửa đêm, rồi được sửa về | Ngày mai đã có dòng mà chưa có ngày nào ghi sau nó. Sang ngày đó trang vẫn không hiện nó, vì giờ ghi còn ở tương lai (mục 5.4). 03:00 câu 1 xoá và câu 2 ghi lại |
| Khôi phục PostgreSQL từ bản sao | Các ngày sau lúc sao lưu mất, để trống. Hôm nay được ghi bù sau một giờ; trong giờ đó cũng không dòng nào bị xoá |
| Đổi múi giờ của máy chủ | Không ảnh hưởng: ngày tính bằng khoảng `+07:00` ghi thẳng trong câu, không theo cấu hình |

Vì sao giới hạn trên không đóng được: "ghi lúc 07:31, rồi đồng hồ chỉ 05:00 cùng ngày" có hai cách hiểu. Hoặc 07:31 là giờ đúng và đồng hồ vừa lùi, hoặc 07:31 là giờ sai do đồng hồ nhảy tới và nay đã được sửa. Mọi thứ database ghi lại ở hai trường hợp giống hệt nhau, nên chỉ một đồng hồ khác mới phân biệt được, và phép so với đồng hồ của tiến trình ở mục 5.2 làm việc đó khi hai bên ở hai máy. Khi không phân biệt được thì chọn thay dòng, vì trường hợp sau có một nguyên nhân quen: máy chủ có đồng hồ phần cứng đặt theo giờ Việt Nam thì lúc khởi động chạy sớm 7 giờ, tới khi chỉnh được giờ qua mạng. Chọn nhầm chiều nào thì ngày đó vẫn có số liệu.

### 5.4 Đọc xu hướng

```sql
-- $1 true khi người xem có mọi nhóm; $2 các nhóm được cấp; $3 nhóm đang chọn, NULL khi không lọc hoặc khi chọn nhóm gốc; $4 số ngày, 1 tới 365; $5 giờ PostgreSQL.
SELECT d.day::date AS day, c.recorded_at, c.connection_days, c.policy_hours, c.content_days, c.agent_version_days, c.scan_days,
  COALESCE(sum(g.machines), 0) AS machines, COALESCE(sum(g.ok), 0) AS ok, COALESCE(sum(g.violated), 0) AS violated, COALESCE(sum(g.unknown), 0) AS unknown,
  COALESCE(sum(g.protection_violated), 0) AS protection_violated, COALESCE(sum(g.connection_violated), 0) AS connection_violated,
  COALESCE(sum(g.policy_violated), 0) AS policy_violated, COALESCE(sum(g.content_violated), 0) AS content_violated,
  COALESCE(sum(g.agent_version_violated), 0) AS agent_version_violated, COALESCE(sum(g.scan_violated), 0) AS scan_violated
FROM generate_series(($5::timestamptz AT TIME ZONE INTERVAL '+07:00')::date - ($4::int - 1),
                     ($5::timestamptz AT TIME ZONE INTERVAL '+07:00')::date, interval '1 day') AS d(day)
LEFT JOIN compliance_day c ON c.day = d.day::date AND c.recorded_at <= $5::timestamptz + interval '2 minutes' -- recorded_at NULL là ngày không có số liệu.
LEFT JOIN compliance_day_group g ON g.day = c.day
  AND ($1 OR g.group_id = ANY($2::uuid[])) -- Phạm vi hiện tại của người xem, áp cho cả ngày cũ.
  AND ($3::uuid IS NULL OR g.path @> ARRAY[$3::uuid]) -- Nhóm đang chọn và nhóm con của nó trong đúng ngày đó.
GROUP BY d.day, c.day ORDER BY d.day
```

- `recorded_at` là `NULL` nghĩa là **không có số liệu**, khác với có số liệu mà nhóm có 0 Máy. Trang phải phân biệt hai trường hợp (nhu cầu 61).
- Hôm nay trước lúc ghi thì cột cuối ghi "Chưa tới giờ ghi", không tính là ngày thiếu.
- Nhóm tạo sau ngày đó thì ngày đó có 0 Máy: đúng, vì nhóm chưa có.
- Quyền xét theo phạm vi **lúc xem**. Người vừa được cấp thêm nhóm thì thấy cả số cũ của nhóm đó.
- Report Service đọc cùng câu này với `$4` tới 365 (ticket 30).

### 5.5 Xoá sau 365 ngày

```sql
-- Mỗi giờ một lần. Tối đa 10 ngày một lượt để giao dịch ngắn. $1: giờ PostgreSQL.
DELETE FROM compliance_day WHERE day IN (
  SELECT t.day FROM compliance_day t
  WHERE t.day < ($1::timestamptz AT TIME ZONE INTERVAL '+07:00')::date - 365
    -- Chỉ xoá khi còn đủ 365 ngày mới hơn. Đồng hồ nhảy tới một năm thì mọi ngày đều "quá hạn", nhưng chỉ mất nhiều nhất bằng số ngày ghi sai.
    AND (SELECT count(*) FROM compliance_day newer WHERE newer.day > t.day) >= 365
  ORDER BY day LIMIT 10);
```

Trước câu này cũng có phép so hai đồng hồ như lượt ghi: lệch quá 2 phút thì bỏ lượt. Năm nào có 10 ngày trống thì 10 ngày cũ nhất được giữ thêm tới khi có số mới thay. Không ai thấy khác, vì trang và báo cáo chỉ đọc tới 365 ngày.

## 6. Hai khối về cảnh báo

Hai khối này do Alert Management đếm, từ database của nó. Không gọi service nào khác (Đ7).

**Mọi giao dịch đọc cảnh báo đặt `SET LOCAL plan_cache_mode = force_custom_plan`**, một dòng trong `inSnapshot`, nên trang Cảnh báo cũng được. Từ lượt thứ sáu trên cùng kết nối, PostgreSQL có thể thôi xét giá trị tham số và dùng một kế hoạch chung cho mọi người xem. Kế hoạch đó không biết người này được cấp 100 nhóm hay một nhóm: câu ở mục 6.3 từ 1 giây thành 8 giây (mục 18.2). Chạy thử tay không thấy, vì năm lượt đầu đều nhanh.

### 6.1 Nhóm đang chọn

Alert Management đã có bản chép cây nhóm cho quy tắc email: bảng `group_node`, đồng bộ mỗi 10 giây ([06.19 mục 22](19-alert-management.md)). Nhóm đã xoá và nhóm biến mất sau khi khôi phục Agent Management vẫn còn trong đó, nên cảnh báo cũ không rơi khỏi nhóm cha.

```sql
-- $1 nhóm đang chọn. Chạy đầu giao dịch đọc; kết quả đi vào Filter.Groups như danh sách mà API Gateway đang gửi.
WITH RECURSIVE under AS (
  SELECT $1::uuid AS group_id -- Luôn có chính nó, kể cả khi vừa tạo chưa kịp chép. Danh sách rỗng sẽ bị hiểu là không lọc.
  UNION -- Không phải UNION ALL: dữ liệu hỏng có vòng thì vẫn dừng.
  SELECT g.group_id FROM group_node g JOIN under u ON g.parent_id = u.group_id
) SELECT group_id FROM under ORDER BY group_id
```

- Chọn nhóm gốc là không lọc, như [LLD 9.3 mục 23.4](09-03-gui-xuong-agent.md#234-lọc-theo-nhóm-cha).
- Nhóm ngoài phạm vi thì từ chối và ghi kiểm toán `agent_group.read` thất bại, như Agent Management đang làm.
- Phạm vi của người xem vẫn áp riêng (`inScope`). Bản chép chỉ dùng để thu hẹp, không cấp quyền: bản chép cũ thì cùng lắm lọc theo cây của 10 giây trước, không để lộ nhóm nào.
- `group_sync.synced_at` là `NULL` (chưa chép được lần nào) thì trả `UNAVAILABLE` lý do `GROUP_TREE_NOT_READY`. Không chọn nhóm thì vẫn đọc được.

Trang Cảnh báo đổi sang cùng cách này. Để nguyên cách cũ thì Agent Management dừng là bấm vào số ở khối chỉ mở ra trang lỗi, và hai trang có thể bung cây ở hai thời điểm khác nhau.

### 6.2 Đối tượng nguy hại

**Đối tượng** là giá trị tìm được trong cảnh báo: mã băm của tệp, địa chỉ IP, tài khoản ([GLOSSARY](../../GLOSSARY.md)). Khối này trả lời "thứ gì đang lan", nên xếp theo **số Máy**, không theo số cảnh báo.

Đối tượng gắn với cả cảnh báo, không gắn với từng Máy trong đó. Một cảnh báo có 5 Máy và 2 mã băm thì mỗi mã băm được tính ở cả 5 Máy. Với luật gộp theo mã băm thì con số đúng; với luật gộp theo thứ khác thì nó là cận trên. Trang ghi "ở tối đa 12 Máy" khi rê chuột, và cột có tên "Máy trong cảnh báo".

```sql
-- Câu 1. Đầu khoảng thật. $1: đầu khoảng đang chọn. Cảnh báo thứ 100.001 tính từ mới nhất là mốc cắt; ít hơn thì GREATEST bỏ qua NULL.
-- Làm tròn lên một mili giây vì JSON chỉ mang tới mili giây: from trong danh sách phải đúng bằng from đã đếm.
SELECT GREATEST($1::timestamptz, date_trunc('milliseconds', (SELECT last_received_at FROM alert
  ORDER BY last_received_at DESC, alert_id DESC OFFSET 100000 LIMIT 1)) + interval '1 millisecond') AS from_at;

-- Câu 2. Chỉ chạy khi câu 1 có cắt mà người xem bị giới hạn nhóm hoặc đang chọn nhóm: cắt lại theo đúng phần của họ,
-- để cảnh báo dồn ở nhóm khác không rút ngắn khoảng của nhóm này. $2: các nhóm được đếm.
SELECT GREATEST($1::timestamptz, date_trunc('milliseconds', (SELECT a.last_received_at FROM alert a
  WHERE a.last_received_at >= $1 AND a.alert_id IN (SELECT m.alert_id FROM alert_agent m WHERE m.group_id = ANY ($2::uuid[]))
  ORDER BY a.last_received_at DESC, a.alert_id DESC OFFSET 100000 LIMIT 1)) + interval '1 millisecond') AS from_at;

-- Câu 3. Mười đối tượng. $1: true khi xem mọi nhóm và không chọn nhóm nào; $2: các nhóm được đếm, là giao của phạm vi và nhóm đang chọn;
-- $3: đầu khoảng của câu 1 hoặc 2; $4: giờ của số liệu, cũng là cuối khoảng.
SELECT o.type_id, lower(o.value) AS object, count(DISTINCT m.agent_id) AS machines, count(DISTINCT a.alert_id) AS alerts
FROM alert a
JOIN alert_observable o ON o.alert_id = a.alert_id AND o.type_id IN (2, 4, 8) -- 2: IP. 4: tài khoản. 8: mã băm (Đ8).
JOIN alert_agent m ON m.alert_id = a.alert_id AND ($1 OR m.group_id = ANY ($2::uuid[])) -- Chỉ đếm Máy người xem được thấy.
WHERE a.status <> 'false_positive' -- Q25.
  AND a.last_received_at >= $3 AND a.created_at < $4 -- Cùng nghĩa khoảng giờ với danh sách cảnh báo.
  -- Tài khoản có sẵn trên mọi máy Windows. Cùng một tài khoản có nhiều cách viết: SYSTEM, NT AUTHORITY\SYSTEM, LocalSystem. Chỉ bỏ đúng
  -- tên miền NT AUTHORITY: CORP\system là tài khoản do người tạo ra, và đặt tên giống tài khoản hệ thống là một cách ẩn mình.
  AND NOT (o.type_id = 4 AND replace(lower(o.value), 'nt authority\', '') IN
    ('system', 'localsystem', 'local service', 'localservice', 'network service', 'networkservice'))
  AND NOT (o.type_id = 2 AND o.value IN ('127.0.0.1', '::1', '0.0.0.0', '::')) -- Địa chỉ chỉ chính máy đó: máy nào cũng có, không nói gì về lây lan.
GROUP BY o.type_id, lower(o.value)
ORDER BY machines DESC, alerts DESC, o.type_id, object LIMIT 10 -- Bằng nhau thì theo thứ tự cố định, để mỗi phút làm mới không đảo chỗ.
```

- `100000` là hằng trong mã, không phải biến môi trường. 1 triệu cảnh báo rải đều một năm thì 30 ngày có khoảng 82.000, chưa chạm trần. Chạm trần thì khối ghi "Chỉ tính từ 14:20 ngày 12/01, vì có hơn 100.000 cảnh báo".
- Máy ở đây là **bản cài** (`agent_id`): cảnh báo chỉ mang bản cài. Máy cài lại Agent trong khoảng thì được đếm hai lần.
- Bấm vào một dòng thì mở trang Cảnh báo với bộ lọc `object_type` và `object` mới (mục 7). Bộ lọc đó khớp **đúng** loại và giá trị:

```sql
-- Thêm vào Filter.where khi có bộ lọc đối tượng. Nối alert_agent trong phạm vi: cảnh báo hệ thống không gắn Máy nào, ví dụ một tài khoản
-- Console đăng nhập sai nhiều lần, không được đếm ở khối nên không được hiện trong danh sách mở ra từ khối.
AND a.alert_id IN (SELECT o.alert_id FROM alert_observable o JOIN alert_agent m ON m.alert_id = o.alert_id
  WHERE lower(o.value) = lower($o) AND o.type_id = $t AND ($1::boolean OR m.group_id = ANY ($2::uuid[])))
```

Ô tìm đang có không dùng thay được: nó tìm cả trong tên cảnh báo, tên Máy và thực thể, nên ra nhiều hơn con số đã bấm.

### 6.3 Tình hình xử lý

Ba phần, đọc trong một ảnh chụp:

1. **Bảng mức độ × trạng thái** trong khoảng đang chọn, bằng đúng phép đếm của `CountAlerts`, thêm `from` và `to`.
2. **Đã xử lý mà còn tiếp diễn** trong khoảng đang chọn, cũng từ `CountAlerts`.
3. **Mới chờ lâu nhất**: năm cảnh báo `new` tạo sớm nhất, kèm chờ bao lâu. Không theo khoảng đang chọn (Đ10), và trang ghi rõ điều đó.

```sql
-- $1, $2: phạm vi như visibleAlert đang có. Khi chọn nhóm thì thêm điều kiện nhóm của Filter.where.
SELECT a.alert_id, a.title, a.severity_id, a.created_at FROM alert a
WHERE /* visibleAlert */ AND a.status = 'new'
ORDER BY a.created_at, a.alert_id LIMIT 5
```

Câu này cần một index mới. Cảnh báo **Mới** chất đống đúng lúc đội SOC quá tải, và không có index theo giờ tạo thì PostgreSQL đọc hết chúng rồi mới chọn năm dòng.

```sql
-- +goose NO TRANSACTION
-- Danh sách "Mới chờ lâu nhất" của dashboard (LLD 9.14 mục 6.3). Bảng alert đã có dữ liệu nên dựng bằng CONCURRENTLY, để không chặn việc
-- nhận cảnh báo; câu này không chạy được trong giao dịch, vì thế có dòng đầu và một tệp riêng.

-- +goose Up
DROP INDEX CONCURRENTLY IF EXISTS alert_new_oldest; -- Lần dựng trước bị ngắt giữa chừng để lại một index không dùng được.
CREATE INDEX CONCURRENTLY alert_new_oldest ON alert (created_at, alert_id) WHERE status = 'new'; -- Chỉ chứa cảnh báo Mới, đúng thứ tự cần đọc.

-- +goose Down
DROP INDEX CONCURRENTLY IF EXISTS alert_new_oldest;
```

Cần **cả hai**, kế hoạch riêng và index. Chỉ có index thì người được cấp một nhóm không có cảnh báo Mới nào vẫn đợi 3 giây từ lượt thứ sáu.

"Chờ" tính từ `created_at`, giờ server nhận bản tin đầu tiên, tới giờ của số liệu. Không dùng giờ phát sinh: cảnh báo về muộn vì Máy mất mạng thì đội SOC chưa có cơ hội xử lý nó.

### 6.4 Đếm cho người bị giới hạn nhóm

`visibleAlert` có dạng "`EXISTS` một Máy trong phạm vi, **hoặc** là cảnh báo chung không gắn Máy". Có chữ "hoặc" nên PostgreSQL phải dò `alert_agent` cho từng cảnh báo. Với danh sách 50 dòng thì đó là cách nhanh nhất; với phép đếm 541.000 cảnh báo thì mất 2 giây.

Hai vế không bao giờ trùng nhau: vế sau đòi cảnh báo **không có** dòng `alert_agent` nào. Vì vậy phép đếm cho người bị giới hạn nhóm tách thành hai vế rồi cộng lại:

```sql
-- $1: các nhóm được cấp; $2, $3: khoảng giờ. Các điều kiện khác của bộ lọc lặp lại ở cả hai vế.
SELECT status, severity_id, count(*) FROM (
  SELECT a.status, a.severity_id FROM alert a
  WHERE a.last_received_at >= $2 AND a.created_at < $3
    AND a.alert_id IN (SELECT m.alert_id FROM alert_agent m WHERE m.group_id = ANY ($1::uuid[])) -- Vế ownedAlert.
  UNION ALL
  SELECT a.status, a.severity_id FROM alert a
  WHERE a.last_received_at >= $2 AND a.created_at < $3
    AND a.source = 'system' AND a.rule_id IN (/* alertcontract.GlobalRuleIDs */) -- Vế globalAlert, nguyên văn điều kiện đang có.
    AND NOT EXISTS (SELECT 1 FROM alert_agent m WHERE m.alert_id = a.alert_id)
) AS visible GROUP BY status, severity_id ORDER BY status, severity_id
```

- Người có toàn bộ nhóm thì không có điều kiện phạm vi nào, như hiện nay `$1` là `true`.
- **Đừng gộp lại thành một câu có tham số bật tắt**, kiểu `$1 OR a.alert_id IN (…)`: đã thử, câu chạy quá 2 phút chưa xong. PostgreSQL xét chữ `OR` trước khi biết `$1` là gì, nên không đổi được `IN` thành phép nối. Mã phải chọn câu theo loại người xem.
- Câu đếm **còn tiếp diễn** và câu **Mới chờ lâu nhất** giữ `visibleAlert` như cũ. Mỗi câu có một index một phần chỉ chứa đúng các dòng nó cần: `alert_still_active` đang có, `alert_new_oldest` ở mục 6.3.
- Hai cách viết phải cho cùng kết quả; có bài so ở mục 14.

## 7. Mỗi con số dẫn tới danh sách nào

Quy tắc: danh sách mở ra dùng **cùng điều kiện SQL** với phép đếm, không phải một điều kiện tương đương. Mọi liên kết giữ `group_id` đang chọn. Dữ liệu đứng yên thì số dòng bằng đúng con số. Dữ liệu đang chạy thì có thể lệch vài Máy, vì danh sách tính lại ở giờ mở.

| Khối | Con số | Mở ra | Bộ lọc |
| --- | --- | --- | --- |
| Tình trạng bảo vệ | Tổng số Máy | Trang Máy | Chỉ nhóm |
| | Đạt, Không đạt, Chưa biết | Trang Máy | `compliance=ok`, `violated`, `unknown` |
| | Vi phạm từng tiêu chí | Trang Máy | `compliance=violated&rule=<tiêu chí>` |
| | Chưa biết ở từng tiêu chí | Trang Máy | `compliance=unknown&rule=<tiêu chí>` |
| | Một ngày của xu hướng | Không mở gì: server không giữ danh sách Máy của ngày cũ. Rê chuột hoặc xem bảng để đọc số | — |
| Cài đặt Agent | Đang kết nối, Mất kết nối, Chưa kết nối lần nào | Trang Máy | `connection=online`, `offline`, `awaiting_first_session` |
| | Từng phiên bản Agent | Trang Máy | `agent_version=1.4.0` |
| | Phiên bản khác (ngoài 50 phiên bản đầu) | Không mở gì, ghi rõ là số gộp | — |
| | Từng trạng thái nâng cấp | Trang Máy | `upgrade_state=<trạng thái>`; nhóm không đặt đích là `upgrade_state=none` |
| | Từng trạng thái bộ nhận diện | Trang Máy | `content_state=<trạng thái>` |
| Đối tượng nguy hại | Một đối tượng | Trang Cảnh báo | `object_type=hash&object=9f86…&status=new,in_progress,resolved&from=…&to=…`. Danh sách có đúng số **cảnh báo** ở dòng đó |
| Tình hình xử lý | Một ô của bảng | Trang Cảnh báo | `status=<trạng thái>&severity=<mức>&from=…&to=…` |
| | Tổng của một mức độ | Trang Cảnh báo | `status=all&severity=<mức>&from=…&to=…`. **Không được bỏ trống `status`**: địa chỉ không nói trạng thái thì trang Cảnh báo hiểu là "Mới, Đang xử lý" (`alertListPath`), và danh sách ít hơn con số |
| | Tổng của một trạng thái | Trang Cảnh báo | `status=<trạng thái>&from=…&to=…`. Bỏ trống `severity` là mọi mức |
| | Tổng cả bảng | Trang Cảnh báo | `status=all&from=…&to=…` |
| | Đã xử lý mà còn tiếp diễn | Trang Cảnh báo | `still_active=true&from=…&to=…` |
| | Một cảnh báo Mới chờ lâu nhất | Chi tiết cảnh báo | Theo ID |

- `from` là giờ mà khối trả về, không phải giờ trình duyệt tự tính: khối có thể đã rút ngắn khoảng (Đ9), và đồng hồ trình duyệt có thể lệch. `to` là giờ của số liệu.
- `compliance` không kèm `rule` là kết quả chung của Máy; kèm `rule` là kết quả của đúng tiêu chí đó. `rule` không kèm `compliance` thì 400.
- Trang Máy có thêm cột **Đánh giá** (Đạt, Không đạt, Chưa biết) và ngăn chi tiết ghi từng tiêu chí với lý do, ví dụ "Không thấy từ 06/01, quá 7 ngày".
- Điều kiện thêm vào câu của `ListMachines`: `($c = '' OR NOT $ended AND CASE $r WHEN '' THEN verdict.result WHEN 'protection' THEN rule.protection … END = $c)`. Máy đã kết thúc không có đánh giá.

**Trang Máy chọn trang trước, đánh giá sau.** Đánh giá không có chỉ mục, nên ghép thẳng chuỗi mục 3.2 vào câu của `ListMachines` thì PostgreSQL đánh giá đủ 10.000 Máy rồi mới lấy 51 dòng: trang chậm từ 0,15 lên 0,62 giây ở mọi lượt mở, kể cả khi không ai lọc. Vì vậy khi bộ lọc không cần mảnh 4 tới 7 của chuỗi:

```sql
/* machinePresenceClock */, page AS MATERIALIZED ( -- 51 Máy của trang, bằng đúng câu đang có: cùng bộ lọc, cùng thứ tự, cùng mốc phân trang.
  SELECT a.agent_id FROM agent a JOIN machine m USING (machine_id)
  /* machineConnectionJoin, machinePolicyJoin, upgradeStateJoin */
  WHERE /* điều kiện đang có */ ORDER BY lower(btrim(a.hostname)) COLLATE "C", m.machine_id LIMIT $15
)
SELECT /* machineColumns */, verdict.result, rule.* FROM page JOIN agent a USING (agent_id) JOIN machine m USING (machine_id)
/* chuỗi phép nối ở mục 3.2 */
ORDER BY lower(btrim(a.hostname)) COLLATE "C", m.machine_id -- Phép nối không giữ thứ tự của page.
```

Có lọc theo đánh giá, bộ nhận diện hoặc lớp bảo vệ thì buộc phải đánh giá trước, và dùng một câu (0,6 giây). Cả hai câu đều cần `SET LOCAL jit = off`; mã hiện nay chỉ đặt `plan_cache_mode`.

## 8. Mốc đánh giá Máy

```sql
-- +goose Up
-- Năm mốc của Máy không đạt (Q24), dùng chung cho cả tổ chức. Đúng một dòng.
CREATE TABLE compliance_threshold (
  only_row boolean PRIMARY KEY DEFAULT true CHECK (only_row), -- Không cách nào có dòng thứ hai: hai dòng thì mọi Máy bị đếm hai lần.
  revision bigint NOT NULL DEFAULT 1, -- Tăng mỗi lần đổi. Người lưu gửi lại số đã xem để không đè lên người khác.
  connection_days smallint NOT NULL DEFAULT 7 CHECK (connection_days BETWEEN 1 AND 90), -- Không thấy Agent quá số ngày này.
  policy_hours smallint NOT NULL DEFAULT 24 CHECK (policy_hours BETWEEN 1 AND 720), -- Chờ áp dụng policy quá số giờ này.
  content_days smallint NOT NULL DEFAULT 3 CHECK (content_days BETWEEN 1 AND 30), -- Đi sau bộ nhận diện quá số ngày này.
  agent_version_days smallint NOT NULL DEFAULT 7 CHECK (agent_version_days BETWEEN 1 AND 90), -- Chưa lên phiên bản đích quá số ngày này.
  scan_days smallint NOT NULL DEFAULT 30 CHECK (scan_days BETWEEN 1 AND 365), -- Chưa quét quá số ngày này.
  updated_at timestamptz, -- NULL khi còn là mốc mặc định.
  updated_by uuid,
  updated_by_name text CHECK (length(updated_by_name) BETWEEN 1 AND 200) -- Tên lúc đổi, để trang ghi được mà không hỏi Identity & Access.
);
INSERT INTO compliance_threshold DEFAULT VALUES;
GRANT SELECT, UPDATE ON compliance_threshold TO agent_management_runtime; -- Không INSERT, không DELETE: mất dòng này thì mọi phép đếm ra 0 Máy.

-- +goose Down
DROP TABLE compliance_threshold;
```

```sql
-- Đổi mốc. $1 tới $5: năm mốc mới; $6: ID người đổi; $7: tên đăng nhập; $8: revision đã xem. Không trả dòng nào là đã có người đổi trước.
UPDATE compliance_threshold SET connection_days = $1, policy_hours = $2, content_days = $3, agent_version_days = $4, scan_days = $5,
  revision = revision + 1, updated_at = clock_timestamp(), updated_by = $6, updated_by_name = $7
WHERE revision = $8 RETURNING revision
```

- Đọc dòng cũ bằng `FOR UPDATE`, ghi dòng mới và bản ghi kiểm toán trong một giao dịch. Bản ghi có đủ mốc cũ và mới. Không ghi được kiểm toán thì không đổi.
- Lưu mà không khác gì thì trả bản đang có, không tăng `revision`, không ghi kiểm toán.
- Có hiệu lực ngay ở lần đọc kế tiếp của mọi nơi, vì không có gì được tính sẵn. Số liệu của ngày đã ghi không đổi.
- Tiêu chí lớp bảo vệ không có mốc: tắt là vi phạm ngay (Q24).
- Khôi phục từ bản sao thì `revision` lùi theo. Trang mở từ trước lúc khôi phục có thể trùng số và lưu đè lên mốc mới hơn. Chấp nhận, như `revision` của nhóm và của danh sách IoC: kiểm toán giữ đủ mốc cũ và mới, đổi lại được ngay.

## 9. Hợp đồng

### 9.1 Agent Management

Tệp mới `proto/edr/internal/agentmanagement/v1/machine_compliance.proto`; LLD này giữ bản gốc.

```proto
// LLD 9.14: Máy đạt, không đạt, chưa biết; số đếm cho dashboard; số liệu theo ngày; mốc đánh giá.
// Phân quyền theo danh tính mTLS của bên gọi như các dịch vụ khác của Agent Management.
syntax = "proto3";

package edr.internal.agentmanagement.v1;

import "edr/internal/agentmanagement/v1/agent_administration.proto";
import "google/protobuf/timestamp.proto";

service MachineComplianceService {
  // Đếm Máy trong phạm vi của người gọi, cho hai khối của dashboard. Lỗi: PERMISSION_DENIED khi vai trò sai hoặc nhóm ngoài phạm vi,
  // INVALID_ARGUMENT khi group_id sai dạng, RESOURCE_EXHAUSTED khi hàng chờ của các câu đếm đầy, DEADLINE_EXCEEDED khi quá 5 giây,
  // UNAVAILABLE khi không đọc được kho.
  rpc GetMachineSummary(GetMachineSummaryRequest) returns (GetMachineSummaryResponse);
  // Số liệu theo ngày. Lỗi như trên, thêm INVALID_ARGUMENT khi days ngoài 1–365.
  rpc GetComplianceTrend(GetComplianceTrendRequest) returns (GetComplianceTrendResponse);
  // Mốc đang dùng. Cả ba vai trò.
  rpc GetComplianceThresholds(GetComplianceThresholdsRequest) returns (GetComplianceThresholdsResponse);
  // Đổi mốc. Chỉ Administrator có phạm vi toàn bộ, không thì PERMISSION_DENIED. INVALID_ARGUMENT khi một mốc ngoài giới hạn.
  // ABORTED (COMPLIANCE_THRESHOLDS_CHANGED) khi revision đã cũ. UNAVAILABLE khi không ghi được kiểm toán.
  rpc UpdateComplianceThresholds(UpdateComplianceThresholdsRequest) returns (UpdateComplianceThresholdsResponse);
}

message GetMachineSummaryRequest {
  AdminActor actor = 1; // Danh tính và phạm vi từ Identity & Access.
  string group_id = 2; // Nhóm đang chọn, gồm nhóm con; rỗng là không lọc.
}

message GetMachineSummaryResponse {
  google.protobuf.Timestamp as_of = 1; // Giờ của số liệu: mọi tiêu chí so với đúng giờ này.
  ComplianceCounts counts = 2; // Toàn bộ Máy trong phạm vi.
  repeated ValueCount connections = 3; // online, offline, awaiting_first_session.
  repeated ValueCount versions = 4; // Tối đa 50, nhiều Máy trước.
  uint32 other_versions = 5; // Số Máy chạy các phiên bản không có trong versions.
  repeated ValueCount upgrade_states = 6; // Như MachineUpgrade.state, thêm none khi nhóm không đặt đích.
  repeated ValueCount content_states = 7; // Như MachineContent.state.
}

// Một giá trị và số Máy mang nó. Giá trị không có Máy nào thì vắng mặt.
message ValueCount {
  string value = 1;
  uint32 machines = 2;
}

// Số Máy theo kết quả. machines = ok + violated + unknown.
message ComplianceCounts {
  uint32 machines = 1;
  uint32 ok = 2;
  uint32 violated = 3;
  uint32 unknown = 4;
  repeated RuleCount rules = 5; // Đủ sáu tiêu chí, theo thứ tự của bảng Q24. Tổng violated ở đây có thể lớn hơn violated ở trên.
}

message RuleCount {
  string rule = 1; // protection, connection, policy, content, agent_version hoặc scan.
  uint32 violated = 2;
  uint32 unknown = 3;
}

message GetComplianceTrendRequest {
  AdminActor actor = 1;
  string group_id = 2; // Như GetMachineSummaryRequest, nhưng theo cây của từng ngày.
  uint32 days = 3; // 1–365, tính cả hôm nay; 0 là 30.
}

message GetComplianceTrendResponse {
  repeated ComplianceDay days = 1; // Đủ mọi ngày của khoảng, cũ trước, kể cả ngày không có số liệu.
}

message ComplianceDay {
  string day = 1; // YYYY-MM-DD theo giờ Việt Nam.
  google.protobuf.Timestamp recorded_at = 2; // Vắng mặt: ngày này không có số liệu, và mọi trường dưới bỏ trống.
  ComplianceCounts counts = 3; // rules chỉ có violated khác 0 là có nghĩa; unknown theo tiêu chí không trả ở đây.
  ComplianceLimits limits = 4; // Mốc đang dùng lúc ghi.
}

// Năm mốc của Q24.
message ComplianceLimits {
  uint32 connection_days = 1; // 1–90.
  uint32 policy_hours = 2; // 1–720.
  uint32 content_days = 3; // 1–30.
  uint32 agent_version_days = 4; // 1–90.
  uint32 scan_days = 5; // 1–365.
}

message GetComplianceThresholdsRequest {
  AdminActor actor = 1;
}

message GetComplianceThresholdsResponse {
  ComplianceThresholds thresholds = 1;
}

message ComplianceThresholds {
  ComplianceLimits limits = 1;
  uint64 revision = 2; // Gửi lại khi lưu.
  google.protobuf.Timestamp updated_at = 3; // Vắng khi còn là mốc mặc định.
  string updated_by_name = 4;
}

message UpdateComplianceThresholdsRequest {
  AdminActor actor = 1;
  ComplianceLimits limits = 2; // Đủ cả năm mốc.
  uint64 revision = 3; // Số đã xem.
}

message UpdateComplianceThresholdsResponse {
  ComplianceThresholds thresholds = 1;
}
```

Thêm vào `agent_administration.proto` ([06.11](11-dang-ky-agent.md) giữ bản gốc). Đánh giá của một Máy nằm ở tệp này, không ở tệp mới, vì tệp mới đã `import` nó:

```proto
// Thêm vào message Machine:
  MachineCompliance compliance = 15; // Vắng khi Máy chỉ còn lịch sử.

// Thêm vào message ListMachinesRequest:
  string compliance = 13; // ok, violated hoặc unknown; rỗng là không lọc.
  string compliance_rule = 14; // Một tiêu chí: compliance áp cho đúng tiêu chí đó. Có mà thiếu compliance thì INVALID_ARGUMENT.
  string agent_version = 15; // Đúng bằng phiên bản Agent khai; rỗng là không lọc.

// Các khai báo mới:
// Đánh giá của một Máy.
message MachineCompliance {
  string result = 1; // ok, violated hoặc unknown.
  repeated MachineRule rules = 2; // Đủ sáu tiêu chí.
}

message MachineRule {
  string rule = 1; // Như RuleCount.rule.
  string result = 2; // ok, violated hoặc unknown.
}
```

`upgrade_state` nhận thêm giá trị `none`. Số 11 và 12 của `ListMachinesRequest`, 13 và 14 của `Machine` thuộc 06.20 và LLD 9.4.

### 9.2 Alert Management

Thêm vào `alert_management.proto` (06.19 giữ bản gốc):

```proto
// Thêm vào message AlertFilter:
  string under_group_id = 13; // Nhóm đang chọn, gồm nhóm con; Alert Management tự bung (LLD 9.14 mục 6.1). Có mặt thì group_id và group_ids bị bỏ qua. Ngoài phạm vi thì PERMISSION_DENIED.
  uint32 observable_type_id = 14; // 2 (IP), 4 (tài khoản) hoặc 8 (mã băm); 0 là không lọc.
  string observable_value = 15; // Khớp đúng, không phân biệt hoa thường. Phải đi cùng observable_type_id.

// Thêm vào service AlertManagementService:
  // Mười đối tượng ở nhiều Máy nhất. Lỗi như CountAlerts, thêm RESOURCE_EXHAUSTED khi hàng chờ của các câu đếm đầy, và UNAVAILABLE
  // (GROUP_TREE_NOT_READY) khi có under_group_id mà chưa chép được cây nhóm lần nào.
  rpc ListTopObservables(ListTopObservablesRequest) returns (ListTopObservablesResponse);
  // Bảng mức độ × trạng thái, số còn tiếp diễn và năm cảnh báo Mới chờ lâu nhất. Lỗi như trên.
  rpc GetHandlingSummary(GetHandlingSummaryRequest) returns (GetHandlingSummaryResponse);

// Các khai báo mới:
message ListTopObservablesRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1; // Người gọi đã qua Check.
  string under_group_id = 2; // Như AlertFilter.under_group_id.
  uint32 hours = 3; // 24, 168 hoặc 720; giá trị khác thì INVALID_ARGUMENT.
}

message ListTopObservablesResponse {
  google.protobuf.Timestamp as_of = 1; // Giờ của số liệu, cũng là cuối khoảng.
  google.protobuf.Timestamp from = 2; // Đầu khoảng thật; muộn hơn as_of trừ hours khi bị cắt.
  bool truncated = 3; // true: có hơn 100.000 cảnh báo nên chỉ tính từ from.
  repeated TopObservable items = 4; // Tối đa 10.
}

message TopObservable {
  uint32 type_id = 1; // 2, 4 hoặc 8.
  string value = 2; // Chữ thường.
  uint32 machines = 3; // Số bản cài khác nhau trong các cảnh báo có đối tượng này, trong phạm vi.
  uint32 alerts = 4; // Số cảnh báo; bằng số dòng của danh sách mở ra.
}

message GetHandlingSummaryRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1; // Người gọi đã qua Check.
  string under_group_id = 2; // Như AlertFilter.under_group_id.
  uint32 hours = 3; // Như ListTopObservablesRequest.
}

message GetHandlingSummaryResponse {
  google.protobuf.Timestamp as_of = 1; // Giờ của số liệu.
  google.protobuf.Timestamp from = 2; // Đầu khoảng của tallies và still_active.
  repeated AlertTally tallies = 3; // Chỉ các cặp có ít nhất một cảnh báo.
  uint64 still_active = 4; // Đã xử lý nhưng còn tiếp diễn.
  repeated WaitingAlert oldest_new = 5; // Tối đa 5, cũ trước. Không theo hours.
}

message WaitingAlert {
  string alert_id = 1; // Mở trang chi tiết.
  string title = 2;
  uint32 severity_id = 3;
  google.protobuf.Timestamp created_at = 4; // Bắt đầu chờ.
}
```

`as_of` ở đây là giờ PostgreSQL của Alert Management, làm tròn xuống mili giây: `created_at` và `last_received_at` do cùng đồng hồ đó ghi.

### 9.3 REST

| Tuyến | Gọi | Hành động phân quyền | Lỗi riêng |
| --- | --- | --- | --- |
| `GET /api/v1/dashboard/machines?group_id=` | `GetMachineSummary` | `machines.read` | — |
| `GET /api/v1/dashboard/trend?group_id=&days=` | `GetComplianceTrend` | `machines.read` | 400 khi `days` ngoài 1–365 |
| `GET /api/v1/dashboard/objects?group_id=&hours=` | `ListTopObservables` | `alerts.read` | 503 `GROUP_TREE_NOT_READY` |
| `GET /api/v1/dashboard/alerts?group_id=&hours=` | `GetHandlingSummary` | `alerts.read` | 503 `GROUP_TREE_NOT_READY` |
| `GET /api/v1/compliance-thresholds` | `GetComplianceThresholds` | `machines.read` | — |
| `PUT /api/v1/compliance-thresholds` | `UpdateComplianceThresholds` | `compliance_thresholds.write` (mới) | 409 `COMPLIANCE_THRESHOLDS_CHANGED`; 400 |

- `GET /machines` thêm `compliance`, `rule`, `agent_version` và giá trị `upgrade_state=none`; mỗi Máy thêm `compliance`.
- `GET /alerts` thêm `object_type` (`hash`, `ip`, `account`) và `object`. `group_id` gửi thẳng sang Alert Management thay vì hỏi Agent Management trước.
- Hàng chờ đầy, hoặc một người đã có bốn yêu cầu đang chạy hay đang chờ, thì 503 `DASHBOARD_BUSY`. Trang tự thử lại một lần sau 5 tới 10 giây chọn ngẫu nhiên, để các trình duyệt không cùng quay lại một lúc; vẫn bận thì đợi lượt làm mới kế tiếp.
- Mỗi tuyến một lời gọi gRPC, hạn 5 giây. Gateway không gộp, không giữ lại kết quả nào.
- 04.3 và ADR 0020 viết "API Gateway hỏi song song". Ở đây trình duyệt gọi song song bốn tuyến qua một kết nối HTTP/2, mỗi tuyến một service. Ý của quyết định giữ nguyên: mỗi service đếm phần của mình, một service dừng chỉ mất khối của nó (Đ6).

### 9.4 Bản cũ gặp bản mới

Thứ tự nâng cấp như mọi phase: Identity & Access, Agent Management, Alert Management, rồi API Gateway kèm Console.

| Tình huống | Kết quả |
| --- | --- |
| Gateway mới, Agent Management cũ | Tuyến mới nhận `UNIMPLEMENTED`, khối báo lỗi. `GET /machines?compliance=` thì bản cũ **bỏ qua** trường lạ và trả mọi Máy trong phạm vi. Gateway chặn: Máy trong phản hồi không có `compliance` mà yêu cầu có lọc thì trả 503 |
| Gateway mới, Alert Management cũ | Hai khối báo lỗi. `GET /alerts` có `under_group_id` thì bản cũ bỏ qua và trả **mọi nhóm trong phạm vi**. Không lộ gì ngoài quyền, nhưng sai bộ lọc. Vì vậy phải nâng Alert Management trước; `make lab-upgrade` kiểm thứ tự này |
| Gateway cũ, service mới | `group_ids` cũ vẫn chạy như trước |
| Hai bản Agent Management cùng chạy | Bản cũ không ghi số liệu theo ngày. Bản mới ghi; khoá chính vẫn giữ mỗi ngày một bản |
| Agent bản cũ sau khi nâng server | Không khai mục mới thì là "Chưa biết", không thành không đạt hàng loạt |

## 10. Quyền và kiểm toán

| Hành động | Administrator | SOC Analyst | Read-only | Phạm vi | Kiểm toán |
| --- | --- | --- | --- | --- | --- |
| Xem bốn khối, xu hướng, đánh giá của Máy | Có | Có | Có | Chỉ Máy và cảnh báo trong nhóm được cấp | Không ghi, như các trang danh sách |
| Chọn nhóm ngoài phạm vi | 403 | 403 | 403 | — | `agent_group.read`, thất bại, `FORBIDDEN` |
| Xem mốc đánh giá | Có | Có | Có | Không theo nhóm: mốc không chứa dữ liệu của nhóm nào | Không ghi |
| Đổi mốc đánh giá | Có, khi có phạm vi toàn bộ | 403 | 403 | Toàn bộ | `compliance_thresholds.update`, mốc cũ và mới. Bị từ chối cũng ghi |

- Các RPC mới vào danh sách danh tính được phép của hai service, chỉ cho API Gateway. Quên dòng này thì mọi lời gọi bị `PERMISSION_DENIED`. Report Service được thêm ở ticket 30.
- Mọi câu đếm luôn có điều kiện phạm vi, kể cả cho người có mọi nhóm: không có nhánh nào để quên.
- Người chỉ được cấp nhóm con thấy số của nhóm con, và trang không nói tổng của cả tổ chức. Tên nhóm cha hiện ở ô chọn nhóm theo quy tắc đang có của trang Nhóm.
- Trang tự làm mới 403 thì dừng hỏi lại, để không ghi một dòng kiểm toán mỗi phút.

## 11. Trang

Mục mới **Dashboard** ở thanh điều hướng, đường dẫn `/dashboard`, cho cả ba vai trò. Đăng nhập xong vẫn vào trang Cảnh báo (Q10). Đầu trang có ô chọn nhóm và khoảng thời gian; cả hai nằm trên đường dẫn, nên gửi liên kết cho đồng nghiệp là họ thấy đúng thứ mình đang xem, trong phạm vi của họ.

| Khối | Bình thường | Trống |
| --- | --- | --- |
| Tình trạng bảo vệ | Ba số lớn Đạt, Không đạt, Chưa biết. Dưới là sáu dòng tiêu chí với số vi phạm và số chưa biết, kèm câu "Một Máy có thể vi phạm nhiều tiêu chí". Dưới nữa là xu hướng 30 ngày | "Chưa có Máy nào trong nhóm này" |
| Cài đặt Agent | Kết nối, phiên bản, nâng cấp, bộ nhận diện: mỗi phần một danh sách thanh ngang có số | Như trên |
| Đối tượng nguy hại | Bảng 10 dòng: loại, giá trị, Máy trong cảnh báo, cảnh báo | "Không có đối tượng nào trong 24 giờ qua" |
| Tình hình xử lý | Bảng 4 mức × 4 trạng thái có tổng, số còn tiếp diễn, năm cảnh báo chờ lâu nhất | "Không có cảnh báo nào trong 24 giờ qua"; "Không còn cảnh báo Mới nào" |

- **Mỗi khối** ghi "Số liệu lúc 09:00:12" từ `as_of`. Khối theo khoảng thời gian ghi thêm khoảng của nó; ba khối còn lại không đổi khi đổi khoảng, và ghi "Lúc này".
- **Tự làm mới** mỗi 60 giây, chỉ khi thẻ đang hiện. Tuyến đọc không gia hạn phiên: chỉ thao tác của người dùng gửi `POST /auth/session/activity`. Người bỏ máy vẫn bị đăng xuất đúng hạn.
- **Lỗi một khối**: khối đó ghi "Chưa đọc được. Lần cuối đọc được lúc 09:00:12", giữ số cũ dưới lớp mờ kèm nút **Thử lại**; các khối khác không đổi. Lần đầu đã lỗi thì không có số nào để giữ.
- **Xu hướng**: mỗi ngày một cột chồng ba phần, mỗi phần có màu **và** hoạ tiết khác nhau, kèm chú giải bằng chữ. Ngày thiếu là khoảng trống có viền đứt và chữ "Không có số liệu"; ngày ghi muộn có dấu và chữ "ghi lúc 07:31". Ngày mốc đánh giá đổi có vạch đứng: "Đổi mốc kết nối từ 7 thành 14 ngày". Nút **Xem dạng bảng** đổi biểu đồ thành bảng có tiêu đề cột; trình đọc màn hình luôn đọc được bảng này. Vẽ bằng SVG trong Console, không thêm thư viện.
- **Mốc đánh giá Máy** mở từ khối đầu. Ai cũng xem được; chỉ Administrator có phạm vi toàn bộ thấy nút **Lưu**. Trước khi lưu, trang nhắc "Áp cho cả tổ chức, có hiệu lực ngay". Có người lưu trước thì hiện mốc mới của họ và để người dùng chọn lại.
- Không màu nào đứng một mình: mọi trạng thái có chữ. Số dùng phông chữ số đều bề rộng.

## 12. Hành vi khi lỗi

| Tình huống | Hệ thống | Người dùng thấy |
| --- | --- | --- |
| Agent Management dừng hoặc chậm quá 5 giây | Hai tuyến về Máy trả 503 | Khối Tình trạng bảo vệ, Cài đặt Agent và xu hướng báo lỗi. Hai khối cảnh báo và trang Cảnh báo chạy, kể cả khi đang chọn nhóm |
| Alert Management dừng | Hai tuyến về cảnh báo trả 503 | Hai khối cảnh báo báo lỗi; phần còn lại chạy |
| Identity & Access dừng | Mọi tuyến trả 503 vì không kiểm được phiên | Cả trang báo lỗi, như mọi trang khác |
| Update Service dừng | Không gọi tới: danh mục gói đã chép sang Agent Management | Không đổi |
| Redpanda hoặc Agent Gateway dừng lâu | Máy mất kết nối giữ trạng thái lớp bảo vệ cuối cùng (LLD 9.4 mục 24). Mốc kết nối tính bằng ngày | Số "Mất kết nối" tăng. Không thành không đạt hàng loạt trong 7 ngày đầu |
| ClickHouse dừng | Không dùng tới | Không đổi |
| PostgreSQL của một service dừng | Service đó trả 503. Số liệu theo ngày: lượt ghi hỏng, phút sau thử lại, ghi bù trong ngày | Như service đó dừng |
| Câu đếm quá 5 giây | PostgreSQL huỷ câu, trả `DEADLINE_EXCEEDED` | Khối đó báo lỗi, có **Thử lại** |
| Hơn hai câu đếm cùng lúc trên một service | Câu thứ ba xếp hàng trong hạn 5 giây; quá 20 câu đang chờ thì từ chối ngay | "Đang bận. Sẽ tự thử lại" |
| Nhóm đang chọn bị xoá | Đọc theo nhóm đã xoá: 0 Máy hiện tại, còn số liệu cũ và cảnh báo cũ | "Nhóm này đã bị xoá", vẫn xem được số cũ |
| Chưa chép được cây nhóm lần nào | 503 `GROUP_TREE_NOT_READY` khi có chọn nhóm | "Chưa đọc được cây nhóm. Bỏ chọn nhóm để xem toàn bộ" |
| Hai Administrator cùng đổi mốc | Người sau nhận 409 | Thấy mốc của người trước, chọn lại |
| Hai đồng hồ lệch quá 2 phút | Không ghi số liệu theo ngày; log và số đo | Ngày đó thành trống nếu không sửa kịp |
| Khôi phục PostgreSQL của Agent Management | Mốc đánh giá và số liệu theo ngày về lúc sao lưu. Chờ một giờ mới ghi bù hôm nay | Các ngày sau lúc sao lưu trống. Kiểm toán cho biết mốc đã đổi thế nào |
| Khôi phục PostgreSQL của Alert Management | Cảnh báo mất từ lúc sao lưu được nhận lại từ topic nếu còn trong hạn (06.19 mục 3.4) | Số tăng dần trở lại |

## 13. Cấu hình, số đo, triển khai

Không có biến môi trường mới. Một biến đang tuỳ chọn thành **bắt buộc**: `EDR_ALERT_MANAGEMENT_AGENT_MANAGEMENT_ADDR`, nơi Alert Management chép cây nhóm. Hiện nay để trống thì chỉ quy tắc email theo nhóm không chạy; sau LLD này thì cả trang Cảnh báo lẫn hai khối đều trả 503 mỗi khi chọn nhóm. Vì vậy để trống thì service không khởi động và lỗi nói đúng tên biến. Compose đã khai biến này. Giờ ghi 03:00, 365 ngày, 100.000 cảnh báo, hai câu cùng lúc và hàng chờ 20 là hằng trong mã, đổi thì phải đo lại.

**Giới hạn cùng lúc (Đ11).** Mỗi tiến trình có một bộ đếm hai chỗ cho các câu đếm của dashboard, riêng với danh sách và chi tiết. Nhóm kết nối tới PostgreSQL có 10 kết nối; hai chỗ để lại tám cho việc nhận tin của Agent. Yêu cầu xếp hàng **trước** khi lấy kết nối. Mỗi người chỉ được bốn yêu cầu đang chạy hoặc đang chờ trên một tiến trình, đủ cho hai trang cùng làm mới; người mở hai mươi thẻ không chiếm hết hàng chờ của người khác. Việc ghi 03:00 không qua bộ đếm này.

| Số đo | Loại, nhãn | Cần chú ý khi |
| --- | --- | --- |
| `edr_agent_management_dashboard_query_seconds` | Histogram, `query` = `summary`, `trend` | p95 quá 1 giây |
| `edr_alert_dashboard_query_seconds` | Histogram, `query` = `objects`, `handling` | p95 quá 2 giây (Q35) |
| `edr_agent_management_dashboard_rejected_total`, `edr_alert_dashboard_rejected_total` | Counter | Tăng đều: cần thêm tiến trình, không phải thêm chỗ |
| `edr_agent_management_compliance_day_recorded_timestamp_seconds` | Gauge, `recorded_at` của ngày mới nhất không ở tương lai | Quá 26 giờ: hôm nay chưa ghi được |
| `edr_agent_management_compliance_day_skipped_total` | Counter, `reason` = `clock_skew`, `error` | Khác 0 sau 03:10 |
| `edr_agent_management_compliance_day_replaced_total` | Counter | Khác 0: đồng hồ từng chạy sai |

**Triển khai.** Hai migration của Agent Management: `compliance_threshold` ở ticket 26, hai bảng `compliance_day*` ở ticket 29; chỉ tạo bảng mới, không chạm bảng có dữ liệu. Một migration của Alert Management: index `alert_new_oldest` ở ticket 28, dựng không khoá bảng (0,6 giây và 39 MB với 600.000 cảnh báo Mới). Số tệp của cả ba lấy kế tiếp lúc viết mã: ticket khác cũng đang thêm migration.

**Đường lùi.** Lùi mã mà không lùi schema: bản cũ không biết các bảng mới, và không bị index mới cản. Số liệu các ngày chạy bản cũ sẽ trống. Chạy `Down` thì mất lịch sử.

## 14. Kiểm thử

Mọi bài SQL chạy trên PostgreSQL 16 thật, bằng role runtime. Cột "Đối chứng" là lỗi cố ý đưa vào để chắc rằng bài bắt được.

| # | Seam | Kịch bản | Dấu hiệu đúng | Đối chứng |
| --- | --- | --- | --- | --- |
| 1 | Chuỗi mục 3.2 | Mỗi tiêu chí: ngay trước mốc, đúng mốc, ngay sau mốc một giây | Đạt, đạt, vi phạm | Đổi `>` thành `>=`: ca đúng mốc phải đỏ |
| 2 | Như trên | Đủ mọi giá trị của `protection.state`, `ps.policy_state`, `content.state`, `up.state`, `va.blocked` | Đúng bảng mục 3.1 | Bỏ nhánh `no_content` |
| 3 | Như trên | Máy vừa vi phạm vừa chưa biết; chỉ chưa biết; không gì cả | Không đạt; chưa biết; đạt | Đổi thứ tự hai nhánh của `verdict` |
| 4 | Như trên | Agent Phase 1 không khai mục nào, đăng ký 200 ngày trước, vẫn online (mục 9.4) | Chưa biết, không phải không đạt | Bỏ nhánh `unknown` của quét |
| 5 | Như trên | Phiên bản đích bị ngừng 10 ngày, rồi mở lại (Đ2) | Không vi phạm lúc ngừng; vi phạm 7 ngày sau khi mở | Bỏ `resumed.at` |
| 6 | Như trên | Mỗi ngày một bộ nhận diện, Máy đứng yên 4 ngày; Máy luôn chậm 1 ngày (Đ3) | Vi phạm; đạt | Thay `lag.since` bằng `ref.effective_from` |
| 7 | Mục 3.3 | 2.000 trạng thái sinh ngẫu nhiên, có lệnh rút, bản tạm dừng, dấu khác nhau | `content.state` bằng đúng câu cũ ở mọi Máy | Bỏ điều kiện `withdraw_above` |
| 8 | Mục 4 so với `ListMachines` | Với mọi con số ở bảng mục 7 về Máy, đi hết các trang của danh sách | Số dòng bằng con số; `as_of` giữ cố định | Bỏ một điều kiện phạm vi |
| 9 | Mục 4, quyền | Người được cấp nhóm cha mà không được nhóm con; chọn nhóm ngoài phạm vi | Chỉ số của nhóm cha; 403 và một dòng kiểm toán | Bỏ `$5` |
| 10 | Mục 5.2 | 8 tiến trình cùng ghi; một tiến trình chết sau câu 2 (Đ4) | Một dòng ngày, đủ dòng nhóm; ngày vẫn được ghi | Bỏ `ON CONFLICT`; ghi câu 2 và 3 ở hai giao dịch |
| 11 | Như trên | Giờ truyền vào: 02:59, 03:00, 23:59, 00:01; lùi về 01:00 và 09:00 của ngày cũ; tới 10 ngày rồi về, tới đúng các ngày đó; tới vài giờ qua nửa đêm (Đ5) | Đúng bảng mục 5.3 | Bỏ câu 1: ngày đó giữ số cũ. Câu 1 chỉ xét giờ ghi: đồng hồ lùi xoá mất số đúng |
| 12 | Như trên | Tổng số riêng của mọi nhóm so với dòng toàn bộ ở mục 4, có nhóm mồ côi và nhóm đã xoá còn Máy | Bằng nhau | Đổi `LEFT JOIN tree` thành `JOIN` |
| 13 | Mục 5.4 | Dời "Kho" khỏi "Kế toán" rồi đọc lại; người chỉ có "Kế toán" | Số cũ không đổi; không gồm "Kho" | Dùng cây hiện tại thay cho `path` |
| 14 | Như trên | Ngày thiếu, ngày có nhóm 0 Máy, hôm nay trước 03:00 | Ba kết quả khác nhau | Đọc `recorded_at` NULL thành 0 |
| 15 | Mục 5.5 | Đồng hồ nhảy tới 400 ngày, đứng ở đó ba ngày và ghi ba dòng | Mất nhiều nhất ba ngày cũ nhất | Bỏ điều kiện 365 ngày mới hơn: mất cả năm |
| 16 | Mục 6.1 | Agent Management dừng, chọn nhóm cha (Đ7) | Hai khối và trang Cảnh báo đúng như lúc nó chạy | Gọi `ResolveGroupFilter` như cũ |
| 17 | Mục 6.2 | Đối tượng có ở cảnh báo sai, ở nhóm khác, ở cảnh báo hệ thống không gắn Máy, khác hoa thường (Đ8) | Đúng số Máy, số cảnh báo; danh sách mở ra bằng số cảnh báo | Bộ lọc không nối `alert_agent` |
| 18 | Như trên | 100.000 và 100.001 cảnh báo trong khoảng; dồn ở nhóm khác (Đ9) | Không cắt; cắt và `truncated`; nhóm này không bị cắt | Bỏ câu 2 |
| 19 | Mục 6.3 | Cảnh báo Mới 20 ngày tuổi, chọn 24 giờ (Đ10) | Vẫn đứng đầu danh sách chờ | Thêm `from` vào câu |
| 20 | Mục 6.4 | So hai cách đếm trên dữ liệu ngẫu nhiên có cảnh báo chung | Bằng nhau từng ô | Bỏ vế thứ hai |
| 21 | Mục 8 | Hai người cùng đổi; giá trị ngoài giới hạn; Administrator một nhóm; kiểm toán hỏng | 409; 400; 403; không đổi | Bỏ `WHERE revision` |
| 22 | Mục 13 | 30 người cùng hỏi trong khi Agent đang gửi tin; một người gửi 30 yêu cầu (Đ11) | Nhiều nhất 2 câu chạy, 20 chờ, còn lại 503, việc nhận tin không chậm quá 20%; người thứ hai vẫn được phục vụ | Bỏ bộ đếm; bỏ trần theo người |
| 23 | Hiệu năng | 10.000 Máy, 1 triệu cảnh báo, 50 lượt mỗi tuyến (Đ1, Q35) | p95 dưới 2 giây; có trần 1 giây cho `summary` | Bỏ `OFFSET 0`, bật JIT |
| 24 | REST và Console | Dừng lần lượt từng service ở bảng mục 12 (Đ6) | Chỉ khối của nó báo lỗi | — |
| 25 | Console | Tự làm mới 40 phút không thao tác; thẻ ẩn | Phiên hết hạn đúng giờ; không gửi yêu cầu | — |
| 26 | Nâng cấp | Gateway mới với Agent Management cũ, có `compliance=` | 503, không phải mọi Máy | — |
| 27 | Mục 7, `ListMachines` | Đi hết các trang bằng câu chọn trang trước và bằng câu ghép thẳng, có Máy trùng tên | Cùng dòng, cùng thứ tự, cùng đánh giá | Bỏ `ORDER BY` ngoài cùng |

## 15. Tài liệu sửa sau khi duyệt

| Tài liệu | Mục |
| --- | --- |
| [06.20](20-update-service.md) | Mục 28: thay khối SQL bằng mục 3.3, bỏ phép tính `late`, `MachineContent.overdue` lấy từ `rule.content`; việc mở 8 |
| [06.21](21-nang-cap-agent.md) | Mục 5.2: câu cuối về 7 ngày trỏ về mục 3.4, thêm mốc mở lại và mở khoá; `upgrade_state=none` |
| [LLD 9.4](09-04-ket-qua-bao-ve-tai-may.md) | Mục 24: bảng tiêu chí trỏ về mục 3.4 |
| [LLD 9.3](09-03-gui-xuong-agent.md) | Mục 23.4: trang Cảnh báo bung nhóm ở Alert Management; trang Sự kiện giữ cách cũ |
| [06.11](11-dang-ky-agent.md) | Khối `agent_administration.proto`: các trường và message của mục 9.1 |
| [06.19](19-alert-management.md) | Mục 6.2, 6.3, 9.1: bộ lọc đối tượng, `under_group_id`, hai RPC mới, cách đếm ở mục 6.4 |
| [06.23](23-danh-tinh-va-quan-tri.md) | Mục 1.2 và 3: sáu tuyến mới, hành động `compliance_thresholds.write`, tham số mới của hai danh sách |
| [04.3](../03-kien-truc-backend.md) | Mục 9.12 bước 2, 11.5, 12.2; dòng Hiện trạng của mục 9.14 và mục 18 khi có mã |
| [GLOSSARY](../../GLOSSARY.md) | Thêm **Mốc đánh giá Máy**; **Số liệu theo ngày** nói rõ số riêng và đường đi |
| `scripts/proto-sync.sh` | Khối `machine_compliance.proto` của mục 9.1 |
| Ticket 26–30 | Bảng thứ hai ở mục 16 |

## 16. Thứ tự làm

| Bước | Việc | Ticket |
| --- | --- | --- |
| 1 | Bảng mốc, chuỗi mục 3.2, cột và bộ lọc trang Máy, trang Mốc đánh giá. Chạy được khi chưa có dashboard | 26 |
| 2 | `GetMachineSummary`, trang Dashboard với hai khối về Máy, bộ đếm hai chỗ | 27 |
| 3 | `under_group_id`, bộ lọc đối tượng, cách đếm mục 6.4, hai khối về cảnh báo | 28 |
| 4 | Hai bảng số liệu, vòng ghi, xu hướng | 29 |

Bước 4 không phụ thuộc bước 3. Làm sớm thì có số liệu sớm: ngày nào chưa ghi là mất hẳn.

Yêu cầu của ticket đổi theo LLD này, sửa khi duyệt:

| Ticket | Đổi gì |
| --- | --- |
| 26 | Tiêu chí bộ nhận diện dùng câu ở mục 3.3 và đếm từ `lag.since` (Đ3, nếu người dùng đồng ý), không từ `ref.effective_from`. Thêm bộ lọc `compliance`, `rule`, `agent_version`, `upgrade_state=none`. Trang Máy chọn trang trước, đánh giá sau (mục 7). `SET LOCAL jit = off` |
| 27 | Thêm bộ đếm hai chỗ và trần theo người (mục 13), 503 `DASHBOARD_BUSY` |
| 28 | Thêm bộ lọc `object_type`, `object`; trang Cảnh báo bung nhóm ở Alert Management; trần 100.000 cảnh báo có ghi rõ trên khối |
| 29 | "Ghi cả số riêng và số gồm nhóm con" thành "ghi số riêng kèm đường đi của nhóm; đọc ra được cả hai số" (Đ4). Thêm ca đồng hồ nhảy tới và lùi về (mục 5.3) |
| 30 | Báo cáo đọc xu hướng bằng câu ở mục 5.4 và danh sách Máy bằng chuỗi mục 3.2; còn việc mở 4 |

## 17. Việc còn mở

| # | Việc | Căn cứ | Ai quyết | Khi nào |
| --- | --- | --- | --- | --- |
| 1 | Bộ nhận diện: đếm 3 ngày từ lúc Máy bắt đầu đi sau, hay từ lúc bản mới nhất ra. **Đã đưa vào bản nháp, chưa chốt** (Đ3) | Q24, 06.20 việc mở 8 | Người dùng | Trước ticket 26 |
| 2 | Số Máy của một đối tượng là cận trên khi luật gộp nhiều thứ vào một cảnh báo (mục 6.2). Muốn chính xác thì bản tin trên topic `alert` phải ghi đối tượng theo từng bản cài | Hợp đồng topic `alert` | Người viết LLD | Khi có phản ánh thật |
| 3 | Tiêu chí quét không phân biệt quét nhanh và quét toàn bộ | Q24 chỉ viết "không có lần quét nào" | Người dùng | Khi có Agent thật |
| 4 | Report Service đọc danh sách Máy cùng đánh giá trong một ảnh chụp qua nhiều trang | Spec, điểm (g) | LLD ticket 30 | Trước ticket 31 |

## 18. Kiểm tra bản nháp

Ngày 30/12/2026. SQL và Protobuf trích thẳng từ tài liệu này bằng một script rồi mới chạy, nên câu đã thử là đúng câu đang đọc. PostgreSQL 16.16 trong container tạm. Mọi câu đọc và ghi chạy bằng **role runtime**; migration chạy bằng role migration, sau 29 migration đang có của Agent Management, migration ở 06.20 mục 32 và ở LLD 9.4 mục 23.

### 18.1 Đúng và sai

"Đối chứng" là số lần cố ý sửa câu cho sai rồi chạy lại; lần nào bài cũng phải báo hỏng.

| Phần | Đã chạy | Kết quả | Đối chứng |
| --- | --- | --- | --- |
| Migration mục 5.1 và 8 | Lên, xuống, lên lại; 12 thao tác theo quyền của role runtime; 5 dòng dữ liệu sai ràng buộc | Đạt. Role runtime không sửa được số đã ghi, không thêm hay xoá được dòng mốc | 1, bắt được |
| Sáu tiêu chí (3.4) | Khoảng 50 ca: ngay trước, đúng và ngay sau từng mốc; Agent Phase 1; ngừng, mở lại, khoá phiên bản; phát hành mỗi ngày; tạm dừng; bản lỗi; bị rút | Đạt | 12, bắt được cả |
| Đoạn bộ nhận diện (3.3) so với câu ở 06.20 mục 28 | 50 lượt, mỗi lượt 40 Máy và một lịch sử phát hành ngẫu nhiên | `content.state` trùng ở cả 2.000 Máy | 3, bắt được cả |
| Con số và danh sách về Máy (4, 7) | 34 con số × 4 người xem: toàn bộ, chọn nhóm lớn, chỉ được cấp nửa số nhóm con, cả hai; 10.000 Máy | Không lệch số nào | 2, bắt được cả |
| Trang Máy (7) | Câu chọn trang trước so với câu ghép thẳng, trang đầu | Cùng 51 dòng, từng cột | — |
| Số liệu theo ngày (5) | Mọi dòng của bảng 5.3 trừ mất điện; 8 tiến trình cùng ghi; dời nhóm; người xem bị giới hạn; ngày thiếu; xoá sau 365 ngày | Đạt | 10, bắt được cả |
| Bung nhóm (6.1) | 41 nhóm, có nhóm đã xoá; nhóm chưa kịp chép; cây hỏng có vòng | Đạt | 2, bắt được cả |
| Đối tượng (6.2) và danh sách mở ra | 4.000 cảnh báo ngẫu nhiên, 3 bộ dữ liệu; 7 người xem × 5 cách chọn nhóm × 4 khoảng; so với phép đếm viết lại bằng Python | Đúng mười đối tượng, đúng số Máy, đúng số cảnh báo | 7, bắt được cả |
| Trần 100.000 (6.2) | Trần thu nhỏ: thiếu một, vừa đủ, thừa một. Trên 1 triệu cảnh báo: trần thật giữ lại đúng 100.000, và 40 dòng xếp hạng đều bằng danh sách mở ra | Đạt | 3, bắt được cả |
| Đếm hai vế (6.4) so với `visibleAlert` | 6 người bị giới hạn × 5 × 4, trên cùng 3 bộ dữ liệu, có cảnh báo chung và bản tin không ghi nhóm | Trùng từng ô | 3, bắt được cả |
| Đổi mốc (8) | 12 người cùng lưu từ một `revision` | Đúng một người lưu được | 1: bỏ `WHERE revision` thì cả 12 lưu được |
| Protobuf (9) | Ghép vào bản chép của `proto/`: `buf lint`, `buf build`, `buf breaking` so với `b1bfb87a` | Đạt | 1, bắt được |

Ba lỗi của bản nháp do các bài này tìm ra, đã sửa ở trên:

- Câu 1 của mục 5.2 lúc đầu chỉ so giờ ghi. Đồng hồ lùi về 09:00 của một ngày cũ thì nó xoá số đúng của ngày đó. Vì vậy có cột `seq`.
- Lệnh xoá ở mục 5.5 lúc đầu chỉ đòi hôm qua có số liệu. Đồng hồ sai quá một ngày thì điều kiện đó đúng, và cả năm bị xoá.
- Trang Máy ghép thẳng chuỗi đánh giá thì chậm gấp bốn ở mọi lượt mở (mục 7).

### 18.2 Số đo

**Điều kiện.** Máy phát triển i7-12700H, 20 luồng, 38 GB RAM, chạy chung với việc khác (tải 3–8 trong lúc đo). Container giới hạn 4 CPU và 4 GB RAM, cấu hình PostgreSQL mặc định (`shared_buffers` 128 MB, `work_mem` 4 MB), chỉ đổi `max_wal_size`. Agent Management: 10.000 Máy, thêm 1.500 bản cài đã kết thúc, 1.000 nhóm trong cây năm tầng, 400 lần phát hành bộ nhận diện. Alert Management: 1 triệu cảnh báo, **541.000 trong 30 ngày gần nhất**, nặng hơn nhiều so với rải đều một năm (82.000). Mỗi dòng là cả giao dịch đọc, 20 lượt ở phần Máy và 12 lượt ở phần cảnh báo.

| Câu | Trường hợp | p50 | p95 |
| --- | --- | --- | --- |
| Đếm Máy (mục 4) | Toàn bộ | 0,38 giây | 0,54 giây |
| | Toàn bộ, hai câu cùng lúc | 0,31 giây | 0,34 giây |
| | Chọn một nhóm có 100 nhóm con | 0,16 giây | 0,18 giây |
| | Ca xấu: mọi Máy ở bản cũ, 1.900 lần phát hành | 0,33 giây | 0,38 giây (chậm nhất) |
| Trang Máy, 51 dòng (mục 7) | Như đang có, chưa có đánh giá | 0,15 giây | 0,16 giây |
| | Chọn trang trước, có đánh giá | 0,16 giây | 0,26 giây |
| | Ghép thẳng, hoặc lọc Không đạt | 0,61–0,62 giây | 0,67 giây |
| Ghi một ngày (mục 5.2) | 1.000 nhóm | 0,24 giây | 0,28 giây (chậm nhất trong 5) |
| Xu hướng (mục 5.4) | 30 ngày, toàn bộ; chọn nhóm lớn | 0,03; 0,08 giây | 0,05; 0,09 giây |
| | 365 ngày, toàn bộ; chọn nhóm lớn | 0,10; 0,07 giây | 0,11; 0,08 giây |
| Đối tượng (mục 6.2) | 24 giờ, toàn bộ | 0,32 giây | 1,80 giây: lượt đầu đọc từ đĩa |
| | 7 ngày, toàn bộ | 1,17 giây | **2,64 giây**: lượt đầu đọc từ đĩa |
| | 30 ngày, toàn bộ | 1,19 giây | 1,42 giây |
| | 30 ngày, người được cấp 100 nhóm | 1,20 giây | 1,64 giây |
| | Như trên, hai câu cùng lúc | 1,79 giây | **2,13 giây** |
| | 30 ngày, người được cấp một nhóm nhỏ | 0,03 giây | 0,07 giây |
| Tình hình xử lý (mục 6.3) | 30 ngày, toàn bộ | 0,17 giây | 0,18 giây |
| | 30 ngày, người được cấp 100 nhóm | 0,84 giây | 0,92 giây |

Hai chỗ **vượt 2 giây** của Q35 đều ở khối Đối tượng: khi dữ liệu chưa có trong bộ nhớ, và khi hai người cùng xem khoảng rộng nhất. Chưa sửa, vì bộ dữ liệu nặng gấp sáu lần mức rải đều và 128 MB bộ nhớ đệm là mức mặc định; khối vẫn xong trong hạn 5 giây. Ca kiểm 23 đo lại trên mã thật, với 50 lượt; vẫn vượt thì hạ trần xuống 50.000.

Các cách viết đã thử và bỏ, để người sau không thử lại (đo trước đó, lúc tải 4–20):

| Cách viết | Thời gian |
| --- | --- |
| Đếm Máy: ghép nguyên câu ở 06.20 mục 28, JIT mặc định | 10,5–19,6 giây |
| Như trên, tắt JIT; thêm `OFFSET 0` | 1,5–1,9; 0,45–0,6 giây. Ca xấu: 2,6–3,3 giây vì `EXISTS` |
| Đếm Máy: câu ở mục 3.3, để JIT mặc định | 2,7 giây |
| Đối tượng: không có trần, 30 ngày | 5,1–5,2 giây, quá hạn |
| Đối tượng: gộp tìm mốc cắt và xếp hạng vào một câu | 16–19 giây, vì PostgreSQL đoán sai số dòng |
| Đếm cảnh báo: `$1 OR a.alert_id IN (…)` | Quá 2 phút, phải dừng |
| Đếm cảnh báo: `visibleAlert` như đang có, 100 nhóm, 30 ngày | 2,0–2,1 giây; hai vế: 0,66 giây |

Bảng `compliance_day_group` với 365 ngày × 1.000 nhóm có 365.000 dòng, 75 MB dữ liệu và 23 MB chỉ mục. Câu của Alert Management không cần tắt JIT: bật hay tắt đo như nhau.

### 18.3 Chưa chạy

- Mã Go, REST, Console: chưa có. Bộ đếm hai chỗ, trần theo người, phép so hai đồng hồ, kiểm toán và mọi chữ trên trang mới chỉ là thiết kế.
- Mất điện giữa giao dịch (60 giây rồi nhả khoá) và nâng cấp từ bản cũ (mục 9.4): cần lab.
- Dashboard ảnh hưởng thế nào tới việc nhận tin của Agent khi chạy cùng lúc (ca kiểm 22).
- Trang Máy: so hai câu mới ở trang đầu, chưa đi hết các trang (ca kiểm 27).
- Cây nhóm và kiểu người xem trong số đo là dữ liệu tự sinh, không phải của tổ chức thật.
