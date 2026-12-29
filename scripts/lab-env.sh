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

# Chứng chỉ của bộ nhận SIEM giả (LLD 06.22 mục 13): một CA riêng của "tổ chức", chứng chỉ máy chủ
# tên siem.lab và một chứng chỉ phía EDR để thử mTLS. EDR chỉ tin CA này khi Administrator nạp nó
# trên trang Tích hợp. edr-client.key là khoá lab, chỉ lab-smoke đọc để nạp qua API.
if [[ ! -d "$dir/receiver-tls" ]]; then
  tls_stage="$(mktemp -d "$dir/.receiver-tls.XXXXXX")"
  # Lần chạy lỗi không để lại bộ chứng chỉ dở; chạy trọn thì thư mục tạm đã đổi tên, không còn gì xoá.
  trap 'rm -f "$tls_stage"/* 2>/dev/null; rmdir "$tls_stage" 2>/dev/null || true' EXIT
  openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -days 365 \
    -subj '/CN=EDR Lab SIEM CA' -addext 'basicConstraints=critical,CA:true,pathlen:0' \
    -addext 'keyUsage=critical,keyCertSign' -keyout "$tls_stage/ca.key" -out "$tls_stage/ca.crt" 2>/dev/null
  # Tệp mở rộng của từng lá: tên và mục đích dùng quyết định bên kia có nhận chứng chỉ hay không.
  printf 'subjectAltName=DNS:siem.lab\nextendedKeyUsage=serverAuth\nkeyUsage=critical,digitalSignature\n' >"$tls_stage/server.ext"
  printf 'extendedKeyUsage=clientAuth\nkeyUsage=critical,digitalSignature\n' >"$tls_stage/edr-client.ext"
  for leaf in server:siem.lab edr-client:edr-server; do
    name="${leaf%%:*}"
    openssl req -new -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes \
      -subj "/CN=${leaf#*:}" -keyout "$tls_stage/$name.key" -out "$tls_stage/$name.csr" 2>/dev/null
    openssl x509 -req -in "$tls_stage/$name.csr" -CA "$tls_stage/ca.crt" -CAkey "$tls_stage/ca.key" \
      -CAcreateserial -days 365 -extfile "$tls_stage/$name.ext" -out "$tls_stage/$name.crt" 2>/dev/null
  done
  openssl verify -CAfile "$tls_stage/ca.crt" -verify_hostname siem.lab -purpose sslserver "$tls_stage/server.crt" >/dev/null
  openssl verify -CAfile "$tls_stage/ca.crt" -purpose sslclient "$tls_stage/edr-client.crt" >/dev/null
  rm "$tls_stage"/{ca.key,ca.srl,server.ext,edr-client.ext,server.csr,edr-client.csr}
  chmod 0444 "$tls_stage"/* # User trong container của Filebeat chỉ cần đọc.
  mv -T "$tls_stage" "$dir/receiver-tls"
  echo "đã cấp chứng chỉ TLS của bộ nhận SIEM trong $dir/receiver-tls"
fi

# Chứng chỉ và tài khoản của máy chủ thư giả (LLD 06.22 mục 28): một CA riêng của "tổ chức" và một chứng chỉ
# tên mail.lab (cổng STARTTLS) và smtps.lab (cổng TLS ngay). EDR chỉ tin CA này khi Administrator nạp nó trên
# trang Tích hợp. Tệp auth là một dòng "tên:mật khẩu" mà máy chủ thư đọc; mật khẩu sinh ngẫu nhiên, để test
# đọc từ đúng tệp này. Thư mục riêng, không gộp vào receiver-tls: lab đã có receiver-tls vẫn được cấp thêm.
if [[ ! -d "$dir/mail-tls" ]]; then
  tls_stage="$(mktemp -d "$dir/.mail-tls.XXXXXX")"
  # Lần chạy lỗi không để lại bộ chứng chỉ dở; chạy trọn thì thư mục tạm đã đổi tên, không còn gì xoá.
  trap 'rm -f "$tls_stage"/* 2>/dev/null; rmdir "$tls_stage" 2>/dev/null || true' EXIT
  openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -days 365 \
    -subj '/CN=EDR Lab Mail CA' -addext 'basicConstraints=critical,CA:true,pathlen:0' \
    -addext 'keyUsage=critical,keyCertSign' -keyout "$tls_stage/ca.key" -out "$tls_stage/ca.crt" 2>/dev/null
  printf 'subjectAltName=DNS:mail.lab,DNS:smtps.lab\nextendedKeyUsage=serverAuth\nkeyUsage=critical,digitalSignature\n' >"$tls_stage/server.ext"
  openssl req -new -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes \
    -subj /CN=mail.lab -keyout "$tls_stage/server.key" -out "$tls_stage/server.csr" 2>/dev/null
  openssl x509 -req -in "$tls_stage/server.csr" -CA "$tls_stage/ca.crt" -CAkey "$tls_stage/ca.key" \
    -CAcreateserial -days 365 -extfile "$tls_stage/server.ext" -out "$tls_stage/server.crt" 2>/dev/null
  openssl verify -CAfile "$tls_stage/ca.crt" -verify_hostname mail.lab -purpose sslserver "$tls_stage/server.crt" >/dev/null
  openssl verify -CAfile "$tls_stage/ca.crt" -verify_hostname smtps.lab -purpose sslserver "$tls_stage/server.crt" >/dev/null
  printf 'edr-lab:%s\n' "$(rand)" >"$tls_stage/auth"
  rm "$tls_stage"/{ca.key,ca.srl,server.ext,server.csr}
  chmod 0444 "$tls_stage"/* # User trong container của máy chủ thư chỉ cần đọc.
  mv -T "$tls_stage" "$dir/mail-tls"
  echo "đã cấp chứng chỉ TLS của máy chủ thư giả trong $dir/mail-tls"
fi

# Chứng chỉ của server TAXII giả lập (LLD 06.22 mục 44.1): một CA riêng của "tổ chức" và một chứng chỉ tên
# taxii.lab. EDR chỉ tin CA này khi Administrator nạp ca.crt vào nguồn IoC trên trang Tích hợp. Thư mục riêng,
# cùng lý do với mail-tls.
if [[ ! -d "$dir/taxii-tls" ]]; then
  tls_stage="$(mktemp -d "$dir/.taxii-tls.XXXXXX")"
  # Lần chạy lỗi không để lại bộ chứng chỉ dở; chạy trọn thì thư mục tạm đã đổi tên, không còn gì xoá.
  trap 'rm -f "$tls_stage"/* 2>/dev/null; rmdir "$tls_stage" 2>/dev/null || true' EXIT
  openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -days 365 \
    -subj '/CN=EDR Lab TAXII CA' -addext 'basicConstraints=critical,CA:true,pathlen:0' \
    -addext 'keyUsage=critical,keyCertSign' -keyout "$tls_stage/ca.key" -out "$tls_stage/ca.crt" 2>/dev/null
  printf 'subjectAltName=DNS:taxii.lab\nextendedKeyUsage=serverAuth\nkeyUsage=critical,digitalSignature\n' >"$tls_stage/server.ext"
  openssl req -new -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes \
    -subj /CN=taxii.lab -keyout "$tls_stage/server.key" -out "$tls_stage/server.csr" 2>/dev/null
  openssl x509 -req -in "$tls_stage/server.csr" -CA "$tls_stage/ca.crt" -CAkey "$tls_stage/ca.key" \
    -CAcreateserial -days 365 -extfile "$tls_stage/server.ext" -out "$tls_stage/server.crt" 2>/dev/null
  openssl verify -CAfile "$tls_stage/ca.crt" -verify_hostname taxii.lab -purpose sslserver "$tls_stage/server.crt" >/dev/null
  rm "$tls_stage"/{ca.key,ca.srl,server.ext,server.csr}
  chmod 0444 "$tls_stage"/* # User nonroot trong container của server TAXII chỉ cần đọc.
  mv -T "$tls_stage" "$dir/taxii-tls"
  echo "đã cấp chứng chỉ TLS của server TAXII giả lập trong $dir/taxii-tls"
fi

# Khoá ký gói cập nhật của lab (LLD 06.20 mục 5 và 14): mỗi loại gói một cặp P-256. private/ đóng vai máy của bên
# phát hành, không container nào của EDR Server được gắn nó (ADR 0018). public/ gắn vào Update Service, tên tệp là mã
# khoá: 16 ký tự hex đầu của SHA-256 trên khoá công khai dạng DER, đúng tên mà "edr-package keygen" đặt. Dùng OpenSSL
# vì nhiều bài lab chép riêng script này sang thư mục tạm, ở đó không có mã Go.
if [[ ! -d "$dir/package-keys" ]]; then
  keys_stage="$(mktemp -d "$dir/.package-keys.XXXXXX")"
  # Lần chạy lỗi không để lại bộ khoá dở; chạy trọn thì thư mục tạm đã đổi tên, không còn gì xoá.
  trap 'rm -rf "$keys_stage"' EXIT
  mkdir "$keys_stage/private" "$keys_stage/public"
  for kind in agent content rules; do
    mkdir "$keys_stage/public/$kind"
    openssl genpkey -algorithm EC -pkeyopt ec_paramgen_curve:P-256 -pkeyopt ec_param_enc:named_curve \
      -out "$keys_stage/private/$kind.key" 2>/dev/null
    key_id="$(openssl pkey -in "$keys_stage/private/$kind.key" -pubout -outform DER | sha256sum | cut -c1-16)"
    openssl pkey -in "$keys_stage/private/$kind.key" -pubout -out "$keys_stage/public/$kind/$key_id.pem"
  done
  # Update Service chạy bằng user khác và cần liệt kê được cả cây public. Thư mục gốc giữ 0700 như store-tls, nên
  # user khác trên máy chủ không mở được khoá bí mật dù tệp là 0444.
  chmod 0444 "$keys_stage"/private/* "$keys_stage"/public/*/*
  chmod 0755 "$keys_stage/public" "$keys_stage"/public/*
  mv -T "$keys_stage" "$dir/package-keys"
  echo "đã sinh khoá ký gói cập nhật trong $dir/package-keys"
fi
