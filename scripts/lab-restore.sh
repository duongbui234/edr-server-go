#!/usr/bin/env bash
# Sao lưu và khôi phục một database PostgreSQL của lab theo quy trình bảo trì có
# kế hoạch: Agent Management (06.1 "Mất dữ liệu giữ chỗ sau khôi phục (Q50)";
# ADR 0011; ticket 13 Phase 2), Alert Management (06.19 mục 3.4 và 11),
# Integration Service (06.22 mục 6.6 và 44.3), Detection engine (06.16 mục 11;
# 06.17 mục 27) hoặc Update Service (06.20 mục 7.4 và 13).
#
# Dùng:
#   scripts/lab-restore.sh backup  <tệp.dump> [lệnh compose…]
#   scripts/lab-restore.sh restore <tệp.dump> [lệnh compose…]
# Lệnh compose mặc định là scripts/compose.sh (lab của người phát triển);
# smoke truyền lệnh compose của project đang thử.
#
# Biến môi trường:
#   EDR_RESTORE_SERVICE  dịch vụ sở hữu database: agent-management (mặc định),
#                        alert-management, integration-service,
#                        detection-engine hoặc update-service.
#   EDR_RESTORE_COMMANDS bắt buộc khi restore Agent Management (LLD 9.3 mục
#                        10.3): cancel huỷ mọi lệnh đang chờ trong bản sao, dùng
#                        khi không chắc; keep gửi tiếp lệnh còn hạn, KỂ CẢ lệnh
#                        đã bị huỷ sau lúc sao lưu. Chọn trước để script chạy một
#                        mạch: dừng giữa chừng hỏi thì mọi Agent mất kết nối.
#
# backup: pg_dump database của dịch vụ đó (định dạng custom) ra tệp.
#
# restore, trước khi dừng dịch vụ nào: đọc thử hết tệp (bản sao bị cụt) và so tên
# database trong tệp (bản sao của dịch vụ khác). Sai thì thoát, lab còn nguyên.
#
# restore của Alert Management: dừng dịch vụ, nạp bản sao, chạy migration, chạy
# lại. Không có phạm vi chặn: vị trí đọc nằm trong chính database nên lùi theo,
# và dịch vụ tự đọc bù từ topic alert (giữ 7 ngày). Trạng thái SOC đổi sau lúc
# sao lưu thì mất.
#
# restore của Integration Service: cùng các bước đó. Vị trí gửi và phần chờ xác
# nhận lùi cùng bản sao, nên SIEM nhận lại từ lúc sao lưu với cùng ID (nhiều
# nhất 7 ngày). Cấu hình cũng lùi: sau đó soát trang Tích hợp (đích, công tắc,
# mức tối thiểu). Lần gửi lại đang chạy trong bản sao sẽ chạy tiếp; huỷ nếu
# không muốn. Tệp khoá mã hoá bí mật nằm ở volume riêng, không nằm trong bản sao.
# Nguồn IoC khai sau lúc sao lưu mất cấu hình nhưng danh sách của nó còn ở
# Detection engine: "edr-detection-engine ioc-source list" liệt kê danh sách của
# mọi nguồn, danh sách nào không còn nguồn trên trang Tích hợp thì gỡ bằng
# "ioc-source delete <source_id>" (06.17 mục 21.7).
#
# restore của Detection engine: cùng các bước đó. Mốc quét, sổ khớp và hàng chờ
# gửi cùng lùi, nên phần kho sau lúc sao lưu được quét lại: không mất cảnh báo,
# nhưng số lần của cảnh báo có thể cộng thêm. Luật, danh sách IoC nhập tay, thu
# hồi và loại trừ làm sau lúc sao lưu thì mất; danh sách của nguồn đang bật được
# nạp lại ở lần giao kế.
#
# restore của Update Service: cùng các bước đó. Bản sao chỉ có database, không có
# tệp của gói; volume package-store giữ nguyên. Dịch vụ chạy lại rồi tự khớp kho với
# database: gói nhập sau lúc sao lưu được nhận lại từ volume, người nhập ghi "Hệ
# thống"; gói đã xoá sau lúc sao lưu hiện "Thiếu tệp", xoá lại hoặc nhập lại đúng
# tệp cũ. Dịch vụ phải có đủ khoá công khai như lúc nhập, nếu không gói bị cất đi
# tới khi khoá trở lại. Phải khôi phục cả volume thì chép tệp vào sau bước này; chép
# bằng user của dịch vụ (65532), vì thư mục của root thì dịch vụ không dọn được.
#
# Khôi phục nhiều dịch vụ về cùng một lúc thì làm Integration Service SAU CÙNG.
# Khôi phục nó là bắt mọi nguồn đang bật kéo lại toàn bộ ngay và giao sang Detection
# engine. Làm trước thì lần giao đó rơi vào Detection engine chưa lùi, rồi bản sao của
# Detection engine xoá phần vừa giao: IoC nguồn phát hành sau lúc sao lưu vắng tới
# chu kỳ kéo kế (make lab-ioc đã bắt được đúng lỗi này).
#
# restore của Agent Management, theo đúng thứ tự:
#   1. Dừng Agent Gateway, Agent Management, Event Search và Detection engine:
#      không còn lô đang ghi dở, phiên cũ hay lượt đọc. Detection engine còn
#      chạy sẽ báo động từ phần dữ liệu sắp bị chặn (ADR 0011).
#   2. Khôi phục edr_agent_management từ tệp trong một giao dịch: lỗi SQL thì
#      database giữ nguyên.
#   3. Chạy migration của Agent Management: bản sao có thể ở phiên bản cũ hơn
#      code, và quyền của role phục hồi phải có trước bước 4.
#   4. Lập phạm vi chặn bằng job agent-management-restore (role
#      agent_management_restore, danh tính chỉ đọc của Redpanda và
#      ClickHouse). Lệnh tự kiểm Agent Management đã dừng, đọc topic nguồn,
#      DLQ và ClickHouse, ghi khoảng chặn và kiểm lại sau khi commit.
#   5. Đưa hai consumer của Agent Management về đầu topic: database vừa lùi đã quên
#      kết quả lệnh và báo cáo quét nhận sau lúc sao lưu, nên phải đọc lại.
#   6. Giữ hay huỷ lệnh đang chờ theo EDR_RESTORE_COMMANDS; in từng lệnh.
#   7. Chỉ khi các bước trên đều xong mới khởi động lại các dịch vụ. Lỗi ở bất kỳ
#      bước nào thì script dừng, dịch vụ vẫn dừng để người vận hành xử lý.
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
  integration-service)
    db=edr_integration_service
    services=(integration-service) # Không dịch vụ nào khác đọc database này.
    ;;
  detection-engine)
    db=edr_detection_engine
    services=(detection-engine) # Không dịch vụ nào khác đọc database này.
    ;;
  update-service)
    db=edr_update_service
    services=(update-service) # Không dịch vụ nào khác đọc database này. Agent vẫn tải gói từ volume trong lúc đó.
    ;;
  *)
    echo "✘ EDR_RESTORE_SERVICE=$service: chỉ nhận agent-management, alert-management, integration-service, detection-engine hoặc update-service" >&2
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

# Bước 6 mới dùng tới, nhưng phải biết trước khi dừng dịch vụ.
commands="${EDR_RESTORE_COMMANDS:-}"
if [[ "$service" == agent-management && "$commands" != keep && "$commands" != cancel ]]; then
  echo "✘ đặt EDR_RESTORE_COMMANDS=cancel (huỷ lệnh đang chờ) hoặc keep (gửi tiếp lệnh còn hạn, kể cả lệnh đã huỷ sau lúc sao lưu)" >&2
  exit 2
fi
if [[ ! -s "$file" ]]; then
  echo "✘ không có tệp sao lưu $file" >&2
  exit 1
fi
# Đọc thử hết tệp: pg_restore gặp tệp cụt thì lỗi ở giữa, lúc đó psql ở bước nạp đã
# nhận phần đầu và vẫn commit. Hai lệnh chạy trong container để đúng phiên bản.
if ! "${compose[@]}" exec -T postgres pg_restore -f /dev/null <"$file"; then
  echo "✘ không đọc được hết $file: tệp hỏng, bị cụt, hoặc PostgreSQL chưa chạy" >&2
  exit 1
fi
dumped="$("${compose[@]}" exec -T postgres pg_restore -l <"$file" | sed -n 's/^; *dbname: //p')"
if [[ "$dumped" != "$db" ]]; then
  echo "✘ $file là bản sao của database ${dumped:-không rõ}, không phải $db" >&2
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

if [[ "$service" == agent-management ]]; then
  # Xoá cả schema rồi nạp lại, trong một giao dịch. pg_restore --clean chỉ xoá thứ
  # nó có trong bản sao, nên bản sao chụp trước khi có bảng lệnh không nạp được:
  # bảng lệnh giữ khoá ngoại tới bảng agent. AUTHORIZATION trả schema về chủ mặc
  # định của PostgreSQL, là chủ database, để role migration còn tạo bảng được.
  # COMMIT chỉ được gửi khi pg_restore đọc xong tệp: nó chết giữa chừng thì psql gặp hết
  # đầu vào, ngắt kết nối và PostgreSQL bỏ cả giao dịch. pipefail để script thấy lỗi đó.
  # shellcheck disable=SC2016
  "${compose[@]}" exec -T postgres bash -o pipefail -c '
    {
      echo "BEGIN; SET LOCAL client_min_messages = warning;"
      echo "DROP SCHEMA public CASCADE; CREATE SCHEMA public AUTHORIZATION pg_database_owner;"
      pg_restore -f - && echo "COMMIT;"
    } | PGPASSWORD="$POSTGRES_PASSWORD" psql -X -q -v ON_ERROR_STOP=1 -h 127.0.0.1 -U postgres -d "$1" >/dev/null' \
    bash "$db" <"$file"
else
  # pg_restore đọc tệp từ stdin; --clean --if-exists xoá đối tượng hiện có
  # trước khi tạo lại, --single-transaction để lỗi giữa chừng không để lại
  # database nửa cũ nửa mới. Quyền (GRANT) của các role đi cùng bản sao.
  # shellcheck disable=SC2016
  "${compose[@]}" exec -T postgres sh -c \
    'PGPASSWORD="$POSTGRES_PASSWORD" pg_restore -h 127.0.0.1 -U postgres --clean --if-exists --single-transaction --exit-on-error -d "$1"' \
    sh "$db" <"$file"
fi
echo "✔ đã khôi phục $db từ $file"

# rewind đưa consumer group $1 về đầu topic $2, bằng danh tính cấp quyền của
# redpanda-config. Group chưa từng đọc bản tin nào cũng được đặt vị trí. Chờ tối đa
# 60 giây cho group hết thành viên: dịch vụ bị tắt đột ngột còn tên trong group tới
# khi hết hạn phiên. rpk thoát 0 kể cả khi broker từ chối, nên phải đọc lại vị trí.
rewind() {
  "${compose[@]}" run --rm -T --no-deps --entrypoint /bin/sh redpanda-config -s "$1" "$2" <<'SH'
deadline=$(($(date +%s) + 60))
while :; do
  if rpk group describe "$1" | grep -Eq '^MEMBERS +0$'; then
    rpk group seek "$1" --to start --topics "$2" --allow-new-topics
    # Mọi partition phải có CURRENT-OFFSET (cột 3) bằng LOG-START-OFFSET (cột 4).
    rpk group describe "$1" | awk -v topic="$2" '
      $1 == topic { n++; if ($3 != $4) bad = 1 }
      END { exit !(n > 0 && !bad) }' && exit 0
  fi
  if [ "$(date +%s)" -ge "$deadline" ]; then
    echo "✘ không đưa được group $1 về đầu topic $2 trong 60 giây" >&2
    rpk group describe "$1" >&2
    exit 1
  fi
  sleep 1
done
SH
}

"${compose[@]}" run --rm -T "$service-migrate"
if [[ "$service" == integration-service ]]; then
  # Email còn chờ trong bản sao lưu có thể đã được gửi sau lúc sao lưu, nên lần gửi sau phải ghi "có thể trùng"
  # (06.22 mục 22.6). Chạy sau migrate để bản sao chụp trước khi có bảng email vẫn nạp được.
  # shellcheck disable=SC2016
  echo "UPDATE email_item SET possibly_duplicate = true WHERE state = 'pending';" | # mark_restored của 06.22.
    "${compose[@]}" exec -T postgres sh -c \
      'PGPASSWORD="$POSTGRES_PASSWORD" psql -X -q -v ON_ERROR_STOP=1 -h 127.0.0.1 -U postgres -d "$1"' sh "$db"
  echo "✔ đã đánh dấu email đang chờ là có thể trùng"
  # Bản chép nguồn IoC lùi theo bản sao lưu nên có thể còn thứ nguồn đã gỡ hay thu hồi sau đó: chỉ giao lại sau một
  # lượt kéo toàn bộ (06.22 mục 44.3). Bắt buộc: thiếu nó thì kéo phần mới trên bản chép cũ có thể gỡ IoC còn hiệu lực.
  # enabled_at và failing_since đặt lại để cảnh báo "Nguồn IoC đang hỏng" tính từ lúc khôi phục: giữ mốc của bản sao
  # thì mọi nguồn đang bật bị báo hỏng ngay, trước lượt kéo đầu (mục 40). CASE giữ nguồn chưa bật lần nào là NULL.
  # Test tích hợp đọc câu bắt đầu từ dòng "-- name:" tới dấu chấm phẩy đầu tiên.
  # shellcheck disable=SC2016
  "${compose[@]}" exec -T postgres sh -c \
    'PGPASSWORD="$POSTGRES_PASSWORD" psql -X -q -v ON_ERROR_STOP=1 -h 127.0.0.1 -U postgres -d "$1"' sh "$db" <<'SQL'
-- name: mark_ioc_restored
UPDATE ioc_source_state SET added_mark = '', full_id = NULL, next_pull_at = clock_timestamp(),
  next_full_at = clock_timestamp(), held_since = NULL, held_current = NULL, held_removing = NULL,
  held_full_id = NULL, held_stale = false, alerted_held = false, claim_id = NULL, claimed_until = NULL,
  enabled_at = CASE WHEN enabled_at IS NOT NULL THEN clock_timestamp() END, failing_since = NULL;
SQL
  echo "✔ đã đánh dấu bản chép nguồn IoC phải kéo lại toàn bộ"
fi
if [[ "$service" == agent-management ]]; then
  # Dịch vụ còn dừng: lệnh lập và kiểm phạm vi chặn. Thoát khác 0 thì dừng ở đây.
  "${compose[@]}" run --rm -T agent-management-restore restore
  echo "✔ đã lập và kiểm phạm vi chặn"
  # Tên group và topic khớp agentcommandcontract; đổi ở đó thì sửa cả ở đây.
  rewind edr-agent-management-cmdresult-v1 agent.cmdresult
  rewind edr-agent-management-scan-v1 agent.scan
  echo "✔ Agent Management sẽ đọc lại kết quả lệnh và báo cáo quét từ đầu topic"
  # Chạy bằng cấu hình của chính dịch vụ (role runtime); --no-deps vì các bước trên
  # đã chạy migration, và lệnh chỉ cần PostgreSQL.
  "${compose[@]}" run --rm -T --no-deps agent-management command restored "$commands"
  echo "✔ đã áp lựa chọn $commands cho lệnh đang chờ"
fi

"${compose[@]}" up -d --wait "${services[@]}"
echo "✔ đã khởi động lại ${services[*]}"
