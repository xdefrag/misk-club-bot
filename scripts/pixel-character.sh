#!/usr/bin/env bash
# Переводит картинку из нейросети в двухцветный пиксельный PNG персонажа.
# Нужен ImageMagick 7. Описание: docs/pixel-characters.md
#
#   scripts/pixel-character.sh convert in.webp out.png   # персонаж на холсте 128×128
#   scripts/pixel-character.sh cutout in.png out.png     # прозрачный фон, тёмное тело и обводка
#   scripts/pixel-character.sh reference in.png out.png  # увеличение ×8 для референса
#
# GRID=128 задаёт сетку вручную, THRESHOLD=45% меняет порог, GAP=5 замыкает большие разрывы контура.
set -euo pipefail

BG='#050F04'
INK='#69EE61'
CANVAS=128
THRESHOLD="${THRESHOLD:-50%}"

if [ $# -ne 3 ]; then
  sed -n '2,9p' "$0" >&2
  exit 2
fi
mode=$1 in=$2 out=$3
[ -f "$in" ] || { echo "нет файла: $in" >&2; exit 1; }

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

case "$mode" in
reference)
  magick "$in" -filter point -resize 800% PNG24:"$out"
  ;;
convert)
  magick "$in" -alpha off -colorspace gray -auto-level -threshold "$THRESHOLD" "$tmp/bw.png"
  read -r w h < <(magick identify -format '%w %h\n' "$tmp/bw.png")
  [ "$w" -eq "$h" ] || { echo "нужна квадратная картинка, получено ${w}x${h}" >&2; exit 1; }

  grid="${GRID:-}"
  if [ -z "$grid" ]; then
    # Сетка — размер, при котором уменьшение и обратное увеличение меняют меньше всего пикселей.
    best=$((w * h))
    for n in $(seq 90 "$CANVAS"); do
      magick "$tmp/bw.png" -filter box -resize "${n}x${n}!" -threshold 50% \
        -filter point -resize "${w}x${h}!" "$tmp/rt.png"
      # compare возвращает 1, если картинки различаются; это ожидаемо.
      err=$(magick compare -metric AE "$tmp/bw.png" "$tmp/rt.png" null: 2>&1 || true)
      err=$(printf '%.0f' "${err%% *}")
      if [ "$err" -lt "$best" ]; then best=$err; grid=$n; fi
    done
    if [ $((best * 100)) -gt $((w * h * 2)) ]; then
      echo "чёткой сетки нет, беру ${CANVAS}: проверьте результат глазами" >&2
      grid=$CANVAS
    fi
  fi
  [ "$grid" -le "$CANVAS" ] || { echo "сетка $grid больше холста $CANVAS" >&2; exit 1; }

  # Рисунок прижат к низу: портрет должен обрезаться краем кадра.
  magick "$tmp/bw.png" -filter box -resize "${grid}x${grid}!" -threshold 50% \
    +level-colors "$BG,$INK" -background "$BG" -gravity south \
    -extent "${CANVAS}x${CANVAS}" -strip PNG24:"$out"
  echo "$out: сетка ${grid}×${grid}, холст ${CANVAS}×${CANVAS}"
  ;;
cutout)
  gap="${GAP:-3}"
  # Рисунок белым по чёрному, без соринок мельче 6 пикселей; снизу — «пол», чтобы тело было замкнуто.
  magick "$in" -background "$BG" -alpha remove -alpha off -fuzz 20% -fill white -opaque "$INK" \
    -fill black +opaque white -threshold 50% "$tmp/ink.png"
  magick "$tmp/ink.png" -define connected-components:area-threshold=6 \
    -define connected-components:mean-color=true -connected-components 8 -threshold 50% \
    -background black -gravity north -splice 0x16 -background white -gravity south -splice 0x16 \
    -bordercolor black -border 16x0 "$tmp/pad.png"
  # Замкнуть контур, залить всё снаружи; остаток — тело. Затем обводка в 2 пикселя.
  magick "$tmp/pad.png" -morphology Close "Disk:$gap" -threshold 50% -colorspace sRGB -type TrueColor \
    -fill red -draw 'color 0,0 floodfill' -fill white +opaque red -fill black -opaque red "$tmp/solid.png"
  magick "$tmp/solid.png" -morphology Open Disk:2 "$tmp/pad.png" -compose Lighten -composite \
    -fill black -draw "rectangle 0,$((CANVAS + 16)) 999,999" -morphology Dilate Square:2 -threshold 50% \
    -colorspace sRGB -type TrueColor "$tmp/body.png"
  # Дыры внутри тела тоже непрозрачны: прозрачно только то, до чего доходит заливка снаружи.
  magick "$tmp/body.png" -fill red -draw 'color 0,0 floodfill' -fill white +opaque red -fill black -opaque red \
    -crop "${CANVAS}x${CANVAS}+16+16" +repage -colorspace gray -threshold 50% "$tmp/alpha.png"
  magick "$tmp/ink.png" "$tmp/alpha.png" -compose Multiply -composite +level-colors "$BG,$INK" \
    "$tmp/alpha.png" -alpha off -compose CopyOpacity -composite -strip -define png:color-type=6 "$out"
  ;;
*)
  echo "неизвестная команда: $mode" >&2
  exit 2
  ;;
esac
