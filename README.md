# QuangDev Sớ v0.6.4 — một file cài đặt duy nhất trọn bộ, 99 mẫu + 19 văn khấn đã duyệt, cập nhật không cần máy chủ, nhắc lễ, nhập sớ cũ, in hàng loạt, sổ bán hàng, đồng bộ mã hoá

> **v0.6.4 đóng gói trọn bộ thành MỘT file cài đặt duy nhất** `QuangDevSo-Setup-v0.6.4.exe`: nhúng sẵn phần mềm, icon/logo chùa cổ, hướng dẫn PDF + Markdown + hình ảnh, README/BAT-DAU-O-DAY — tải một file, bấm đúp cài, không cần giải nén zip. Cài không cần admin vào `%LOCALAPPDATA%\QuangDevSo`, tạo đầy đủ shortcut **QuangDev Sớ** và **Hướng dẫn QuangDev Sớ** trên Desktop + Start Menu (icon chùa cổ), mục gỡ cài đặt trong Settings; gỡ mặc định giữ dữ liệu, nâng cấp giữ nguyên dữ liệu/cấu hình/trạng thái duyệt.
>
> **v0.6.2 duyệt toàn bộ thư viện:** cả **99 mẫu sớ và 19 bài văn khấn** đã chuyển trạng thái **đã duyệt** bởi Phùng (chủ phần mềm) ngày 2026-12-26 theo yêu cầu của chủ phần mềm (duyệt hàng loạt, chưa nâng lên chính thức — trạng thái chính thức để dành bước sau). Tiến độ duyệt 99/99; mẫu đã duyệt bị khóa sửa, muốn sửa thì quản trị trả về nháp trong mục Duyệt mẫu. Trạng thái duyệt người dùng tự đặt trước đó trên máy được giữ nguyên, không bị ghi đè khi nâng cấp.
>
> **v0.6.1 sửa lỗi cài xong không thấy shortcut Desktop:** bộ cài nay tạo shortcut bằng nhiều cách dự phòng (PowerShell kèm `-ExecutionPolicy Bypass` → VBScript qua cscript → ghi trực tiếp file .lnk), thử các vị trí Desktop thật (thư mục hệ thống kể cả Desktop chuyển hướng OneDrive, `%USERPROFILE%\Desktop`, Desktop OneDrive) và **kiểm chứng file shortcut tồn tại thật** mới báo xong; thất bại thì hiện hộp thông báo tiếng Việt + ghi `install.log` trong thư mục cài + hướng dẫn tạo tay. Tạo lại shortcut bất cứ lúc nào không cần cài lại: chạy `QuangDevSo-Setup.exe /shortcut`, chọn mục 4 trong menu bộ cài, hoặc bấm nút **Tạo shortcut Desktop** ở đầu giao diện phần mềm. Tạo tay: mở `%LOCALAPPDATA%\QuangDevSo`, chuột phải `QuangDevSo.exe` → **Send to → Desktop (create shortcut)**.
>
> **v0.6.0 nâng cấp 10 hạng mục:** (1) **bộ cài `QuangDevSo-Setup.exe` không cần quyền admin** + shortcut Desktop/Start Menu + gỡ cài đặt giữ dữ liệu; (2) hướng dẫn chi tiết cập nhật v0.6.0 (Markdown + PDF + hướng dẫn trong phần mềm), mật khẩu quản trị giấu dạng `***-*-20**` trong mọi tài liệu; (3) **duyệt mẫu 99 mẫu** nháp → đã duyệt → chính thức, khóa sửa mẫu đã duyệt, xuất/nhập trạng thái duyệt JSON; (4) **cập nhật mẫu / thu hồi key không cần máy chủ** bằng file/USB, URL cấu hình để sau này có máy chủ điền vào, kèm máy chủ mẫu `server/` triển khai sau; (5) **checklist phát hành chính thức** `RELEASE.md` (chốt tên/giá, khóa chính thức, ký số — chờ Phùng); (6) **nhắc lịch lễ** tự động (rằm, mùng một, giỗ, lễ hội) + nhắc thủ công; (7) **nhập sớ cũ** Word/văn bản/ảnh chụp qua Gemini thành mẫu riêng; (8) **hồ sơ máy in**, căn lề, in thử, in hàng loạt theo hồ sơ gia chủ; (9) **sổ bán hàng**, phiếu thu, thống kê doanh thu, nhắc gia hạn; (10) **đồng bộ gói mã hoá** qua file/USB, thư mục dùng chung, WebDAV tuỳ chọn sau. Nền cũ giữ nguyên: 99 mẫu, Gemini mặc định tự nhập API key, nút Thoát phần mềm (thoát hẳn), song ngữ bật/tắt, sách văn khấn, điểm tâm linh, bản quyền dùng thử.
>
> **v0.5.0 mở rộng thư viện lên 99 mẫu**: 20 mẫu tầng 1 + **61 mẫu tầng 2** (cầu an đầu năm, sám hối, phóng sinh, quy y, an vị Phật, khai quang, Phật đản, Vu Lan, thanh minh tảo mộ, sang cát, nhập mộ, tang lễ đủ các tuần, cưới hỏi đủ các lễ, nhà cửa, làm ăn, sức khỏe/thi cử, Tết/rằm trong năm, chúng sinh, đền phủ…) + **18 mẫu tầng 3** chuyên sâu (hộ trì Tam bảo, khoa cúng cổ bản khung, giỗ tổ, khánh thành nhà thờ họ, cải táng, trình đồng mở phủ, văn chầu Tứ phủ…). Lọc theo nhóm sự kiện và tầng 1/2/3, tìm không dấu. Mẫu tầng 3 là **bản khung thông dụng**, cần thầy/chùa/đền địa phương duyệt và chỉnh theo truyền thống nơi dùng.
>
> **v0.4.5 bổ sung nội dung cho 17 mẫu sớ còn trống** (cầu siêu, giỗ, tạ mộ, an vị bát hương, cầu tự, cúng 49 ngày, thành hôn, động thổ, nhập trạch, Thổ công — Táo quân, khai trương, Thần tài, cúng xe mới, dâng sao giải hạn, giao thừa, tất niên, cúng chúng sinh): cả **20/20 mẫu tầng 1 viết sớ được**, mỗi mẫu 7 đoạn song ngữ Hán tự + phiên âm + nghĩa, ghi nguồn tham khảo (Pháp Sự Khoa Nghi, Nghi Lễ Hàng Ngày — Thư Viện Hoa Sen, văn khấn cổ truyền đối chiếu trên web). (Ở v0.6.2 cả 99 mẫu đã được Phùng (chủ phần mềm) duyệt ngày 2026-12-26, chưa nâng lên chính thức.)
>
> **v0.4.4 tích hợp Google Gemini:** nhà cung cấp AI mặc định là **Gemini** — chỉ cần dán Gemini API key của bạn (lấy miễn phí tại Google AI Studio), chọn model (mặc định `gemini-2.5-flash`), bấm **Kiểm tra kết nối** / **Tải danh sách model**. Vẫn giữ lựa chọn dịch vụ tương thích OpenAI cũ, cấu hình cũ không mất. Phần mềm không nhúng sẵn API key của bất kỳ ai.
>
> **v0.4.3 thêm nút "Thoát phần mềm"** ở góc phải đầu giao diện: bấm nút, xác nhận, phần mềm **thoát hẳn, không chạy nền nữa** (đóng tab trình duyệt không tắt được phần mềm vì nó chạy như máy chủ trên máy bạn). Dữ liệu đã lưu tự động; lần sau bấm đúp `QuangDevSo.exe` để mở lại. Chỉ khi nút thoát không dùng được mới cần mở Task Manager (Ctrl+Shift+Esc) đóng `QuangDevSo.exe` bằng End task.
>
> **v0.4.2 sửa lỗi "bấm exe không thấy gì":** nếu một bản QuangDev Sớ cũ còn chạy nền chiếm cổng 8791, bản mới nay tự nhận diện, mở trình duyệt tới bản đang chạy và hiện thông báo hướng dẫn đóng bản cũ trong Task Manager để chạy bản mới; cổng bị chương trình khác chiếm thì tự chuyển sang cổng trống 8792–8800. Lỗi khởi động hiện hộp thông báo tiếng Việt, nhật ký khởi động ghi vào `quangdev-so.log` trong thư mục dữ liệu. Số phiên bản hiện ở đầu giao diện.
>
> **v0.4.1 sửa lỗi:** chạy exe trực tiếp trong file nén (WinRAR giải nén tạm) từng gây lỗi "không tạo được key / The system cannot find the path specified" khi lưu dữ liệu. Nay phần mềm tự tạo lại thư mục dữ liệu và chuyển sang `%APPDATA%\QuangDevSo` khi cần. Dù vậy vẫn nên giải nén ra thư mục thật trước khi chạy (xem Cách dùng).

Phần mềm viết sớ song ngữ Hán–Việt. **Người dùng chỉ nhập tiếng Việt**, phần mềm tự chuyển sang bản song ngữ và bật/tắt được chế độ hiển thị/in: **Chỉ tiếng Việt / Chỉ Hán tự / Song ngữ Hán–Việt** (kèm bật/tắt lớp phiên âm Hán Việt).

**Logo mới:** hình một ngôi chùa cổ (mái cong ba tầng, tông đỏ trầm/vàng đồng), dùng ở giao diện, favicon và icon của file `.exe`.

## Cách dùng

1. **Cài bằng MỘT file Setup duy nhất (khuyên dùng):** tải `QuangDevSo-Setup-v0.6.4.exe`, bấm đúp, chọn Cài đặt trong menu tiếng Việt — **không cần giải nén zip, không cần quyền admin**, cài vào `%LOCALAPPDATA%\QuangDevSo`, tạo shortcut **QuangDev Sớ** và **Hướng dẫn QuangDev Sớ** trên Desktop + Start Menu (icon chùa cổ) và mục gỡ trong Settings → Apps. Hướng dẫn PDF/Markdown + hình ảnh nằm trong thư mục `Huong-dan` trong thư mục cài. Mở phần mềm bằng shortcut **QuangDev Sớ**, đọc hướng dẫn bằng shortcut **Hướng dẫn QuangDev Sớ**. **Gỡ cài đặt mặc định giữ dữ liệu** (cài lại thấy dữ liệu cũ); chỉ xóa cả dữ liệu khi chọn rõ ràng. Cài im lặng: `QuangDevSo-Setup.exe /silent /launch`; gỡ im lặng giữ dữ liệu: `QuangDevSo-Setup.exe /uninstall /silent` (thêm `/delete-data` nếu muốn xóa cả dữ liệu). Nếu bản cũ đang chạy nền, bộ cài thông báo và mở bản đang chạy thay vì cài chồng — bấm **Thoát phần mềm** ở bản cũ rồi chạy lại bộ cài. **Cài xong không thấy shortcut trên Desktop:** chạy `QuangDevSo-Setup.exe /shortcut` (hoặc mục 4 trong menu bộ cài, hoặc nút **Tạo shortcut Desktop** ở đầu giao diện); tạo tay bằng chuột phải `QuangDevSo.exe` trong `%LOCALAPPDATA%\QuangDevSo` → **Send to → Desktop (create shortcut)**; chi tiết lỗi ở `install.log` trong thư mục cài.
2. **Hoặc chạy bản portable:** giải nén file zip ra thư mục thật trước (ví dụ Desktop hoặc ổ D:), rồi mới bấm đúp `QuangDevSo.exe` trong thư mục đã giải nén. **Không chạy trực tiếp exe bên trong file nén** (WinRAR/zip chưa giải nén) — thư mục tạm của trình giải nén bị xóa bất cứ lúc nào, dữ liệu dễ mất. Trình duyệt tự mở giao diện (chạy trên máy của bạn, không cần mạng, không cần quyền admin).
   - Nếu Windows SmartScreen cảnh báo (phần mềm chưa ký số): bấm **More info → Run anyway**.
   - **Bấm exe mà không thấy gì:** mở trình duyệt gõ tay `http://127.0.0.1:8791`. Nếu giao diện hiện ra là bản cũ còn chạy nền — mở Task Manager (Ctrl+Shift+Esc), đóng `QuangDevSo.exe` cũ (End task) rồi chạy lại bản mới. Số phiên bản hiện ở đầu giao diện để phân biệt bản cũ/mới.
3. **Bước 1:** chọn mẫu sớ (lọc theo nhóm sự kiện, tầng 1/2/3, tìm không dấu). Cả 99 mẫu đều viết được ở trạng thái “đã duyệt” bởi Phùng (chủ phần mềm) ngày 2026-12-26 (chưa nâng lên chính thức); mẫu “tự tạo” là mẫu của riêng bạn.
4. **Bước 2:** nhập thông tin bằng tiếng Việt (họ tên, năm sinh, địa chỉ, ngày cúng…). Phần mềm tự tính ngày âm lịch, can chi, tuổi. Chọn câu nguyện trong thư viện **134 câu thuộc 16 nhóm** (bình an, gia đình, học hành, tài lộc, nhà cửa, cưới hỏi, cầu tự, giải hạn, sám hối, báo hiếu, cầu siêu, phước đức, đi xa, kiện tụng, đền phủ, thông dụng) có sẵn bản Hán–Việt — lọc theo nhóm, tìm không dấu, chọn nhiều câu ghép theo thứ tự chọn, phần mềm gợi ý nhóm theo mẫu sớ đang viết — và/hoặc nhập nguyện vọng tự do.
5. **Bước 3:** xem trước, chọn chế độ Chỉ Việt / Chỉ Hán / Song ngữ, bật/tắt phiên âm, hoặc bật **Giấy vàng — chữ Hán dọc**. Chọn **khổ giấy** A4/A5/giấy sớ dài hoặc nhập kích thước tùy chỉnh (rộng × dài, mm) — xem trước, bản in/PDF và file Word đều theo khổ đã chọn.
6. Bấm **In / Xuất PDF** (xuất PDF bằng cách chọn “Save as PDF” trong hộp thoại in) hoặc **Xuất Word (.docx)** để mở/sửa tiếp bằng Microsoft Word hay LibreOffice, đúng chế độ và khổ giấy đang chọn.
7. Lưu hồ sơ tín chủ để dùng lại; lịch sử sớ đã tạo mở lại được (kèm chữ Hán đã chọn, khổ giấy, chế độ hiển thị). Sao lưu/khôi phục dữ liệu bằng file JSON ở cuối trang.
8. **Dùng xong, bấm nút "Thoát phần mềm" ở góc phải đầu trang** và xác nhận: phần mềm đóng hẳn, không chạy nền, trang hiện "Đã thoát QuangDev Sớ". Đóng tab trình duyệt thôi thì phần mềm vẫn chạy nền; muốn mở lại cứ bấm đúp `QuangDevSo.exe`. Nếu giao diện không mở được để bấm nút thoát, mở Task Manager (Ctrl+Shift+Esc), tìm `QuangDevSo.exe`, bấm **End task**.

Dữ liệu lưu trong thư mục `QuangDevSo-data` cạnh file exe (nếu exe nằm trong thư mục tạm của trình giải nén hoặc không ghi được cạnh exe, dữ liệu tự chuyển sang `%APPDATA%\QuangDevSo`). Dữ liệu bản v0.1/v0.2/v0.3 dùng tiếp được nguyên vẹn.

## Sách Văn khấn cổ truyền cá nhân hoá (mới ở v0.4)

Mục **Sách Văn khấn cổ truyền — in bộ sách của gia đình**: nhập thông tin gia chủ một lần (họ tên, địa chỉ, thành viên gia đình, ngày in), tick chọn trong **19 bài văn khấn** (thần linh/thổ công và gia tiên mùng một — ngày rằm, Thần Tài — Thổ Địa, ông Công ông Táo, tất niên, giao thừa, Tết Nguyên đán, hóa vàng, Rằm tháng Giêng, Vu Lan, giỗ gia tiên, khai trương, động thổ, nhập trạch, cô hồn chúng sinh, cầu an, cầu siêu, dâng sao giải hạn, Thanh minh tảo mộ), chọn khổ **A4/A5**, bấm **Xem trước sách** rồi **In sách / Xuất PDF**.

Sách in ra có **trang bìa ghi tên gia chủ, mục lục, đánh số trang**, từng bài đã điền sẵn họ tên, địa chỉ, ngày âm lịch (phần mềm tự đổi) vào mọi chỗ trống — không phải điền tay như sách mẫu. Bài cần thông tin riêng (người được giỗ, tên cửa hàng, địa chỉ nhà mới, sao hạn…) sẽ hiện ô nhập tương ứng; còn thiếu thì phần mềm cảnh báo và chưa cho in.

Các bài sưu tầm từ văn khấn truyền thống lưu hành rộng rãi, đối chiếu các bản đăng trên web, ghi nguồn từng bài, trạng thái **đã duyệt** bởi Phùng (chủ phần mềm) ngày 2026-12-26; không sao chép nguyên cuốn sách thương mại nào.

## Trợ lý AI & hướng dẫn sử dụng (mới ở v0.4)

Mục **Trợ lý AI & hướng dẫn sử dụng** gồm hai phần:

- **Hướng dẫn chi tiết + giải thích thuật ngữ dùng offline** (11 mục: viết sớ, chọn chữ Hán, in sách văn khấn, in ấn, bản quyền, cập nhật mẫu, điểm tâm linh, thuật ngữ sớ/văn khấn…), tìm kiếm không dấu, không cần mạng.
- **AI online tuỳ chọn — mặc định Google Gemini (mới ở v0.4.4)**: lấy Gemini API key miễn phí tại [Google AI Studio](https://aistudio.google.com/apikey) (đăng nhập tài khoản Google → **Create API key** → sao chép key), dán vào mục Trợ lý AI, chọn model (mặc định `gemini-2.5-flash`, bấm **Tải danh sách model** để chọn model khả dụng với key của bạn), bấm **Lưu cấu hình AI** rồi **Kiểm tra kết nối**. Hạn mức miễn phí/chi phí do Google quy định. **Không chia sẻ API key cho người khác, không gửi key qua chat.** Ai đang dùng dịch vụ tương thích OpenAI vẫn chọn được ở ô **Nhà cung cấp AI**, cấu hình cũ giữ nguyên.
- **API key của riêng bạn** chỉ lưu trên máy này, không hiện lại, không ghi log, không nằm trong file sao lưu; phần mềm không nhúng sẵn key của bất kỳ ai. Việc nhờ AI: giải thích đoạn sớ/văn khấn, dịch Việt ↔ Hán, gợi ý câu nguyện vọng, tham khảo mẫu trên mạng (giới thiệu nguồn uy tín, lưu ý dị bản). Chỉ đoạn nội dung bạn chọn mới được gửi đi, không gửi hồ sơ tín chủ. Kết quả AI là **gợi ý tham khảo, bạn phải duyệt** trước khi đưa vào sớ; AI không thay văn mẫu đã được thầy duyệt. Chưa cấu hình AI thì phần mềm báo rõ và hướng dẫn offline vẫn dùng đầy đủ.

## Điểm du lịch tâm linh Bắc — Trung — Nam (mới ở v0.4)

Mục **Điểm du lịch tâm linh** giới thiệu **24 điểm nổi tiếng** (miền Bắc 10, miền Trung 7, miền Nam 7): Đền Hùng, Yên Tử, Chùa Hương, Bái Đính, Tam Chúc, Côn Sơn — Kiếp Bạc, Đền Trần, Phủ Dầy, Tây Thiên, Chùa Một Cột — Trấn Quốc; Lam Kinh, Thiên Mụ, Mỹ Sơn, Ngũ Hành Sơn, Linh Ứng Sơn Trà, điện Hòn Chén/núi Bân, La Vang; Núi Bà Đen, Chùa Bà Thiên Hậu, Miếu Bà Chúa Xứ, Núi Cấm, Côn Đảo, Dinh Cậu, Vĩnh Nghiêm — Giác Lâm. Mỗi điểm có giới thiệu, **điển tích/câu chuyện, danh nhân liên quan**, lễ hội, **gợi ý nên viết sớ gì, cầu gì** và lưu ý hành lễ. Lọc theo miền, tìm kiếm không dấu; nút **Viết sớ cho chuyến đi** mở mẫu sớ phù hợp, điền sẵn nơi cúng và câu nguyện gợi ý để bạn kiểm tra, sửa và in mang theo.

## Chọn chữ Hán cho tên riêng (mới ở v0.2)

Một âm tiếng Việt có thể ứng nhiều chữ Hán (ví dụ “Thanh” là 清 trong sạch / 青 xanh, tuổi trẻ / 誠 thành thật / 成 thành tựu). Khi tên hoặc địa danh có âm như vậy, phần mềm hiện panel **Chọn chữ Hán đúng** ở Bước 3: bấm chữ đúng nghĩa tên của bạn, bản sớ đổi ngay. Lựa chọn được **nhớ theo hồ sơ tín chủ** khi bạn bấm “Lưu hồ sơ tín chủ”, lần sau chọn hồ sơ là chữ đã chọn tự áp dụng.

Ngoài ra có mục **Từ điển cá nhân Việt → Hán tự**: tự thêm cặp âm → chữ Hán cho tên riêng, địa danh quê nhà; từ điển cá nhân được ưu tiên hơn từ điển tích hợp (đã mở rộng ở v0.2: hơn 580 âm họ/tên/địa danh, 140 cụm địa danh, 111 âm có danh sách chữ để chọn kèm nghĩa).

## Quản trị thư viện mẫu (mới ở v0.2)

Mục **Quản trị thư viện mẫu** ở cuối trang:

- **Sửa/thêm mẫu:** sửa từng đoạn 3 lớp (Hán tự/phiên âm/dịch nghĩa), thêm/bớt trường thông tin (biến viết dạng `{{ho_ten}}`), đặt trạng thái nháp/đã duyệt/chính thức, ghi nguồn mẫu và người duyệt. Mẫu mới tạo có sẵn khung trường và đoạn mẫu để sửa tiếp.
- **Mẫu gốc luôn an toàn:** sửa một mẫu tích hợp rồi lưu sẽ tạo **bản sao riêng của bạn** (gắn nhãn “Tự tạo” trong thư viện), không ghi đè mẫu gốc; chỉ xóa được mẫu tự tạo.
- **Xuất/nhập gói thư viện mẫu (JSON):** xuất các mẫu tự tạo thành một file để sao lưu hoặc chuyển sang máy khác; nhập gói vào máy khác sẽ gộp vào thư viện, giữ nguyên nguồn/người duyệt/trạng thái, mẫu trùng mã tích hợp thành bản sao riêng.

## Cách chuyển đổi Việt → Hán tự (không bịa chữ)

- Nội dung cố định của mẫu là các đoạn song ngữ định sẵn: Hán tự + phiên âm Hán Việt + dịch nghĩa.
- Họ tên, địa danh, số, ngày tháng, can chi, tuổi chuyển bằng từ điển tích hợp + chữ bạn đã chọn + từ điển cá nhân.
- Nguyện vọng: câu mẫu song ngữ định sẵn; phần nhập tự do chỉ hiện ở lớp tiếng Việt, lớp Hán đánh dấu “chờ bổ sung bản Hán” — phần mềm **không dịch máy văn sớ cổ**.
- Âm/chữ chưa có trong từ điển được **tô đỏ và liệt kê** trong bản xem trước; phần mềm tuyệt đối không đoán chữ.

## Trạng thái mẫu trong v0.6.0

- Thư viện nạp đủ **99 mẫu** theo danh mục: **20 tầng 1 + 61 tầng 2 + 18 tầng 3**, 10 nhóm sự kiện (Phật giáo 12, Gia tiên — dòng họ 13, Tang lễ 12, Cưới hỏi 8, Nhà cửa — đất đai 12, Làm ăn — kinh doanh 10, Sức khỏe — bình an 9, Lễ Tết — rằm/mùng một 10, Chúng sinh — cô hồn 6, Đền phủ — Thánh Mẫu — Thành hoàng 7).
- **Cả 99 mẫu dùng được trọn vẹn** (đã duyệt bởi Phùng (chủ phần mềm) ngày 2026-12-26, chưa nâng lên chính thức): 3 mẫu đầu (cầu an, cúng gia tiên, rằm — mùng một) và 17 mẫu bổ sung ở v0.4.5 (cầu siêu, giỗ, tạ mộ, an vị bát hương, cầu tự, cúng 49 ngày, thành hôn, động thổ, nhập trạch, Thổ công — Táo quân, khai trương, Thần tài, cúng xe mới, dâng sao giải hạn, giao thừa, tất niên, cúng chúng sinh). Cấu trúc/xưng hô tham khảo *Pháp Sự Khoa Nghi* (HT. Thích Huyền Quang), *Nghi Lễ Hàng Ngày* (Thư Viện Hoa Sen) và văn khấn cổ truyền đối chiếu trên web; nguồn từng mẫu ghi ngay trong phần mềm. **Chưa nâng lên văn sớ chính thức.** Mẫu đã duyệt bị khóa sửa trực tiếp; muốn sửa thì quản trị trả mẫu về nháp trong mục Duyệt mẫu, hoặc sửa thành bản sao riêng bằng trình sửa mẫu.

## Bản quyền (mới ở v0.3)

- **Dùng thử 30 ngày đầy đủ tính năng** từ lần chạy đầu (nâng cấp từ v0.1/v0.2 cũng tính từ lần chạy v0.3 đầu tiên). Hết hạn có **5 ngày ân hạn** vẫn viết sớ được kèm nhắc mua bản quyền; sau ân hạn phần mềm **khóa viết sớ mới** nhưng vẫn **xem/in lại lịch sử, xuất dữ liệu** bình thường — kích hoạt key mới là mở lại ngay, dữ liệu không mất.
- **Key gắn một máy tính:** mã máy (dạng `QDS-…`) hiện ở mục **Bản quyền** trong phần mềm, gửi mã này cho QuangDev khi mua. Kích hoạt offline bằng chuỗi key, file bản quyền hoặc mã QR. Gói: **3 tháng / 6 tháng / 1 năm / trọn đời**. Giá hiển thị hiện là **giá tạm** (100.000đ / 150.000đ / 200.000đ / 1.000.000đ), Phùng chốt giá bán chính thức sau và sửa được trong khu quản trị.
- Key bị thu hồi hoặc key của máy khác sẽ bị từ chối; chuyển key sang máy mới được **một lần** (key cũ bị thu hồi), liên hệ QuangDev để chuyển.
- Danh sách thu hồi nạp được từ file (offline) hoặc kiểm tra online qua URL cấu hình trong khu quản trị.

## Khu quản trị — mật khẩu admin (mới ở v0.3)

Mục **Khu quản trị** ở cuối trang, mở bằng mật khẩu admin. Tại đây Phùng: quản lý khách hàng, tạo key (chuỗi + file bản quyền + mã QR), thu hồi key, chuyển key sang máy mới một lần, xuất danh sách thu hồi ký số, đóng gói cập nhật mẫu ký số, cài đặt giá/liên hệ mua bản quyền/URL cập nhật. **Trình sửa mẫu cũng cần đăng nhập quản trị** kể từ v0.3.

> **Mật khẩu quản trị của bản thử được giấu trong tài liệu dưới dạng `***-*-20**`** — README/hướng dẫn không in mật khẩu thật ở bất kỳ đâu; người quản trị tự nhớ mật khẩu thật, không gửi qua chat.
>
> ⚠️ Đây là mật khẩu tạm của cặp khóa DEV. **Trước khi bán hoặc phát hành chính thức, bắt buộc tạo cặp khóa chính thức bằng mật khẩu thật của Phùng rồi build lại phần mềm** (xem mục “Đổi khóa trước khi bán” dưới đây). Ai biết mật khẩu DEV đều tạo được key cho bản DEV này, nên không bán/phát hành rộng rãi bản DEV này. Key và gói cập nhật ký bằng khóa DEV sẽ hết hiệu lực sau khi đổi khóa — đổi khóa trước lần bán đầu tiên.

### Đổi khóa trước khi bán

Trong thư mục mã nguồn, chạy:

```
go run ./cmd/keysetup -password '<mật khẩu admin thật, nên dài>' -label PRODUCTION
```

Lệnh này ghi đè `assets/public_key.txt` (khóa công khai ghim trong exe) và `assets/admin_key.enc.json` (khóa riêng mã hóa bằng mật khẩu admin). Sau đó build lại `QuangDevSo.exe`. Từ đó đăng nhập quản trị bằng mật khẩu thật; key/gói mẫu ký bằng khóa cũ không còn xác minh được.

## Cập nhật thư viện mẫu & thu hồi key — không cần máy chủ (v0.6.0)

- Mục **Cập nhật thư viện mẫu** hiện phiên bản thư viện hiện tại và lịch sử cập nhật.
- **Không cần máy chủ (cách chính ở v0.6.0):** người phát hành đóng gói file cập nhật mẫu / danh sách thu hồi ký số, gửi khách qua **file/USB/Zalo/email**; khách nhập file ở mục **Cập nhật mẫu & thu hồi key** là xong, không cần mạng.
- **URL cấu hình để sau:** ô URL cập nhật/thu hồi trong Cài đặt quản trị để sẵn — sau này có máy chủ thật, đưa file gói lên https, dán URL vào là khách bấm “Kiểm tra cập nhật ngay” / “Tải và nạp cập nhật online” được, không phải cài lại. Chưa cấu hình URL thì phần mềm báo rõ, không lỗi ngầm. Mã nguồn kèm **máy chủ mẫu `server/`** để triển khai sau khi Phùng chốt máy chủ.
- Gói cập nhật có **chữ ký số**: phần mềm kiểm tra chữ ký trước khi nạp, gói bị sửa/hỏng bị từ chối. Mẫu tự tạo của người dùng **không bị ghi đè**; trước khi cập nhật phần mềm tự sao lưu thư viện, bấm **“Khôi phục thư viện bản trước”** để rollback.
- **Quy trình phát hành mẫu mới cho Phùng:** duyệt mẫu (nguồn + người duyệt + trạng thái) trong trình sửa mẫu → khu quản trị → “Đóng gói cập nhật mẫu ký số” (nhập phiên bản thư viện mới, ví dụ 1.1.0; để trống danh sách mã = đóng gói toàn bộ mẫu tự tạo) → đưa file `quangdev-so-cap-nhat-mau-<phiên bản>.json` lên máy chủ cập nhật hoặc gửi khách nhập từ file/USB. Danh sách thu hồi cũng vậy: xuất file ký số rồi đưa lên URL thu hồi hoặc gửi file.


## Tính năng mới v0.6.0

- **Duyệt mẫu 99 mẫu:** mục **Duyệt mẫu sớ — nháp → đã duyệt → chính thức** (đăng nhập quản trị `***-*-20**`): duyệt từng mẫu hoặc duyệt các mẫu đã chọn, ghi tên người duyệt + ghi chú dị bản, chuyển chính thức, trả về nháp để mở khóa sửa. **Mẫu đã duyệt bị khóa sửa** để bản thầy duyệt không bị sửa lén. Xuất/nhập trạng thái duyệt JSON để sao lưu/chuyển máy.
- **Nhắc lịch lễ:** mục **Nhắc lịch lễ** tự nhắc mùng một, ngày rằm, ngày giỗ, lễ hội sắp tới (đặt nhắc trước mấy ngày, nút Mở mẫu sớ / Văn khấn / Đã biết, tắt lần này) và **nhắc thủ công** của gia đình (âm/dương lịch, lặp lại, mẫu sớ gợi ý, ghi chú).
- **Nhập sớ cũ:** mục **Nhập sớ cũ của gia đình thành mẫu riêng** — nhập file Word `.docx`/văn bản `.txt`/`.md`, dán văn bản, hoặc **ảnh chụp sớ cũ qua Gemini đọc ảnh** (cần Gemini API key của bạn), xem trước, sửa, lưu thành mẫu Tự tạo. Kết quả đọc ảnh phải đối chiếu bản giấy và duyệt trước khi dùng thật.
- **In ấn chuyên nghiệp:** **hồ sơ máy in** (khổ giấy, lề, độ lệch X/Y, chế độ chữ), **in trang thử căn lề**, **in nhiều bản/in hàng loạt** theo hồ sơ gia chủ với ngày cúng/nơi cúng chung và số bản mỗi hồ sơ.
- **Quản lý bán hàng (khu quản trị):** **sổ bán hàng** (khách, gói, ngày mua/hết hạn, số tiền thực thu), gợi ý từ key đã cấp, **phiếu thu**, **thống kê doanh thu**, xuất CSV, sao lưu sổ key JSON, **nhắc gia hạn** 30 ngày tới + đã quá hạn.
- **Đồng bộ nhiều máy — không cần máy chủ:** **gói mã hoá bằng mật khẩu đồng bộ** (ít nhất 6 ký tự, quên là không mở lại được) chuyển qua file/USB/Zalo/email hoặc **thư mục dùng chung** (gửi gói lên thư mục / lấy gói từ thư mục & gộp); **WebDAV tuỳ chọn sau** (mật khẩu WebDAV không được lưu).
- **Checklist phát hành chính thức:** file `RELEASE.md` — chốt tên chính thức, giá bán, mật khẩu quản trị thật qua kênh bảo mật, tạo khóa chính thức trước lần bán đầu, chứng thư ký số OV/EV, người duyệt nội dung, máy chủ cập nhật; tất cả chờ Phùng, chưa chốt thay.

## Giới hạn đã biết

- Phông Hán rút gọn (Noto Serif CJK TC, giấy phép SIL OFL) đã nhúng sẵn trong exe cho các chữ đang dùng trong mẫu/từ điển; chữ hiếm ngoài bộ rút gọn (tên riêng đặc biệt, mẫu tự thêm) sẽ dùng phông Hán sẵn trên máy (Microsoft JhengHei trên Windows).
- In giấy vàng chữ dọc và khổ giấy tùy chỉnh qua hộp thoại in của trình duyệt; chưa kiểm chứng trên máy in/giấy vàng thật. File Word đã kiểm chứng mở được bằng LibreOffice; chưa kiểm chứng trên Microsoft Word thật.
- Bản v0.6.0 vẫn dùng cặp khóa DEV + mật khẩu quản trị bản thử (giấu dạng `***-*-20**` trong tài liệu): phải đổi khóa chính thức trước khi bán theo checklist `RELEASE.md` (chốt tên/giá, khóa chính thức, ký số — chờ Phùng). Chưa có máy chủ cập nhật/thu hồi thật — cập nhật/thu hồi bằng file/USB không cần máy chủ đã sẵn sàng, URL cấu hình và máy chủ mẫu `server/` để triển khai sau.
- Cả 99 mẫu + 19 bài văn khấn đã duyệt bởi Phùng (chủ phần mềm) ngày 2026-12-26 kèm nguồn tham khảo, chưa nâng lên chính thức; cập nhật mẫu online chỉ phát hành mẫu đã duyệt.
