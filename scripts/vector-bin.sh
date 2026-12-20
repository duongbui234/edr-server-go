#!/usr/bin/env bash
# Công cụ cho image binary Vector đã vá (edr-vector-bin; ADR 0012). Một chỗ
# duy nhất định nghĩa tên image, các tệp "công thức" và cách tính mã băm, để
# workflow vector-image, Makefile và CI dùng cùng một quy tắc.
#
#   scripts/vector-bin.sh image    tên image trên GHCR, không tag
#   scripts/vector-bin.sh hash     SHA-256 của công thức (nhãn recipe-sha256)
#   scripts/vector-bin.sh tag      <phiên bản Vector>-<12 ký tự đầu của hash>
#   scripts/vector-bin.sh pinned   tham chiếu đang ghim trong service.Dockerfile
#   scripts/vector-bin.sh check [--offline]
#                                  ảnh ghim có khớp công thức không; --offline
#                                  chỉ so tag, không hỏi registry
#   scripts/vector-bin.sh build    build công thức ở máy (dev không có quyền
#                                  GHCR hoặc offline), in biến cần đặt
#
# Thoát 0 khi lệnh đạt; 1 khi kiểm báo đỏ hoặc thiếu dữ liệu; 2 khi gọi sai.
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
cd "$root"

# Image trên GHCR (private). Chữ thường: tên image OCI không nhận chữ hoa.
image="ghcr.io/duongbui234/edr-vector-bin"
# Dockerfile công thức; dòng ARG VECTOR_VERSION của nó cho phiên bản trong tag.
recipe_dockerfile="deploy/docker/vector-bin.Dockerfile"
# Các tệp quyết định binary, theo thứ tự cố định. Thêm tệp ảnh hưởng binary
# (vd bản vá thứ hai) thì thêm vào đây: mã băm đổi, CI đòi build và ghim lại.
# Không đưa vào tệp không ảnh hưởng binary (workflow, script này): đổi chúng
# không cần build lại.
recipe_files=(
  "$recipe_dockerfile"
  deploy/vector/kafka-source-delivery.patch
)
# Tệp và dòng giữ tham chiếu ghim mà target edr-vector chép binary từ đó.
pin_file="deploy/docker/service.Dockerfile"
pin_arg="EDR_VECTOR_BIN_IMAGE"
# Nhãn OCI mang mã băm công thức của image (vector-bin.Dockerfile đặt).
recipe_label="io.github.duongbui234.edr.vector-bin.recipe-sha256"

# fail in lỗi kèm tên script rồi thoát 1.
fail() {
  echo "vector-bin: $*" >&2
  exit 1
}

# recipe_hash in SHA-256 của danh sách "<sha256>  <đường dẫn>" của từng tệp
# công thức: đổi nội dung hay đường dẫn một tệp đều đổi kết quả. Tính trên
# cây làm việc (không qua git) để chạy được cả trước khi commit.
recipe_hash() {
  sha256sum "${recipe_files[@]}" | sha256sum | cut -d' ' -f1
}

# vector_version in giá trị ARG VECTOR_VERSION của Dockerfile công thức.
vector_version() {
  local version
  version="$(sed -n -E 's/^ARG VECTOR_VERSION=([0-9]+\.[0-9]+\.[0-9]+)$/\1/p' "$recipe_dockerfile")"
  [[ -n $version ]] || fail "không đọc được 'ARG VECTOR_VERSION=x.y.z' trong $recipe_dockerfile"
  echo "$version"
}

# recipe_tag in tag ứng với công thức hiện tại.
recipe_tag() {
  local hash
  hash="$(recipe_hash)"
  echo "$(vector_version)-${hash:0:12}"
}

# pinned_ref in giá trị mặc định của ARG ghim trong service.Dockerfile.
pinned_ref() {
  local ref
  ref="$(sed -n -E "s/^ARG ${pin_arg}=(.+)$/\1/p" "$pin_file")"
  [[ -n $ref ]] || fail "không thấy dòng 'ARG ${pin_arg}=<image>:<tag>@sha256:<digest>' trong $pin_file"
  echo "$ref"
}

# check so ảnh ghim với công thức. Tham số: --offline để bỏ bước hỏi registry.
# Bước 1 (offline): tag trong tham chiếu ghim phải bằng tag của công thức hiện
# tại và có digest. Bước 2 (registry): nhãn recipe-sha256 của đúng digest
# ghim phải bằng mã băm hiện tại, để tag sửa tay mà không build ảnh cũng bị bắt.
check() {
  local offline=false ref want hash label
  case "${1:-}" in
    --offline) offline=true ;;
    "") ;;
    *) echo "dùng: $0 check [--offline]" >&2; exit 2 ;;
  esac
  ref="$(pinned_ref)"
  want="$(recipe_tag)"
  hash="$(recipe_hash)"
  # Hướng dẫn chung khi ảnh ghim không còn khớp công thức.
  local howto="Build ảnh mới bằng workflow vector-image (push công thức lên nhánh, hoặc chạy tay workflow_dispatch), lấy digest trong job summary rồi ghim lại ARG ${pin_arg} trong ${pin_file}."
  # So tiền tố như chuỗi (tên image có dấu chấm, không đưa vào regex), rồi
  # phần còn lại phải đúng là một digest SHA-256.
  local prefix="${image}:${want}@sha256:"
  if [[ $ref != "$prefix"* || ! ${ref#"$prefix"} =~ ^[0-9a-f]{64}$ ]]; then
    fail "ảnh ghim '$ref' không khớp công thức hiện tại (cần ${image}:${want}@sha256:<digest>). $howto"
  fi
  if $offline; then
    echo "vector-bin: tag ghim khớp công thức ($want); bỏ qua kiểm nhãn trên registry (--offline)"
    return
  fi
  # imagetools đọc manifest và cấu hình từ registry mà không kéo layer; cần
  # đã "docker login ghcr.io" vì package private.
  if ! label="$(docker buildx imagetools inspect "$ref" --format "{{ index .Image.Config.Labels \"${recipe_label}\" }}" 2>&1)"; then
    fail "không đọc được ảnh ghim từ registry: $label
Chạy một lần: gh auth token | docker login ghcr.io -u <tài khoản GitHub> --password-stdin (token cần read:packages), hoặc dùng --offline."
  fi
  [[ $label == "$hash" ]] || fail "nhãn ${recipe_label} của ảnh ghim là '$label', công thức hiện tại là '$hash'. $howto"
  echo "vector-bin: ảnh ghim khớp công thức ($want, nhãn ${recipe_label} trên registry)"
}

# build dựng công thức ở máy, gắn tag edr-vector-bin:<tag> trong kho image
# cục bộ, rồi in biến cần đặt để mọi build edr-vector dùng ảnh này thay ảnh
# ghim. Lần đầu mất vài chục phút (biên dịch Rust); cache mount của BuildKit
# giữ thư mục target cho lần sau.
build() {
  local tag local_ref
  tag="$(recipe_tag)"
  local_ref="edr-vector-bin:$tag"
  # RECIPE_SHA256: nhãn để "check" so được nếu ảnh này được đẩy lên registry.
  # SOURCE_REVISION: commit đang build; "unknown" khi không có git.
  docker build -f "$recipe_dockerfile" --target vector-bin \
    --build-arg RECIPE_SHA256="$(recipe_hash)" \
    --build-arg SOURCE_REVISION="$(git rev-parse HEAD 2>/dev/null || echo unknown)" \
    -t "$local_ref" .
  echo
  echo "Đã build $local_ref. Đặt biến này trước make images, make lab-*, make test:"
  echo "  export ${pin_arg}=$local_ref"
}

case "${1:-}" in
  image) echo "$image" ;;
  hash) recipe_hash ;;
  tag) recipe_tag ;;
  pinned) pinned_ref ;;
  check) shift; check "$@" ;;
  build) build ;;
  *)
    echo "dùng: $0 image|hash|tag|pinned|check [--offline]|build" >&2
    exit 2
    ;;
esac
