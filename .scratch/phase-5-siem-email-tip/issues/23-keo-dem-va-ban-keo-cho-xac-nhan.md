# 23: Kéo đêm và bản kéo chờ xác nhận

**What to build:** IoC bị nguồn gỡ thì hết hiệu lực trong ngày. Nhưng nếu nguồn bỗng trả về gần như rỗng, danh sách cũ được giữ và Administrator được hỏi trước khi áp dụng. Xem [spec Phase 5](../spec.md), nhu cầu 42, 45, mục Nguồn IoC và STIX.

**Blocked by:** [22 · Bật nguồn, IoC tự về mỗi giờ](22-bat-nguon-ioc-tu-ve-moi-gio.md)

**Status:** ready-for-agent

- [ ] Mỗi đêm kéo lại toàn bộ trong khoảng số ngày hiệu lực của nguồn. IoC không còn thấy thì hết hiệu lực.
- [ ] Nguồn trả về rỗng, hoặc làm mất quá nửa danh sách: thành bản kéo chờ xác nhận, danh sách cũ vẫn được đối chiếu.
- [ ] Nguồn trả về đúng một nửa: áp dụng bình thường.
- [ ] Có bản kéo chờ xác nhận thì có một cảnh báo hệ thống mức Trung bình.
- [ ] Trang nguồn cho thấy bản kéo này sẽ bỏ bao nhiêu IoC. Administrator xác nhận hoặc bỏ nó, có kiểm toán. SOC Analyst và Read-only thấy là đang chờ, không bấm được.
- [ ] Trong lúc chờ, các lần kéo mỗi giờ và lần kéo đêm sau xử lý theo LLD. Không áp dụng nhầm một bản đã cũ.
- [ ] Kéo đêm bị ngắt giữa chừng không làm mất IoC nào.
- [ ] Theo LLD (06.17 mục 21.3): chốt áp cho mọi lần giao, không riêng kéo đêm; danh sách đã bị giữ chỉ tự thả khi bản mới không gỡ gì.
