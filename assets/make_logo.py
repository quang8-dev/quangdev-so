#!/usr/bin/env python3
"""Tạo logo QuangDev Sớ: hình một ngôi chùa cổ (mái cong nhiều tầng).

Vẽ bằng hình khối (Pillow) ở độ phân giải cao rồi thu nhỏ, tông đỏ trầm /
vàng đồng trên nền giấy kem, dạng biểu tượng sắc nét đọc được ở cỡ icon nhỏ.
Xuất:
  - assets/logo.png                  (1024x1024, dùng trong giao diện + favicon)
  - assets/quangdev-so.ico           (16/24/32/48/64/128/256)
  - resource_windows_amd64.syso      (nhúng icon vào exe Windows, thư mục gốc)
  - ~/workspace/your_files/quangdev-so-logo-chua-co.png (ảnh xem trước cho Phùng)

Chạy: python3 assets/make_logo.py   (cần Pillow)
"""
import io
import struct
from pathlib import Path

from PIL import Image, ImageDraw

ROOT = Path(__file__).resolve().parent.parent
ASSETS = ROOT / "assets"
SIZES = [16, 24, 32, 48, 64, 128, 256]
SS = 4  # supersampling
S = 1024 * SS

RED = (123, 30, 30, 255)
RED_DARK = (92, 20, 20, 255)
RED_SOFT = (156, 43, 43, 255)
GOLD = (201, 162, 39, 255)
GOLD_LIGHT = (232, 197, 92, 255)
CREAM = (253, 246, 227, 255)
PAPER = (255, 250, 240, 255)
BROWN = (74, 44, 26, 255)
INK = (43, 33, 24, 255)


def P(x, y):
    return (x * SS, y * SS)


def roof(d, cx, y_top, half_w, h, fill, outline):
    """Mái chùa cong: đỉnh giữa cao, hai đầu mái hếch lên."""
    pts = []
    # mép trên của mái: cong từ đầu trái hếch lên -> đỉnh -> đầu phải hếch lên
    import math
    for i in range(41):
        t = i / 40.0            # 0..1 trái -> phải
        x = cx - half_w + 2 * half_w * t
        # parabol ngược: giữa cao nhất, hai đầu thấp nhưng hếch ở cực đầu
        yy = y_top + h * (2 * t - 1) ** 2
        edge = max(0.0, (abs(2 * t - 1) - 0.80) / 0.20)
        yy -= h * 0.85 * edge ** 2  # đầu mái cong vút lên, vuốt mềm
        pts.append(P(x, yy))
    # mép dưới: cong nhẹ ngược lại
    for i in range(40, -1, -1):
        t = i / 40.0
        x = cx - half_w + 2 * half_w * t
        yy = y_top + h * 1.55 - h * 0.45 * (1 - (2 * t - 1) ** 2)
        pts.append(P(x, yy))
    d.polygon(pts, fill=fill, outline=outline, width=7 * SS)
    # đường gờ mái (ridge) vàng
    d.line([P(cx - half_w * 0.34, y_top + 4), P(cx + half_w * 0.34, y_top + 4)],
           fill=GOLD_LIGHT, width=10 * SS)


def tier(d, cx, y_roof, half_w, roof_h, wall_w, wall_h):
    """Một tầng chùa: mái + tường kem + cột đỏ + cửa vòm."""
    y_wall = y_roof + roof_h * 1.35
    # tường
    d.rectangle([P(cx - wall_w, y_wall), P(cx + wall_w, y_wall + wall_h)],
                fill=PAPER, outline=BROWN, width=6 * SS)
    # cột hai bên
    for sx in (-1, 1):
        x = cx + sx * (wall_w - 16)
        d.rectangle([P(x - 13, y_wall), P(x + 13, y_wall + wall_h)], fill=RED)
    # cửa vòm giữa
    dw, dh = wall_w * 0.42, wall_h * 0.86
    d.pieslice([P(cx - dw, y_wall + wall_h - dh - dw), P(cx + dw, y_wall + wall_h - dh + dw)],
               180, 360, fill=RED_DARK)
    d.rectangle([P(cx - dw, y_wall + wall_h - dh), P(cx + dw, y_wall + wall_h)],
                fill=RED_DARK)
    d.line([P(cx, y_wall + wall_h - dh - dw * 0.4), P(cx, y_wall + wall_h)],
           fill=GOLD, width=5 * SS)
    # mái vẽ sau để che mép trên tường
    roof(d, cx, y_roof, half_w, roof_h, RED_DARK, GOLD)
    return y_wall + wall_h


def draw_logo() -> Image.Image:
    img = Image.new("RGBA", (S, S), (0, 0, 0, 0))
    d = ImageDraw.Draw(img)

    # Nền: ô bo góc đỏ trầm, viền vàng đồng + vòng kem mảnh bên trong
    d.rounded_rectangle([P(24, 24), P(1000, 1000)], 150 * SS, fill=RED,
                        outline=GOLD, width=14 * SS)
    d.rounded_rectangle([P(58, 58), P(966, 966)], 122 * SS, outline=(232, 197, 92, 160),
                        width=5 * SS)

    cx = 512
    # Mặt trăng/tròn sáng sau tháp chùa
    d.ellipse([P(cx - 250, 120), P(cx + 250, 620)], fill=(250, 231, 184, 255))
    d.ellipse([P(cx - 250, 120), P(cx + 250, 620)], outline=GOLD, width=6 * SS)

    # Chóp tháp (bảo tháp nhỏ + kim)
    d.polygon([P(cx, 92), P(cx - 26, 168), P(cx + 26, 168)], fill=GOLD, outline=BROWN, width=5 * SS)
    d.ellipse([P(cx - 20, 158), P(cx + 20, 198)], fill=GOLD_LIGHT, outline=BROWN, width=5 * SS)
    d.rectangle([P(cx - 9, 196), P(cx + 9, 232)], fill=BROWN)

    # Ba tầng chùa, tầng trên nhỏ -> tầng dưới lớn
    y = tier(d, cx, 228, 215, 62, 128, 104)     # tầng 3 (trên cùng)
    y = tier(d, cx, y - 6, 300, 72, 185, 118)   # tầng 2
    y = tier(d, cx, y - 6, 392, 84, 252, 138)   # tầng 1 (dưới cùng)

    # Bậc thềm / nền đá
    d.polygon([P(cx - 330, y + 6), P(cx + 330, y + 6), P(cx + 372, y + 58), P(cx - 372, y + 58)],
              fill=GOLD, outline=BROWN, width=6 * SS)
    d.rectangle([P(cx - 400, y + 58), P(cx + 400, y + 96)], fill=RED_DARK,
                outline=GOLD, width=5 * SS)

    # Đèn lồng hai bên hiên tầng dưới
    for sx in (-1, 1):
        lx, ly = cx + sx * 330, y - 150
        d.line([P(lx, ly - 46), P(lx, ly - 18)], fill=GOLD, width=6 * SS)
        d.ellipse([P(lx - 34, ly - 20), P(lx + 34, ly + 52)], fill=GOLD_LIGHT,
                  outline=RED_DARK, width=6 * SS)
        d.line([P(lx, ly + 52), P(lx, ly + 82)], fill=GOLD, width=6 * SS)

    # Mây cách điệu hai bên
    for sx, my in ((-1, 300), (1, 380)):
        mx = cx + sx * 360
        for dx, r in ((-52, 34), (0, 46), (52, 34)):
            d.ellipse([P(mx + dx - r, my - r * 0.62), P(mx + dx + r, my + r * 0.62)],
                      fill=(253, 246, 227, 210))

    return img.resize((1024, 1024), Image.LANCZOS)


def ico_bytes(img: Image.Image) -> bytes:
    buf = io.BytesIO()
    img.save(buf, format="ICO", sizes=[(s, s) for s in SIZES])
    return buf.getvalue()


def parse_ico(data: bytes):
    _, _, count = struct.unpack_from("<HHH", data, 0)
    out = []
    for i in range(count):
        entry = data[6 + i * 16: 6 + (i + 1) * 16]
        size, offset = struct.unpack_from("<II", entry, 8)
        out.append((entry, data[offset:offset + size]))
    return out


def make_syso(ico: bytes) -> bytes:
    """COFF amd64 chứa .rsrc (RT_ICON + RT_GROUP_ICON) cho Go linker nhúng
    icon vào exe Windows — cùng kỹ thuật assets/make_icon.py của QuangDev Lab."""
    icons = parse_ico(ico)
    n = len(icons)
    RT_ICON, RT_GROUP, LANG = 3, 14, 0x0409
    root_off = 0
    icon_dir_off = root_off + 16 + 2 * 8
    icon_lang_offs = []
    off = icon_dir_off + 16 + n * 8
    for _ in range(n):
        icon_lang_offs.append(off)
        off += 16 + 8
    group_dir_off = off
    group_lang_off = group_dir_off + 16 + 8
    data_entry_off = group_lang_off + 16 + 8
    blob_off = data_entry_off + (n + 1) * 16
    blobs, cur = [], blob_off
    for _, img in icons:
        blobs.append((cur, img))
        cur += (len(img) + 7) & ~7
    group = struct.pack("<HHH", 0, 1, n)
    for i, (entry, img) in enumerate(icons):
        group += entry[:12] + struct.pack("<H", i + 1)
    group_off = cur
    cur += (len(group) + 7) & ~7
    section_size = cur
    sec = bytearray(section_size)
    relocs = []

    def put_dir(offset, entries):
        struct.pack_into("<IIHHHH", sec, offset, 0, 0, 0, 0, 0, len(entries))
        for i, (name, target, is_dir) in enumerate(entries):
            struct.pack_into("<II", sec, offset + 16 + i * 8,
                             name, target | (0x80000000 if is_dir else 0))

    def put_data_entry(index, blob_offset, size):
        eoff = data_entry_off + index * 16
        struct.pack_into("<IIII", sec, eoff, blob_offset, size, 0, 0)
        relocs.append(eoff)

    put_dir(root_off, [(RT_ICON, icon_dir_off, True), (RT_GROUP, group_dir_off, True)])
    put_dir(icon_dir_off, [(i + 1, icon_lang_offs[i], True) for i in range(n)])
    for i in range(n):
        put_dir(icon_lang_offs[i], [(LANG, data_entry_off + i * 16, False)])
        put_data_entry(i, blobs[i][0], len(blobs[i][1]))
        sec[blobs[i][0]:blobs[i][0] + len(blobs[i][1])] = blobs[i][1]
    put_dir(group_dir_off, [(1, group_lang_off, True)])
    put_dir(group_lang_off, [(LANG, data_entry_off + n * 16, False)])
    put_data_entry(n, group_off, len(group))
    sec[group_off:group_off + len(group)] = group

    nrel = len(relocs)
    raw_ptr = 20 + 40
    rel_ptr = raw_ptr + section_size
    sym_ptr = rel_ptr + nrel * 10
    header = struct.pack("<HHIIIHH", 0x8664, 1, 0, sym_ptr, 2, 0, 0)
    section = struct.pack("<8sIIIIIIHHI", b".rsrc\x00\x00\x00", 0, 0, section_size,
                          raw_ptr, rel_ptr, 0, nrel, 0, 0x40000040)
    rel = b"".join(struct.pack("<IIH", r, 0, 0x0003) for r in relocs)
    symbol = struct.pack("<8sIhHBB", b".rsrc\x00\x00\x00", 0, 1, 0, 3, 1)
    aux = struct.pack("<IHHIHHI", section_size, nrel, 0, 0, 0, 0, 0)[:18].ljust(18, b"\x00")
    strtab = struct.pack("<I", 4)
    return header + section + bytes(sec) + rel + symbol + aux + strtab


def main():
    logo = draw_logo()
    logo.save(ASSETS / "logo.png")
    preview = Path.home() / "workspace" / "your_files" / "quangdev-so-logo-chua-co.png"
    preview.parent.mkdir(parents=True, exist_ok=True)
    logo.save(preview)
    ico = ico_bytes(logo)
    (ASSETS / "quangdev-so.ico").write_bytes(ico)
    syso = make_syso(ico)
    (ROOT / "resource_windows_amd64.syso").write_bytes(syso)
    print(f"Đã tạo logo chùa cổ 1024x1024, ico {len(ico)} byte, syso {len(syso)} byte")
    print("Xem trước:", preview)


if __name__ == "__main__":
    main()
