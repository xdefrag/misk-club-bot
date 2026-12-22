#!/usr/bin/env python3
"""Собирает анимацию загрузки: лемур с логотипа курит.

    scripts/loader-lemur.py internal/site/static/base.css   # обновить картинку в CSS
    scripts/loader-lemur.py out.png                         # посмотреть ленту кадров

Лента из 16 кадров 50×42, один цвет на прозрачном фоне. Она встроена в CSS как data URI:
на медленной связи отдельный файл сам бы долго загружался. Только стандартная библиотека.
"""
import base64
import re
import struct
import sys
import zlib

WIDTH, HEIGHT = 50, 42
INK = (238, 8, 14)  # --color-accent

# Логотип, уменьшенный вдвое и очищенный от фона.
BODY = """




....................................#
...................................##
....................#.#.#.#.....###.##
....................#####..###.####.##
.................####.........####..##
...............##.......#.####.###..##
..............#.....#.###########...##
.............#.....#########....#...#
................###########......#.##
..............############........##
.............#####..######........##
..#########.####.....#####........#
..#########.###.......#####........#
..#...#####.###........####
..#........###.........##.###.....##
..##.......###.........##...###.####
...##.......##.........##....###.###
...##......###.........#.......#####
...###......##........##.......####
....#####..####......###.......###
............###.....###.........##
.............##########.........#
..............#########........##
..............########........##
................############.##
.............##...##########
...........####...#########..##
.........###..##..########..####
.......###....##..########.##..##
......###......##..######..#....##
.....###.......##..######.##...##
....###.........##.######.#...##
...###..........##.#####.##..##
...###...........##.####.#..##
..###.....##.....##.####.#.##
..###.....##......##.###.#.#
..###.....##......##.##.##.#
.###......##.......#.##.#.#
"""

# Рука с дымящейся сигаретой: «o» — тёмный зазор, отделяющий её от пиджака.
HAND = """
.oooooooo.
oo#####ooo
o##oo####o
o#oo#####o
o###oo###o
o#oo####oo
oo###o##o.
.oo##o##o.
..o##o##o.
.oo##o##o.
.o######oo
.o#oooo##o
o##oooo##o
o##oooo##o
o##oooo##o
o##oooo##o
o##oooo##o
"""
REST = (38, 29)
MOUTH = (34, 25)

# Кадр: рука (0 — внизу, 1 — на полпути, 2 — у рта), глаза, возраст выдоха.
FRAMES = [
    (0, "open", None), (0, "open", None), (0, "shut", None), (0, "open", None),
    (1, "open", None), (2, "half", None), (2, "shut", None), (2, "shut", None),
    (2, "half", None), (1, "open", None), (0, "open", 0), (0, "open", 1),
    (0, "open", 2), (0, "open", 3), (0, "open", 4), (0, "open", None),
]
EYES = ((19, 19), (30, 14))  # центр глаза: пиксель правее и ниже него
PUFFS = [
    [(34, 24), (35, 24), (35, 23)],
    [(35, 23), (36, 23), (37, 23), (36, 22), (37, 22), (36, 24), (38, 22)],
    [(37, 20), (38, 20), (39, 20), (37, 21), (38, 21), (39, 21), (40, 20), (38, 19), (39, 19), (38, 22)],
    [(39, 16), (41, 16), (40, 17), (42, 17), (39, 18), (41, 18), (40, 15), (38, 17)],
    [(41, 12), (43, 13), (40, 14), (42, 15)],
]


def render(index):
    pose, eyes, puff = FRAMES[index]
    px = [[0] * WIDTH for _ in range(HEIGHT)]

    def put(x, y, value=1):
        if 0 <= x < WIDTH and 0 <= y < HEIGHT:
            px[y][x] = value

    for y, row in enumerate(BODY[1:].rstrip("\n").split("\n")):
        for x, ch in enumerate(row):
            put(x, y, int(ch == "#"))
    for cx, cy in EYES:
        for dy in range(-2, 3):
            for dx in range(-2, 3):
                corner = abs(dx) == 2 and abs(dy) == 2
                pupil = dx in (0, 1) and dy in (-1, 0)
                if eyes == "open":
                    put(cx + dx, cy + dy, int(not corner and not pupil))
                elif eyes == "half":
                    put(cx + dx, cy + dy, int(not corner and dy >= 0 and not (pupil and dy == 0)))
                else:
                    put(cx + dx, cy + dy, int(dy == 1))
    hx = round(REST[0] + (MOUTH[0] - REST[0]) * pose / 2)
    hy = round(REST[1] + (MOUTH[1] - REST[1]) * pose / 2)
    for y, row in enumerate(HAND.strip("\n").split("\n")):
        for x, ch in enumerate(row):
            if ch != ".":
                put(hx + x, hy + y, int(ch == "#"))
    # Сигарета над пальцами и уголёк через просвет.
    for x in range(-3, 7):
        put(hx + x, hy - 1)
        put(hx + x, hy, 0)
    put(hx + 8, hy - 1)
    if pose == 2 and eyes == "shut":
        for x, y in ((8, -2), (9, -2), (9, -1)):
            put(hx + x, hy + y)
    # Струйка дыма: волна высотой 8 пикселей поднимается на пиксель за кадр.
    wave = (0, 1, 1, 2, 2, 1, 1, 0)
    for y in range(hy - 4, max(-1, hy - 22), -1):
        x = wave[(y + index) % 8]
        put(hx + 7 + x, y)
        if wave[(y + index + 1) % 8] != x:
            put(hx + 7 + wave[(y + index + 1) % 8], y)
    if puff is not None:
        for x, y in PUFFS[puff]:
            put(x, y)
    return px


def png():
    raw = bytearray()
    frames = [render(i) for i in range(len(FRAMES))]
    for y in range(HEIGHT):
        bits = "".join(str(c) for frame in frames for c in frame[y])
        raw.append(0)
        raw += int(bits, 2).to_bytes(len(bits) // 8, "big")

    def chunk(kind, data):
        body = kind + data
        return struct.pack(">I", len(data)) + body + struct.pack(">I", zlib.crc32(body))

    header = struct.pack(">IIBBBBB", WIDTH * len(FRAMES), HEIGHT, 1, 3, 0, 0, 0)
    return (b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", header) + chunk(b"PLTE", bytes(3) + bytes(INK))
            + chunk(b"tRNS", b"\x00") + chunk(b"IDAT", zlib.compress(bytes(raw), 9)) + chunk(b"IEND", b""))


def main():
    if len(sys.argv) != 2:
        sys.exit(__doc__)
    path = sys.argv[1]
    if not path.endswith(".css"):
        with open(path, "wb") as out:
            out.write(png())
        return
    with open(path, encoding="utf-8") as source:
        css = source.read()
    uri = "--loader: url(data:image/png;base64," + base64.b64encode(png()).decode() + ")"
    css, count = re.subn(r"--loader: url\([^)]*\)", lambda _: uri, css)
    if count != 1:
        sys.exit("в CSS нет переменной --loader")
    with open(path, "w", encoding="utf-8") as out:
        out.write(css)


if __name__ == "__main__":
    main()
