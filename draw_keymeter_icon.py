from pathlib import Path
import struct

from PIL import Image, ImageDraw

image = Image.new("RGBA", (256, 256))
draw = ImageDraw.Draw(image)
draw.rounded_rectangle((8, 8, 248, 248), radius=59, fill="#122437", outline="#53E8CE", width=12)
draw.rounded_rectangle((36, 66, 220, 192), radius=24, fill="#53E8CE")
for y in (84, 121):
    for x in (55, 96, 137, 178):
        draw.rounded_rectangle((x, y, x + 24, y + 23), radius=4, fill="#122437")
draw.rounded_rectangle((75, 155, 181, 176), radius=6, fill="#122437")
root = Path(__file__).parent
icon = root / "assets" / "KeyMeter.ico"
image.save(icon, sizes=[(n, n) for n in (16, 20, 24, 32, 40, 48, 64, 128, 256)])

# Put the ICO images in RT_ICON and their directory in RT_GROUP_ICON.
ico = icon.read_bytes()
count = struct.unpack_from("<H", ico, 4)[0]
group = bytearray(ico[:6])
images = {}
for i in range(count):
    entry = ico[6 + 16 * i:22 + 16 * i]
    length, offset = struct.unpack_from("<II", entry, 8)
    images[i + 1] = {0: ico[offset:offset + length]}
    group += entry[:12] + struct.pack("<H", i + 1)

resources = bytearray()
leaves = []


def directory(tree):
    start = len(resources)
    resources.extend(struct.pack("<IIHHHH", 0, 0, 0, 0, 0, len(tree)))
    entries = len(resources)
    resources.extend(bytes(len(tree) * 8))
    for i, (key, value) in enumerate(sorted(tree.items())):
        if isinstance(value, dict):
            child = directory(value) | 0x80000000
        else:
            child = len(resources)
            leaves.append((child, value))
            resources.extend(bytes(16))
        struct.pack_into("<II", resources, entries + 8 * i, key, child)
    return start


directory({3: images, 14: {101: {0: bytes(group)}}})
relocations = bytearray()
for field, payload in leaves:
    resources.extend(bytes((-len(resources)) % 4))
    struct.pack_into("<II", resources, field, len(resources), len(payload))
    resources.extend(payload)
    relocations.extend(struct.pack("<IIH", field, 0, 3))  # AMD64 ADDR32NB

# A single relocatable COFF section lets the Go linker embed the resources.
raw_offset = 60
reloc_offset = raw_offset + len(resources)
symbol_offset = reloc_offset + len(relocations)
header = struct.pack("<HHIIIHH", 0x8664, 1, 0, symbol_offset, 1, 0, 0)
section = struct.pack("<8sIIIIIIHHI", b".rsrc", 0, 0, len(resources),
                      raw_offset, reloc_offset, 0, len(leaves), 0, 0x40300040)
symbol = struct.pack("<8sIhHBB", b".rsrc", 0, 1, 0, 3, 0)
(root / "cmd" / "keymeter" / "keymeter_windows_amd64.syso").write_bytes(
    header + section + resources + relocations + symbol + struct.pack("<I", 4)
)
