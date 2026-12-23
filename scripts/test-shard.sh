#!/usr/bin/env bash
# Chạy một phần của gói test/integration, để CI chia gói này ra nhiều máy.
# Gói này chiếm gần hết thời gian của "make test": 961 giây trên runner GitHub
# (22/12/2026), các gói khác dưới 50 giây.
#
# Cách dùng:
#   scripts/test-shard.sh K/N   chạy phần thứ K trong N phần, K từ 1 tới N
#   scripts/test-shard.sh rest  chạy mọi gói còn lại của repo
#
# N phần cộng với "rest" bằng đúng "make test": test thứ i vào phần
# (i chia lấy dư cho N), nên mỗi test nằm trong đúng một phần và test mới thêm
# tự có chỗ. Danh sách theo thứ tự trong mã, nên các test nặng nằm cạnh nhau
# trong một tệp được rải đều ra các phần.
#
# Mỗi phần tự dựng PostgreSQL và kho riêng (TestMain), không chia sẻ gì với phần
# khác.
set -euo pipefail

cd "$(dirname "$0")/.."
package=./test/integration
# Cùng các cờ với "make test" (Makefile giải thích từng cờ).
flags=(-race -count=1 -timeout 30m)

usage() {
  echo "Cách dùng: scripts/test-shard.sh K/N | rest (nhận '${1:-}')" >&2
  exit 2
}

if [[ "${1:-}" == rest ]]; then
  # go list in đường dẫn đầy đủ của gói; bỏ đúng gói được chia ở trên. Hai gói
  # con của nó (alertmanagement, identityaccess) ngắn nên chạy ở đây.
  skip="$(go list "$package")"
  mapfile -t packages < <(go list ./... | grep -vxF "$skip")
  exec go test "${flags[@]}" "${packages[@]}"
fi

[[ "${1:-}" =~ ^([1-9][0-9]*)/([1-9][0-9]*)$ ]] || usage "${1:-}"
index="${BASH_REMATCH[1]}" total="${BASH_REMATCH[2]}"
((index <= total)) || usage "$1"

# -list . in cả Test, Fuzz và Example, tức mọi thứ "go test" chạy khi không có
# -run, rồi một dòng "ok <gói>". Lấy vào biến trước: lỗi biên dịch phải dừng
# script, thay vì thành danh sách rỗng.
listed="$(go test -race -list . "$package")"
mapfile -t tests < <(grep -E '^(Test|Fuzz|Example)' <<<"$listed" | awk -v k="$index" -v n="$total" 'NR % n == k % n')
if ((${#tests[@]} == 0)); then
  echo "test-shard: phần $1 không có test nào" >&2
  exit 1
fi
echo "test-shard: phần $1 có ${#tests[@]}/$(grep -cE '^(Test|Fuzz|Example)' <<<"$listed") test"
exec go test "${flags[@]}" -run "^($(IFS='|'; echo "${tests[*]}"))\$" "$package"
