# Lệnh phát triển của EDR Server. CI (.github/workflows/ci.yml) gọi đúng các
# target này, nên "make check" xanh trên máy thì CI cũng xanh.
#
#   make check-fast chạy trước mỗi lần đẩy code: hợp đồng protobuf, lint, unit
#                   test (cần Docker); khoảng 20 giây khi đã có cache
#   make check      đủ các bước của CI: thêm test tích hợp, quét bí mật, lab
#                   mTLS, smoke test lab, nghiệm thu luồng sự kiện, nâng cấp và
#                   Web Console (khoảng 25 phút). Dùng khi sửa lab,
#                   Compose hay migration và muốn thấy lỗi trước khi CI chạy
#   make proto-generate  sinh lại gen/ sau khi sửa proto/
#   make vector-bin build binary Vector đã vá ở máy (offline, máy arm64);
#                   make vector-bin-check  ảnh ghim khớp công thức
#   make lab-up     dựng lab Compose        make lab-smoke  smoke test lab
#   make lab-down   dừng lab, giữ dữ liệu   make lab-clean  dừng lab, xoá dữ liệu

# Phiên bản công cụ ghim cố định để mọi máy và CI cho cùng kết quả.
GOLANGCI_LINT_VERSION := v2.15.0

COMPOSE := scripts/compose.sh
BIN := $(CURDIR)/bin

.PHONY: check check-fast ci-scope-selftest test-unit test-shard proto proto-lint proto-breaking proto-breaking-selftest proto-generate proto-generate-check proto-sync vector-bin vector-bin-check lint test secrets console-check lab-console lab-mtls build images lab-env lab-up lab-smoke lab-events lab-siem lab-ioc lab-load lab-upgrade lab-down lab-clean

# Giải phóng mạng ingress và cổng HTTPS trước khi dựng các lab tạm; các lab
# tạm chạy lần lượt vì cùng dùng dải IP cố định của mạng ingress.
#
# Không có images: lab-smoke dựng lab bằng "up --build", tức đã build đủ các
# image đó.
check: ci-scope-selftest proto vector-bin-check lint test secrets console-check lab-mtls lab-smoke lab-down lab-events lab-siem lab-ioc lab-upgrade lab-console

# Các test Go mà lab-events chạy ở phần 2 nằm trong test/integration, và "test"
# ở trên đã chạy chúng. Biến này chỉ có hiệu lực khi chạy qua "make check";
# "make lab-events" chạy riêng vẫn đủ hai phần.
check: export EDR_LAB_EVENTS_GO_TESTS := 0

# Phần nhanh của check, để chạy trước mỗi lần đẩy code.
check-fast: proto lint test-unit

# Chứng minh bộ lọc "PR chỉ sửa tài liệu" của CI không xếp nhầm mã thành tài liệu.
ci-scope-selftest:
	scripts/ci-scope.sh selftest

# buf và plugin sinh code chạy qua "go tool", phiên bản ghim trong tools/go.mod
# (modfile riêng để module backend không kéo dependency của buf).
BUF := go tool -modfile=tools/go.mod buf

# Mọi kiểm tra của hợp đồng protobuf (ADR 0003).
proto: proto-lint proto-breaking proto-breaking-selftest proto-generate-check proto-sync

# Quy tắc đặt tên và cấu trúc trong buf.yaml.
proto-lint:
	$(BUF) lint

# So với nhánh main; đặt BUF_BREAKING_AGAINST để so với bản khác.
proto-breaking:
	BUF="$(BUF)" scripts/proto-breaking.sh

# Chứng minh buf breaking còn bắt được thay đổi phá tương thích (đổi số trường
# trên bản chép), kể cả khi main chưa có hợp đồng để so.
proto-breaking-selftest:
	BUF="$(BUF)" scripts/proto-breaking-selftest.sh

# Sinh code Go vào gen/. Chạy sau mỗi lần sửa proto/, rồi commit cả gen/.
proto-generate:
	$(BUF) generate

# Báo đỏ nếu gen/ không khớp proto/.
proto-generate-check:
	BUF="$(BUF)" scripts/proto-generate-check.sh

# Proto của repo, khối proto trong 06.1 và lab/mtls/uplink.proto phải khớp.
proto-sync:
	BUF="$(BUF)" scripts/proto-sync.sh

# Image binary Vector đã vá (ADR 0012). Ảnh dùng chung nằm trên GHCR, ghim
# theo digest ở deploy/docker/service.Dockerfile; scripts/vector-bin.sh giữ
# tên image, danh sách tệp công thức và cách tính mã băm.
#
# vector-bin: build công thức ở máy (lần đầu vài chục phút), in lệnh đặt
# EDR_VECTOR_BIN_IMAGE để images, lab-* và test dùng ảnh vừa build.
# VECTOR_BIN_FLAGS=--push đẩy thêm lên GHCR với tag <tag>-local-<YYYYMMDD> và
# in dòng ghim; chỉ khi workflow vector-image không chạy được (ADR 0012).
VECTOR_BIN_FLAGS ?=
vector-bin:
	scripts/vector-bin.sh build $(VECTOR_BIN_FLAGS)

# Selftest chứng minh kiểm còn bắt được công thức đổi, rồi kiểm ảnh ghim thật:
# tag mang mã băm công thức hiện tại và nhãn của đúng digest đó trên GHCR
# khớp. Package public nên không cần đăng nhập; máy không tới được ghcr.io
# (offline) đặt VECTOR_BIN_CHECK_FLAGS=--offline để chỉ so tag.
VECTOR_BIN_CHECK_FLAGS ?=
vector-bin-check:
	scripts/vector-bin-selftest.sh
	scripts/vector-bin.sh check $(VECTOR_BIN_CHECK_FLAGS)

# golangci-lint cài vào ./bin (không dùng bản cài sẵn trên máy, có thể khác phiên bản).
$(BIN)/golangci-lint:
	GOBIN=$(BIN) go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)

lint: $(BIN)/golangci-lint
	$(BIN)/golangci-lint run ./...

# -race: bật bộ phát hiện truy cập dữ liệu đồng thời. -count=1: không dùng kết quả cache.
# -timeout 30m: gói test/integration dựng hàng chục container, chạy khoảng 10
# phút trên máy 20 CPU (21/12/2026, kể cả biên dịch) và chạy nối tiếp bảy test
# khôi phục kho. Runner CI ít lõi hơn nhiều: lượt CI 50664850875 còn hai test
# khôi phục đang chạy ở phút 20 (lúc đó rustc build Vector chiếm CPU cùng
# máy). Hạn này chừa chỗ cho runner chậm; quá hạn vẫn là treo, go test dừng
# cả gói và in stack của mọi goroutine.
test:
	go test -race -count=1 -timeout 30m ./...

# Mọi gói trừ test/integration và các gói con. Vẫn cần Docker: test outbox của
# internal/identityaccess dựng PostgreSQL và Redpanda tạm, vài giây.
test-unit:
	go test -race -count=1 $$(go list ./... | grep -v /test/integration)

# Một phần của "make test", để CI chạy các phần trên nhiều máy cùng lúc:
# SHARD=K/N là phần K trong N phần của gói test/integration, SHARD=<tên> là một
# gói con nặng của nó (scripts/test-shard.sh liệt kê), SHARD=rest là mọi gói còn
# lại.
test-shard:
	scripts/test-shard.sh $(SHARD)

# Dùng cùng lockfile như tầng build Console trong image API Gateway.
console-check:
	cd web/console && npm ci && npm run build && npm test && npx playwright install chromium && EDR_CONSOLE_TEST_STATIC=1 npm run test:e2e

# Dùng image API Gateway thật, cùng tất cả dịch vụ của luồng đăng ký Agent.
lab-console:
	bash scripts/lab-console.sh

secrets:
	scripts/scan-secrets.sh

# Bài lab mTLS là module Go riêng; chạy để chắc nó vẫn đạt mọi bước.
lab-mtls:
	cd lab/mtls && go vet ./... && go run .

build:
	go build ./...

# Mỗi binary một image; tên image = tên binary
# = target trong Dockerfile.
SERVICES := edr-agent-management edr-agent-gateway edr-identity-access edr-api-gateway edr-event-search edr-alert-management edr-detection-engine edr-integration-service edr-update-service edr-agent-sim edr-taxii-sim edr-package edr-dlq

# Image Vector của Event normalize: không có binary Go, build từ cùng
# Dockerfile (descriptor sinh từ proto/, "vector test" chạy lúc build).
# Binary Vector lấy từ ảnh ghim trên GHCR; --build-arg không kèm giá trị
# chuyển EDR_VECTOR_BIN_IMAGE của môi trường (make vector-bin) vào build,
# biến không đặt thì Dockerfile dùng ảnh ghim.
VECTOR_IMAGE := edr-vector

images:
	for s in $(SERVICES); do \
	  docker build -f deploy/docker/service.Dockerfile --target $$s --build-arg SERVICE=$$s -t $$s:dev . || exit 1; \
	done
	docker build -f deploy/docker/service.Dockerfile --target $(VECTOR_IMAGE) --build-arg EDR_VECTOR_BIN_IMAGE -t $(VECTOR_IMAGE):dev .
	docker build -t edr-prometheus:dev deploy/prometheus

lab-env:
	scripts/lab-env.sh

# --remove-orphans: gỡ container của service đã đổi tên hay bỏ khỏi compose
# (ví dụ vector → event-normalize ở Phase 2) khi lab cũ chạy mã mới; không
# gỡ thì container cũ còn chạy, giữ cổng và nhóm consumer cũ.
# audit-flush: edr-dlq không chạy nền, nên lệnh này migrate database của nó,
# chép bản ghi kiểm toán có trước nâng cấp vào hàng chờ rồi gửi (06.23 mục 8.4).
# --build vì up không build service của profile tools.
lab-up: lab-env
	$(COMPOSE) up -d --build --wait --wait-timeout 180 --remove-orphans
	$(COMPOSE) run --rm --build dlq audit-flush

lab-smoke: lab-env
	scripts/lab-smoke.sh

# Nghiệm thu luồng sự kiện mốc 2A và 2B (ticket 14 và 20 Phase 2): các ca
# KT-05, mất Ack, phát lại, phục hồi kho, Q15, hàng đợi đã nghỉ, khôi phục
# PostgreSQL, cảnh báo tại máy và lịch sử bảo vệ trên project Compose tạm với
# cổng riêng, rồi các test tích hợp đặt tên trên kho ghim. Dọn đúng project
# tạm; không đụng lab làm việc.
lab-events:
	scripts/lab-events.sh

# SIEM hỏng rồi chạy lại thì không sót dòng nào (ticket 07 Phase 5, LLD 06.22 mục 14):
# 10.000 bản tin tồn rồi đẩy hết trong 5 phút, và giết bộ nhận rồi Integration Service giữa
# lúc gửi. Chạy trên project Compose tạm với cổng riêng; không đụng lab làm việc.
lab-siem:
	scripts/lab-siem.sh

# Nguồn IoC cỡ lớn (ticket 27 Phase 5, LLD 06.22 mục 35–44): nguồn 20.000 IoC có hiệu lực
# trong 5 phút mà sự kiện mới vẫn thành cảnh báo trong 10 giây, bản kéo mất hơn một nửa phải
# chờ xác nhận, khôi phục ba database về cùng một bản sao rồi nguồn tự kéo lại, tắt và xoá
# nguồn. Chạy trên project Compose tạm với cổng riêng; không đụng lab làm việc.
lab-ioc:
	scripts/lab-ioc.sh

# Thử tải mốc 2B (ticket 19 Phase 2, kế hoạch "Thử tải Phase 2B"): tải đều
# 15 phút, ngắt mạng 99 Agent 5 phút, dừng ClickHouse 5 phút; mỗi bài một
# project Compose tạm, tổng khoảng một giờ. Không nằm trong make check: bài
# dài và kết quả là số đo, không phải kiểm tra nhanh. EDR_LOAD_TESTS chọn bài.
lab-load:
	scripts/lab-load.sh

# Dựng lab của các đời mã cũ (Phase 0, Phase 1, cuối Đợt 3, Đợt 4 và Đợt 5 của
# Phase 3, cuối Phase 3, cuối Đợt 1, Đợt 2 và Đợt 3 của Phase 4, cuối Phase 4) trong các project
# tạm nối tiếp, chạy nâng cấp lên code hiện tại (kể cả chép mốc nhận sang Agent
# Management, Q14) rồi dọn. Bài của Đợt 5 còn thử đường lùi Detection engine
# (06.17 mục 10); bài cuối Phase 3 nâng thẳng qua cả Phase 4, thử Agent bản cũ, bản
# sao chưa có bảng lệnh và đường lùi (LLD 9.3 mục 11); ba bài của Phase 4 thử thêm
# policy, danh sách tệp cách ly (LLD 9.4 mục 12), huỷ đăng ký và mã gỡ (LLD 9.7 mục 12).
# Bài cuối Phase 4 thử lên Phase 5 Đợt 1: SIEM chưa khai, dữ liệu cũ và đường lùi (LLD
# 06.22 mục 13). Bài cuối Đợt 1 thử lên Đợt 2: SIEM đang bật vẫn gửi, cảnh báo cũ không sinh email và đường lùi
# không chạy goose down (LLD 06.19 mục 25). Bài cuối cùng nâng thẳng từ cuối Phase 4 lên cuối Phase 5, bật một
# nguồn IoC rồi lùi và lên lại (LLD 06.22 mục 44.2).
lab-upgrade:
	scripts/lab-upgrade.sh
	scripts/lab-upgrade-phase1.sh
	scripts/lab-upgrade-phase3.sh
	scripts/lab-upgrade-phase3-dot4.sh
	scripts/lab-upgrade-phase3-dot5.sh
	scripts/lab-upgrade-phase4-dot1.sh
	scripts/lab-upgrade-phase4-dot2.sh
	scripts/lab-upgrade-phase4-dot3.sh
	scripts/lab-upgrade-phase4-dot4.sh
	scripts/lab-upgrade-phase5-dot1.sh
	scripts/lab-upgrade-phase5-dot2.sh
	scripts/lab-upgrade-phase5-dot3.sh

# --profile tools: gỡ cả container của công cụ chạy theo yêu cầu. "run dlq"
# để lại container đã thoát của job dlq-migrate; không gỡ thì nó còn trỏ vào
# mạng vừa bị xoá. --remove-orphans như lab-up.
lab-down:
	$(COMPOSE) --profile tools down --remove-orphans

# Xoá cả volume: mất toàn bộ dữ liệu lab, script khởi tạo PostgreSQL chạy lại lần sau.
# --profile tools để xoá cả volume chỉ công cụ dùng (agent-sim-data).
lab-clean:
	$(COMPOSE) --profile tools down -v --remove-orphans
