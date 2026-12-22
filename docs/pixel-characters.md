# Пиксельные персонажи

Персонажи для игр в стиле логотипа (`internal/site/static/logo.png`): грубый однобитный рисунок, два цвета, крупный пиксель. Рисунок делает нейросеть по референсу, точную сетку и цвета задаёт `scripts/pixel-character.sh`.

## 1. Файлы

| Файл | Персонаж |
|---|---|
| `internal/site/static/games/knowledge/burroughs-chan.png` | Берроуз-чан: шляпа, круглые очки, костюм |
| `internal/site/static/games/knowledge/captain-mission.png` | Капитан Миссион с лемуром на плече |
| `internal/site/static/games/knowledge/*-anims.png` | кадры анимаций, собираются из исходника |
| `art/knowledge-characters.px.js` | исходник анимаций для pxl |

Формат: PNG 128×128, рисунок `#69EE61`, тело и обводка в 2 пикселя `#050F04`, вокруг прозрачно, без полутонов. Непрозрачное тело нужно, чтобы персонажи перекрывали друг друга и фон. В репозитории лежит только исходный размер, увеличивает браузер. Имя — латиницей через дефис.

## 2. Генерация

1. Подготовить референсы (нужен ImageMagick 7):

   ```sh
   scripts/pixel-character.sh reference internal/site/static/logo.png /tmp/ref-logo.png
   scripts/pixel-character.sh reference internal/site/static/games/knowledge/captain-mission.png /tmp/ref-mission.png
   ```

2. Открыть новый чат в Gemini (Nano Banana), приложить оба файла и отправить промпт. В скобках — то, что меняется у каждого персонажа.

   ```text
   Draw an original character in crude 1-bit pixel art. The attached images are my own club's artwork; use them only as a guide for pixel size, colors and roughness.

   Style: a 128×128 pixel grid, enlarged, every pixel a big visible square block. Only two flat colors: #050F04 background and #69EE61 green. Rough hasty drawing: jagged stair-step lines, broken contours with gaps, ragged solid green blobs, a few stray pixels. Dark areas merge into the background. No smooth curves, no anti-aliasing.

   Character: a soft sewn plush doll of [WHO]. Huge wide rounded head, no neck, no nose, tiny body, stubby fingerless hands. [HAT OR HAIR]. Big uneven round eyes with tiny pupils, small crooked mouth. [MOOD]. [CLOTHES].

   Companion or prop: [ONE LARGE SIMPLE OBJECT, ITS POSITION AND SIZE].

   Pose: [HEAD DIRECTION, GAZE, HANDS].

   Composition: square, tight bust portrait, top of the head and shoulders cut off by the frame. Empty background except [ONE BACKGROUND DETAIL].

   New pose and new clothes, different from the attached images: [WHAT NOT TO COPY]. No text, no symmetry, no polished pixel art.
   ```

3. Скачать результат и перевести в формат игры:

   ```sh
   scripts/pixel-character.sh convert ~/Downloads/result.webp internal/site/static/games/knowledge/new-name.png
   ```

   Скрипт сам находит сетку рисунка, оставляет два цвета и ставит рисунок на холст 128×128 с прижимом к низу.

4. Вырезать персонажа из фона:

   ```sh
   scripts/pixel-character.sh cutout new-name.png new-name.png
   ```

   Скрипт закрывает разрывы контура, заливает тело тёмным, добавляет обводку и делает остальное прозрачным. Если фон протёк внутрь фигуры, увеличить замыкание: `GAP=5`.

5. Посмотреть результат рядом с остальными: читаются глаза и силуэт, поза не повторяет соседей.

### Правила промпта

- Поза, силуэт и запреты задаются явно. Без них модель копирует позу и одежду референса.
- Каждый персонаж — новый чат.
- Не писать `linocut`, `sticker`, `outline`: получается гладкая наклейка вместо грубого пикселя.
- Один спутник или предмет и одна деталь фона. Мелочи на такой сетке сливаются.
- Имена и слово `fumo` не использовать: персонаж описывается внешностью. Запрос с ними Gemini отклонял со ссылкой на авторские права.

### Если не получилось

| Проблема | Что сделать |
|---|---|
| Слишком аккуратно | Дописать: `Too clean. Break half of the outlines, make the edges ragged and the eyes uneven.` |
| Каша из деталей | Дописать: `Remove the background and small details. Make the face bigger and simpler.` |
| Не похоже на плюшевую игрушку | Дописать: `Make it a plush doll: much wider head, no neck, no nose, stubby fingerless hands.` |
| Отказ из-за авторских прав | Убрать имена, затем второй референс, затем оба |
| Скрипт не нашёл сетку | Задать вручную: `GRID=128 scripts/pixel-character.sh convert …` |
| Внутри фигуры дыры после `cutout` | `GAP=5 scripts/pixel-character.sh cutout …` |
| Линии рвутся или слипаются | `THRESHOLD=40%` добавляет зелёного, `THRESHOLD=60%` убирает |

## 3. Отрисовка

Увеличивать без сглаживания так, чтобы пиксель рисунка занимал целое число пикселей экрана. Уменьшать ниже 128 нельзя: пропадают глаза и тонкие линии.

HTML:

```html
<img class="character" src="/static/games/knowledge/captain-mission.png" width="256" height="256" alt="Капитан Миссион с лемуром на плече">
```

```css
.character {
    width: 256px;
    height: 256px;
    image-rendering: pixelated;
}
```

Canvas:

```js
ctx.imageSmoothingEnabled = false; // сбрасывается при изменении размера canvas
ctx.drawImage(image, Math.round(x), Math.round(y), 128 * scale, 128 * scale); // scale — целое
```

- Размер не задавать в процентах и `vw`: дробный масштаб делает пиксели разной ширины. В Mini App масштаб `--s` (CSS-пикселей на пиксель рисунка) считает JS: `k / devicePixelRatio`, где `k` — наибольшее целое, при котором рисунок помещается. Для блока с шириной в пикселях рисунка достаточно атрибута `data-pixel-scale`. Все размеры и сдвиги — `calc(var(--s) * Npx)` с целым `N`.
- Координаты целые. Повороты и плавное масштабирование ломают сетку.
- Перекраска в палитру сайта — как у логотипа: `mix-blend-mode: lighten` поверх `--color-accent`. Если персонажи перекрываются, режим задаётся общей группе с `isolation: isolate`.
- Статика кэшируется на сутки. При замене картинки под тем же именем версионировать URL (`?v=…`) или дать файлу новое имя.

## 4. Анимация

Исходник — `art/knowledge-characters.px.js`: оба рисунка сеткой символов и список поз для каждой анимации. Поза называет длительность кадра и только то, что меняется: сдвиг головы, тела, руки или лемура, глаза, брови, рот. Всё движется на целые пиксели.

| Анимация | Когда в игре |
|---|---|
| `idle` | всегда, кроме случаев ниже; по кругу |
| `talk` | говорящий, пока реплика печатается и звучит голос; по кругу |
| `wink` | говорящий, слово найдено; один раз |
| `camera` | говорящий, промах; один раз |

После правки собрать ленты кадров и таблицу длительностей в `game.js`:

```sh
scripts/character-anims.sh
```

- Рисунок в исходнике — копия PNG персонажа. Если PNG заменён, заменить и сетку.
- Итог нажатия виден 1,2 секунды, поэтому главный кадр реакции должен появиться в первые полсекунды.
- `wink` и `camera` начинаются без паузы: их запускает нажатие.
