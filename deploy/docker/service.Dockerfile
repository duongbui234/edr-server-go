# syntax=docker/dockerfile:1
#
# Image cho mọi service Go của EDR Server. Mỗi service là một target cuối tệp,
# cùng tên với binary (thư mục trong cmd/):
#   docker build -f deploy/docker/service.Dockerfile --target edr-agent-management \
#     --build-arg SERVICE=edr-agent-management -t edr-agent-management .
# Build context là gốc repo. Thêm service mới: thêm một target ở cuối tệp.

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
#   /var/lib/edr/uninstall-key  khoá AES-256 cho bí mật mã gỡ của Agent
#   /etc/edr/ca-public      chứng chỉ CA công khai, phát cho Gateway và agent
#   /etc/edr/gateway-tls    chứng chỉ và khoá server của Gateway
#   /var/lib/edr/internal-ca  khoá Internal CA, chỉ bước cấp mount
#   /etc/edr/internal/*    volume chứng chỉ riêng cho từng dịch vụ
#   /var/lib/edr-agent-sim  trạng thái SQLite của agent giả lập
#   /etc/edr/console-tls    chứng chỉ và khoá HTTPS của Web Console
RUN install -d -m 0700 -o 65532 -g 65532 /out/fs/var/lib/edr/ca /out/fs/var/lib/edr/uninstall-key && \
    install -d -m 0755 -o 65532 -g 65532 /out/fs/etc/edr/ca-public /out/fs/etc/edr/gateway-tls && \
    install -d -m 0700 -o 65532 -g 65532 /out/fs/var/lib/edr/internal-ca \
      /out/fs/etc/edr/internal/agent-management /out/fs/etc/edr/internal/agent-gateway \
      /out/fs/etc/edr/internal/identity-access /out/fs/etc/edr/internal/api-gateway && \
    install -d -m 0700 -o 65532 -g 65532 /out/fs/var/lib/edr-agent-sim && \
    install -d -m 0700 -o 65532 -g 65532 /out/fs/etc/edr/console-tls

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

# Agent giả lập: công cụ test, không phải service, nên không có HEALTHCHECK.
FROM runtime AS edr-agent-sim
COPY --from=build --chown=nonroot:nonroot /out/fs/var/lib/edr-agent-sim /var/lib/edr-agent-sim
ENTRYPOINT ["/app/edr-agent-sim"]
