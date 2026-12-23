# 09: Viết, sửa và nhân bản luật

**What to build:** SOC Analyst viết luật lọc hoặc luật đếm, được chỉ đúng chỗ sai, và lưu ở chế độ Nháp. Xem [spec Phase 3](../spec.md), nhu cầu 28, 31, 36–40, và [06.16](../../../docs/06-thiet-ke-chi-tiet/16-detection-engine-va-luat.md) mục 3.2, 3.3, 10.

**Blocked by:** [07 · Luật đếm: dò mật khẩu trên KT-05 thành một cảnh báo](07-luat-dem.md), [08 · Trang Luật: xem hệ thống đang canh những gì](08-trang-luat-chi-xem.md)

**Status:** resolved

- [x] Câu sai được gạch chân đúng vị trí, có lời giải thích bằng tiếng Việt, kể cả với chữ có dấu.
- [x] Mỗi lần sửa tạo phiên bản mới; phiên bản cũ còn xem được. Cảnh báo ghi phiên bản đã khớp.
- [x] Hai người cùng sửa: người sau nhận thông báo xung đột, không ghi đè.
- [x] Đặt được cửa sổ gộp từ 1 giờ tới 7 ngày và thời gian chờ từ 0 tới 24 giờ; ngoài khoảng thì bị từ chối.
- [x] Luật đi kèm server không sửa được, nhưng nhân bản được để sửa.
- [x] Read-only bị từ chối. Mọi thay đổi và lần bị từ chối có trong kiểm toán.

## Comments

**23/12/2026.** SOC Analyst và Administrator tạo, sửa và nhân bản luật trên trang Luật; luật mới ở chế độ Nháp. Đủ các tầng: chỗ sai có vị trí trong `internal/pipe`, RPC `CreateRule`, `AddRuleVersion`, `CheckQuery` của Detection engine, ba tuyến `POST /api/v1/rules…` với hành động `rules.write`, và trang soạn luật. Không đổi lược đồ database.

Bằng chứng (`-race`, PostgreSQL, ClickHouse, Redpanda thật; trang chạy bằng Playwright với API giả):

| Tiêu chí | Bài kiểm |
| --- | --- |
| 1 · gạch chân đúng chỗ | `TestProblemPointsAtTheWrongPartOfTheQuery` (chữ có dấu, dấu tách rời, emoji, NUL), `TestCreateRulePointsAtTheWrongPartOfTheQuery`, `query-problems.test.ts` (đổi byte UTF-8 sang chỉ số của trình duyệt), `rules.spec.ts` ca "câu sai được gạch chân đúng chỗ…" và "server từ chối khi lưu…". Nét gạch nằm đúng dưới đoạn sai trên câu dài xuống dòng: đã xem bằng ảnh chụp một lần, chưa có bài so ảnh |
| 2 · mỗi lần sửa một phiên bản | `TestAddRuleVersionIsUsedAtOnceAndKeepsTheOld` (bản tin cảnh báo ghi phiên bản 1 rồi 2), `TestEditDuringAScanDiscardsTheOldResults`, `rules.spec.ts` ca "phiên bản cũ xem được đủ…" |
| 3 · không ghi đè nhau | `TestAddRuleVersionRefusesAStaleEdit` (hai lần sửa đồng thời, đúng một lần thành công), `rules.spec.ts` ca "người khác vừa sửa…" |
| 4 · khoảng của cửa sổ gộp và thời gian chờ | `TestCreateRuleChecksEveryField` (đúng biên và quá một), `form.test.ts`, `rules.spec.ts` ca "cửa sổ gộp và thời gian chờ ngoài khoảng…" |
| 5 · luật đi kèm server | `TestAddRuleVersionRefusesRulesThatCannotBeEdited`, `TestBuiltInRulesCanBeClonedAsSOCRules`, `rules.spec.ts` ca "luật đi kèm server không sửa được…" |
| 6 · quyền và kiểm toán | `TestOnlyAdministratorsAndAnalystsWriteRules`, `TestRuleIsNotSavedWithoutItsAuditRecord`, `TestCreateRuleStoresADraft`, `TestOnlyAdministratorsAndAnalystsMayWriteRules` (Identity & Access ghi `access_denied`), `TestRuleWriteErrors` |

Luật đếm lưu đúng điều ticket 07 dặn: có cửa sổ, `entity_fields` là trường sau `by`, `group_by = 'entity'` (`TestCreateCountingRuleGroupsByTheCountedField`); chọn "mỗi sự kiện một cảnh báo" bị từ chối.

**Chờ CI chạy lab**, chưa chạy lab nào trên máy này: ca mới trong `phase3.spec.ts` (`make lab-console`) nhân bản luật `certutil`, gạch chân câu sai có dấu, sửa thành phiên bản 2, thử ghi đè bằng `change_seq` cũ và Read-only bị từ chối, trên dịch vụ thật.

**Đề xuất của người viết, chưa chốt:** xem 06.16 dòng thay đổi của ticket 09 và phần "Phần viết đã làm" ở mục 10.

**Chưa làm và còn hỏi:**

- Xoá luật SOC (`DeleteRule`) có trong 06.16 nhưng không thuộc ticket nào. Việc mở 16(a) của 06.16 đi cùng việc đó.
- Engine vẫn chạy được một luật đếm có `group_by = 'event'` nếu dữ liệu bị chèn thẳng vào database. API không lưu được dòng như vậy. Muốn chặn hẳn thì thêm ràng buộc `CHECK (window_seconds = 0 OR group_by = 'entity')` ở một migration sau.
- Cho ticket 10: sửa một luật lọc đang chạy thành luật đếm đổi nó sang loại khác, nên trần số luật đang chạy phải được kiểm cả khi sửa, không chỉ khi bật.

