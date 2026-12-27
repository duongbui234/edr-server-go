# 03: Hợp đồng uplink được CI bảo vệ

**What to build:** Hợp đồng giữa **agent** và Agent Gateway có trong repo dưới dạng một buf module độc lập, sinh sẵn code Go, và CI báo đỏ khi ai đổi `.proto` theo cách phá tương thích hoặc quên sinh lại code. Đội agent lấy được tệp `.proto` để sinh code C++. Spec: [Phase 0](../spec.md), mục "Hợp đồng".

**Blocked by:** 01 (Agent Management chạy trong lab)

**Status:** resolved

- [ ] Một buf module chứa mọi tệp `.proto`; `buf` chạy như tool của Go module.
- [ ] Package `edr.lab.uplink.v1` chép từ proto của [06.1](../../../docs/06-thiet-ke-chi-tiet/01-giao-tiep-agent-server.md), giữ nguyên số trường, enum và các dải `reserved`; service `AgentSession` với RPC stream hai chiều `Connect`.
- [ ] Code Go sinh ra được commit.
- [ ] CI: `buf lint`, `buf breaking` so với `main`, sinh lại code và báo đỏ nếu có khác biệt. `make check` chạy cùng các bước.
- [ ] Thử một thay đổi phá tương thích (ví dụ đổi số trường) để thấy `buf breaking` báo đỏ, rồi bỏ đi.
- [ ] Nếu `buf lint` yêu cầu đổi tên khác 06.1, ghi rõ chỗ khác trong comment và trong "Việc còn mở" của 06.1 thay vì sửa lặng lẽ.
- [ ] `lab/mtls/uplink.proto` vẫn khớp proto của 06.1.
- [ ] ADR 0003: hợp đồng lab đặt riêng trong package `edr.lab.uplink.v1` trong lúc chờ Techlead (kế hoạch việc mở 10).
- [ ] Kế hoạch có dòng `**Thay đổi dd/mm/yyyy**` cho Q25: proto Phase 0 chỉ chứa phần đã có LLD, việc 0.3 đáp ứng một phần.
- [ ] Comment tiếng Việt trong `.proto` theo luật trong AGENTS.md.

## Comments

**27/12/2026 (dọn trạng thái).** Đóng ticket theo phase: mã của Phase 0 vào `main` ngày 18/12/2026, các phase sau xây tiếp trên đó, và cách chạy lại bài kiểm nằm ở [hướng dẫn Phase 0, mục 5](../../../docs/phase/00-lab-va-hop-dong-gia-lap.md#5-chạy-thử-và-đối-chiếu). Các ô tiêu chí ở trên để nguyên vì chưa đối chiếu lại từng ô.
