#!/usr/bin/env bash
# Chạy một phần của "make test", để CI chia bộ test ra nhiều máy. Tốn thời gian
# nhất là gói test/integration (961 giây trên runner GitHub, 22/12/2026) và ba
# gói con của nó ở biến "heavy" bên dưới (536 tới 1.258 giây, 30/12/2026). Chạy
# chung một máy, ba gói con giành nhau CPU tới mức các test có hạn chờ đỏ oan.
#
# Cách dùng:
#   scripts/test-shard.sh K/N   chạy phần thứ K trong N phần của test/integration,
#                               K từ 1 tới N
#   scripts/test-shard.sh TEN   chạy riêng gói con test/integration/TEN, TEN là
#                               một tên trong "heavy"
#   scripts/test-shard.sh rest  chạy mọi gói còn lại của repo
#
# N phần, các gói "heavy" và "rest" cộng lại bằng đúng "make test": test thứ i
# của test/integration vào phần (i chia lấy dư cho N), nên mỗi test nằm trong
# đúng một phần và test mới thêm tự có chỗ. Danh sách theo thứ tự trong mã, nên
# các test nặng nằm cạnh nhau trong một tệp được rải đều ra các phần.
#
# Mỗi phần tự dựng PostgreSQL và kho riêng (TestMain), không chia sẻ gì với phần
# khác.
set -euo pipefail

cd "$(dirname "$0")/.."
package=./test/integration
# Cùng các cờ với "make test" (Makefile giải thích từng cờ).
flags=(-race -count=1 -timeout 30m)
# Gói con nặng, mỗi gói một máy. Thêm tên ở đây thì thêm cả vào dòng "shard:" của
# .github/workflows/ci.yml; phần "rest" kiểm điều đó.
heavy=(detectionengine integrationservice updateservice)

usage() {
  echo "Cách dùng: scripts/test-shard.sh K/N | TEN | rest (nhận '${1:-}')" >&2
  exit 2
}

if [[ "${1:-}" == rest ]]; then
  # Gói nặng bị bỏ ở đây phải có máy riêng trong CI. Thiếu tên trong ma trận thì
  # gói đó không chạy ở đâu mà CI vẫn xanh, nên dừng ngay với lỗi rõ ràng.
  matrix="$(grep -E '^ +shard: \[.*\]$' .github/workflows/ci.yml)"
  for name in "${heavy[@]}"; do
    if ! grep -qE "[[ ]$name[],]" <<<"$matrix"; then
      echo "test-shard: ma trận \"shard:\" của ci.yml thiếu $name, gói này sẽ không được chạy" >&2
      exit 1
    fi
  done
  # go list in đường dẫn đầy đủ của gói; bỏ đúng các gói có máy riêng. Gói con
  # ngắn (alertmanagement, identityaccess) chạy ở đây. Lấy vào biến trước: gói bị
  # đổi tên hay lỗi biên dịch phải dừng script, thay vì thành danh sách thiếu.
  skip="$(go list "$package" "${heavy[@]/#/$package/}")"
  all="$(go list ./...)"
  mapfile -t packages < <(grep -vxF "$skip" <<<"$all")
  exec go test "${flags[@]}" "${packages[@]}"
fi

for name in "${heavy[@]}"; do
  if [[ "${1:-}" == "$name" ]]; then
    exec go test "${flags[@]}" "$package/$name"
  fi
done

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
