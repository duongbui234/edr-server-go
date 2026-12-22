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
#   scripts/vector-bin.sh build [--push]
#                                  build công thức ở máy (dev không có quyền
#                                  GHCR hoặc offline), in biến cần đặt; --push
#                                  đẩy thêm lên GHCR với tag
#                                  <tag>-local-<YYYYMMDD> và in dòng ghim (chỉ
#                                  khi workflow không chạy được, ADR 0012)
#
# Thoát 0 khi lệnh đạt; 1 khi kiểm báo đỏ hoặc thiếu dữ liệu; 2 khi gọi sai.
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
cd "$root"

# Image trên GHCR (package đang private, 22/12/2026: kéo và đọc nhãn cần
# "docker login ghcr.io"). Chữ thường: tên image OCI không nhận chữ hoa.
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
# Hậu tố tag của ảnh build ở máy dev rồi đẩy lên GHCR: tag chuẩn
# <phiên bản>-<hash12> để dành cho workflow vector-image, nên workflow sau
# này không ghi đè tag (và digest) đang được ghim. Ngày UTC lúc đẩy.
local_suffix_re='-local-[0-9]{8}'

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
# tại (có thể kèm hậu tố -local-<YYYYMMDD> của ảnh build ở máy) và có digest.
# Bước 2 (registry): nhãn recipe-sha256 của đúng digest ghim phải bằng mã băm
# hiện tại, để tag sửa tay mà không build ảnh cũng bị bắt. Ảnh build ở máy
# vẫn đạt nhưng có cảnh báo: ảnh ghim chưa do workflow CI build.
check() {
  local offline=false ref want hash label rest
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
  # phần còn lại phải đúng là hậu tố local tuỳ chọn cộng một digest SHA-256.
  local prefix="${image}:${want}"
  rest="${ref#"$prefix"}"
  if [[ $ref != "$prefix"* || ! $rest =~ ^(${local_suffix_re})?@sha256:[0-9a-f]{64}$ ]]; then
    fail "ảnh ghim '$ref' không khớp công thức hiện tại (cần ${image}:${want}@sha256:<digest>). $howto"
  fi
  # BASH_REMATCH[1] là hậu tố local khi có: nhắc trên mọi lượt kiểm (trong
  # GitHub Actions thành annotation cảnh báo) cho tới khi ghim lại ảnh CI build.
  if [[ -n ${BASH_REMATCH[1]} ]]; then
    local warn="cảnh báo: ảnh ghim là bản build ở máy dev (${want}${BASH_REMATCH[1]}), không do workflow vector-image build. Khi Actions chạy được, chạy vector-image rồi ghim lại digest do CI build (ADR 0012)."
    if [[ ${GITHUB_ACTIONS:-} == true ]]; then
      echo "::warning::$warn"
    else
      echo "vector-bin: $warn" >&2
    fi
  fi
  if $offline; then
    echo "vector-bin: tag ghim khớp công thức ($want); bỏ qua kiểm nhãn trên registry (--offline)"
    return
  fi
  # imagetools đọc manifest và cấu hình từ registry mà không kéo layer.
  # Package public nên không cần đăng nhập; lỗi ở đây thường là không có mạng
  # tới ghcr.io, hoặc digest ghim không có trên registry.
  if ! label="$(docker buildx imagetools inspect "$ref" --format "{{ index .Image.Config.Labels \"${recipe_label}\" }}" 2>&1)"; then
    fail "không đọc được ảnh ghim từ registry: $label
Kiểm mạng tới ghcr.io và digest trong ${pin_file}; làm việc offline thì dùng --offline."
  fi
  [[ $label == "$hash" ]] || fail "nhãn ${recipe_label} của ảnh ghim là '$label', công thức hiện tại là '$hash'. $howto"
  echo "vector-bin: ảnh ghim khớp công thức ($want, nhãn ${recipe_label} trên registry)"
}

# build dựng công thức ở máy, gắn tag edr-vector-bin:<tag> trong kho image
# cục bộ, rồi in biến cần đặt để mọi build edr-vector dùng ảnh này thay ảnh
# ghim. Lần đầu mất vài chục phút (biên dịch Rust); cache mount của BuildKit
# giữ thư mục target cho lần sau.
#
# Tham số: --push để đẩy thêm ảnh lên GHCR với tag <tag>-local-<YYYYMMDD>
# rồi in dòng ghim. Chỉ dùng khi workflow vector-image không chạy được (ADR
# 0012); cần đã docker login ghcr.io bằng token có write:packages. Lỗi khi tag
# đó đã có trên registry: không ghi đè ảnh có thể đang được ghim.
build() {
  local push=false tag local_ref remote_ref digest
  case "${1:-}" in
    --push) push=true ;;
    "") ;;
    *) echo "dùng: $0 build [--push]" >&2; exit 2 ;;
  esac
  tag="$(recipe_tag)"
  local_ref="edr-vector-bin:$tag"
  # RECIPE_SHA256: nhãn để "check" so được nếu ảnh này được đẩy lên registry.
  # SOURCE_REVISION: commit đang build; "unknown" khi không có git.
  # --provenance=mode=max: BuildKit gắn provenance SLSA (Dockerfile, build arg,
  # nguồn) vào ảnh như workflow làm; cần kho image containerd của Docker.
  docker build -f "$recipe_dockerfile" --target vector-bin \
    --provenance=mode=max \
    --build-arg RECIPE_SHA256="$(recipe_hash)" \
    --build-arg SOURCE_REVISION="$(git rev-parse HEAD 2>/dev/null || echo unknown)" \
    -t "$local_ref" .
  echo
  if ! $push; then
    echo "Đã build $local_ref. Đặt biến này trước make images, make lab-*, make test:"
    echo "  export ${pin_arg}=$local_ref"
    return
  fi
  remote_ref="${image}:${tag}-local-$(date -u +%Y%m%d)"
  # Không ghi đè: tag đã có có thể là ảnh đang ghim ở nhánh khác.
  if docker buildx imagetools inspect "$remote_ref" >/dev/null 2>&1; then
    fail "$remote_ref đã có trên registry; không ghi đè. Ghim digest của nó, hoặc đẩy vào ngày khác."
  fi
  docker tag "$local_ref" "$remote_ref"
  docker push "$remote_ref"
  # Digest của index trên registry (gồm manifest amd64 và provenance), đúng
  # giá trị mà FROM ... @sha256 kéo.
  digest="$(docker buildx imagetools inspect "$remote_ref" --format '{{ .Manifest.Digest }}')"
  echo
  echo "Đã đẩy $remote_ref. Ghim trong ${pin_file}:"
  echo "ARG ${pin_arg}=${remote_ref}@${digest}"
}

case "${1:-}" in
  image) echo "$image" ;;
  hash) recipe_hash ;;
  tag) recipe_tag ;;
  pinned) pinned_ref ;;
  check) shift; check "$@" ;;
  build) shift; build "$@" ;;
  *)
    echo "dùng: $0 image|hash|tag|pinned|check [--offline]|build [--push]" >&2
    exit 2
    ;;
esac
