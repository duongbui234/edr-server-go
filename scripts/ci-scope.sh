#!/usr/bin/env bash
# Cho CI biết một PR có đụng tới gì ngoài tài liệu không. PR chỉ sửa tài liệu
# thì ci.yml bỏ qua lint, test, image và các lab: chúng không đọc tài liệu nên
# kết quả không thể đổi. Các job proto (so khối protobuf trong LLD với proto/),
# secrets và vector-pin vẫn chạy trên mọi PR.
#
# Cách dùng:
#   git diff --name-only --no-renames <gốc> <đầu> | scripts/ci-scope.sh
#     Đọc danh sách tệp đã đổi từ stdin, mỗi dòng một đường dẫn tính từ gốc
#     repo. In "code=true" hoặc "code=false", đúng dạng của $GITHUB_OUTPUT.
#     --no-renames: đổi tên một tệp mã thành .md phải hiện cả tên cũ, nếu không
#     lần xoá mã đó bị coi là sửa tài liệu.
#   scripts/ci-scope.sh selftest
#     Chứng minh phép phân loại còn đúng. Thoát khác 0 và nêu ca sai.
#
# Phân loại nhầm về phía "có mã" chỉ tốn thời gian; nhầm về phía "chỉ tài liệu"
# làm test bị bỏ qua mà CI vẫn xanh. Vì vậy chỉ những đường dẫn liệt kê dưới đây
# là tài liệu, còn lại, kể cả danh sách rỗng, đều tính là mã.
set -euo pipefail

# is_doc đạt (thoát 0) khi đường dẫn $1 là tài liệu: không lệnh build, test hay
# lab nào đọc nó.
is_doc() {
  case "$1" in
    *.md) return 0 ;;          # Mọi tệp Markdown, kể cả bài đọc luồng trong internal/ và lab/.
    docs/*.svg) return 0 ;;    # Sơ đồ. SVG ở web/console là mã của Console.
    .scratch/*) return 0 ;;    # Spec, ticket và bản nháp; go và Docker bỏ qua thư mục này.
    *) return 1 ;;
  esac
}

# scope đọc danh sách từ stdin và in kết quả phân loại. Đọc hết đầu vào kể cả khi
# đã gặp mã: dừng sớm thì lệnh đứng trước trong pipe bị SIGPIPE, và pipefail của
# bước CI làm job đỏ với PR nhiều tệp.
scope() {
  local path seen=0 code=false
  # "|| [[ -n … ]]": không bỏ sót dòng cuối khi danh sách thiếu ký tự xuống dòng.
  while IFS= read -r path || [[ -n "$path" ]]; do
    seen=1
    # git đặt tên có dấu tiếng Việt trong ngoặc kép; dạng đó không khớp mẫu
    # nào ở trên nên tính là mã, tức vẫn chạy đủ.
    is_doc "$path" || code=true
  done
  ((seen)) || code=true
  echo "code=$code"
}

# expect chạy một ca: $1 kết quả mong đợi, $2 mô tả, còn lại là các tệp đã đổi.
expect() {
  local want="$1" desc="$2" got
  shift 2
  got="$(if (($#)); then printf '%s\n' "$@"; fi | scope)"
  if [[ "$got" != "$want" ]]; then
    echo "ci-scope selftest: $desc: nhận '$got', cần '$want'" >&2
    exit 1
  fi
}

if [[ "${1:-}" == selftest ]]; then
  expect code=false "chỉ tài liệu" docs/03-kien-truc-backend.md docs/images/kien-truc/07-phat-hien.svg .scratch/phase-1/a.sql AGENTS.md
  expect code=false "Markdown nằm cạnh mã" internal/agentmanagement/01-doc-luong-agent-management.md
  expect code=true "tài liệu kèm một tệp Go" docs/a.md internal/platform/audit/audit.go docs/b.md
  expect code=true "tệp Go đứng cuối" docs/a.md cmd/edr-dlq/main.go
  expect code=true "workflow của CI" .github/workflows/ci.yml
  expect code=true "Makefile" Makefile
  expect code=true "SVG của Console" web/console/public/logo.svg
  expect code=true "tệp lạ trong docs" docs/kiem-tra.go
  expect code=true "đổi tên mã thành tài liệu" internal/x.go docs/x.md
  expect code=true "tên có dấu trong ngoặc kép của git" '"docs/ki\341\272\277n.md"'
  expect code=true "danh sách rỗng"
  echo "ci-scope selftest: đạt"
  exit 0
fi
scope
