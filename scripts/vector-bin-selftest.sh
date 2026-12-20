#!/usr/bin/env bash
# Tự kiểm "scripts/vector-bin.sh check" còn bắt được ảnh ghim cũ. Chạy trong
# "make vector-bin-check" để tiêu chí "đổi bản vá mà quên ghim lại thì CI đỏ"
# luôn có bằng chứng, độc lập với digest đang ghim thật.
#
# Cách làm: chép script, công thức và service.Dockerfile sang một cây tạm,
# ghim ở cây tạm một tham chiếu khớp công thức hiện tại (digest giả, vì kiểm
# offline không hỏi registry), rồi lần lượt:
#   1. sửa service.Dockerfile ở chỗ khác dòng ghim: kiểm vẫn đạt, vì tệp đó
#      không quyết định binary nên không bắt build lại ảnh;
#   2. sửa bản vá: kiểm phải báo đỏ và chỉ cách ghim lại;
#   3. sửa Dockerfile công thức: kiểm phải báo đỏ.
# Thoát 0 khi cả ba đúng như mong đợi; khác 0 và nói ca nào sai khi không.
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
cd "$root"

work="$(mktemp -d)"
trap 'rm -r "$work"' EXIT

# Các tệp script đọc, đặt đúng đường dẫn tương đối như trong repo: script tự
# tìm gốc repo từ vị trí của chính nó, nên bản chép chỉ thấy cây tạm.
files=(
  scripts/vector-bin.sh
  deploy/docker/vector-bin.Dockerfile
  deploy/docker/service.Dockerfile
  deploy/vector/kafka-source-delivery.patch
)
for f in "${files[@]}"; do
  install -D -m "$(stat -c '%a' "$f")" "$f" "$work/$f"
done
script="$work/scripts/vector-bin.sh"

fail() {
  echo "vector-bin-selftest: $*" >&2
  exit 1
}

# Mã băm và tag phải đúng dạng, vì workflow dùng chúng làm nhãn và tag ảnh.
hash="$("$script" hash)"
[[ $hash =~ ^[0-9a-f]{64}$ ]] || fail "hash không phải SHA-256 hex: '$hash'"
tag="$("$script" tag)"
[[ $tag =~ ^[0-9]+\.[0-9]+\.[0-9]+-[0-9a-f]{12}$ ]] || fail "tag sai dạng <phiên bản>-<12 hex>: '$tag'"
[[ $tag == *-"${hash:0:12}" ]] || fail "tag '$tag' không mang 12 ký tự đầu của mã băm '$hash'"

# Ghim ở cây tạm một tham chiếu khớp công thức hiện tại. Digest giả: kiểm
# offline chỉ so tag với công thức, không kéo ảnh.
pin="$("$script" image):$tag@sha256:$(printf '0%.0s' {1..64})"
sed -i -E "s|^ARG EDR_VECTOR_BIN_IMAGE=.*|ARG EDR_VECTOR_BIN_IMAGE=$pin|" "$work/deploy/docker/service.Dockerfile"
grep -qxF "ARG EDR_VECTOR_BIN_IMAGE=$pin" "$work/deploy/docker/service.Dockerfile" \
  || fail "service.Dockerfile không có dòng 'ARG EDR_VECTOR_BIN_IMAGE=' để ghim"
"$script" check --offline >/dev/null || fail "ảnh ghim khớp công thức mà kiểm vẫn báo đỏ"

# Ca 1: service.Dockerfile không thuộc công thức.
echo "# selftest: dòng thêm ngoài công thức" >> "$work/deploy/docker/service.Dockerfile"
"$script" check --offline >/dev/null || fail "sửa service.Dockerfile (ngoài công thức) mà kiểm báo đỏ"

# expect_stale <tệp>: thêm một dòng vào tệp công thức, kiểm phải báo đỏ và chỉ
# cách ghim lại, rồi trả tệp về như cũ cho ca sau.
expect_stale() {
  local file="$work/$1" status=0 output
  cp "$file" "$file.orig"
  echo "# selftest: công thức đổi" >> "$file"
  output="$("$script" check --offline 2>&1)" || status=$?
  mv "$file.orig" "$file"
  [[ $status -ne 0 ]] || fail "sửa $1 mà kiểm không báo đỏ"
  grep -q 'vector-image' <<< "$output" || fail "báo đỏ khi sửa $1 nhưng không chỉ cách ghim lại: $output"
}
expect_stale deploy/vector/kafka-source-delivery.patch
expect_stale deploy/docker/vector-bin.Dockerfile

# Ca 2: ảnh build ở máy dev rồi đẩy lên GHCR (ADR 0012, khi Actions không
# chạy được) mang tag <tag công thức>-local-<YYYYMMDD>, để workflow sau này
# đẩy tag chuẩn mà không ghi đè tag của ảnh đang ghim. Kiểm phải nhận dạng
# này, nhắc rằng ảnh không do CI build, và vẫn báo đỏ khi công thức đổi.
# set_pin <tag>: ghim ở cây tạm tham chiếu với tag cho trước, digest giả.
set_pin() {
  local ref
  ref="$("$script" image):$1@sha256:$(printf '0%.0s' {1..64})"
  sed -i -E "s|^ARG EDR_VECTOR_BIN_IMAGE=.*|ARG EDR_VECTOR_BIN_IMAGE=$ref|" "$work/deploy/docker/service.Dockerfile"
}
set_pin "$tag-local-20261221"
output="$("$script" check --offline 2>&1)" || fail "ảnh build ở máy khớp công thức mà kiểm báo đỏ: $output"
grep -q 'build ở máy' <<< "$output" || fail "ảnh ghim là bản build ở máy mà kiểm không nhắc: $output"
expect_stale deploy/vector/kafka-source-delivery.patch
expect_stale deploy/docker/vector-bin.Dockerfile

# Ca 3: hậu tố khác dạng -local-<8 chữ số> không được nhận, để tag tuỳ ý
# không lọt qua phép so tiền tố.
for bad in "$tag-foo" "$tag-local-2026" "$tag-local-20261221x"; do
  set_pin "$bad"
  if "$script" check --offline >/dev/null 2>&1; then
    fail "tag '$bad' sai dạng mà kiểm vẫn đạt"
  fi
done

echo "vector-bin-selftest: kiểm ảnh ghim báo đỏ khi công thức đổi, đúng như mong đợi"
