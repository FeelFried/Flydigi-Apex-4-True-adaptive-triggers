#!/usr/bin/env python3
"""Из original.ico делает app.ico со всеми размерами и ../icon_windows_amd64.syso, который go build подхватывает сам."""
import io, os, struct
from PIL import Image
os.chdir(os.path.dirname(os.path.abspath(__file__)))
SIZES = [16, 20, 24, 32, 40, 48, 64, 128, 256]
src = Image.open('original.ico').convert('RGBA')
l, t, r, b = src.getchannel('A').point(lambda a: 255 if a > 8 else 0).getbbox()
side = max(r - l, b - t); x, y = (l + r - side) // 2, (t + b - side) // 2
tight = src.crop((x, y, x + side, y + side))  # мелкие размеры без пустых полей, чтобы геймпад читался

def picture(n):
    im = src if n == 256 else tight.resize((n, n), Image.LANCZOS)
    if n == 256:
        f = io.BytesIO(); im.save(f, 'PNG'); return f.getvalue()
    px = im.transpose(Image.FLIP_TOP_BOTTOM)
    q, g, b_, a = px.split()
    mask = b''
    for row in range(n):
        bits = ''.join('0' if px.getpixel((c, row))[3] else '1' for c in range(n))
        bits += '0' * (-n % 32); mask += int(bits, 2).to_bytes(len(bits) // 8, 'big')
    return struct.pack('<IiiHHIIiiII', 40, n, 2 * n, 1, 32, 0, 0, 0, 0, 0, 0) + Image.merge('RGBA', (b_, g, q, a)).tobytes() + mask

pics = [picture(n) for n in SIZES]
off, head, body = 6 + 16 * len(pics), struct.pack('<HHH', 0, 1, len(pics)), b''
group = head
for i, (n, p) in enumerate(zip(SIZES, pics)):
    e = struct.pack('<BBBBHHI', n % 256, n % 256, 0, 0, 1, 32, len(p))
    head += e + struct.pack('<I', off + len(body)); group += e + struct.pack('<H', i + 1); body += p
open('app.ico', 'wb').write(head + body)

# Раздел .rsrc: тип → номер → язык → данные. 3 — картинки, 14 — группа с номером 1.
tree = [(3, [(i + 1, p) for i, p in enumerate(pics)]), (14, [(1, group)])]
n = sum(len(v) for _, v in tree)
dirs = 16 + 8 * len(tree) + sum(16 + 8 * len(v) for _, v in tree) + 24 * n
D = lambda k: struct.pack('<IIHHHH', 0, 0, 0, 0, 0, k)
top, mid, low, desc, data, rel = D(len(tree)), b'', b'', b'', b'', []
m0, l0 = 16 + 8 * len(tree), dirs - 24 * n
k = 0
for typ, items in tree:
    top += struct.pack('<II', typ, 0x80000000 | (m0 + len(mid))); mid += D(len(items))
    for name, d in items:
        mid += struct.pack('<II', name, 0x80000000 | (l0 + 24 * k)); low += D(1) + struct.pack('<II', 0x409, dirs + 16 * k)
        rel.append(dirs + 16 * k); desc += struct.pack('<IIII', dirs + 16 * n + len(data), len(d), 0, 0)
        data += d + b'\0' * (-len(d) % 8); k += 1
raw = top + mid + low + desc + data
relocs = b''.join(struct.pack('<IIH', a, 0, 3) for a in rel)  # ADDR32NB
pr = 60 + len(raw); ps = pr + len(relocs)
out = struct.pack('<HHIIIHH', 0x8664, 1, 0, ps, 1, 0, 0)
out += struct.pack('<8sIIIIIIHHI', b'.rsrc', 0, 0, len(raw), 60, pr, 0, len(rel), 0, 0x40000040)
out += raw + relocs + struct.pack('<8sIhHBB', b'.rsrc', 0, 1, 0, 3, 0) + struct.pack('<I', 4)
open('../icon_windows_amd64.syso', 'wb').write(out)
