#!/usr/bin/env bash
# Собирает анимации персонажей игры из art/knowledge-characters.px.js:
# ленты кадров в static/games/knowledge и таблицу кадров между метками ANIMS в game.js.
# Нужны Node ≥ 22.18, pxl и ImageMagick 7. Описание: docs/pixel-characters.md
#
#   scripts/character-anims.sh          # PXL=<путь к pxl.js>, если он лежит не в ~/.claude/skills
set -euo pipefail
cd "$(dirname "$0")/.."

PXL="${PXL:-$HOME/.claude/skills/pxl-pixel-art/bin/pxl.js}"
SITE=internal/site/static
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

node "$PXL" build art/knowledge-characters.px.js --out "$tmp" --no-preview
for pair in burroughs:burroughs-chan mission:captain-mission; do
  # Прозрачные пиксели одного цвета, палитра и без метаданных: файл не меняется от сборки к сборке.
  magick "$tmp/${pair%%:*}_anims.png" -background '#050F04' -alpha background -strip \
    -define png:exclude-chunks=date,time PNG8:"$SITE/games/knowledge/${pair##*:}-anims.png"
done

node - "$tmp" "$SITE/game.js" <<'JS'
const fs = require("fs");
const [dir, target] = process.argv.slice(2);
const rows = ["burroughs", "mission"].map((id) => {
  const sheet = JSON.parse(fs.readFileSync(`${dir}/${id}_anims.json`));
  const frames = Object.values(sheet.frames);
  const columns = sheet.meta.size.w / 128;
  frames.forEach(({frame}, i) => {
    if (frame.x !== (i % columns) * 128 || frame.y !== Math.floor(i / columns) * 128) {
      throw new Error(`${id}: кадр ${i} не на своём месте в ленте`);
    }
  });
  const clips = sheet.meta.frameTags.map((tag) =>
    `            ${tag.name.slice(id.length + 1)}: {from: ${tag.from}, ms: [${frames.slice(tag.from, tag.to + 1).map((f) => f.duration).join(", ")}]}`);
  return `        ${id}: {\n${clips.join(",\n")}\n        }`;
});
const js = fs.readFileSync(target, "utf8");
const block = /(\/\/ ANIMS:начало[^\n]*\n)[\s\S]*?( *\/\/ ANIMS:конец)/;
if (!block.test(js)) throw new Error("в game.js нет меток ANIMS");
fs.writeFileSync(target, js.replace(block, (_, start, end) => `${start}    var ANIMS = {\n${rows.join(",\n")}\n    };\n${end}`));
JS
