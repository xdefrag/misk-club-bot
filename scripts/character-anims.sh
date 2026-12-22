#!/usr/bin/env bash
# Собирает анимации встроенных персонажей из art/knowledge-characters.px.js:
# пишет anims.png и clips.json в каталог персоны.
# Нужны Node ≥ 22.18, pxl и ImageMagick 7. Описание: docs/pixel-characters.md
#
#   scripts/character-anims.sh          # PXL=<путь к pxl.js>, если он лежит не в ~/.claude/skills
set -euo pipefail
cd "$(dirname "$0")/.."

PXL="${PXL:-$HOME/.claude/skills/pxl-pixel-art/bin/pxl.js}"
PERSONAS=internal/persona/builtin
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

node "$PXL" build art/knowledge-characters.px.js --out "$tmp" --no-preview
for id in burroughs mission; do
  # Прозрачные пиксели одного цвета, палитра и без метаданных: файл не меняется от сборки к сборке.
  magick "$tmp/${id}_anims.png" -background '#050F04' -alpha background -strip \
    -define png:exclude-chunks=date,time PNG8:"$PERSONAS/$id/anims.png"
done

node - "$tmp" "$PERSONAS" <<'JS'
const fs = require("fs");
const path = require("path");
const [dir, root] = process.argv.slice(2);
for (const id of ["burroughs", "mission"]) {
  const sheet = JSON.parse(fs.readFileSync(`${dir}/${id}_anims.json`));
  const frames = Object.values(sheet.frames);
  const columns = sheet.meta.size.w / 128;
  frames.forEach(({frame}, i) => {
    if (frame.x !== (i % columns) * 128 || frame.y !== Math.floor(i / columns) * 128) {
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
