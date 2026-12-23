#!/usr/bin/env bash
# Собирает анимации встроенных персонажей из art/*.px.js: пишет anims.png и clips.json
# в каталог персоны, а праздничным персонажам — ещё и still.png.
# Нужны Node ≥ 22.18, pxl и ImageMagick 7. Описание: docs/pixel-characters.md
#
#   scripts/character-anims.sh          # PXL=<путь к pxl.js>, если он лежит не в ~/.claude/skills
set -euo pipefail
cd "$(dirname "$0")/.."

PXL="${PXL:-$HOME/.claude/skills/pxl-pixel-art/bin/pxl.js}"
PERSONAS=internal/persona/builtin
GAME=(burroughs mission)
HOLIDAY=(infant-jesus)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

# Прозрачные пиксели одного цвета, палитра и без метаданных: файл не меняется от сборки к сборке.
pack() {
  magick "$1" -background '#050F04' -alpha background -strip \
    -define png:exclude-chunks=date,time PNG8:"$2"
}

node "$PXL" build art/knowledge-characters.px.js --out "$tmp" --no-preview
node "$PXL" build art/holiday-characters.px.js --out "$tmp" --no-preview
for id in "${GAME[@]}" "${HOLIDAY[@]}"; do
  pack "$tmp/${id}_anims.png" "$PERSONAS/$id/anims.png"
done
for id in "${HOLIDAY[@]}"; do
  pack "$tmp/sprites/$id.png" "$PERSONAS/$id/still.png"
done

node - "$tmp" "$PERSONAS" "${GAME[@]}" "${HOLIDAY[@]}" <<'JS'
const fs = require("fs");
const path = require("path");
const [dir, root, ...ids] = process.argv.slice(2);
for (const id of ids) {
  const sheet = JSON.parse(fs.readFileSync(`${dir}/${id}_anims.json`));
  const size = JSON.parse(fs.readFileSync(path.join(root, id, "persona.json"))).frame;
  const frames = Object.values(sheet.frames);
  const columns = sheet.meta.size.w / size.w;
  frames.forEach(({frame}, i) => {
    if (frame.x !== (i % columns) * size.w || frame.y !== Math.floor(i / columns) * size.h) {
      throw new Error(`${id}: кадр ${i} не на своём месте в ленте`);
    }
  });
  const clips = {};
  for (const tag of sheet.meta.frameTags) {
    clips[tag.name.slice(id.length + 1)] = {
      from: tag.from,
      ms: frames.slice(tag.from, tag.to + 1).map((f) => f.duration),
    };
  }
  const rows = Object.entries(clips).map(([name, clip]) =>
    `    ${JSON.stringify(name)}: {"from": ${clip.from}, "ms": [${clip.ms.join(", ")}]}`);
  fs.writeFileSync(path.join(root, id, "clips.json"), `{\n${rows.join(",\n")}\n}\n`);
}
JS
