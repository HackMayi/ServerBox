"""Regenerate the shared WebView icon and Go resource on Windows x64."""
import os
from pathlib import Path
from struct import pack
import subprocess
from tempfile import TemporaryDirectory
import zlib

ROOT = Path(__file__).resolve().parent.parent
SIZES = (16, 20, 24, 32, 40, 48, 64, 128, 256)


def pixel(x, y):
    # Rounded blue chassis, three rack units and cyan status lights on a 32-unit grid.
    if max(abs(x - 16) - 9, 0)**2 + max(abs(y - 16) - 9, 0)**2 > 49:
        return (0, 0, 0, 0)
    dy = min(abs(y - row) for row in (8, 16, 24))
    if max(abs(x - 16) - 9, 0)**2 + max(dy - 1, 0)**2 <= 4:
        if (x - 9)**2 + dy**2 < 2.56:
            return (0, 156, 205, 255)
        if 18 <= x < 24 and dy < 1:
            return (36, 90, 185, 255)
        return (241, 250, 255, 255)
    t = (x + y * 2) / 96
    return (int(28 - 12*t), int(163 - 107*t), int(255 - 79*t), 255)


def chunk(tag, data):
    return pack('>I', len(data)) + tag + data + pack('>I', zlib.crc32(tag + data))


def png(size):
    scale = 4
    step = 32 / (size * scale)
    rows = bytearray()
    for y in range(size):
        rows.append(0)
        for x in range(size):
            samples = [pixel((x*scale + i + .5)*step, (y*scale + j + .5)*step)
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
        (ROOT / 'frontend/src/shared/assets/serverbox.ico').write_bytes(directory + images)
        (ROOT / 'icon_windows_amd64.syso').write_bytes(obj)


if __name__ == '__main__':
    build()
