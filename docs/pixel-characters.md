# Пиксельные персонажи и персоны

Персонажи для игр в стиле логотипа (`internal/site/static/logo.png`): грубый однобитный рисунок, два цвета, крупный пиксель. Рисунок делает нейросеть по референсу, точную сетку и цвета задаёт `scripts/pixel-character.sh`.

## 1. Файлы

Встроенная персона — каталог `internal/persona/builtin/<slug>/`. Slug — имя каталога, `^[a-z][a-z0-9-]*$`; в файлах его нет, и он постоянный, потому что на него ссылается база.

| Файл | Что внутри |
|---|---|
| `internal/persona/builtin/burroughs/still.png`, `anims.png`, `persona.json`, `clips.json` | Берроуз-чан: шляпа, круглые очки, костюм |
| `internal/persona/builtin/mission/still.png`, `anims.png`, `persona.json`, `clips.json` | Капитан Миссион с лемуром на плече |
| `internal/persona/builtin/lemur/still.png`, `anims.png`, `persona.json`, `clips.json` | Лемур заставки медленной загрузки: 16 кадров 50×42 |
| `internal/persona/builtin/infant-jesus/still.png`, `anims.png`, `persona.json`, `clips.json` | Младенец Иисус, праздничная пасхалка: 22 кадра 256×256 |
| `art/knowledge-characters.px.js` | исходник анимаций Берроуза и Миссиона для pxl |
| `art/holiday-characters.px.js` | исходник праздничных персонажей для pxl |

- `persona.json` задаёт `frame` (`{"w": 128, "h": 128}`), необязательные `eyes` (`{"x": 62, "y": 52}` — середина глаз по горизонтали и верх полосы глаз высотой 32 пикселя) и `voice` (`{"type": "sawtooth", "pitch": 92, "spread": 0.08, "duration": 0.055, "volume": 0.32, "shift": 0.85, "q": 3}`; тип — `sine`, `square`, `sawtooth` или `triangle`).
- `clips.json` — карта клипов `{"idle": {"from": 0, "ms": [700, 260]}, ...}`: с какого кадра ленты начинается клип и длительности кадров. Клип `idle` обязателен; для игры с диалогом нужны ещё `talk`, `wink`, `camera`.
- `still.png` — ровно один кадр персонажа; `anims.png` — лента кадров, размеры кратны кадру.
- Имя и описание пользователю лежат в шаблонах `persona.<slug>.name` и `persona.<slug>.alt`; в файле персоны текстов нет.

Формат PNG для персонажей игр: 128×128, рисунок `#69EE61`, тело и обводка в 2 пикселя `#050F04`, вокруг прозрачно, без полутонов. Непрозрачное тело нужно, чтобы персонажи перекрывали друг друга и фон. В репозитории лежит только исходный размер, увеличивает браузер. Имя — латиницей через дефис.

Сайт отдаёт `still.png` и `anims.png` по `/static/personas/{slug}/{file}` с тем же кэшированием, что `/static/*`; `site.New` готовит версионированные адреса с `?v=<хэш>`.

## 2. Генерация

1. Подготовить референсы (нужен ImageMagick 7):

   ```sh
   scripts/pixel-character.sh reference internal/site/static/logo.png /tmp/ref-logo.png
   scripts/pixel-character.sh reference internal/persona/builtin/mission/still.png /tmp/ref-mission.png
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
   mkdir -p internal/persona/builtin/new-name
   scripts/pixel-character.sh convert ~/Downloads/result.webp internal/persona/builtin/new-name/still.png
   ```

   Скрипт сам находит сетку рисунка, оставляет два цвета и ставит рисунок на холст 128×128 с прижимом к низу.

4. Вырезать персонажа из фона:

   ```sh
   scripts/pixel-character.sh cutout internal/persona/builtin/new-name/still.png internal/persona/builtin/new-name/still.png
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
<img class="character" src="/static/personas/mission/still.png?v=…" width="256" height="256" alt="Капитан Миссион с лемуром на плече">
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
- Статика кэшируется на сутки. Картинки персон отдаются по версионированному адресу `?v=<хэш>`; при замене файла меняется и адрес.

## 4. Анимация

Исходник — `art/knowledge-characters.px.js`: оба рисунка сеткой символов и список поз для каждой анимации. Поза называет длительность кадра и только то, что меняется: сдвиг головы, тела, руки или лемура, глаза, брови, рот. Всё движется на целые пиксели.

| Анимация | Когда в игре |
|---|---|
| `idle` | всегда, кроме случаев ниже; по кругу |
| `talk` | говорящий, пока реплика печатается и звучит голос; по кругу |
| `wink` | говорящий, слово найдено; один раз |
| `camera` | говорящий, промах; один раз |

После правки собрать ленты кадров и клипы встроенных персонажей:

```sh
scripts/character-anims.sh
```

Скрипт пишет `anims.png` и `clips.json` в `internal/persona/builtin/burroughs`, `mission` и `infant-jesus`. У персонажей игры `still.png` остаётся отдельным файлом, у праздничных его тоже пишет скрипт. Повторный запуск не меняет файлы в git.

- Рисунок в исходнике — копия PNG персонажа. Если `still.png` заменён, заменить и сетку.
- Итог нажатия виден 1,2 секунды, поэтому главный кадр реакции должен появиться в первые полсекунды.
- `wink` и `camera` начинаются без паузы: их запускает нажатие.
- Младенец Иисус нарисован акцентом сайта `#EE080E` вместо `#69EE61` и собран из слоёв: нимб, тело, голова, кисть, рукав; лицо и нимб рисует код. Поза задаёт сдвиг кисти (рукав идёт за ней вполовину), кивок и глаза. Клип `idle` — благословение крестом: вверх, вниз, затем для зрителя справа налево.
- Лемур заставки собирается отдельно: `scripts/loader-lemur.py internal/persona/builtin/lemur` пишет `anims.png` и `still.png`; его `clips.json` — один клип `idle` из 16 кадров по 150 мс (цикл 2,4 с).

## 5. Как добавить персону

1. Создать `internal/persona/builtin/<slug>/` со slug из строчных латинских букв, цифр и дефиса (`^[a-z][a-z0-9-]*$`).
2. Положить `persona.json`: `frame` с положительными размерами; для игры с диалогом кадр 128×128 и обязательны `eyes`; `voice` необязателен, но без него персона молчит. Для остальных страниц достаточно кадра своего размера (например, лемур 50×42 без `eyes` и `voice`).
3. Приготовить `still.png` ровно в один кадр и `anims.png` с числом ячеек, кратным кадру.
4. Описать в `clips.json` анимации. `idle` обязателен; `from >= 0`, длительности больше нуля, клип не выходит за число ячеек ленты. Персона для игры с диалогом должна иметь `idle`, `talk`, `wink` и `camera` — это проверяет `persona.CheckActor`.
5. Добавить тексты `persona.<slug>.name` и `persona.<slug>.alt` миграцией (`INSERT` в `template` и `template_version`) и обновить ожидаемое число шаблонов в `TestSeedSettingsAndTemplates` (сейчас 378).
6. Для персонажа из pxl добавить рисунок и позы в `art/knowledge-characters.px.js` и в список `scripts/character-anims.sh`, затем пересобрать. Проверить каталог: `go test ./internal/persona`.

### Праздничная пасхалка на другие даты

Календарь — список `seasons` в `internal/site/seasonal.go`. Чтобы добавить пасхалку:

1. Добавить персону по шагам выше: рисунок — в `art/holiday-characters.px.js`, slug — в список `HOLIDAY` скрипта `scripts/character-anims.sh`. Достаточно клипа `idle`. Ширина кадра — не больше 256: на телефоне рисунок стоит в масштабе 1, на экране шире 900 px — в масштабе 2.
2. Добавить в `seasons` строку со slug, первым и последним днём. Обе даты входят в период, год не указывается, период может переходить через Новый год. Если периоды пересекаются, показывается первый в списке.

## 6. Как заменить персону в уровне

Состав уровня задаётся необязательным полем `cast` в файле содержания игры:

```json
"cast": {"left": "mission", "right": "burroughs"}
```

Пропущенная роль получает значение по умолчанию: `left` — `burroughs`, `right` — `mission`. В `cast` допустимы только `left` и `right`; персона должна быть в каталоге и проходить `CheckActor`, иначе импорт завершается ошибкой с названием уровня и роли. Одна персона в двух ролях разрешена.

Реплика указывает роль в поле `speaker`: `left` или `right`. Старые значения `burroughs` и `mission` остаются псевдонимами `left` и `right`, поэтому файл без `cast` импортируется без правок. Повторный импорт `misk games import <файл>` одной транзакцией заменяет реплики и состав, не трогая попытки и очки. Клиент игры получает `cast` уровня и словарь `personas` в ответе списка уровней и строит сцену, голос, подпись и полосу глаз по ролям `left`/`right`.
