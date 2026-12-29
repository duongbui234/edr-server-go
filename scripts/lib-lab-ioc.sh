# shellcheck shell=bash disable=SC2034,SC2154 # Các biến dưới đây do script gọi đặt hoặc đọc.
# Phần dùng chung của các bài lab có nguồn IoC (LLD 06.22 mục 35–44): đổi nội dung server TAXII giả lập, khai và
# điều khiển một nguồn qua đúng API mà trang Tích hợp gọi. Được nạp bằng "source", không chạy trực tiếp.
#
# Script gọi phải có sẵn:
#   compose          mảng lệnh compose của lab.
#   lab_api          địa chỉ API Gateway, ví dụ https://127.0.0.1:13443.
#   console_curl     hàm gọi curl như trình duyệt cùng origin.
#   jar, csrf        tệp cookie và token CSRF của phiên Administrator.
#   taxii_ca         tệp CA đã ký chứng chỉ của server TAXII giả lập.
#   integration_sql  hàm chạy câu SQL $1 trên database của Integration Service, bằng role sửa được bảng.
# Script này đặt:
#   taxii_password   mật khẩu Basic mà server TAXII giả lập đòi; mỗi lần nạp một mật khẩu mới.
#   source_id, source_version  nguồn đang thao tác và version của nó, do source_saved và source_toggled cập nhật.

# taxii_path là đường dẫn collection của server giả lập (internal/taxiisim.CollectionPath).
taxii_path=/api/collections/91a7b528-80eb-42ed-a74d-c6fbd5a26116/
taxii_password="taxii-$(openssl rand -hex 16)"
source_id=""
source_version=0

# taxii_publish thay nội dung của server TAXII giả lập, đòi đăng nhập Basic tên "edr". stdin: mỗi dòng một chỉ dấu
# "<số thứ tự><TAB><modified, RFC 3339 có micro giây><TAB><mẫu STIX>"; cùng số là cùng một chỉ dấu. $1 = số đối
# tượng mỗi trang. Mật khẩu đi qua môi trường và stdin nên không nằm trên dòng lệnh.
taxii_publish() {
  PASSWORD="$taxii_password" jq -Rnc --argjson size "$1" '{
      page_size: $size, username: "edr", password: env.PASSWORD,
      objects: [inputs | split("\t") | {
        type: "indicator", spec_version: "2.1",
        id: ("indicator--00000000-0000-4000-8000-" + ("000000000000" + .[0])[-12:]),
        created: .[1], modified: .[1], valid_from: .[1], pattern_type: "stix", pattern: .[2], name: ("Chỉ dấu " + .[0])}]}' |
    "${compose[@]}" exec -T taxii-server /app/edr-taxii-sim set
}

# stix_now in giờ hiện tại theo dạng STIX, làm "modified" của một phiên bản mới.
stix_now() { date -u +%Y-%m-%dT%H:%M:%S.%6NZ; }

# source_api gọi API nguồn IoC. $1 = phương thức; $2 = phần sau /ioc-sources, ví dụ /<id>/enable; $3 = thân JSON,
# "-" để đọc từ stdin, bỏ trống khi không có thân. In thân trả lời.
source_api() {
  local -a body=()
  if [[ -n "${3:-}" ]]; then body=(-H 'Content-Type: application/json' --data-binary "${3/#-/@-}"); fi
  # 120 giây: kéo thử đọc cả nguồn, và nguồn lớn đọc nhiều trang.
  console_curl --max-time 120 -b "$jar" -H "X-CSRF-Token: $csrf" -X "$1" "${body[@]}" "$lab_api/api/v1/integrations/ioc-sources$2"
}

# source_save khai nguồn mới khi source_id rỗng, sửa nguồn đó khi có. In thân trả lời.
#   $1 = tên nguồn, cũng là tên danh sách IoC;
#   $2 = máy chủ, kèm cổng nếu khác 443; đường dẫn luôn là collection của server giả lập;
#   $3 = tệp CA; $4 = mật khẩu Basic; $5 = trần số IoC, mặc định 20.000.
source_save() {
  local method=POST path="" version=null
  if [[ -n "$source_id" ]]; then method=PUT path="/$source_id" version="$source_version"; fi
  PASSWORD="$4" jq -n --argjson version "$version" --arg name "$1" --arg url "https://$2$taxii_path" --rawfile ca "$3" \
    --argjson max "${5:-20000}" '{
      name: $name, url: $url, auth_kind: "basic", username: "edr", secret: env.PASSWORD, ca_pem: $ca,
      interval_seconds: 3600, validity_days: 90, max_iocs: $max,
      severity_sha256: 4, severity_sha1: 4, severity_md5: 4, severity_ip: 3
    } + (if $version == null then {} else {version: $version} end)' |
    source_api "$method" "$path" -
}

# source_saved lưu nguồn rồi giữ ID và version mới. Tham số như source_save; đạt khi API nhận. Bị từ chối thì ID và
# version giữ nguyên: gán "null" vào source_id làm mọi bước sau gọi nhầm /ioc-sources/null và hỏng theo.
source_saved() {
  local saved id version
  saved="$(source_save "$@")"
  id="$(jq -er .source_id <<<"$saved")" || return 1
  version="$(jq -er .version <<<"$saved")" || return 1
  source_id="$id" source_version="$version"
}

# source_test kéo thử bằng cấu hình đã lưu và in kết quả.
source_test() { source_api POST "/$source_id/test"; }

# source_test_is đạt khi biểu thức jq $1 trên kết quả kéo thử là đúng.
source_test_is() { source_test | jq -e "$1" >/dev/null; }

# source_toggled bật ($1 = enable) hoặc tắt ($1 = disable) nguồn, rồi giữ version mới.
source_toggled() {
  local version
  version="$(source_api POST "/$source_id/$1" "{\"version\":$source_version}" | jq -er .version)" && source_version="$version"
}

# source_status in tình trạng của nguồn trên trang Tích hợp, một object JSON.
source_status() {
  console_curl -b "$jar" "$lab_api/api/v1/integrations" |
    jq -c --arg id "$source_id" '.ioc_sources[] | select(.source_id == $id)'
}

# source_is đạt khi biểu thức jq $1 trên tình trạng đó là đúng.
source_is() { source_status | jq -e "$1" >/dev/null; }

# source_ok_at in giờ lần giao được gần nhất; chuỗi rỗng khi chưa giao lần nào.
source_ok_at() { source_status | jq -r '.last_ok_at // ""'; }

# source_ok_after đạt khi đã có một lần giao được muộn hơn $1 (kết quả của source_ok_at) và lần gần nhất không lỗi.
source_ok_after() { source_status | jq -e --arg last "$1" '(.last_ok_at // "") > $last and .last_error_code == ""' >/dev/null; }

# source_pull đưa giờ kéo của nguồn về ngay bây giờ, để lab không chờ một giờ hay chờ tới đêm; vòng kéo nhận nó ở
# nhịp kế (5 giây). $1 = hourly: phần mới; nightly: toàn bộ, tức là lần kéo gỡ được IoC. Chờ tới khi giao xong, tối
# đa 90 giây.
source_pull() {
  local column=next_pull_at before
  if [[ "$1" == nightly ]]; then column=next_full_at; fi
  before="$(source_ok_at)"
  integration_sql "UPDATE ioc_source_state SET $column = clock_timestamp() WHERE source_id = '$source_id'" >/dev/null
  eventually 90 source_ok_after "$before"
}

# ioc_entry in dòng của giá trị $1 trong danh sách của nguồn (trang IoC), một object JSON; không in gì khi không có.
ioc_entry() {
  console_curl -b "$jar" "$lab_api/api/v1/ioc/entries?value=$1" |
    jq -c --arg source "$source_id" '.items[] | select(.source_id == $source)'
}

# ioc_state_is đạt khi giá trị $1 ở danh sách của nguồn có trạng thái $2 (active, expired, revoked, excluded).
ioc_state_is() { ioc_entry "$1" | jq -e --arg state "$2" '.state == $state' >/dev/null; }

# ioc_revoked thu hồi giá trị $1 ngay ở dòng của danh sách nguồn, như nút trên trang IoC.
ioc_revoked() {
  local list
  list="$(ioc_entry "$1" | jq -er .list_id)" &&
    console_curl -f -b "$jar" -H "X-CSRF-Token: $csrf" -H 'Content-Type: application/json' \
      -d "{\"value\":\"$1\",\"reason\":\"lab thử thu hồi\",\"list_id\":\"$list\"}" "$lab_api/api/v1/ioc/revoke" >/dev/null
}
