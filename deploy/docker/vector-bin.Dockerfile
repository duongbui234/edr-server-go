# syntax=docker/dockerfile:1
#
# Công thức build binary Vector đã vá của EDR Server (ticket 21 Phase 2; LLD 9.1
# mục 4; ADR 0012). Ra một image nhỏ chỉ chứa /usr/bin/vector; image
# edr-vector trong service.Dockerfile chép binary này theo digest ghim, nên
# CI và lab không phải biên dịch Rust.
#
# Ai build:
#   - Workflow .github/workflows/vector-image.yml build và đẩy lên
#     ghcr.io/duongbui234/edr-vector-bin (private), tag
#     <phiên bản Vector>-<12 ký tự đầu mã băm công thức>.
#   - Dev không có quyền GHCR hoặc làm việc offline: "make vector-bin" build ở
#     máy rồi đặt EDR_VECTOR_BIN_IMAGE theo lệnh đó in ra.
#
# Tệp này và deploy/vector/kafka-source-delivery.patch là "công thức": mã băm
# của chúng (scripts/vector-bin.sh hash) gắn vào nhãn và tag của image. Sửa
# một byte bất kỳ ở hai tệp này, kể cả chú thích, là phải build và ghim lại
# ảnh; "make vector-bin-check" báo đỏ nếu quên.

# Phiên bản Vector mà LLD 9.1 đã kiểm (retry mặc định, parse_proto). Dùng cho
# tag và nhãn; nguồn thật là commit dưới đây.
ARG VECTOR_VERSION=0.54.0
# Commit của tag v0.54.0 trên github.com/vectordotdev/vector. Ghim commit thay
# vì tag: tag git có thể bị đẩy lại, commit thì không.
ARG VECTOR_COMMIT=2b8b875681fbf4ef8da827650f75e936f16a36a4
# SHA-256 của archive mã nguồn tại commit trên. ADD kiểm mã này trước khi
# giải nén: archive bị tráo hoặc hỏng đường truyền thì build dừng.
ARG VECTOR_ARCHIVE_SHA256=809b960080701b5b95f74213ff46b1dc136910b14841f6f59d8562ab425a619f

# Biên dịch bản vá báo toạ độ từ finalizer Kafka, trên đúng nguồn v0.54.0.
# Image Rust ghim tag và digest như các tầng khác của repo; Cargo.lock của
# Vector ghim các crate.
FROM rust:1.92.0-bookworm@sha256:e90e846de4124376164ddfbaab4b0774c7bdeef5e738866295e5a90a34a307a2 AS build
# Nhận lại ARG toàn cục trong tầng này (ARG trước FROM chỉ dùng được ở dòng FROM).
ARG VECTOR_COMMIT
ARG VECTOR_ARCHIVE_SHA256
WORKDIR /src
# Công cụ build của rdkafka (cmake), bindgen (libclang) và prost (protoc).
# Chưa ghim phiên bản gói apt: chỉ ảnh hưởng tầng build, image cuối không chứa
# chúng, và Debian xoá bản cũ khỏi mirror khi ra bản vá nên ghim cứng làm
# build hỏng theo thời gian. Đề xuất của người viết, chưa chốt; muốn tái lập
# đúng từng byte thì đọc gói từ snapshot.debian.org theo ngày cố định.
RUN apt-get update && apt-get install -y --no-install-recommends cmake libclang-dev protobuf-compiler \
    && rm -rf /var/lib/apt/lists/*
ADD --checksum=sha256:${VECTOR_ARCHIVE_SHA256} \
    https://codeload.github.com/vectordotdev/vector/tar.gz/${VECTOR_COMMIT} /tmp/vector.tar.gz
RUN tar xzf /tmp/vector.tar.gz --strip-components=1 && rm /tmp/vector.tar.gz
COPY deploy/vector/kafka-source-delivery.patch /tmp/kafka-source-delivery.patch
# Số tiến trình rustc chạy song song. Không quyết định binary nên không thuộc
# mã băm công thức: workflow đặt theo RAM của runner, máy dev giữ mặc định.
# Một số crate của Vector tốn nhiều bộ nhớ khi biên dịch; để cargo tự chọn
# (bằng số lõi) thì máy nhiều lõi mà ít RAM có thể hết bộ nhớ giữa chừng.
ARG CARGO_JOBS=6
# git apply --check trước: bản vá không còn khớp nguồn thì dừng với lỗi rõ
# ràng, thay vì vá một nửa. Chỉ biên dịch thành phần có trong hai pipeline
# (Event normalize, Event sink) để giảm thời gian build. --locked: dùng đúng
# Cargo.lock của Vector, lệch thì dừng. Cache mount giữ registry crate và
# thư mục target giữa các lần build trên cùng máy.
RUN --mount=type=cache,target=/usr/local/cargo/registry \
    --mount=type=cache,target=/usr/local/cargo/git \
    --mount=type=cache,target=/src/target \
    git apply --check /tmp/kafka-source-delivery.patch && git apply /tmp/kafka-source-delivery.patch && \
    CARGO_NET_GIT_FETCH_WITH_CLI=true cargo +1.92.0 build --locked --release --jobs "${CARGO_JOBS}" --no-default-features \
      --features api,rdkafka/cmake_build,sources-kafka,sources-internal_metrics,sources-static_metrics,transforms-filter,transforms-log_to_metric,transforms-remap,transforms-route,sinks-kafka,sinks-clickhouse,sinks-prometheus,sinks-socket,vrl/stdlib && \
    install -D /src/target/release/vector /out/vector

# ---- Image kết quả: chỉ một binary, không hệ điều hành. ----
# Không chạy được một mình (thiếu glibc, chứng chỉ): chỉ để image edr-vector
# chép /usr/bin/vector sang, trên nền timberio/vector:0.54.0-debian đã có
# thư viện chạy.
FROM scratch AS vector-bin
ARG VECTOR_VERSION
ARG VECTOR_COMMIT
# Mã băm công thức, do scripts/vector-bin.sh tính và truyền vào; "make
# vector-bin-check" so nhãn này với công thức ở repo.
ARG RECIPE_SHA256
# Repo và commit của EDR Server đã build image; workflow truyền vào. Nhãn
# org.opencontainers.image.source cũng nối package GHCR với repo, để
# GITHUB_TOKEN của repo kéo được ảnh private.
ARG SOURCE_URL=https://github.com/duongbui234/edr-server-go
ARG SOURCE_REVISION=unknown
COPY --from=build /out/vector /usr/bin/vector
LABEL org.opencontainers.image.title="edr-vector-bin" \
      org.opencontainers.image.description="Binary Vector ${VECTOR_VERSION} đã vá bước xác nhận Kafka source (EDR Server ticket 21)" \
      org.opencontainers.image.version="${VECTOR_VERSION}" \
      org.opencontainers.image.licenses="MPL-2.0" \
      org.opencontainers.image.source="${SOURCE_URL}" \
      org.opencontainers.image.revision="${SOURCE_REVISION}" \
      io.github.duongbui234.edr.vector-bin.vector-commit="${VECTOR_COMMIT}" \
      io.github.duongbui234.edr.vector-bin.recipe-sha256="${RECIPE_SHA256}"
