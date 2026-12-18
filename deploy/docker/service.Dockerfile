# syntax=docker/dockerfile:1
#
# Image cho mọi service Go của EDR Server. Mỗi service là một target cuối tệp,
# cùng tên với binary (thư mục trong cmd/):
#   docker build -f deploy/docker/service.Dockerfile --target edr-agent-management \
#     --build-arg SERVICE=edr-agent-management -t edr-agent-management .
# Build context là gốc repo. Thêm service mới: thêm một target ở cuối tệp.

# ---- Tầng build: có trình biên dịch Go, không đi vào image cuối. ----
# Ghim đúng bản Go của dòng "toolchain" trong go.mod và tools/go.mod: lệch thì
# go tự tải thêm một toolchain trong lúc build, chậm và cần mạng. Thêm digest
# @sha256 để tag bị đẩy lại cũng không đổi image (build tái lập được, chặn
# image bị tráo). Nâng phiên bản: đổi tag, lấy digest mới bằng
# "docker buildx imagetools inspect <image:tag>", đổi cả hai go.mod (ADR 0003).
FROM golang:1.26.11-bookworm@sha256:ea47ee45f1284d60f9cc09cb2c3bb4f508c256b640bd8bb30342ff13d1adcb52 AS build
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
#   /etc/edr/ca-public      chứng chỉ CA công khai, phát cho Gateway và agent
#   /etc/edr/gateway-tls    chứng chỉ và khoá server của Gateway
#   /var/lib/edr-agent-sim  trạng thái SQLite của agent giả lập
RUN install -d -m 0700 -o 65532 -g 65532 /out/fs/var/lib/edr/ca && \
    install -d -m 0755 -o 65532 -g 65532 /out/fs/etc/edr/ca-public /out/fs/etc/edr/gateway-tls && \
    install -d -m 0700 -o 65532 -g 65532 /out/fs/var/lib/edr-agent-sim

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
# Cổng agent TLS (EDR_AGENT_GATEWAY_LISTEN_ADDR), cổng duy nhất công bố ra ngoài.
EXPOSE 8443
HEALTHCHECK --interval=10s --timeout=5s --start-period=10s --retries=3 \
    CMD ["/app/edr-agent-gateway", "healthcheck"]
ENTRYPOINT ["/app/edr-agent-gateway"]

# Agent giả lập: công cụ test, không phải service, nên không có HEALTHCHECK.
FROM runtime AS edr-agent-sim
COPY --from=build --chown=nonroot:nonroot /out/fs/var/lib/edr-agent-sim /var/lib/edr-agent-sim
ENTRYPOINT ["/app/edr-agent-sim"]
