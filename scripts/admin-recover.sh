#!/usr/bin/env bash
# Khôi phục quyền quản trị Web Console khi không còn Administrator nào đăng
# nhập được (06.23, khôi phục quản trị; ticket 12). Lệnh chạy trên máy chủ lab
# bằng sudo từ tài khoản cá nhân của người vận hành:
#
#   sudo scripts/admin-recover.sh list
#   sudo scripts/admin-recover.sh recover --user-id <UUID> --reason access_lost
#   sudo scripts/admin-recover.sh recover --user-id <UUID> --reason admin_ip_blocked --rescue-cidr 10.20.0.5/32
#
# list in các Administrator để chọn ID. recover đặt mật khẩu tạm (nhập từ
# terminal, không hiện lên màn hình; hoặc --password-file), gỡ khoá, kết thúc
# mọi phiên cũ và ghi audit với người thực hiện "sudo:<tài khoản sudo>". Với
# admin_ip_blocked, --rescue-cidr thêm dải IP sẽ dùng để đăng nhập lại.
#
# Vì sao cần sudo: Identity & Access chỉ chấp nhận admin recover khi tiến trình
# chạy bằng UID 0 trong container và mang tên người vận hành trong
# EDR_RECOVERY_OPERATOR. Script lấy tên đó từ SUDO_USER, tức tài khoản sudo đã
# xác thực, nên dấu vết kiểm toán chỉ đúng một người thật. Lệnh không tạo tài
# khoản mới và không dùng lại admin init.
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"

# Từ chối khi không qua sudo, hoặc khi đăng nhập thẳng bằng root (SUDO_USER
# rỗng hay bằng root): khi đó không biết người thật nào chịu trách nhiệm.
if [[ ${EUID} -ne 0 || -z ${SUDO_USER:-} || ${SUDO_USER} == root ]]; then
  echo "admin-recover: chạy bằng sudo từ tài khoản cá nhân, ví dụ: sudo $0 list" >&2
  exit 1
fi

# exec -T khi stdin không phải terminal (ví dụ --password-file /dev/stdin từ
# pipe); có terminal thì để compose cấp TTY cho lời nhắc nhập mật khẩu.
tty_flag=()
[[ -t 0 ]] || tty_flag=(-T)

case "${1:-}" in
  list)
    shift
    exec "$root/scripts/compose.sh" exec -T identity-access /app/edr-identity-access admin list "$@"
    ;;
  recover)
    shift
    exec "$root/scripts/compose.sh" exec "${tty_flag[@]}" -u 0 -e "EDR_RECOVERY_OPERATOR=${SUDO_USER}" \
      identity-access /app/edr-identity-access admin recover "$@"
    ;;
  *)
    echo "dùng: sudo $0 list | recover --user-id <UUID> --reason access_lost|admin_ip_blocked [--rescue-cidr <CIDR>] [--password-file <tệp>]" >&2
    exit 2
    ;;
esac
