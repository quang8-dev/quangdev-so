#!/usr/bin/env bash
# Build QuangDevSo.exe + QuangDevSo-Setup.exe (Windows amd64) vào dist/.
# Bộ cài MỘT FILE DUY NHẤT nhúng trọn bộ: QuangDevSo.exe, icon/logo chùa
# cổ, hướng dẫn PDF + Markdown + hình ảnh, README/BAT-DAU-O-DAY.
# Tài liệu hướng dẫn lấy từ thư mục $QUANGDEV_GUIDE_DIR (mặc định
# ../your_files cạnh thư mục dự án); thiếu tài liệu thì dừng build.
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
GUIDE_DIR="${QUANGDEV_GUIDE_DIR:-../your_files}"
for f in Huong-dan-cai-dat-va-su-dung-QuangDevSo-chi-tiet.pdf \
         Huong-dan-cai-dat-va-su-dung-QuangDevSo-chi-tiet.md \
         quangdev-so-logo-chua-co.png; do
  [ -f "$GUIDE_DIR/$f" ] || { echo "Thiếu tài liệu hướng dẫn $GUIDE_DIR/$f (đặt QUANGDEV_GUIDE_DIR nếu để nơi khác)"; exit 1; }
done
[ -d "$GUIDE_DIR/huong-dan-quangdev-so-images" ] || { echo "Thiếu thư mục hình ảnh hướng dẫn $GUIDE_DIR/huong-dan-quangdev-so-images"; exit 1; }
# Hướng dẫn không được chứa mật khẩu quản trị thật (chỉ dạng ***-*-20**).
if grep -q 'QuangDev-Dev-20' "$GUIDE_DIR/Huong-dan-cai-dat-va-su-dung-QuangDevSo-chi-tiet.md"; then
  echo "Hướng dẫn Markdown còn chứa mật khẩu quản trị thật — hãy giấu dạng ***-*-20** trước khi build"; exit 1
fi
cp dist/QuangDevSo.exe cmd/setup/payload/
[ -f assets/quangdev-so.ico ] && cp assets/quangdev-so.ico cmd/setup/payload/QuangDevSo.ico
mkdir -p cmd/setup/payload/docs/Huong-dan
cp "$GUIDE_DIR/Huong-dan-cai-dat-va-su-dung-QuangDevSo-chi-tiet.pdf" cmd/setup/payload/docs/Huong-dan/
cp "$GUIDE_DIR/Huong-dan-cai-dat-va-su-dung-QuangDevSo-chi-tiet.md" cmd/setup/payload/docs/Huong-dan/
cp "$GUIDE_DIR/quangdev-so-logo-chua-co.png" cmd/setup/payload/docs/Huong-dan/
cp -r "$GUIDE_DIR/huong-dan-quangdev-so-images" cmd/setup/payload/docs/Huong-dan/
cp README.md cmd/setup/payload/docs/README.md
cat > cmd/setup/payload/docs/BAT-DAU-O-DAY.txt <<'EOF'
QuangDev Sớ — bắt đầu ở đây
============================

1. Bấm đúp shortcut "QuangDev Sớ" trên Desktop để mở phần mềm.
2. Bấm đúp shortcut "Hướng dẫn QuangDev Sớ" trên Desktop để đọc
   hướng dẫn chi tiết (PDF) kèm hình ảnh.
3. Dùng xong bấm nút "Thoát phần mềm" ở góc phải giao diện để đóng
   hẳn, không chạy nền.
4. Dữ liệu của bạn nằm trong thư mục QuangDevSo-data cạnh file exe
   (hoặc %APPDATA%\QuangDevSo); nâng cấp/gỡ cài đặt mặc định giữ lại.
EOF
trap 'rm -rf cmd/setup/payload/QuangDevSo.exe cmd/setup/payload/QuangDevSo.ico cmd/setup/payload/docs' EXIT
go build -trimpath -ldflags="-s -w" -o dist/QuangDevSo-Setup.exe ./cmd/setup
echo "Đã build dist/QuangDevSo.exe và dist/QuangDevSo-Setup.exe (một file cài đặt duy nhất, nhúng trọn bộ)"
echo "Ký số (khi đã có chứng thư): xem scripts/sign-windows.ps1 và RELEASE.md"
