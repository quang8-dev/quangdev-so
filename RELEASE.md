# QuangDev Sớ — checklist phát hành chính thức

Tài liệu này chuẩn bị sẵn quy trình phát hành. **Chưa có gì trong đây được
chốt thay Phùng**: tên chính thức, giá bán, mật khẩu quản trị thật và
chứng thư ký số đều chờ Phùng quyết định/cung cấp qua kênh bảo mật.
Bản hiện tại vẫn là bản DEV (khóa DEV, mật khẩu quản trị mặc định của bản
thử) — **không bán/phát hành rộng rãi bản DEV**, vì ai biết mật khẩu DEV
đều tạo được key cho nó.

## 1. Chờ Phùng chốt (trước mọi bước kỹ thuật)

- [ ] **Tên chính thức** của phần mềm (hiện dùng tên tạm "QuangDev Sớ";
      đổi tên kéo theo tên exe/shortcut/thư mục cài — chốt trước khi in
      tài liệu, làm trang bán hàng hay mua chứng thư).
- [ ] **Giá bán chính thức** cho các gói 3 tháng / 6 tháng / 1 năm /
      trọn đời (giá đang hiển thị trong phần mềm là giá tạm; sửa giá
      trong khu quản trị sau khi chốt). Điều khoản kèm theo cần chốt
      luôn: dùng thử 30 ngày + 5 ngày ân hạn, key gắn một máy, chuyển
      máy một lần — giữ nguyên hay đổi?
- [ ] **Mật khẩu quản trị thật** (dài, riêng cho phần mềm này) — cung
      cấp qua kênh bảo mật (thẻ nhập bảo mật), **không gửi qua chat
      thường, không ghi vào repo/tài liệu**. Mật khẩu này dùng để tạo
      khóa chính thức ở bước 2 và đăng nhập quản trị để cấp key.
- [ ] **Chứng thư ký số** (code signing certificate) nếu muốn hết cảnh
      báo SmartScreen: loại OV (xác thực tổ chức/cá nhân, rẻ hơn, cần
      thời gian tích lũy uy tín) hay EV (USB token, uy tín ngay, đắt
      hơn). Mua đứng tên ai/tổ chức nào — tên này hiện trên hộp thoại
      Windows khi khách cài. Chưa có chứng thư vẫn phát hành được,
      khách bấm *More info → Run anyway*.
- [ ] **Người duyệt nội dung mẫu sớ/văn khấn** (99 mẫu + 19 bài văn khấn
      hiện là bản nháp chờ duyệt) và khổ giấy chính — nội dung chưa
      duyệt thì chưa nên bán như bản chính thức.
- [ ] **Máy chủ cập nhật mẫu/thu hồi key** (URL thật) nếu muốn dùng tính
      năng cập nhật mẫu ký số qua mạng; chưa có thì phát hành cập nhật
      bằng file/USB vẫn được.

## 2. Tạo khóa chính thức (chỉ làm một lần, trước lần bán đầu tiên)

⚠️ Đổi khóa làm **key và gói cập nhật mẫu ký bằng khóa DEV hết hiệu
lực**. Vì vậy đổi khóa **trước** lần bán đầu tiên, không đổi sau khi đã
có khách. Chỉ chạy khi Phùng đã chốt mật khẩu thật ở bước 1:

```powershell
# Tại thư mục gốc dự án, trên máy của Phùng. Thay <...> bằng mật khẩu
# thật; cân nhắc gõ lệnh trong phiên PowerShell riêng và xóa lịch sử
# lệnh sau đó (mật khẩu nằm trong dòng lệnh).
go run ./cmd/keysetup -password '<mật khẩu quản trị thật>' -label PRODUCTION
```

Lệnh ghi đè `assets/public_key.txt` (khóa công khai ghim vào exe khi
build) và `assets/admin_key.enc.json` (khóa riêng mã hóa bằng mật khẩu
quản trị). Sau đó:

- [ ] Sao lưu `assets/admin_key.enc.json` + mật khẩu thật ở nơi an toàn
      riêng (mất mật khẩu = không cấp/thu hồi key, không ký gói cập
      nhật mẫu được nữa; không có cách khôi phục).
- [ ] Build lại toàn bộ (bước 3) và kiểm tra: đăng nhập quản trị bằng
      mật khẩu thật được, mật khẩu DEV cũ **không** vào được, tạo thử
      một key kích hoạt được trên máy sạch.
- [ ] Cập nhật README/hướng dẫn: bỏ mật khẩu DEV, ghi rõ bản chính thức.
- [ ] Không đưa mật khẩu thật, file chứng thư `.pfx` hay dữ liệu khách
      hàng/key đã cấp lên GitHub.

## 3. Build bộ cài

Bộ cài `QuangDevSo-Setup.exe` nhúng kèm `QuangDevSo.exe` + icon chùa cổ,
cài vào `%LOCALAPPDATA%\QuangDevSo` không cần Admin, tạo shortcut
Desktop + Start Menu và mục gỡ cài đặt trong Settings → Apps.

```powershell
# Windows:
powershell -ExecutionPolicy Bypass -File scripts\build-setup.ps1
# Linux/macOS (build chéo):
bash scripts/build-setup.sh
```

Kết quả: `dist\QuangDevSo.exe` và `dist\QuangDevSo-Setup.exe`.
Kiểm tra trước khi phát hành: `go vet ./...`, `go test ./...`, cài thử
trên máy Windows sạch (cài → mở → viết thử một lá sớ → in thử → gỡ cài
đặt giữ dữ liệu → cài lại thấy dữ liệu cũ → gỡ kèm xóa dữ liệu).

Cách dùng bộ cài (ghi vào hướng dẫn khách):

| Việc | Lệnh |
|---|---|
| Cài (menu tiếng Việt) | Bấm đúp `QuangDevSo-Setup.exe` |
| Cài im lặng, mở luôn | `QuangDevSo-Setup.exe /silent /launch` |
| Gỡ im lặng, **giữ dữ liệu** | `QuangDevSo-Setup.exe /uninstall /silent` |
| Gỡ im lặng, xóa cả dữ liệu | thêm `/delete-data` |

Nếu bản cũ đang chạy, bộ cài thông báo và mở bản đang chạy thay vì cài
chồng (mã thoát 3); khách bấm "Thoát phần mềm" rồi chạy lại bộ cài.

## 4. Ký số (khi đã có chứng thư)

Phải ký **cả hai** file, đúng thứ tự để bản exe nhúng trong bộ cài cũng
có chữ ký:

```powershell
# 1) Build exe chính rồi ký nó trước
powershell -ExecutionPolicy Bypass -File scripts\build-setup.ps1
$env:QUANGDEV_CERT_PATH = "D:\chung-thu\quangdev.pfx"
$env:QUANGDEV_CERT_PASSWORD = "<mật khẩu file .pfx>"   # chỉ trong phiên này
powershell -ExecutionPolicy Bypass -File scripts\sign-windows.ps1 -Files dist\QuangDevSo.exe

# 2) Đóng bộ cài từ exe đã ký (không build lại exe chính)
$env:QUANGDEV_SKIP_APP_BUILD = "1"
powershell -ExecutionPolicy Bypass -File scripts\build-setup.ps1
Remove-Item Env:QUANGDEV_SKIP_APP_BUILD

# 3) Ký bộ cài
powershell -ExecutionPolicy Bypass -File scripts\sign-windows.ps1 -Files dist\QuangDevSo-Setup.exe
Remove-Item Env:QUANGDEV_CERT_PASSWORD
```

Chứng thư EV trên USB token / đã cài trong Windows Certificate Store thì
dùng `$env:QUANGDEV_CERT_THUMBPRINT = "<thumbprint>"` thay cho
`QUANGDEV_CERT_PATH`. Script `scripts/sign-windows.ps1` tự tìm
`signtool.exe` (Windows SDK), ký SHA-256 kèm đóng dấu thời gian và kiểm
tra lại chữ ký; xem ghi chú đầu script. Kiểm tra riêng bất cứ lúc nào:
`scripts\sign-windows.ps1 -VerifyOnly`. Script không chứa chứng thư/mật
khẩu và không tự mua chứng thư.

## 5. Đóng gói & phát hành

- [ ] Gói phát hành gồm: `QuangDevSo-Setup.exe` (file khách chạy),
      hướng dẫn cài đặt/sử dụng (PDF + Markdown), ghi chú phiên bản.
      Không kèm mã nguồn, khóa, file `.pfx`.
- [ ] Ghi lại mã băm SHA-256 của file phát hành để khách đối chiếu:
      `Get-FileHash dist\QuangDevSo-Setup.exe -Algorithm SHA256`.
- [ ] Đẩy mã nguồn lên repo riêng tư (không kèm `.exe`, `.pfx`, mật
      khẩu, dữ liệu khách) và gắn thẻ phiên bản (ví dụ `v0.6.0`).
- [ ] Thử tải/cài từ đúng file sẽ gửi khách trên một máy Windows chưa
      từng cài phần mềm; kiểm tra SmartScreen, shortcut, icon chùa cổ,
      gỡ cài đặt trong Settings → Apps.
- [ ] Chuẩn bị kênh hỗ trợ + quy trình cấp key (khách gửi mã máy
      `QDS-…`, QuangDev cấp key gắn máy đó) và chuyển máy/thu hồi key.

## Tóm tắt phần chờ Phùng

Tên chính thức · giá bán · mật khẩu quản trị thật (kênh bảo mật) ·
chứng thư ký số (có mua hay không, OV/EV, đứng tên ai) · người duyệt
nội dung mẫu · máy chủ cập nhật. Xong các mục này mới chạy bước 2–5.
