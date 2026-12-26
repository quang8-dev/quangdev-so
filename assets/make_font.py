#!/usr/bin/env python3
"""Tạo phông Hán rút gọn nhúng trong exe: assets/han-subset.woff2.

Lấy các chữ Hán đang dùng trong dữ liệu mẫu/từ điển/câu nguyện/mã nguồn,
cắt từ Noto Serif CJK TC (phông mã nguồn mở, giấy phép SIL OFL 1.1) thành
WOFF2 nhỏ để máy nào cũng hiển thị Hán tự giống nhau, không phụ thuộc phông
cài sẵn. Chữ ngoài bộ rút gọn (tên riêng hiếm, mẫu người dùng tự thêm) sẽ
tự rơi về phông hệ thống nhờ font-family dự phòng trong giao diện.

Chạy: python3 assets/make_font.py   (cần fonttools + brotli, phông Noto CJK)
"""
import re
from pathlib import Path

from fontTools import subset
from fontTools.ttLib import TTCollection

ROOT = Path(__file__).resolve().parent.parent
TTC = "/usr/share/fonts/opentype/noto/NotoSerifCJK-Regular.ttc"
TC_INDEX = 3  # Noto Serif CJK TC trong file .ttc

chars = set("。，、；：「」『』（）·—…0123456789")
for path in list((ROOT / "data").glob("*.json")) + [ROOT / "main.go", ROOT / "docx.go"]:
    text = path.read_text(encoding="utf-8")
    chars.update(c for c in text if "\u4e00" <= c <= "\u9fff")

font = TTCollection(TTC).fonts[TC_INDEX]
opts = subset.Options(flavor="woff2", layout_features="*", name_IDs="*",
                      notdef_outline=True, recalc_bounds=True)
ss = subset.Subsetter(options=opts)
ss.populate(text="".join(sorted(chars)))
ss.subset(font)
out = ROOT / "assets" / "han-subset.woff2"
font.save(out)
print(f"Đã tạo {out.name}: {len(chars)} ký tự, {out.stat().st_size} byte")
