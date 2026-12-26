# Thư mục phát file đã ký số

Khi triển khai máy chủ (sau này, khi Phùng có máy chủ/tên miền), đặt vào
đây đúng hai file xuất từ phần mềm QuangDev Sớ ở máy quản trị:

- `cap-nhat-mau.json` — gói cập nhật mẫu ký số mới nhất
  (file gốc tên `quangdev-so-cap-nhat-mau-<phiên-bản>.json`, đổi tên khi đặt vào đây)
- `thu-hoi.json` — danh sách thu hồi key ký số mới nhất
  (file gốc tên `quangdev-so-thu-hoi.json`, đổi tên khi đặt vào đây)

Hiện chưa có máy chủ: hai file này chép USB sang máy khách và nạp trực
tiếp trong phần mềm là được — xem `../README.md` mục 1. Không đặt khóa
riêng hay file nào khác vào thư mục này; máy chủ chỉ phát đúng hai file
trên.
