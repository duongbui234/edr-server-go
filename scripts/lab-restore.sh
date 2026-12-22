#!/usr/bin/env bash
# Sao lưu và khôi phục một database PostgreSQL của lab theo quy trình bảo trì có
# kế hoạch: Agent Management (06.1 "Mất dữ liệu giữ chỗ sau khôi phục (Q50)";
# ADR 0011; ticket 13 Phase 2) hoặc Alert Management (06.19 mục 3.4 và 11).
#
# Dùng:
#   scripts/lab-restore.sh backup  <tệp.dump> [lệnh compose…]
#   scripts/lab-restore.sh restore <tệp.dump> [lệnh compose…]
# Lệnh compose mặc định là scripts/compose.sh (lab của người phát triển);
# smoke truyền lệnh compose của project đang thử.
#
# Biến môi trường:
#   EDR_RESTORE_SERVICE  dịch vụ sở hữu database: agent-management (mặc định)
#                        hoặc alert-management.
#
# backup: pg_dump database của dịch vụ đó (định dạng custom) ra tệp.
#
# restore của Alert Management: dừng dịch vụ, nạp bản sao, chạy migration, chạy
# lại. Không có phạm vi chặn: vị trí đọc nằm trong chính database nên lùi theo,
# và dịch vụ tự đọc bù từ topic alert (giữ 7 ngày). Trạng thái SOC đổi sau lúc
# sao lưu thì mất.
#
# restore của Agent Management, theo đúng thứ tự:
#   1. Dừng Agent Gateway, Agent Management, Event Search và Detection engine:
#      không còn lô đang ghi dở, phiên cũ hay lượt đọc. Detection engine còn
#      chạy sẽ báo động từ phần dữ liệu sắp bị chặn (ADR 0011).
#   2. Khôi phục edr_agent_management từ tệp trong một giao dịch (pg_restore
#      --clean --single-transaction): lỗi thì database giữ nguyên.
#   3. Chạy migration của Agent Management: bản sao có thể ở phiên bản cũ hơn
#      code, và quyền của role phục hồi phải có trước bước 4.
#   4. Lập phạm vi chặn bằng job agent-management-restore (role
#      agent_management_restore, danh tính chỉ đọc của Redpanda và
#      ClickHouse). Lệnh tự kiểm Agent Management đã dừng, đọc topic nguồn,
#      DLQ và ClickHouse, ghi khoảng chặn và kiểm lại sau khi commit.
#   5. Chỉ khi bước 4 thoát 0 mới khởi động lại các dịch vụ. Lỗi ở bất kỳ bước
#      nào thì script dừng, dịch vụ vẫn dừng để người vận hành xử lý.
# Sau đó chạy "scripts/compose.sh run --rm agent-management-restore reconcile"
# để thu hẹp phạm vi khi đủ bằng chứng; phần thiếu bằng chứng còn chặn.
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
if (($# < 2)) || [[ "$1" != backup && "$1" != restore ]]; then
  echo "dùng: $0 backup|restore <tệp.dump> [lệnh compose…]" >&2
  exit 2
fi
mode="$1"
file="$2"
shift 2
if (($# == 0)); then
  set -- "$root/scripts/compose.sh"
fi
compose=("$@")
service="${EDR_RESTORE_SERVICE:-agent-management}"
# services là các dịch vụ phải dừng trước khi restore.
case "$service" in
  agent-management)
    db=edr_agent_management
    services=(agent-gateway agent-management event-search detection-engine) # 06.1 Q50 bước 1.
    ;;
  alert-management)
    db=edr_alert_management
    services=(alert-management) # Không dịch vụ nào khác đọc database này.
    ;;
  *)
    echo "✘ EDR_RESTORE_SERVICE=$service: chỉ nhận agent-management hoặc alert-management" >&2
    exit 2
    ;;
esac

if [[ "$mode" == backup ]]; then
  "${compose[@]}" up -d --wait postgres
  # Mật khẩu superuser lấy trong container postgres, không qua đối số.
  # shellcheck disable=SC2016
  "${compose[@]}" exec -T postgres sh -c 'PGPASSWORD="$POSTGRES_PASSWORD" pg_dump -h 127.0.0.1 -U postgres -Fc "$1"' \
    sh "$db" >"$file"
  echo "✔ đã sao lưu $db vào $file"
  exit 0
fi

if [[ ! -s "$file" ]]; then
  echo "✘ không có tệp sao lưu $file" >&2
  exit 1
fi
"${compose[@]}" stop "${services[@]}"
for svc in "${services[@]}"; do
  if [[ -n "$("${compose[@]}" ps -q --status running "$svc")" ]]; then
    echo "✘ $svc còn chạy: không khôi phục" >&2
    exit 1
  fi
done
echo "✔ đã dừng ${services[*]}"

# pg_restore đọc tệp từ stdin; --clean --if-exists xoá đối tượng hiện có
# trước khi tạo lại, --single-transaction để lỗi giữa chừng không để lại
# database nửa cũ nửa mới. Quyền (GRANT) của các role đi cùng bản sao.
# shellcheck disable=SC2016
"${compose[@]}" exec -T postgres sh -c \
  'PGPASSWORD="$POSTGRES_PASSWORD" pg_restore -h 127.0.0.1 -U postgres --clean --if-exists --single-transaction --exit-on-error -d "$1"' \
  sh "$db" <"$file"
echo "✔ đã khôi phục $db từ $file"

"${compose[@]}" run --rm -T "$service-migrate"
if [[ "$service" == agent-management ]]; then
  # Dịch vụ còn dừng: lệnh lập và kiểm phạm vi chặn. Thoát khác 0 thì dừng ở đây.
  "${compose[@]}" run --rm -T agent-management-restore restore
  echo "✔ đã lập và kiểm phạm vi chặn"
fi

"${compose[@]}" up -d --wait "${services[@]}"
echo "✔ đã khởi động lại ${services[*]}"
