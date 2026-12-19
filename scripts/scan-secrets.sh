#!/usr/bin/env bash
# Quét bí mật (khoá riêng, mật khẩu, token) bằng gitleaks.
#
# Quét hai thứ:
#   1. Lịch sử Git: bí mật đã từng commit vẫn lộ dù đã xoá ở commit sau.
#   2. Các tệp sắp commit: tệp đã theo dõi và tệp mới chưa bị .gitignore loại.
#      Tệp bị .gitignore (deploy/compose/.env, khoá lab, lab/mtls/out) không
#      được quét, vì chúng không bao giờ lên Git.
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
image="zricethezav/gitleaks:v8.30.1"

echo "gitleaks: lịch sử Git (nhánh và tag)"
# Mặc định gitleaks quét mọi ref (--all), gồm cả ref do công cụ khác tạo, như
# checkpoint refs/t3/* chụp lại cây làm việc chưa commit. Các ref đó thay đổi
# theo phiên làm việc, nên kết quả sẽ đạt hay trượt tuỳ lúc. Chỉ nhánh và tag
# mới là lịch sử thật sẽ được đẩy lên; cây làm việc có bước quét riêng bên dưới.
docker run --rm -v "$root:/repo:ro" "$image" git /repo --no-banner --redact \
  --log-opts="--branches --tags"

echo "gitleaks: tệp trong cây làm việc (trừ tệp bị .gitignore)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
# Chép đúng các tệp Git sẽ thấy sang thư mục tạm rồi quét thư mục đó.
(cd "$root" && git ls-files -z --cached --others --exclude-standard | tar --null -T - -cf -) | tar -xf - -C "$tmp"
docker run --rm -v "$tmp:/scan:ro" "$image" dir /scan --no-banner --redact
