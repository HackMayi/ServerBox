"""Regenerate the shared WebView icon and Go resource on Windows x64."""
import os
from pathlib import Path
from struct import pack, unpack_from
import subprocess
from tempfile import TemporaryDirectory
import zlib

ROOT = Path(__file__).resolve().parent.parent
SIZES = (16, 20, 24, 28, 32, 36, 40, 48, 60, 64, 72, 80, 96, 128, 256)
ICO = ROOT / 'frontend/src/shared/assets/serverbox.ico'
SYSO = ROOT / 'icon_windows_amd64.syso'


def rounded(x, y, half_width, half_height, radius):
    dx = max(abs(x) - half_width + radius, 0)
    dy = max(abs(y) - half_height + radius, 0)
    return dx*dx + dy*dy <= radius*radius


def pixel(x, y, small):
    if not rounded(x-16, y-16, 16, 16, 7):
        return (0, 0, 0, 0)
    if rounded(x-16, y-12, 12, 8, 3.5):
        # Mirror one diagonal stroke about the prompt's centre line.
        dy = abs(y-12)
        along = min(4, max(0, (x-14-dy) / -2))
        if (x-14+along)**2 + (dy-along)**2 <= (2 if small else 1.75)**2:
            return (255, 255, 255, 255)
        if rounded(x-21, y-15, 3, 1 if small else 1.5, 1):
            return (77, 255, 214, 255)
        return (8, 19 + int(y), 53 + int(y), 255)
    if rounded(x-16, y-25, 12, 3, 2.5):
        if (x-9)**2 + (y-25)**2 <= (1.65 if small else 1.5)**2:
            return (0, 125, 123, 255)
        # Merge the vents into one slot below 32 px.
        if small and rounded(x-21, y-25, 3, 1, 1):
            return (13, 48, 102, 255)
        if not small and any(rounded(x-c, y-25, .85, 1.5, .8) for c in (18, 21, 24)):
            return (13, 48, 102, 255)
        return (232, 249, 255, 255)
    t = (x + y * 2) / 96
    return (int(20 + 24*t), int(201 - 147*t), int(255 - 45*t), 255)


def chunk(tag, data):
    return pack('>I', len(data)) + tag + data + pack('>I', zlib.crc32(tag + data))


def png(size):
    scale = 8 if size < 32 else 4
    small = size < 32
    step = 32 / (size * scale)
    rows = bytearray()
    for y in range(size):
        rows.append(0)
        for x in range(size):
            samples = [pixel((x*scale + i + .5)*step, (y*scale + j + .5)*step, small)
                       for i in range(scale) for j in range(scale)]
            opaque = [p for p in samples if p[3]]
            if not opaque:
                rows.extend(bytes(4))
                continue
            rows.extend(sum(channel) // len(opaque) for channel in list(zip(*opaque))[:3])
            rows.append(round(255 * len(opaque) / len(samples)))
    header = pack('>IIBBBBB', size, size, 8, 6, 0, 0, 0)
    return (b'\x89PNG\r\n\x1a\n' + chunk(b'IHDR', header)
            + chunk(b'IDAT', zlib.compress(rows, 9)) + chunk(b'IEND', b''))


def build():
    sdk = Path(os.environ['ProgramFiles(x86)']) / 'Windows Kits/10/bin'
    rc = max(sdk.glob('10.*/x64/rc.exe'), key=lambda p: tuple(map(int, p.parts[-3].split('.'))))
    cvtres = Path(os.environ['WINDIR']) / 'Microsoft.NET/Framework64/v4.0.30319/cvtres.exe'
    directory = bytearray(pack('<HHH', 0, 1, len(SIZES)))
    images = bytearray()
    for size in SIZES:
        image = png(size)
        offset = 6 + 16 * len(SIZES) + len(images)
        directory.extend(pack('<BBBBHHII', size % 256, size % 256, 0, 0, 1, 32, len(image), offset))
        images.extend(image)
    with TemporaryDirectory() as tmp:
        work = Path(tmp)
        (work / 'serverbox.ico').write_bytes(directory + images)
        # Wails v2 loads the window icon from group 3.
        (work / 'icon.rc').write_text('3 ICON "serverbox.ico"\n', encoding='ascii')
        subprocess.run([rc, '/nologo', 'icon.rc'], cwd=work, check=True)
        subprocess.run([cvtres, '/nologo', '/machine:x64', '/out:icon.obj', 'icon.res'], cwd=work, check=True)
        obj = bytearray((work / 'icon.obj').read_bytes())
        # Go rejects cvtres's absolute compiler ID. Mark it IMAGE_SYM_DEBUG
        # to skip it without changing the symbol indices used by relocations.
        symbols = int.from_bytes(obj[8:12], 'little')
        if obj[symbols:symbols+8] == b'@comp.id':
            obj[symbols+12:symbols+14] = pack('<h', -2)
        # cvtres embeds the temporary directory and local SDK paths in CodeView.
        # Clear only the discardable debug payload, preserving all COFF offsets.
        obj[4:8] = bytes(4)  # COFF timestamp
        sections, = unpack_from('<H', obj, 2)
        for header in range(20, 20 + 40 * sections, 40):
            if obj[header:header+8] == b'.debug$S':
                length, offset = unpack_from('<II', obj, header + 16)
                obj[offset:offset+length] = bytes(length)
        for target, data in ((ICO, directory + images), (SYSO, obj)):
            if not target.exists() or target.read_bytes() != data:
                target.write_bytes(data)


if __name__ == '__main__':
    build()
