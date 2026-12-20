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
else
  echo "giữ nguyên $env_file"
fi

# CA của kho ký hai chứng chỉ máy chủ và chứng chỉ client Prometheus. Mỗi kho chỉ được mount
# khoá của nó. Client chỉ nhận ca.crt. Tạo cả bộ trong thư mục tạm để lần
# chạy lỗi không để lại bộ chứng chỉ dở. Các tệp con đọc được bởi UID
# container qua bind mount; thư mục trên host chỉ chủ sở hữu được mở.
if [[ ! -d "$dir/store-tls" ]]; then
  tls_stage="$(mktemp -d "$dir/.store-tls.XXXXXX")"
  trap 'rm -rf "$tls_stage"' EXIT
  # CA và khoá lá được sinh bằng OpenSSL trên host, ngoài quá trình build image.
  openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -days 365 \
    -subj '/CN=EDR Lab Store CA' -addext 'basicConstraints=critical,CA:true,pathlen:0' \
    -addext 'keyUsage=critical,keyCertSign' -keyout "$tls_stage/ca.key" -out "$tls_stage/ca.crt" 2>/dev/null
  for store in redpanda clickhouse; do
    # DNS là tên service trong Compose; IP loopback dùng cho kiểm tra nội bộ.
    printf 'subjectAltName=DNS:%s,IP:127.0.0.1\nextendedKeyUsage=serverAuth\nkeyUsage=critical,digitalSignature\n' "$store" >"$tls_stage/extensions"
    openssl req -new -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes \
      -subj "/CN=$store" -keyout "$tls_stage/$store.key" -out "$tls_stage/$store.csr" 2>/dev/null
    openssl x509 -req -in "$tls_stage/$store.csr" -CA "$tls_stage/ca.crt" -CAkey "$tls_stage/ca.key" \
      -CAcreateserial -days 365 -extfile "$tls_stage/extensions" -out "$tls_stage/$store.crt" 2>/dev/null
    openssl verify -CAfile "$tls_stage/ca.crt" -verify_hostname "$store" "$tls_stage/$store.crt" >/dev/null
  done
  # Prometheus chỉ nhận một lá clientAuth, không dùng chung khoá với broker.
  printf 'extendedKeyUsage=clientAuth\nkeyUsage=critical,digitalSignature\n' >"$tls_stage/extensions"
  openssl req -new -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes \
    -subj /CN=prometheus -keyout "$tls_stage/prometheus.key" -out "$tls_stage/prometheus.csr" 2>/dev/null
  openssl x509 -req -in "$tls_stage/prometheus.csr" -CA "$tls_stage/ca.crt" -CAkey "$tls_stage/ca.key" \
    -days 365 -extfile "$tls_stage/extensions" -out "$tls_stage/prometheus.crt" 2>/dev/null
  openssl verify -CAfile "$tls_stage/ca.crt" -purpose sslclient "$tls_stage/prometheus.crt" >/dev/null
  rm "$tls_stage"/{ca.key,ca.srl,extensions,redpanda.csr,clickhouse.csr,prometheus.csr}
  chmod 0444 "$tls_stage"/* # UID container chỉ cần đọc từng tệp được mount.
  mv -T "$tls_stage" "$dir/store-tls"
  echo "đã cấp chứng chỉ TLS của kho trong $dir/store-tls"
fi
