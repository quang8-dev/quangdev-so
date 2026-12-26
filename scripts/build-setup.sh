#!/usr/bin/env bash
# Build QuangDevSo.exe + QuangDevSo-Setup.exe (Windows amd64) vào dist/.
# Bộ cài nhúng kèm QuangDevSo.exe và icon chùa cổ (assets/quangdev-so.ico).
# Chạy từ bất cứ đâu: bash scripts/build-setup.sh
set -euo pipefail
cd "$(dirname "$0")/.."

if [ ! -f assets/admin_key.enc.json ] || [ ! -f assets/public_key.txt ]; then
  echo "Thiếu assets/admin_key.enc.json hoặc assets/public_key.txt"
  echo "Xem RELEASE.md: tạo khóa bằng cmd/keysetup (khóa chính thức chỉ tạo"
  echo "khi Phùng chốt, bằng mật khẩu thật qua kênh bảo mật)."
  exit 1
fi

mkdir -p dist
export GOOS=windows GOARCH=amd64 CGO_ENABLED=0
# QUANGDEV_SKIP_APP_BUILD=1: dùng dist/QuangDevSo.exe có sẵn (ví dụ đã ký
# số) để nhúng vào bộ cài, không build lại làm mất chữ ký. Xem RELEASE.md.
if [ "${QUANGDEV_SKIP_APP_BUILD:-}" = "1" ]; then
  [ -f dist/QuangDevSo.exe ] || { echo "Thiếu dist/QuangDevSo.exe để nhúng vào bộ cài"; exit 1; }
  echo "Dùng dist/QuangDevSo.exe có sẵn (không build lại)"
else
  go build -trimpath -ldflags="-s -w -H=windowsgui" -o dist/QuangDevSo.exe .
fi
cp dist/QuangDevSo.exe cmd/setup/payload/
[ -f assets/quangdev-so.ico ] && cp assets/quangdev-so.ico cmd/setup/payload/QuangDevSo.ico
trap 'rm -f cmd/setup/payload/QuangDevSo.exe cmd/setup/payload/QuangDevSo.ico' EXIT
go build -trimpath -ldflags="-s -w" -o dist/QuangDevSo-Setup.exe ./cmd/setup
echo "Đã build dist/QuangDevSo.exe và dist/QuangDevSo-Setup.exe"
echo "Ký số (khi đã có chứng thư): xem scripts/sign-windows.ps1 và RELEASE.md"
