# syntax=docker/dockerfile:1
#
# Image cho mọi service Go của EDR Server. Mỗi service là một target cuối tệp,
# cùng tên với binary (thư mục trong cmd/):
#   docker build -f deploy/docker/service.Dockerfile --target edr-agent-management \
#     --build-arg SERVICE=edr-agent-management -t edr-agent-management .
# Build context là gốc repo. Thêm service mới: thêm một target ở cuối tệp.
# Target edr-vector là image Vector của Event normalize và Event sink: cùng
# tệp để dùng chung tầng Go đã ghim khi sinh descriptor.

# Image chỉ chứa binary Vector đã vá (ADR 0012), build một lần từ công thức
# deploy/docker/vector-bin.Dockerfile bằng workflow vector-image rồi ghim theo
# digest: build edr-vector chỉ kéo ảnh này, không biên dịch Rust. Package GHCR
# phải public để máy build kéo ảnh không cần đăng nhập.
# Ghi đè khi offline hoặc máy arm64: "make vector-bin" build công
# thức ở máy rồi đặt biến môi trường EDR_VECTOR_BIN_IMAGE theo lệnh đó in ra;
# Makefile, Compose và test/integration chuyển biến này thành build arg.
# Đổi công thức thì phải ghim lại dòng dưới; "make vector-bin-check" báo đỏ
# nếu tag hoặc nhãn mã băm công thức của ảnh ghim không khớp. ARG đặt trước
# FROM đầu tiên để dòng FROM của tầng vector-bin dùng được.
# Ảnh đang ghim do workflow vector-image build ngày 22/12/2026 (run
# 51085150851, ADR 0012).
ARG EDR_VECTOR_BIN_IMAGE=ghcr.io/duongbui234/edr-vector-bin:0.54.0-d398530ad9ae@sha256:9ebd56073b551f516378a55c78bb9ee1175640f71f5484306ca3c1c0649cf495

# ---- Tầng build Web Console: Node chỉ dùng lúc build, không đi vào image cuối. ----
# Ghim tag và digest như tầng Go. Bản build là tệp tĩnh mà API Gateway phục vụ;
# mọi tài nguyên nằm trong dist/ nên console chạy được trong mạng cách ly.
FROM node:24.22.1-bookworm-slim@sha256:be8204d4bd327363357f532187b752ff62759c31bedf98e9e18fc08c9cbd605c AS console
WORKDIR /web
# Cài đúng phiên bản trong package-lock.json; tầng này được cache khi lock không đổi.
COPY web/console/package.json web/console/package-lock.json ./
RUN --mount=type=cache,target=/root/.npm npm ci --no-audit --no-fund
COPY web/console ./
RUN npm run build

# ---- Tầng build: có trình biên dịch Go, không đi vào image cuối. ----
# Ghim đúng bản Go của dòng "toolchain" trong go.mod và tools/go.mod: lệch thì
# go tự tải thêm một toolchain trong lúc build, chậm và cần mạng. Thêm digest
# @sha256 để tag bị đẩy lại cũng không đổi image (build tái lập được, chặn
# image bị tráo). Nâng phiên bản: đổi tag, lấy digest mới bằng
# "docker buildx imagetools inspect <image:tag>", đổi cả hai go.mod (ADR 0003).
FROM golang:1.26.11-bookworm@sha256:ea47ee45f1284d60f9cc09cb2c3bb4f508c256b640bd8bb30342ff13d1adcb52 AS go

FROM go AS build
WORKDIR /src

# Tải thư viện trước khi chép code: go.mod ít đổi, nên tầng này được cache
# và các lần build sau không tải lại.
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download

COPY cmd ./cmd
COPY internal ./internal
# Code sinh từ protobuf (make proto-generate), đã commit cùng repo.
COPY gen ./gen

ARG SERVICE
# CGO_ENABLED=0: binary tĩnh, không cần thư viện C, chạy được trên distroless static.
# -trimpath: bỏ đường dẫn máy build khỏi binary (không lộ thông tin máy build).
# -ldflags "-s -w": bỏ bảng ký hiệu gỡ lỗi để binary nhỏ hơn.
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    test -n "$SERVICE" && \
    CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /out/${SERVICE} ./cmd/${SERVICE}

# Thư mục dữ liệu, chủ là user nonroot (uid 65532) của tầng chạy. Image
# distroless không có shell để mkdir, nên tạo ở đây rồi chép sang. Volume có
# tên của Compose khi mount lần đầu nhận cả quyền của thư mục trong image;
# thiếu bước này thì volume thuộc root và service không ghi được.
#   /var/lib/edr/ca         khoá CA (0700: chỉ Agent Management đọc)
#   /var/lib/edr/uninstall-key  khoá AES-256 cho bí mật mã gỡ của Agent
#   /etc/edr/ca-public      chứng chỉ CA công khai, phát cho Gateway và agent
#   /etc/edr/gateway-tls    chứng chỉ và khoá server của Gateway
#   /var/lib/edr/internal-ca  khoá Internal CA, chỉ bước cấp mount
#   /etc/edr/internal/*    volume chứng chỉ riêng cho từng dịch vụ
#   /var/lib/edr-agent-sim  trạng thái SQLite của agent giả lập
#   /etc/edr/console-tls    chứng chỉ và khoá HTTPS của Web Console
#   /etc/edr/integration-key  khoá AES-256 cho bí mật kết nối ra ngoài (khoá riêng phía EDR)
#   /srv/edr/packages       kho gói cập nhật (0755: Agent Gateway cũng đọc kho này)
RUN install -d -m 0700 -o 65532 -g 65532 /out/fs/var/lib/edr/ca /out/fs/var/lib/edr/uninstall-key && \
    install -d -m 0755 -o 65532 -g 65532 /out/fs/etc/edr/ca-public /out/fs/etc/edr/gateway-tls && \
    install -d -m 0700 -o 65532 -g 65532 /out/fs/var/lib/edr/internal-ca \
      /out/fs/etc/edr/internal/agent-management /out/fs/etc/edr/internal/agent-gateway \
      /out/fs/etc/edr/internal/identity-access /out/fs/etc/edr/internal/api-gateway \
      /out/fs/etc/edr/internal/event-search /out/fs/etc/edr/internal/alert-management \
      /out/fs/etc/edr/internal/detection-engine /out/fs/etc/edr/internal/integration-service \
      /out/fs/etc/edr/internal/update-service && \
    install -d -m 0700 -o 65532 -g 65532 /out/fs/var/lib/edr-agent-sim && \
    install -d -m 0700 -o 65532 -g 65532 /out/fs/etc/edr/console-tls /out/fs/etc/edr/integration-key && \
    install -d -m 0755 -o 65532 -g 65532 /out/fs/srv/edr/packages

# ---- Tầng chạy chung: distroless static, không shell, không trình quản lý gói. ----
# Ít thành phần thì ít lỗ hổng phải vá; không có shell thì kẻ tấn công chiếm
# được tiến trình cũng khó làm gì thêm.
# Digest ghim vì cùng lý do với tầng build; tag nonroot được Google đẩy lại khi
# vá lỗi, nên cần cập nhật digest định kỳ để nhận bản vá.
FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab AS runtime
ARG SERVICE
COPY --from=build /out/${SERVICE} /app/${SERVICE}
# Chạy bằng user nonroot (uid 65532) có sẵn trong image distroless.
USER nonroot:nonroot
# Cổng quản trị: /healthz, /readyz, /metrics (EDR_ADMIN_ADDR mặc định :9090).
EXPOSE 9090

# ---- Target của từng service. ----
# ENTRYPOINT và HEALTHCHECK dạng exec không thay được biến build, nên mỗi
# service ghi rõ đường dẫn binary của mình.

FROM runtime AS edr-agent-management
# Thư mục khoá CA và hai thư mục lệnh con "ca init" ghi ra (xem tầng build).
# --chown đặt chủ là nonroot (COPY giữa các tầng mặc định đặt chủ là root);
# quyền 0700 của thư mục khoá được giữ nguyên.
COPY --from=build --chown=nonroot:nonroot /out/fs/var/lib/edr /var/lib/edr
COPY --from=build --chown=nonroot:nonroot /out/fs/etc/edr /etc/edr
# Cổng gRPC nội bộ cho Agent Gateway (EDR_AGENT_MANAGEMENT_GRPC_ADDR).
EXPOSE 8080
# Image không có curl, nên binary tự gọi /readyz của chính nó.
HEALTHCHECK --interval=10s --timeout=5s --start-period=10s --retries=3 \
    CMD ["/app/edr-agent-management", "healthcheck"]
ENTRYPOINT ["/app/edr-agent-management"]

FROM runtime AS edr-agent-gateway
# Gốc của kho gói (xem tầng build). Gateway chỉ đọc kho, nhưng Docker lấy quyền của volume
# mới từ image gắn đầu tiên: Gateway thường lên trước Update Service, và thiếu thư mục này
# thì volume package-store thuộc root nên Update Service không ghi được.
COPY --from=build --chown=nonroot:nonroot /out/fs/srv/edr/packages /srv/edr/packages
# Cổng agent TLS (EDR_AGENT_GATEWAY_LISTEN_ADDR), cổng duy nhất công bố ra ngoài.
EXPOSE 8443
HEALTHCHECK --interval=10s --timeout=5s --start-period=10s --retries=3 \
    CMD ["/app/edr-agent-gateway", "healthcheck"]
ENTRYPOINT ["/app/edr-agent-gateway"]

FROM runtime AS edr-identity-access
# Cổng gRPC mTLS nội bộ (EDR_IDENTITY_ACCESS_GRPC_ADDR).
EXPOSE 8080
HEALTHCHECK --interval=10s --timeout=5s --start-period=10s --retries=3 \
    CMD ["/app/edr-identity-access", "healthcheck"]
ENTRYPOINT ["/app/edr-identity-access"]

FROM runtime AS edr-api-gateway
# Bản build Web Console, chỉ đọc; API Gateway phục vụ cùng origin với /api/v1.
COPY --from=console /web/dist /srv/edr/console
# Thư mục chứng chỉ HTTPS mà lệnh "tls init" ghi khi dựng lab.
COPY --from=build --chown=nonroot:nonroot /out/fs/etc/edr/console-tls /etc/edr/console-tls
# Cổng HTTPS (EDR_API_GATEWAY_LISTEN_ADDR); Compose công bố ra máy chủ ở 443.
EXPOSE 8443
HEALTHCHECK --interval=10s --timeout=5s --start-period=10s --retries=3 \
    CMD ["/app/edr-api-gateway", "healthcheck"]
ENTRYPOINT ["/app/edr-api-gateway"]

# Event Search chỉ nhận gRPC nội bộ, gọi /readyz bằng binary.
FROM runtime AS edr-event-search
EXPOSE 8080
HEALTHCHECK --interval=10s --timeout=5s --start-period=10s --retries=3 \
    CMD ["/app/edr-event-search", "healthcheck"]
ENTRYPOINT ["/app/edr-event-search"]

# Alert Management đọc topic alert và phục vụ gRPC nội bộ cho API Gateway.
FROM runtime AS edr-alert-management
EXPOSE 8080
HEALTHCHECK --interval=10s --timeout=5s --start-period=10s --retries=3 \
    CMD ["/app/edr-alert-management", "healthcheck"]
ENTRYPOINT ["/app/edr-alert-management"]

# Integration Service phục vụ gRPC nội bộ cho API Gateway.
FROM runtime AS edr-integration-service
# Thư mục tệp khoá mã hoá bí mật mà "secret-key init" ghi (xem tầng build).
# Image không có thư mục này thì volume integration-key thuộc root và job sinh
# khoá, chạy bằng nonroot, bị từ chối ghi.
COPY --from=build --chown=nonroot:nonroot /out/fs/etc/edr/integration-key /etc/edr/integration-key
# Cổng gRPC mTLS nội bộ (EDR_INTEGRATION_SERVICE_GRPC_ADDR).
EXPOSE 8080
# Image không có curl, nên binary tự gọi /readyz của chính nó.
HEALTHCHECK --interval=10s --timeout=5s --start-period=10s --retries=3 \
    CMD ["/app/edr-integration-service", "healthcheck"]
ENTRYPOINT ["/app/edr-integration-service"]

# Update Service giữ kho gói cập nhật và phục vụ gRPC nội bộ cho API Gateway.
FROM runtime AS edr-update-service
# Gốc của kho gói (xem tầng build). Docker lấy quyền của volume mới từ image gắn đầu tiên:
# thiếu thư mục này thì volume package-store thuộc root và dịch vụ không khởi động được.
COPY --from=build --chown=nonroot:nonroot /out/fs/srv/edr/packages /srv/edr/packages
# Cổng gRPC mTLS nội bộ (EDR_UPDATE_SERVICE_GRPC_ADDR).
EXPOSE 8080
# Image không có curl, nên binary tự gọi /readyz của chính nó.
HEALTHCHECK --interval=10s --timeout=5s --start-period=10s --retries=3 \
    CMD ["/app/edr-update-service", "healthcheck"]
ENTRYPOINT ["/app/edr-update-service"]

# Detection engine chỉ gọi ra ngoài, chưa mở cổng nào ngoài cổng quản trị.
FROM runtime AS edr-detection-engine
HEALTHCHECK --interval=10s --timeout=5s --start-period=10s --retries=3 \
    CMD ["/app/edr-detection-engine", "healthcheck"]
ENTRYPOINT ["/app/edr-detection-engine"]

# Agent giả lập: công cụ test, không phải service, nên không có HEALTHCHECK.
FROM runtime AS edr-agent-sim
COPY --from=build --chown=nonroot:nonroot /out/fs/var/lib/edr-agent-sim /var/lib/edr-agent-sim
ENTRYPOINT ["/app/edr-agent-sim"]

# Server TAXII 2.1 giả lập của lab (LLD 06.22 mục 44.1): công cụ test đóng vai server tin tình báo của tổ chức,
# không phải service của EDR, nên không có HEALTHCHECK.
FROM runtime AS edr-taxii-sim
ENTRYPOINT ["/app/edr-taxii-sim"]

# Công cụ đóng gói và ký gói cập nhật của bên phát hành (LLD 06.20 mục 4.5). Lab dùng image này để tạo gói; không có
# trong image nào chạy trên server (ADR 0018). Chạy một lệnh rồi thoát nên không có HEALTHCHECK.
FROM runtime AS edr-package
# Người chạy gắn thư mục chứa tệp vào và gói ra ở đây, nên tên tệp trong lệnh không cần đường dẫn.
WORKDIR /work
ENTRYPOINT ["/app/edr-package"]

# Công cụ vận hành DLQ: chạy một lệnh rồi thoát, không lắng nghe cổng nào,
# nên không có HEALTHCHECK. Không ghi đĩa: kết quả in ra stdout, kiểm toán
# vào PostgreSQL.
FROM runtime AS edr-dlq
ENTRYPOINT ["/app/edr-dlq"]

# ---- Descriptor protobuf cho Event normalize: chỉ dùng lúc build. ----
# Vector giải mã envelope bằng descriptor set (LLD 9.1 mục 3.1), sinh từ
# đúng proto/ của repo ở mỗi lần build thay vì một tệp nhị phân commit tay:
# hợp đồng đổi thì descriptor đổi theo. buf đúng phiên bản ghim trong
# tools/go.mod (ADR 0003), build bằng tầng Go đã ghim ở trên.
FROM go AS descriptor
WORKDIR /src
COPY tools/go.mod tools/go.sum ./tools/
# tools/go.mod là module riêng của công cụ: build buf từ trong thư mục đó,
# đúng phiên bản và go.sum đã ghim.
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    cd tools && go build -o /out/buf github.com/bufbuild/buf/cmd/buf
COPY buf.yaml ./
COPY proto ./proto
# Chọn raw.proto, tệp uplink mà nó import và schema SCAN riêng cho lab.
# buf build giữ imports mặc định. --as-file-descriptor-set: dạng FileDescriptorSet chuẩn mà
# parse_proto của Vector đọc. --exclude-source-info: bỏ chú thích và vị trí
# dòng, Vector không cần.
RUN /out/buf build --path proto/edr/lab/raw/v1/raw.proto --path proto/edr/lab/scan/v1/scan.proto \
      --as-file-descriptor-set --exclude-source-info -o /out/uplink.desc

# Binary Vector đã vá, lấy từ ảnh ghim ở đầu tệp. Tầng chỉ để COPY --from:
# BuildKit chỉ kéo ảnh này khi build target edr-vector, các service Go khác
# không phải kéo nó.
FROM ${EDR_VECTOR_BIN_IMAGE} AS vector-bin

# Binary tĩnh kiểm cấu hình lúc chạy dùng cùng thư viện Kafka của backend.
# Tầng riêng thay vì tầng build chung: chỉ chép đúng các gói preflight dùng,
# nên sửa code service khác không làm build lại image Vector. Cùng cờ build
# với tầng build (binary tĩnh, bỏ đường dẫn máy build và ký hiệu gỡ lỗi).
FROM go AS vector-preflight
WORKDIR /src
COPY go.mod go.sum ./
COPY cmd/edr-vector-preflight ./cmd/edr-vector-preflight
COPY internal/platform/storetls ./internal/platform/storetls
COPY internal/contract ./internal/contract
COPY gen ./gen
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /out/edr-vector-preflight ./cmd/edr-vector-preflight

# ---- Image Vector của chặng sự kiện (Event normalize và Event sink). ----
# Ghim tag và digest như các tầng khác; cùng phiên bản 0.54.0 mà LLD 9.1 đã
# kiểm (retry mặc định, parse_proto).
FROM timberio/vector:0.54.0-debian@sha256:099732c890b095d5222f59bdc82a0579ae3d48b9e2407f3680586dd8d2f75f64 AS edr-vector
# Binary Vector đã vá (tầng vector-bin), thay binary gốc của image nền; thư
# viện chạy (glibc, chứng chỉ) lấy từ image nền cùng bản Debian.
COPY --from=vector-bin /usr/bin/vector /usr/bin/vector
COPY --from=vector-preflight /out/edr-vector-preflight /usr/bin/edr-vector-preflight
COPY --from=descriptor /out/uplink.desc /etc/edr/vector/uplink.desc
# Cấu hình, chương trình VRL và unit test của Vector (deploy/vector/).
COPY deploy/vector/ /etc/edr/vector/
# Chạy unit test của Vector với đúng descriptor và cấu hình vừa đóng gói:
# ánh xạ sai hay descriptor thiếu message là build hỏng, image lỗi không ra
# đời. Unit test không mở nguồn hay đích, nên địa chỉ broker và đường dẫn CA
# chỉ cần có mặt để cấu hình đọc được (biến bắt buộc, không có mặc định).
RUN EDR_EVENT_NORMALIZE_KAFKA_BROKERS=unit-test.invalid:9092 \
    EDR_KAFKA_USER=unit-test EDR_KAFKA_PASSWORD=unit-test-not-a-secret \
    EDR_KAFKA_CA_FILE=/etc/ssl/certs/ca-certificates.crt \
    vector test /etc/edr/vector/event-normalize.yaml \
      /etc/edr/vector/tests/event-normalize.test.yaml \
      /etc/edr/vector/tests/event-normalize-dlq.test.yaml \
      /etc/edr/vector/tests/scan-history.test.yaml
# Unit test của Event sink (ticket 08): kiểm và chiếu cột events_raw, nhánh
# DLQ. Như trên, broker, URL ClickHouse, mật khẩu và CA chỉ cần có mặt để cấu
# hình đọc được; unit test không mở kết nối nào, mật khẩu giả không phải bí
# mật.
RUN EDR_EVENT_SINK_KAFKA_BROKERS=unit-test.invalid:9092 \
    EDR_EVENT_SINK_CLICKHOUSE_ENDPOINT=https://unit-test.invalid:8443 \
    EDR_EVENT_SINK_CLICKHOUSE_PASSWORD=unit-test-not-a-secret \
    EDR_KAFKA_USER=unit-test EDR_KAFKA_PASSWORD=unit-test-not-a-secret \
    EDR_KAFKA_CA_FILE=/etc/ssl/certs/ca-certificates.crt \
    EDR_CLICKHOUSE_CA_FILE=/etc/ssl/certs/ca-certificates.crt \
    vector test /etc/edr/vector/event-sink.yaml \
      /etc/edr/vector/tests/event-sink.test.yaml
# data_dir của Vector thuộc user nobody (65534) mà Compose chạy: volume có
# tên mount lần đầu nhận quyền này, Vector ghi được khi cần buffer đĩa.
RUN install -d -m 0700 -o 65534 -g 65534 /var/lib/vector
# Không chạy bằng root; Compose cũng đặt cùng user.
USER 65534:65534
# Mỗi service chọn pipeline để kiểm tra trước khi Vector đọc Kafka.
ENTRYPOINT ["/etc/edr/vector/start.sh"]
