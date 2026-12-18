#!/usr/bin/env bash
# Tạo deploy/compose/.env từ .env.example, mật khẩu sinh ngẫu nhiên.
#
# Đã có .env thì giữ nguyên mọi dòng, để không làm mất mật khẩu của volume
# đang dùng; chỉ thêm biến mà .env.example có còn .env chưa có (ví dụ một kho
# mới được thêm vào lab): biến *_PASSWORD nhận mật khẩu ngẫu nhiên mới, biến
# khác nhận giá trị mẫu.
set -euo pipefail

dir="$(cd "$(dirname "$0")/../deploy/compose" && pwd)"
example="$dir/.env.example"
env_file="$dir/.env"

# rand tạo chuỗi 32 ký tự chữ và số từ nguồn ngẫu nhiên của hệ điều hành.
# head đủ 32 ký tự thì thoát, tr nhận SIGPIPE: chuyện bình thường, nên tắt
# pipefail trong subshell để set -e không dừng script vì nó.
rand() { (set +o pipefail; LC_ALL=C tr -dc 'A-Za-z0-9' </dev/urandom | head -c 32); }

# umask 077: tệp chứa mật khẩu chỉ chủ tệp đọc được.
umask 077
new_file=false
if [[ ! -f "$env_file" ]]; then
  # Giữ phần chú thích đầu tệp mẫu; các biến thêm ở vòng dưới.
  grep '^#' "$example" >"$env_file"
  new_file=true
fi

# Mỗi dòng "TÊN=giá trị mẫu" của tệp mẫu mà .env chưa có TÊN thì thêm.
added=()
while IFS='=' read -r name value; do
  grep -q "^$name=" "$env_file" && continue
  if [[ "$name" == *_PASSWORD ]]; then
    value="$(rand)"
  fi
  echo "$name=$value" >>"$env_file"
  added+=("$name")
done < <(grep -E '^EDR_[A-Z_]+=' "$example")

if $new_file; then
  echo "đã tạo $env_file"
elif ((${#added[@]} > 0)); then
  echo "đã thêm vào $env_file: ${added[*]}"
  # Script khởi tạo PostgreSQL chỉ chạy trên volume rỗng (ADR 0002): mật
  # khẩu role mới thêm vào .env không tạo role trong volume pg-data đã có.
  # Mọi biến mật khẩu PostgreSQL đều có "POSTGRES" hoặc kết thúc "_DB_PASSWORD".
  if [[ " ${added[*]} " =~ (POSTGRES|_DB_PASSWORD\ ) ]]; then
    echo "chú ý: volume PostgreSQL đã có dữ liệu không tạo role mới; chạy make lab-clean để dựng lại từ đầu" >&2
  fi
else
  echo "giữ nguyên $env_file"
fi
