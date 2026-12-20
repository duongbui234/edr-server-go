# Lệnh phát triển của EDR Server. CI (.github/workflows/ci.yml) gọi đúng các
# target này, nên "make check" xanh trên máy thì CI cũng xanh.
#
#   make check      đủ các bước của CI: hợp đồng protobuf, lint, test, quét bí
#                   mật, lab mTLS, build image, smoke test lab, nghiệm thu
#                   luồng sự kiện, nâng cấp và Web Console (cần Docker)
#   make proto-generate  sinh lại gen/ sau khi sửa proto/
#   make lab-up     dựng lab Compose        make lab-smoke  smoke test lab
#   make lab-down   dừng lab, giữ dữ liệu   make lab-clean  dừng lab, xoá dữ liệu

# Phiên bản công cụ ghim cố định để mọi máy và CI cho cùng kết quả.
GOLANGCI_LINT_VERSION := v2.15.0

COMPOSE := scripts/compose.sh
BIN := $(CURDIR)/bin

.PHONY: check proto proto-lint proto-breaking proto-breaking-selftest proto-generate proto-generate-check proto-sync lint test secrets console-check lab-console lab-mtls build images lab-env lab-up lab-smoke lab-events lab-load lab-upgrade lab-down lab-clean

# Giải phóng mạng ingress và cổng HTTPS trước khi dựng các lab tạm; các lab
# tạm chạy lần lượt vì cùng dùng dải IP cố định của mạng ingress.
check: proto lint test secrets console-check lab-mtls images lab-smoke lab-down lab-events lab-upgrade lab-console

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

# golangci-lint cài vào ./bin (không dùng bản cài sẵn trên máy, có thể khác phiên bản).
$(BIN)/golangci-lint:
	GOBIN=$(BIN) go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)

lint: $(BIN)/golangci-lint
	$(BIN)/golangci-lint run ./...

# -race: bật bộ phát hiện truy cập dữ liệu đồng thời. -count=1: không dùng kết quả cache.
# -timeout 20m: gói test/integration dựng hàng chục container và đã chạy gần
# 500 giây, sát hạn mặc định 10 phút mỗi gói của go test; hết hạn thì go test
# dừng cả gói giữa chừng thay vì báo test nào chậm.
test:
	go test -race -count=1 -timeout 20m ./...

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
SERVICES := edr-agent-management edr-agent-gateway edr-identity-access edr-api-gateway edr-event-search edr-agent-sim edr-dlq

# Image Vector của Event normalize: không có binary Go, build từ cùng
# Dockerfile (descriptor sinh từ proto/, "vector test" chạy lúc build).
VECTOR_IMAGE := edr-vector

images:
	for s in $(SERVICES); do \
	  docker build -f deploy/docker/service.Dockerfile --target $$s --build-arg SERVICE=$$s -t $$s:dev . || exit 1; \
	done
	docker build -f deploy/docker/service.Dockerfile --target $(VECTOR_IMAGE) -t $(VECTOR_IMAGE):dev .
	docker build -t edr-prometheus:dev deploy/prometheus

lab-env:
	scripts/lab-env.sh

# --remove-orphans: gỡ container của service đã đổi tên hay bỏ khỏi compose
# (ví dụ vector → event-normalize ở Phase 2) khi lab cũ chạy mã mới; không
# gỡ thì container cũ còn chạy, giữ cổng và nhóm consumer cũ.
lab-up: lab-env
	$(COMPOSE) up -d --build --wait --wait-timeout 180 --remove-orphans

lab-smoke: lab-env
	scripts/lab-smoke.sh

# Nghiệm thu luồng sự kiện mốc 2A và 2B (ticket 14 và 20 Phase 2): các ca
# KT-05, mất Ack, phát lại, phục hồi kho, Q15, hàng đợi đã nghỉ, khôi phục
# PostgreSQL, cảnh báo tại máy và lịch sử bảo vệ trên project Compose tạm với
# cổng riêng, rồi các test tích hợp đặt tên trên kho ghim. Dọn đúng project
# tạm; không đụng lab làm việc.
lab-events:
	scripts/lab-events.sh

# Thử tải mốc 2B (ticket 19 Phase 2, kế hoạch "Thử tải Phase 2B"): tải đều
# 15 phút, ngắt mạng 99 Agent 5 phút, dừng ClickHouse 5 phút; mỗi bài một
# project Compose tạm, tổng khoảng một giờ. Không nằm trong make check: bài
# dài và kết quả là số đo, không phải kiểm tra nhanh. EDR_LOAD_TESTS chọn bài.
lab-load:
	scripts/lab-load.sh

# Dựng Phase 0 rồi Phase 1 trong hai project tạm nối tiếp, chạy nâng cấp lên
# code hiện tại (kể cả chép mốc nhận sang Agent Management, Q14) rồi dọn.
lab-upgrade:
	scripts/lab-upgrade.sh
	scripts/lab-upgrade-phase1.sh

# --profile tools: gỡ cả container của công cụ chạy theo yêu cầu. "run dlq"
# để lại container đã thoát của job dlq-migrate; không gỡ thì nó còn trỏ vào
# mạng vừa bị xoá. --remove-orphans như lab-up.
lab-down:
	$(COMPOSE) --profile tools down --remove-orphans

# Xoá cả volume: mất toàn bộ dữ liệu lab, script khởi tạo PostgreSQL chạy lại lần sau.
# --profile tools để xoá cả volume chỉ công cụ dùng (agent-sim-data).
lab-clean:
	$(COMPOSE) --profile tools down -v --remove-orphans
