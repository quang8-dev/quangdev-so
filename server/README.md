# Máy chủ cập nhật mẫu + thu hồi key — QuangDev Sớ

> **Trạng thái hiện nay (chốt với Phùng 26/12/2026): chưa có máy chủ, chưa
> thuê/đăng ký dịch vụ nào.** Cập nhật mẫu và thu hồi key dùng **file/USB
> là chính**. Thư mục này là thành phần máy chủ mẫu để **triển khai sau**,
> khi Phùng có máy chủ + tên miền: điền URL vào phần mềm là dùng, không
> phải sửa phần mềm.

## 1. Cách dùng KHÔNG cần máy chủ (luồng chính hiện nay)

Mọi file đều **ký số Ed25519** bằng khóa quản trị; máy khách tự xác minh
chữ ký trước khi nạp, file bị sửa/giả sẽ bị từ chối.

**Ở máy quản trị (máy của Phùng, đã đăng nhập quản trị trong phần mềm):**

1. **Gói cập nhật mẫu:** Khu quản trị → tạo gói cập nhật mẫu (chọn phiên
   bản thư viện mới, ví dụ `1.1.0`) → phần mềm tải xuống file
   `quangdev-so-cap-nhat-mau-1.1.0.json`.
2. **Danh sách thu hồi key:** Khu quản trị → xuất danh sách thu hồi →
   file `quangdev-so-thu-hoi.json`.
3. Chép hai file vào USB (hoặc gửi Zalo/email cho khách).

**Ở máy khách:**

1. **Nạp gói mẫu:** mục Bản quyền/Cập nhật mẫu → chọn file gói cập nhật
   từ USB. Phần mềm xác minh chữ ký, sao lưu thư viện cũ (khôi phục được)
   rồi nạp. Mẫu tự tạo của khách không bị ghi đè.
2. **Nạp thu hồi:** mục Bản quyền → nhập danh sách thu hồi từ file. Key
   bị thu hồi sẽ bị khóa viết sớ mới.

Không cần mạng, không cần máy chủ. Đây là cách dùng chính cho tới khi có
máy chủ thật.

## 2. Khi nào có máy chủ thì làm gì

Máy chủ chỉ việc **phát hai file JSON đã ký số** ở trên qua HTTPS:

| URL | File trên máy chủ | Nội dung |
|---|---|---|
| `https://<tên-miền>/quangdev-so/cap-nhat-mau.json` | `public/cap-nhat-mau.json` | Gói cập nhật mẫu ký số mới nhất |
| `https://<tên-miền>/quangdev-so/thu-hoi.json` | `public/thu-hoi.json` | Danh sách thu hồi ký số mới nhất |
| `https://<tên-miền>/healthz` | — | Kiểm tra máy chủ sống (`ok`) |

Sau đó trong phần mềm: **Khu quản trị → Cài đặt**, điền:

- URL cập nhật mẫu: `https://<tên-miền>/quangdev-so/cap-nhat-mau.json`
- URL kiểm tra thu hồi: `https://<tên-miền>/quangdev-so/thu-hoi.json`

Từ đó nút **“Kiểm tra cập nhật ngay”** và **kiểm tra định kỳ** (mặc định
bật, 24 giờ/lần, tắt/đổi chu kỳ trong giao diện) chạy qua mạng: có bản
mẫu mới thì phần mềm **thông báo** (khách bấm nạp mới nạp), danh sách thu
hồi thì **áp dụng luôn**. URL để trống = phần mềm nằm im, không gọi mạng,
vẫn dùng file/USB như mục 1.

**Nguyên tắc an toàn:** không bao giờ đưa khóa riêng ký key/gói mẫu lên
máy chủ. Máy chủ chỉ giữ file đã ký; máy chủ bị xâm nhập sửa file thì máy
khách cũng từ chối vì sai chữ ký.

## 3. Triển khai máy chủ mẫu này

Yêu cầu: một VPS/máy Linux bất kỳ + tên miền trỏ về máy đó (Phùng cấp
sau). Máy chủ mẫu viết bằng Go, không thư viện ngoài.

```bash
# Trên máy chủ, trong thư mục server/:
go build -o quangdev-so-server .
mkdir -p public
# Đặt hai file đã ký (xuất từ phần mềm ở máy quản trị, đổi tên đúng):
#   public/cap-nhat-mau.json
#   public/thu-hoi.json
```

### Cách A — HTTPS trực tiếp bằng chứng chỉ Let's Encrypt

```bash
sudo certbot certonly --standalone -d capnhat.example.vn
TLS_CERT=/etc/letsencrypt/live/capnhat.example.vn/fullchain.pem \
TLS_KEY=/etc/letsencrypt/live/capnhat.example.vn/privkey.pem \
ADDR=:443 DATA_DIR=./public ./quangdev-so-server
```

(Chạy cổng 443 cần quyền root hoặc `setcap cap_net_bind_service`. Nhớ gia
hạn chứng chỉ: `certbot renew` + khởi động lại dịch vụ.)

### Cách B — Sau Caddy (tự động HTTPS, khuyên dùng vì nhàn)

```bash
ADDR=127.0.0.1:8080 DATA_DIR=./public ./quangdev-so-server
```

`Caddyfile`:

```
capnhat.example.vn {
    reverse_proxy 127.0.0.1:8080
}
```

Caddy tự xin/gia hạn chứng chỉ Let's Encrypt. Nginx + certbot tương tự:
`proxy_pass http://127.0.0.1:8080;`.

### Chạy nền bằng systemd (ví dụ)

`/etc/systemd/system/quangdev-so-server.service`:

```ini
[Unit]
Description=QuangDev So update server
After=network.target

[Service]
WorkingDirectory=/opt/quangdev-so-server
Environment=ADDR=127.0.0.1:8080
Environment=DATA_DIR=/opt/quangdev-so-server/public
ExecStart=/opt/quangdev-so-server/quangdev-so-server
Restart=on-failure
User=www-data

[Install]
WantedBy=multi-user.target
```

```bash
sudo systemctl daemon-reload
sudo systemctl enable --now quangdev-so-server
curl https://capnhat.example.vn/healthz
curl -I https://capnhat.example.vn/quangdev-so/cap-nhat-mau.json
```

Mở tường lửa chỉ cổng 80/443 (cổng nội bộ 8080 không mở ra internet).

## 4. Phát hành bản mẫu mới / thu hồi mới khi đã có máy chủ

1. Ở máy quản trị: xuất gói cập nhật mẫu / danh sách thu hồi ra file như
   mục 1.
2. Tải file lên máy chủ, **thay** `public/cap-nhat-mau.json` (hoặc
   `public/thu-hoi.json`). Giữ một bản sao file cũ để quay lui nếu cần
   (chép đè lại file cũ là xong; lưu ý danh sách thu hồi cũ hơn bản máy
   khách đã có sẽ bị máy khách bỏ qua — đúng thiết kế).
3. Máy khách tự thấy ở lần kiểm tra định kỳ kế tiếp, hoặc bấm “Kiểm tra
   cập nhật ngay”.

Không cần khởi động lại máy chủ khi thay file.

## 5. Biến môi trường

| Biến | Mặc định | Ý nghĩa |
|---|---|---|
| `ADDR` | `:8443` nếu có TLS, `:8080` nếu không | Địa chỉ nghe |
| `DATA_DIR` | `./public` | Thư mục chứa hai file JSON đã ký |
| `TLS_CERT` | — | Chứng chỉ PEM (fullchain) |
| `TLS_KEY` | — | Khóa riêng **của chứng chỉ TLS** (không phải khóa ký QuangDev Sớ) |

Chạy HTTP thường (không TLS) chỉ để thử nội bộ hoặc sau reverse proxy
HTTPS; chương trình sẽ in cảnh báo. Ra internet thật phải có HTTPS.
