#!/usr/bin/env bash
# Tự kiểm "buf breaking" còn bắt được thay đổi phá tương thích. Chạy trong
# "make proto" để tiêu chí "đổi số trường thì CI báo đỏ" luôn có bằng chứng,
# kể cả khi main chưa có hợp đồng để so (proto-breaking.sh bỏ qua lúc đó).
#
# Cách làm: chép hợp đồng hiện tại (buf.yaml + proto/) làm bản gốc, chép thêm
# một bản rồi đổi số của trường đầu tiên tìm thấy, chạy buf breaking bản đổi so
# với bản gốc. Thoát 0 khi buf báo đỏ đúng như mong đợi; khác 0 khi buf không
# báo gì (cấu hình breaking đã bị nới) hoặc không tìm được trường để đổi.
#
# Tham số qua biến môi trường:
#   BUF  lệnh chạy buf. Makefile truyền vào; mặc định
#        "go tool -modfile=tools/go.mod buf".
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
cd "$root"
read -r -a buf <<< "${BUF:-go tool -modfile=tools/go.mod buf}"

work="$(mktemp -d)"
trap 'rm -r "$work"' EXIT
# Hai workspace buf giống nhau: base là bản gốc, changed sẽ bị sửa.
for dir in base changed; do
  mkdir "$work/$dir"
  cp -R buf.yaml proto "$work/$dir/"
done

# Tìm dòng khai báo trường đầu tiên: "<kiểu> <tên> = <số>;" (ba phần, khác dòng
# giá trị enum chỉ có "<TÊN> = <số>;"), rồi cộng 1000 vào số trường.
file="$(grep -rlE '^\s+[A-Za-z_.]+\s+[a-z_0-9]+ = [0-9]+;' "$work/changed/proto" | head -n 1)"
if [[ -z "$file" ]]; then
  echo "proto-breaking-selftest: không tìm thấy trường nào để đổi" >&2
  exit 1
fi
# 0,/…/ của sed GNU: chỉ đổi lần khớp đầu tiên trong tệp.
sed -E -i '0,/^(\s+[A-Za-z_.]+\s+[a-z_0-9]+ = )([0-9]+);/s//\1\21000;/' "$file"

# Chạy từ gốc repo (go tool cần module của repo để tìm tools/go.mod); buf
# dùng buf.yaml nằm trong thư mục input. Chỉ tính là đạt khi buf thoát mã 100
# (có vi phạm breaking) và nêu trường bị xoá. Mã khác (buf không chạy được,
# cấu hình sai) là lỗi của chính bài tự kiểm, không được coi là "đã báo đỏ".
status=0
output="$("${buf[@]}" breaking "$work/changed" --against "$work/base" 2>&1)" || status=$?
if [[ $status -eq 0 ]]; then
  echo "proto-breaking-selftest: đổi số trường mà buf breaking không báo đỏ; kiểm lại mục breaking trong buf.yaml" >&2
  exit 1
fi
if [[ $status -ne 100 ]] || ! grep -q 'Previously present field' <<< "$output"; then
  echo "proto-breaking-selftest: buf breaking lỗi không đúng loại (mã $status):" >&2
  echo "$output" >&2
  exit 1
fi
echo "$output" | head -n 3
echo "proto-breaking-selftest: buf breaking báo đỏ khi đổi số trường, đúng như mong đợi"
