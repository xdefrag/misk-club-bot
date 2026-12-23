// Праздничные персонажи сайта в pxl: исходные рисунки и анимации.
//   scripts/character-anims.sh
//
// Рисунок — сетка: g — линия, k — тело и обводка, . — прозрачно (docs/pixel-characters.md).
// Младенец Иисус собран из слоёв: нимб, тело, голова, кисть, рукав. Каждый слой — сетка
// и её левый верхний угол на холсте 256×256; лицо и нимб рисует код.

// Линия — акцент сайта (--color-accent), как у лемура заставки: на странице нет зелёного.
pal({ k: "#050F04", g: "#ee080e" })

const BODY_AT = [18, 153]
const BODY = `
.........................................................................................................................................kkkkkkkkkkk
...................................................................................................................kkkkkkkkkkkkkkkkkkkkkkkkkgkkkkkkkkk
.............................................................................................kkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkggkkkkkkkkkkkkkk
.................................................................................kkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkggkkkkgkkkkkkkkk
...............................................................................kkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkgkkggkkkkgggkkkkkkkkk
............................................................................kkkkgggkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkggkkkkkkggkkkkggggggkkkkkkk
..........................................................................kkkkggggkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkgggkkkkkkggkkkkkkggggggkkkkkk
.......................................................................kkkkkkggggkkkkggkgkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkgggggkkkkkgggkkkkkkkgkkggggkkkkkk
.....................................................................kkkkkkggggkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkggggggkkkkkgggkkkkggkkgkkkggggkkkkk
..................................................................kkkkkkkggggkkkkkkkkkkgkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkggggggkkkkkggkgkkkgkggkkggggkgggkgkkkk
................................................................kkkkkkkggggkkkkkggkkkkkggkkkkkkkkkgkkkkkkkkkkkkkkkkkkkkkkgggggggkkkkkkgkkgkkkgkggggkgkggkkggggkkkk
..............................................................kkkkkkkggggkkkkkkgkkkkkkggkgkkkkkkkkkkkkkkkgkkkkgkkkkkkkkkgggggggkkkkkkggkkgkkkkgkkgggkgkkggkkgggkkkk
.............................................................kkkkkgggggkkkkkkggkkggkkkkggkgkkkkkkkgkkkkkkkkkkkkkkkkkkkggggggggkkkkkggggkkgkkgkkggkgggggkkgggkkgkkgggk
...........................................................kkkkggggggkkgkkkggkkgggkkkkkgggggkkkkkkgkkkgkkkkkgkkkkkkkkggggggggkkkkkggggkkgkkkgkgkgggggggggkggggkgkkkggg
..........................................................kkkkgggggkkggkkggkkkkgkkggkkkkgggggkkkkkkkgkgkkkgkkkkkkggggggggggkkkkkgggggkkggkkgggkggggkkgggggkkkggggkkkggg
.........................................................kkkggggkkkgggkkggkkgggkggkgggkkkgggggggkkkkkkgggkkkkkgggggggggggkkkkkkgggggkgggkkkgkggggggggkkgggggkkkgggggkkggg
.......................................................kkkgggkgkkggggkgggkkggkkggkgkgggkkkgggggggggkkkkkkggggggggggggggkkkkkkgggggkkgggkkkgggggggggggggkgkgggggkkgggggkkgggg
......................................................kkggggkkgggggkkgggkgggkgggkgggggggkkkgggggggggkkkkkkkggggggggggkkkkkkgggggkkkgggkkgggggggggggggggggggggggggggggggkgggg.............k
.....................................................kkggggkkgggggkkgggkggkkgggkkggggkgggkkkggggggggggggkkkkkkgkggggkkkkkggggggkkggggkkggggggggggggggggggggggggggggggkgkggggk..........kkkk
.....................................................kkgggggkkggggggggggggggggkgggggkggggggkkkgggggggggggggkkkkkkkgkkkgggggggkkgggggkkggggggggggggggggggggggggggggggkgkgggggkk.......gggkkkk
......................................................kggggkkkggggggggggggggggggggggggggggggkkkkgggggggggggggkkkkkkkgggggggkkkgggkgkkgggggggggggggggggggggggggggggggkgkggggkkk.......ggggkkkk
......................................................kkkgggkkkggggggggggggggggggggggggggggggggkkkkggggggggggggkkkkkgggggkgggggkkkgggggggggggggggggggggggggggggggkgggkgggggkkk.....kkggggkkkk
......................................................kkkggggkkkggggggggggggggggggggggggggggggggggkkkgggggggggggkkkgggggkgggggkkggggggggggggggggggggggggggggggggggkggkggggkkkk....kkkggggkkkkk
.......................................................kkkgggkkkggggggggggggggggggggggggggggggggggggkkkkkkkgggggkkkggggkkggkkgkgggggggggggggggggggggkggggggggggkkgggkkgggkkkkkk..kkkkggggkkkkkk
.......................................................kkkgggggkkkkkkkkgggggggggggggggggggggggggggggggkggkkkkgggkkkgkgkkggkkkkgggggggggggggggggggggggggggggggkkkkkkkggggkkkkkkkkkkkkkggggkkkkkkk
.......................................................kkkkggggggggggggkggggggggggggggggggggggggggggggggggggkkkgkkkkkkggggggggggggggggggggggggggggggggggggggkgggggggggggkkkkkkkkgkkkkggggkkkkgkkk
.......................................................kkkkggggggggkggggkgggggggggggggggggggggggggggggggggggggggkkkkkkgggggggggggggggggggggggggggggggggggggkkggggggggggkkkkkkkkkggggggggggggggkk
........................................................kkkkggggggggggggggggkgggggggggggggggggggggggggggggkggggkkkkkkgggkkgggggggggggggggggggggggggggggggggkkgggggggkkkkkgkkkkkkggggggggggggggkk
........................................................kkkkkkkkkkkkkgggkgggkggggggggggggggggggggggggggggkkggkkkkkkkkkkkkkkggggggggggggggggggggggggggggggggkkgggkkkkkkkkkkgkkkkkggggggggggggggk
.......................................................ggkkkkkkkkkkkkkggkggkkggggggggggggggggggggggggggkkkkggkkkkkkggkkkkkkkgggggggggggggggggggggggggggggggkkgggkkkkkkkgkkggkkkkgkkkkggggkkkkgk
......................................................gg.kgkkkkkkkkkkgggkgggggggggkkggggggggggggggggggkkggggkkkkkkkkkkkkkkgkkkggggggggggggggggggggggkggggggkgggkkkkkkgkggkggkkkkkkkkkggggkkkkk
.....................................................gg..gkggkkkkkkkkgggkgggggggggkkggggggggggggggggggkggggkkkkkkkkkkkkkkkgggkkgggggggggggggggggkgggkggggggkgggkkkkkgggkggkggkkkkkkkkggggkkkkk
........................................................gkkgkgkkkkkkkgggkkggggkkgggkgggggggggggggggggkkggkkkgggkkkkkkggggkkgggkkgggggggggggggggkkggggkkgggkggggkkkgkkgggkggkkkkkkkkkkggggkkkk
....................................................gg.gkkkkgkggkkkkkkgggkkkkkkgggkkgggggggggggggggkgkggkkkgggggggggggggkkkkgggkgggggggggggggggkgggggkkkkkgggggkkkkggkgggkggkkkkkkkkkggggkkkk
.....................................................gkkkkggkggkgggkkkgggggkgggggggkggggggggggggggkkggggkkkkkkkkkggkkkkkkkkkggggkgggggggggggggkkggggggggggggggkkkkgkggkgggkggggkkkkkkggggkkkkkk
....................................................kkgkkgkkgggggggkkkggggggggggggggkgggkkgggggggkkggggkkkggkkkkkggkkkkkkgkgkgggggggggggggggggkggggggggggggggkkkkkggkggkggggggggkkkkgggggkkkkkkk
...................................................kkkkkgkkggggggggkkkgggggggggggggggkgggkgggggggggggkkkggggkkkkkgggkkkkggggkkkggggkggggggggggkggggggkkgggggkkkkkggggkggkgggkkkkkkkkkkkkkkkkkkkkkk
................................................kkkkkkkkkgggggggggggkkkgggkkkkkkkggggkggggggggkkggggggkkggggkkkkkgggkkkggggkkkkgggggkkggggggggkkggggkkkggggkkkkkkggggggggkkkkkkkkkkkggggggkkkkkkkkkk
............................................kkkkkkkkkkkkggggggkggggggkkkkkkkkkkkkggggkggggggkkggggggkkkkkkkggggggggggkggggkkkkkkkgggggkkgggggkkkgggkkkkkkkkkkkggggggggggggkkkkkkkkkggggggggggkkkkkkkk
.......................................kkkkkkkkkkkkkkkkkgkgggkgggkgggkkkkkkkkkkkkgggggkkggkkkggggggkkkkkkkkkgggggggggggggkkkkgkkkkggggggkkkgkkkgggkkkgkkkkkkgggggggggggggkkkkkkgkgkkggggkkgkggggkkkkkkk
..................................kkkkkkkkkkkkkkkkkkkkkkkkgkkggggggggggkkggggkkkkkgggggkkkkgggggggkkkkkkkkkkkkkgggkkkgkkkkkkkggkkkkgggggggkkkgggggkkkkgggggkggggggggggggkkkkkgggggkkgggggkgggggggkkkkkkk
..............................kkkkkkkkkkkkkkkkkkkkkkkkkkkkkggkkkggkkkggggkgggggkkkkggggggggggggggkkkkgkkkkkkkkkkkkkkkkkkkkkkkkgggkkkkggggggggggggkkkgggggggggggggggggggkkkkggggggggkgggggkggggkggggkkkkkkk
.........................kkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkgggggkkkggggkkkkkggggkkkkgggggggggggkkkkgggkkkkkkkggkkkkkkkkkkkkkkkkgggkkkkkgggggggggkkkkggggggggggggggggggkkkggggggggggkgggggkkggggkkgggkkkkkkk
......................kkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkggggggkkkkggggggggkkkkgggggggggkkkkkgggkkkkkkkkgkkggkkkgkkkkgkkkkggggkkkkkkggggggkkkkggggggggggggggggggkkkgggggggggggkgggggkgggkggkkggkkkkkkk
......................kkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkggggggggggggggkkkggggkkkkkkkkggggkkkkkkkkgkkggkkggkgkkgkkkkkggggkkkkkkkkkkkkkkggggggggggggggggggkkkkggggggggggggkggggkkgggkggkkggkkkkkk
.....................kkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkggkgggggggggggggggggggkgkkkkkgkkkkkkkgggggkkkkkkkggkkggkkggkgkkggkkkkkgggkkkkkkkkkkkkkggkgggggggggggggggkkkkgggggggggggggkggggkkggggkgkkkggkkkkkk
.....................kkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkgggggggggggggggggggggkkggkkkkkkkkkkgggggkkkkkgkkggkgggkkggkgkgggkkkkkggggkkkkkkkkkkkkggkkggkgggkkggggggkkkggggggggggggggkggggkkgggggkgkkgggkkkkk
.....................kkgkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkgggggggggggggggggggkkkggkkkkkkkkkggggkkkkkkgkgggkgggkkggkgkkggkkkkkkggggkkkkkkgkkkkkggkkggkgggkkkgggkkkkggkgggggggggggkggggkgggggggkgkkggkkkkk
....................kkkgkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkgkkgggggggggggggggggkkkggggggkkkkkgggggkkkkkgkggggkgggggggkgkkggkkkkkkgggggkkkkggkkkkkggggkggkggkgkgggkkkgggkgggggggggggkggggkkggggkkkkkgkggkkkk
....................kkggkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkggkkkkgggggggkkkggkkkgggggggkkkkggggggkkkkkkggkgggkggggkggkgkkggkgkkkkkgggggkkkkkkkkkkkkgggkgggggkgkggkkkggkggggggggggggkggggkkggggkkkkkkkggkkkkk
...................kkggkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkgkkkkkkkkkkkkgggkkkgggggggkkkkkgggggkkkkkkggggggkgggggkggkgkkggkgkkkkkkgggggkkkkggggkkkkgggkgggggkkkkkkggggggggggggggggkggggkkgkgggkkkkkkggkkkkk
...................kkggkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkgkkkkkkkkkkkgggkkkkgggggggkkkkkgggggkkkkkkggkggggkgggggkggkgkggggkgkkkkkggggggkkkgggggkkkkkgkkgggggkkkkkgkkgggggggggggggkggggkkggkkkkkkkkkggkkkkk
...................kggkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkggggkkkkkkkkkkkkkgggggggkkkkgkgggggkkkkkkkgkgggggkgggggkggkkgggggkgkkkkkkggggggkkkggggggkkkkgkkgggggkkkkgkkkkggggggggggkkggggkkgkkkkkkkkkgkkkkkkk
..................kkggkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkgggggkkkkkkkkkkgggggggkkkggkkggggggkkkkkkggkgggggkgggggkggkkggggggggkkkkkgggggggkkkgggggggkkkgkkgggggkkggggkkkkkkkkkkkkkkggggkkkkkkkkkkkkkkggkkkkk
..................kgggkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkggggggkkkkkkkkgggkkkkkgggkkggggggkkkkkkkgkggggggkgggggkggkgggggggggkkkkkkgggggggkkkgggggggggggkkggggkkgggggggggkkkkkkkkkgggggggggggggkkkggggkkkkk
..................kggkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkggggggkkkkkkkkkkkkkgggkkkggggggkkkkkgkkkkggggggkgggggkggkggggggggggkgkkkkggggggggkkggggggggggggkkgkkkggggggggggggggggggggggggggkkkkkkkgggggkkkkk
.................kgggkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkggggggkkkkkkkkkggggkkkgggggggkkkkkkgkkggggggggkgggggkggkggggggggkgkkkkkkkggggggggkkkgggggggggggkkkkkkkggggggggggggggggggkkkkgggkkkkgggggggkkkkk
.................kgggkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkgggggggkkkkgggggkkkkgggggggkkkkkggkkkggggggggkgggggkggkggggggggkkgkkkkkkgggggggggkkgkggggggggggkkkkkkggggggggggggggggggggggggggggggggggggkkkkkk
................kggggkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkgggggggkkkkkkkkkkggggggggkkkkkkkkkgkkgggggggkgggggkggkggggggggkkgkgkkkkkgggggggggkkkkkgggggggggkkkkgkkkkggggggggggggggggggggggggggkkkkkkkkkkkk
................kggggkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkgggggggggggkkkgggggggggkkkkkkggkkgkkgggggggkgggggkggkggggggggkkkkkkkkkkkgggggggggkkkkkgggggggkkkkkggkkkkkkkkkggggggggggggggkkkkkkkkkkgkkkkkkk
................gggggkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkggggggggggggggggggggggkkkkkkkgkgkgkkgggggggkgggggkggkggggggggkgkkggkkkkkkgggggggggkkkkkkkkkgggkkkkgggggggkkkkkkkkkkkkkkkkkkkkkkkkkkkggkkkkkkk
...............kggggkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkgggggggggggggggggggkkkkkkgkkkggkkkkggggggggggggkggkgggggggkkgkkkgkkkkkkkggggggggggggkkkkkkkkkkkkgkgkgggggggggggggggkkkkkkgggkkkgkkggkkkkkkkk
...............kggggkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkggggggggggggggggkkkkkkkgkgkggkkgkkggggggggggggkggggggggggkkkkgkkggkkkkkkggggggggggggkkkkkkkkkkkggkgkgggggggggggggkkkkkggkgkkkkkgggkkkggkkkk
...............gggggkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkgggggggggggggkkkkkkkgkgkgggkggkkkgggggggggggkgggggggggkkgkgggkkggkkkkkkgggggggggggggggggggkkkgggkgkgkgggggggggkkkgkkkkgkkgggkkggkkkgggkkk
..............kgggggkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkggggggggggkkkkkkkgkgkgggggggkkggggggggggggkgggggggggkgkkggggkkgkkkkkkkggggggggggggggggkgkkkkgggkgkkgggkkkkggkkggggkggkkggggkgkkkggggkkk
..............gggggkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkggkkgggggkkkkkkkkkgkgkgkggggggkkgkggggggggggkggggggggkkgkggggggkkkkkkkkkkgggggggggggggggggkkkkggkkkgkgkkkgkkkgkkggggkkgkkggggkkkkgggggkkkk
.............kgggggkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkgkgkggggggggggkgkgggggggggggggggggggkggkgggggggkkkkkkkkkkggggggggggggkkkkkkkkkgkkkkgkgkggggkkkkggggkkkkkggggkkkgggggkkkkk
.............kgggggkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkgkkkgkkkkkkggkgkgkgggggggggkggggggggggggggggggggkkgkkggggggggkkkkkkkkkkgggggggggggggkkkkkkkkkggkkggkggggkkkkgggggkkkkggggkkkgggggkkkkk
.............ggggggkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkggkkkgkggggggggggkkgkgggggggggggggggggkggkgggggggggkkkkkkkkkkkkggkkkkkggggkkkkkkkkggggkkkkggggkkkkgggggkkkkgggggkkggggkkkkkk
............kggggggkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkgkkkkkkkkkkkkkkkkkkkkkggkgggkgggggggkgkgggggggggggggggggkggkgggggggggkkkkkkkkkkkkkkkkkkkggkkkkkkkkkkggggkkkkggggkkkkgggggkkkkgggggkkgggkkkkkkkk
............kgggggkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkgkkggkgggkggggggggkkgkgggggggggggggggkkgkggggggggggkkkggkkgkkkkkkkkkkkkkkkkkkkkkkkggggkkkkgggggkkkgggggkkkkgggggkkggkkkkkkkkk
............ggggggkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkggkkkkkkgggkgggkkgggggggggkkgkgggggggggggggkkgkkggggggggggkkkggkkgkkgkkgkkkkkkkkkkkkkkkkkggggkkkkgggggkkkgggggkkkkgggggkkggkkkkkkkkk
...........kggggggkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkgkkkkkkkggkgggkggggggggggggkgkkggggggggggggkggkgggggggggggkkkgggkkkkgkkgkkkkkkkkkkkkkkkkkggggkkkkgggggkkkggggggkkkgggggkkkkkkgkkkkkk
...........kggggggkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkgkkggkkkgkkkgkgggkgggggggggggggkgggggggggggggggkggkgggggggggggkkkkggkgkkkkkkkkkkkkkkkkkkgkkkkkgggkkkkgggggkkkggggggkkkgggggkkkkkggkkkkkkk
..........kkggggggkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkgkkggkkgkkkgkgggkgggggggggggggggkgkggggggggggggkgkggggggggggggkkkgggkggkkkkkkkkkkkkkkkkgkgkkkkggggkkkgggggkkkggggggkkgggggkkkkkggggkkkkkk
..........kgggggggkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkgkkgkkkkkgggkgggggggggggggggggkgkggggggggggkgggggggggggggggkkkgggkgggkkkkkkkkgkkkkgkgggkkkkgggggkkggggggkkggggggkkgggggkkkkkkgggkkkkkk
..........kgggggggkkkgkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkgkkgkkkkgggkggggggggggggggggggkggkggggggggkggkgggggggggggggkkkgggkgggkkkkkkkkkkkkgkkkggkkkkgggggkkggggggkkgggggkkggggggkkkgkkgggkkkkkk
.........kgggggggkkkkggkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkgkggkkkkggkgggggggggggggggggggkkgkgggggggkggkgggggggggkggggkkkgggkkggkkkkkkkkkkkggkkkggkkkkggggggkkgggggkggggggkggggggkkkkggkggggkkkkkk
.........kgggggggkkkkggkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkgkkkgggkkkkgkgggggggggggggggggggggkgkkgggggkkgkggggggggggkggggkkkkggkggkkgkkkkkkkkkggkkggggkkkkggggggkgggggggggggkggggggkkkkkggkggggkkkkkk
.........ggggggggkgkkggkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkgkgkggkkgkkggggggggkgggggggggggggggkgkkkgkkggkgggggggggggkggggkkkgggkggkkgkkkkkkkkkggkkggggkkkkggggggggggggggggggggggggkkkkkkggkkgggkkkkkk
........kggggkgggkgkkggkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkgggkggkkgkkggggggggkggggggggggggggggkgkkkggkkggggggggggggkggggkkkgkgkggkkgkkkkkkgkkggkkgggkggkkkggggggggggggggggggggggkkkkkkkgggkggggkkkkk
........kggggkgggggkkggkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkgkkgggkgkgggkkggggggggkggggggggggggggggkkkkggkkkggggggggggggkggggkkkgkgkgggkkkkkkkkkkggkgkgggkgkkkkkkggggggggggggggggkkkkkkkggkkkggkggggkkkkkk
.......kggggkggggggkgggkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkgkgkkggggkggggkkggggggggkgggggggggggggggggkkkggkkkgggggggggggggggggkkkgkgkggggkkkkkkkkkggkkkgggkgkkkkkkkggggggggggggggkkkkkkkgggkkkgggkggggkkkkk
.......kgggkkggggggkgggkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkgkkkkgggkkggggkkggggggggkggggggggggggggggggkkgggkkggggggggggggkggggkkgggkgkgggkkkkkkkkkggkkkgggkgkkkkkkkkggggggggkkkkkkkkkkkkgggkkkggkkggggkkkkk
.......kgggkggggggkkgggkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkgkkkkgggkgggggkkggggggggkkgggggggggggggggggkkgggkkgggggggggggggkgggkggggggkgggkkkkkkkkkggkkkgggkggkkkkkkkkkkkkkkkkkkkkkkkkkkkgggkkkgggkkggggkkkk
......kkgggkggggggkkggkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkggkkgggggkkgggggggggkgggggggggggggggggkkgggkkgggggggggggggggggkggggggggggkkkkkkkkkgkkkkggggkgkkkkkkkkkkkkkkkkkkkkkkkkgkkkggkkkgggkkggggkkkkk
......kkggkkggggggkkggkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkgkkggkggggggkkgggggggggkgggggggggggggggggkkgggkkgggggggggggggggggkggggggggggkkkkkkkkkgkkkkggggkggkkkkkkkkkgkkgggkkkkkkkkgkkkggkkkgggkgkgggkkkkk
......kkggkgggggggkkggkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkgkkggkggggggkkgggggggggkgggggggggggggggggkkgggkkgggggggggggggggggkggggggggggkkgkkkkkkgkkkkggggkggkkkkkkkkkkkkkkkkggkkkkkggkgggkkkgggkgkgggkkkkk
.....kkkggkgggggkgkkggkkkgkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkgkkkkggkkggggggkkgggggggggkgggggggggggggggggkkgggkkgggggggggggggggggkgggggggkggkkgggkkkkgkkkkggggkggkkkkgkkkkggkggggkkkkkkkgggkgkkkkkggkgkggggkkkk
.....kkggkkgggggkgkgggkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkggkgggggggkkgggggggggkgggkggggggggkggggkkgggkkgggggkgggggggggggkgggggggkggkkkggkkkkkgkkkggggkgggkkkkggkkkkggggkkkkkkkggggkgkkkkkggkgkggggkkkkk
....kkkggkkgggggggkgggkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkgkkkkgkggggggggggkkgggggggggkgggkggggggkkggkkkkkgggkkkkkggkkgggggggggkkggkggggkggkkkggkkkkkgkkkggggkkggkkkkkkkggggkkkkkkkkkgggggkkkkkkkgggggggggkkkkk
....kkkgkkkgggggkgkgggkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkgkggggggggggkkgggggggggkgggkggggggkkgggggggggggggggggkkgggggggggkgggkggggkggkkkggkkkkkkkkkkggggkgggkkkkkkkkkkkkkkkkkkkgggggkkkkkkkkggkggggggkkkk
....kkkgkkggggggggkgggkkgkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkgkkgggkggggggkkgggggggggkgggkggggggkkgggggggggggggggggkggggggggggkgggkggggkggkkkkggkkkkkkkkkggggkgggkkkkkkggkkkkkkkkkkkggggkkkkkkkkkggkgkggggkkkk
...kkkkgkkgggggggkkgggkkgkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkgkkgggkggggggkkgggggggggkgggkgggggkkkggkkkkkgggkkkkkggkkgggggggggkgggkkgggkggkkgkggkkkkkkkkgkgggkgggkkkkkkkkkkkkkkkkkkkggggkkkkkkkkkggkgkgggggkkkk
...kkkggkkgggggggkkgggkkgkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkggkkggkggggggkkkgggggggggkgggkgggggkkkkkkkkkkgggkkkkkkkkkgggggggggkggggggggkggkkgkggkkkkkkkkgkgggkggggkkkkkkkkkkkkkkkkkggggkkkkkkkkkkggkgkgggggkkkk
...kkkgkkggggggkggkgggkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkgkkkkgkkkggkggkgggkkgggggggggggkggkggggggkkkkkkkkkgggkkkkkkkkkggggggggggggggggggkggkkgkggkkkkkgkkkgggggkggggkkkkkkkkkkkkkkkkggggkkkkkkkkkkkgkgkgggggkkkk
..kkkkgkkgggggggggkgkgkkkkkkkgkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkgkkkkkggkkggkggkgggkkggggggggggggkggggggggggggggkkkgggkkgggggggggggggggggggggggggkggkkgkgkkkkkkkgkkgggggkgggggkkkkkkkkkkkkkkgggggkkkkkgkkkkkgkgkgggggkkkk
..kkkgkkkgggggggggggkgkkkkkkkgkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkggkgggkggkgggkkggggggggggggkgggggggggggggggkkgggkkgggggggggggggggkgggggggggkggkkgkgkgkkkkkgkkkkkgggkggggkkgkkkkkkkkkkgggggkkkkkkgkkkkkgkgkkgggggkkkk
.kkkkgkkggggggggggggkgkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkgggkgggkgggkkkgggggggggggggggggggggggggggkkgggkkgggggggggggggggkggggggggggggkkgkgkgkkkkkkkkkkkkggkggggggkggkkkkkkkggggggkkkkkkgkkkkkgggkkgggggkkkk
.kkkkgkkggggggggggggkgkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkggkkkggkgggkggkggggkkkgggggggggggggggggggggggggggkkgggkkgggggggggggggggkggggggggggggkkggkkgkkkkkkkkkkkkkggkgggggkkkgggkkkkgggggkkkkkkkgkkkkkgggkkgggggkkkk
.kkkgkkkgggggggkkggkkgkkkkkkkkkkkkkkgkkkkkkkkkkkkkkkkkkkkkkkkkkggkkgkgkggkkggkgggggkkgggggggggggggggggggggggggggkkgggkkggggggggggggggkkggggggggggggkkkgkggkkkkkkkkkkkkkkggkggggggkkgkkgggggggkkkkkkkkkkkkkkgggkkggggggkkk
kkkkgkkkgggggggkgggkkgkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkgkkgggggggkggggggkgggggggggggggggggggggggggggkkgggkkggggggggggggkkkgggggggggggggkgkgkgkkkkkkkkkkkkkkkkkkkkggggggkggggggggkkkkkkkkkkkkkkkggggkkgggggkkkk
kkkkgkkkgggggggkgggkkgkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkggkkgggkgggggggggggggggggggggggggggggggggggkkgggkkggggggggggggkkggggggggggggggkgkgkkkkkkkkkkkkkkkkkkkkkkkkkgggggggggggkkkkkkkkkkkkkkkkggggkkgggggkkkk`

const HEAD_AT = [69, 3]
const HEAD = `
.........................................................kkkk
........................................................kkkkkkkkk
.......................................................kkkkkkkkkkk
......................................................kkkkkkkkkkkkk
.....................................................kkkkgggggggkkkk
.....................................................kkkkkggggggkkkkk
....................................................kkkkkkgggggkkkkkkk
...................................................kkkkkkkgggggkkkkkkkk
...................................................kkkkkkkgggggkkkkkkkkk
...................................................kkkkkkkgggggkkkkkkkkkk
..................................................kkgkkkkkgggggkkkkkgkkkkk
.................................................kkkggggggggggggggggggkkkk
.................................................kkkggggggggggggggggggkkkk
.................................................kkkggggggggggggggggggkkk
.................................................kkkgggggggggggggggggkkkk
................................................kkkkgggkkkgggggkkkgggkkkk
.................................................kkkkkkkkkgggggkkkkkkkkkk
..................................................kkkkkkkkgggggkkkkkkkkk
...................................................kkkkkkkgggggkkkkkkkk
......................................................kkkkkggggkkkkkk........................kkkkk
......................................................kkkkkggggkkkkk........................kkkkkkk
......................................................kkkkggggggkkkk.......................kkkkkkkkk
.......................................................kkkgggggggkkk......................kkggkkkkkk
...........................kkkkk.......................kkkgggggggkkk....................kkkgggkkkkkk
..........................kkkkkkk......................kkkgggggggkkk...................kkkkgggkkkkkkk
.........................kkkkgggkk.....................kkkkgggggggkkk.................kkgkkgggkkgkkk
........................kkkkkgggkkk....................kkkkgggggggkkk.................kkgggggggggkkkk
........................kkkkkgggkkkk...................kkkggggggggkkk.................kkggggggggggkkk...............kkkk
........................kkgkkgggkkgkk..................kkkggggkkggkkkk................kkgkkgggkkgkkkk.............kkkkkkk
........................kkgggggggggkk.................kkkkgggggkkggkkkk................kkkkgggkkkkkkk...........kkkkkkkkkk
.......................kkggggggggggkk.................kkkggggggkkggkkkk................kkkkgggkkkkkkk..........kkkkkggkkkkk
.......................kkkgkkgggkkgkk................kkkkgggkggkkgggkkk.................kkkgggkkkkkkk.........kkkkkkggkkkkk
.......................kkkkkkgggkkkk.................kkkkgggkgggkkggkkkk.................kkgggkkkkkkk........kkkkgggggkkkk
....kk.................kkkkkkgggkkkk.................kkkkgggkggggkgggkkk................kkggggkkkkkk.........kkkggggggkkkk
...kkkkk...............kkkkkkgggkkkk................kkkkggkggggggggggkkkk...............kkggggkkkkk...........kkggggggkkkk
..kkkkkkkk..............kkkkkgggkkkkk...............kkkgggkggggggkkgggkkkk.............kkkgggggkkk............kkkggggkkkkk
..kkkkkkkkkk.............kkkkgggkkkkk...............kkkgggkgggggggkggggkkk.............kkggggggkkk............kkkgggkkkkkk
.kkkkgkkkkkkk.............kkkggggkkkk...............kkgggkkggkkkggkggggkkk............kkgggggggkkkk...........kkkgggkkkkk
..kkgggkkkkkkk.............kkgggggkkkk.............kkgggkkgggkggggggggggkkk...........kkgggkkggkkkk..........kkkggggkkkkk
..kkkggggggkkkk............kkkggggkkkkk............kkgggkgggggkgggggggggkkk..........kkgggkkkggkkkk.........kkkgggggkkkkk
..kkkgggggggkkkk..........kkkggggggkkkk...........kkkggkkggggggggggggggggkkkkk......kkkgggkkkgggkkk........kkkggggggkkkkk
.kkkkggggggkkkkkk.........kkkgggggggkkkkkk........kkgggkggggggggggggggggggkkkkk..kkkkkggggkgkgggkkkk.......kkkgggggkkkkk
..kkkkggggkkkkkkk.........kkkgggkgggggkkkkk...kkkkkggggkgggggkkkggggggkggggkkkkkkkkkggggkkggkkggkkkk......kkkggggggkkkkk
..kkkkkggkkkkkkkk.........kkkggkkkggggkkkkkkkkkkkkgggkggggggkkkkkggggggkggggkkkkkggggggkkgggkkggkkkk.....kkkgggkgggkkkkk
..kkkkkggggkkkkkk........kkkggkkkgggggggkkkkkkkkgggggkggggggkggkkkkggggggggggggggggggggkggggkkkggkkkk...kkggggkkgggkkkkk
...kkkkkggggkkkkkk.......kkkggkkggggggggggkggggggggkkgggggkkkggkkkkgggggggggggggggggkkggggggggkgggkkkk.kkkggkkkkggkkkkk
...kkkkkgggggkkkkkkk.....kkgggkkggggggggggggggggggkkggggggkkggggkkkkgggggggggggggggggggggggggkkkgggkkkkkgggkkkkkggkkkkk
...kkkkkggggggkkkkkkk....kkgggkgkggggggggggggggggkkggggggkkkgggggkkkggggggggggkkggggggggggggkgggggggkkkggggkkkkkggkkkkk
....kkkkkggggggkkkkkkkk.kkggggkgggggggkkkkggkkgkgggggggggkkgggggkkkkkgggggggggggggggggggggggggggkggggggggkkkkkkkggkkkkk
....kkkkkkggkgggkkkkkkkkkkgggkggggggggggkkkggggggggggggggkkggggkkgkkkggggggggggggggggggggkkgggggggggggkkkkkkkkkggkkkkkk
....kkkkkkggkkggggkkkkkkkkgggkgggggggggggggggggggggggggggkkgkkkkkgkkkgggggggggggggggggggkkkkgggggggggggkkkkkkkgggkkkkk
.....kkkkkggkkgggggkkkkkggggkkgggggggggggggggggggggggggggkkkkkkkgkkkkgggggggkkkggggggggkkggkkggggggkgggkkkkkkkgggkkkkk
.....kkkkkkgkkkggggggggggggkkkgggggkggggggggggggkggggggggkkkkkgkkgkkkgggggggkkkkgggggggkgggkkgkggggkkkkkkkkkkkgggkkkkk
......kkkkkggkkkgkkggggggkgkkgggggkkkggggggggggkgkggggggggkkkkgkkkkkggggggggkgkkggggggkkgggkkkgggkggkkgkkgkkkkgggkkkkk
......kkkkkkgkkggkkkggkkkkkkgkgggkggkkkggggggggkgkkggggggggkkkkkkkkggggggggkkkkgggggggkkkgkkkkggkgggkkkkkgkkkkgggkkkk
......kkkkkkgkkgkkkkkgkkkgkkgkggkkgggkkgggggggkkkkgggggggggkkkkkkkkggggggggggkgggggggggkkkkkkggkkgkkkkkkkkkkkggggkkkk
.......kkkkkggggkkkkkkkgggkgggggkkkggkkggggggggkkkggggggggggkkkkkkggggggggggggggggggggggkkkggggkkggkkkkkkkkkkggggkkkk
........kkkkggggkkkkgkkkkkkggggggkkggkkggggggggggggggggggggggkkkgggggggggggggggggggggggggggggkgkkggkkkkkkkkkkgggggkkk
........kkkkkggkkkkkgkggkkkkgggggkkkkkggggggggggggggggggggggggggggggggggggggggggggggkgggggggkggkgkkkkkkkkkkkgggggkkk
........kkkkkggkkkkkkkggkkkkgggggkkkkkggggggggggggggggggggggggggggggggggggggggggggggkggggggggkgggkkkkkkkkkkkggggkkkk
.........kkkggggkkkkkgkkgkkkggggggkkkggggggggggggggggggggggkkkkggkkkkkkkkkkkkkkkkgggggggggggkgggkgkkkkkkkkkkkggkkkkk
.........kkkkggggkkkkkkkkkkkggkgggggggggggggggggggggggggkkkkkkgkkkgkkkggkkkgkkkggkkkkggkkkkkkkgkgkgkkkkkkkkkgggkkkkk
.........kkkkggggkkkkkgkkkgggkggggggggggggggkgggkgkkkgkkgggggggggggggggggggggggggggggkkggkkkkkkkkkkkkkkgkkkkggkkkkkk
..........kkkggggkkkkkkkkgggkggkggggggggggkkkkkgggggggggggggggggggggggggggggggggggggggggggggggggggkkkgggkkkkggkkkkk
..........kkkkggggkkkkkkkgkkgkggggkkggkkkkkkgggggggggggggkgggggggggggggggggggggggggggggggggggggggggkkkkkgkkkggkkkkk
..........kkkkkgggkkkkkkgkkggkgggkkkkkggggggggggggggggggkkkkgggggggggggggggggkkkkkkkggkggkkkkggkkgggggkkkkkkggkkkkk
...........kkkkgggkkkkkgkgkkgkkkkkggggggggggggkkkkkkggggggggggggggggggggggggggggkkggkkkkkkkkkkkkkkkkgggggkkkgkkkkkk
...........kkkkkggkkkggkkkkgkkkkgggggggkggkgkkkggggggggggggggggggggggggggggggggggggggggggggggkkkkkkkkkggggkkkkkkkk
............kkkkgggkkkkkkggkggggggkkkkkkkggggggggggggggggggggkggkkggkkkkkkkggkkkgggggggggggggggggkkkkkkkgggggkkkkk
............kkkkkggkkkkkgkkggggggkkkkkkkggggggggggggkkkkkgkkkkkkkkkkkkkkkkkkkkkkkkkkggkkgggggggggggkkkkkkkggggkkkk
............kkkkkggkkkkkgkkkgkkkkkkgggggggggggkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkgkkkgggggkkkkkgggkkkk
.............kkkkggkggggkkkkkkkkggggggggggkkkkkkkkkkkkkkkkkkkkkggkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkggggggkkkggkkkk
..............kkkkgggggkkkkkkggggggggkkgkkkkkkkkkkkkkkgkkkkkggggggggkkkkkkgkkkkkggkkkkkkkkkkkkkkkkkkkggggggkgkkkk
..............kkkgggggkkkkkkggggggggkkkkkkkkkkkkkkkkkkkkkkkggkgggggggkkkkkgkkkkggggkgkkkkkkkkkkkkkkkkkkkkggkggkkk
..............kkkggggkkkkgggggggkkkkkkkkkkkkkgggkkgkggkkkkggkgggggggkkkkggggkkkggggggggkkkkkkkkkkkkkkkkkkkggggkkk
...............kkgggkkkggggggkkkkkkkkkkkkkggggggkkggggkkkgkkkggggkkkkkggggggkkkgggggkkgggkkgkkkkkkkkkkkkkkkgkkkkkk
...............kkggggkgggggkkkkkkkkkkkkkggggggggkkkgggkkkgkkgggkkkkggggggggkkkgggggggkggggkggkkkkkkkkkkkkkkkkkkkkkkkk
..............kkkkggggggkkkkkkkkkkkkkkkggggggggkkkkkggkkkgkkgkgkggggggggggkkkggggggggkkgggkggkkkkgkkkkkkkkkkkkkkkkkkkk
.............kkkkkggggkkkkkkkkkkkkkkkkggggggggggkkkgggkkkkgkgkgkggggggggkkkkggggggggggkggkkgkkkkkgkkkkkkkkkkkgggkkkkkkk
............kkkkkkkggkkkkkkkkkkkkkkkkggggggggggggkkggggkkggkkkkggggggkkkkkgggggggggggggggkkggkkkkkgkkkkkkkkkkggggkkkkkk
...........kkkkkkkkkkkkkkkkkkkkggkkkggggggggggggggkggggkkgkkkkkggggggkkggggggggggggggggggkkgggkkkgggkkgkkkkkkggggkkkkkk
...........kkkkkkkkkkkkkkkkkkkkgggkkggggggggggggggkkgggkkgkkgkkgggggggggggggggggggggggggggkkgggkkgggkkggkkkgkkggggkkkkk
..........kkkkkkggkkkggkkkkkkkkgggkgggggggggggggggggggggkkkkgkkkgggggggggggggggggggggggggggkkkggkkggkkkggkkggkkkggkkkkkk
..........kkkkkggkkkggkkkkgggkkgggkgggggggggggggggggggggkkgkkkkkkgggggggggggggggggggggggggggkkggkkgggkkggggggkkkkggkkkkk
..........kkkkggkkkkggkkkgggkkggggkgggggggggggggggggggggkkggkkkkkkggggggggggggggggggggggggggkkkgggkggkkkggkggkkkkgggkkkk
..........kkkkgkkkkgggkkkggkkkgkgkgggggggggggggggggggggggkkggkkkkkkkkggggggggggggggggggggggggkkkgkgkggggggkkkkkkkkggkkkk
..........kkkggkkkkgkkkkkggkkgggkkgggggggggggggggggggggggkkkgggggggkkgggggggggggggggggggggggggkkkggkkgggggggkkgkkkggkkkkk
.........kkkggkkkkkkkkkkkggkkgkgkkggggggggggggggggggggggggkkkggggkkkgggggggggggggggggggggggggggkkkkkkkggggggkkkkkkggkkkkk
.........kkkgggkkkkkkkkgkkkkkkkkkgggggggggggggggggggggggggggggkkkkkgggggggggggggggggggggggggggggkkkkkkkkgggggkkkkkkgkkkkk
.........kkkkggkkkkkkkggkkkkkkkkggggggggggggggggggggggggggggggggkgggggggggggggggggggggggggggggggggggkkkkkggggkkkkkggkkkkk
.........kkkkggkkkkgkkgkkkkkkkggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggkkkggggkkkkkggkkkkk
........kkkkkggkkkkkkkgkkkkggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggkkkgggkkkgkkggkkkk
........kkkkkgggkkkkkkkgkkkggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggkkggkkkggkkkkgkkggkkkk
........kkkkkkggkkggkkkgkkgggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggkkggkkkgkkkkkkkkggkkkk
...kk..kkkkkkkgggkggkkkkkggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggkkggkkkgggkkkkkggkkkk
..kkkkkkkkkkkkkgggkkkkkkkkkgggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggkkgkkkgggkkkkkgkkkkk
.kkkkkkkkkkkkkggggkkkgkkkkkgggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggkkgkkkggkkkkkggkkkkkk
.kkkkkkkkkkkkkggkkkkggkkkkkgggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggkkkkkkkkkkkgkggkkkkkk...k
.kkkgkkkkkkkkggggkkkggkkkkkgggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggkkkkkggkkkkkggggkkkkk..kkkkk
.kkkggkkkkkkggkkgkkgggkkkkgkgggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggkkgkgggkkkkggggkkkk..kkkkkkk
..kkgggkkkkgggkkkkggggkkkkkggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggkkgggggkkgkkggkkkkkkkkkkkkkkk
..kkgggggggggggkkggkkkkkkkkggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggkkkggkggkggkkgkkkkkkkkkggkkkk
..kkkkkkkgggggkkkkkgkkkkkkggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggkkkkgkkkkgggkkggkkkkkkkgggkkkk
...kkggkkkkkkkkkkkkkkkkkkkgggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggkkkkkggkkgggkkggkkkkgggggkkkk
...kkggkkkkkkkkkkkkkkkkkkkgggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggkkkkkgggkkggggggggggggggkkkk
...kkkgggkkggkkkkkkkkkkkkkgggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggkkkkkkgggkkggkggggggkkkgkkkk
...kkkkkggggkkkkkkkggkkkkgggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggkkkkkkkkgggkkkkkkkkkkkkggkkkk
...kkkkkkgggkkkkkkggkkkkkkgggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggkkkkkkkkkkgkkkkkkkkkkggkkkk
..kkkkkkggkkkkkggkkkkkkkkkgggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggkkkgkkkkkkkkggkkgkkkggkkkk
..kkkkkkgkkkkkggkkkkkkkkkkgggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggkkkkgkggkkkkkgkkgggggkkkk
..kkkkkggkkkgkkkkkgggkkkkkgggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggkkkkkkgggkgggkkgggggkkkk
..kkkkggkkkkkkkkkgggggkkkkgggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggkkkkkkkggggggkkkggkkkkk
.kkkkkggkkkkkkkkggkkggkkkkgggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggkkkkkkkkkkkkkkkkggkkkkk
.kkkkggkkkgkkkkkggkkkggkkkgggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggkkkkkkkkkkkkkgkkgggkkkk
.kkkkggkkggkkkkggkkkkggkkkkgggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggkkkkkkkkggkkkkgkkkggkkkk
.kkkkggkkkgkkkkggkkkkkggkkggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggkkkkkggggggkkkggkkggkkkk
.kkkkggkkkgkkkkggkkkkkkggkgggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggkkkggggkkgkkkggkkggkkkk
kkkkkggkgggkkkkggkkgkkkkgggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggkkkggkkkkggkkkgkkggkkkk
kkkkkkggggkkkkkgggggkkkkgggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggkkkgkkkkkggkkkkkkkgkkkk
kkkkkkgggggkkkkgggggkkkkggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggkkgkkkkkkkggkkkkkkkggkkk
kkkkkkkgggggkkkkggggkkkggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggkkkggkgggkkkkkkkggkkk
kkkkkkkkkkggkkkkggggkkkgkkgggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggkkkgggggkkkkkgkggkkkk
.kkkkkkkkkkggkkkkgggkkkgkkkggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggkkkkggggkkkkkkkggkkkk
..kkkkkkkkkkgkkkkgggkkkggkkggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggkkkkggggkkkkkkkggkkkk
...kkkkkkkkkkggkkkgggkkgkkggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggkkggggkkkkkkkkkkkkk
......kkkkkkkkgkkkkgggggkkkgggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggkkggggkkkkkkgkkkkk
.......kkkkkkkkkkkkgggggkkkgggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggkkgggkkkkkkggkkkk
..........kkkkkkkkkkgggggkkgggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggkggkkggggkkkkkkgkkkkk
...........kkkkkkkkkkggggkkggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggkggkkgggggkkkkkkkkkkkk
..............kkkkkkkkgggkkggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggkggggggggkkkkkkkkkkkk
............kkkkkkkkkkkkkkkkgggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggkgggggggkkkgkkkkkkkk
...........kkkkkkkkkkkkkkkkkgggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggkggggggkkkkkkkkkkkk
..........kkkkkkkgkkkkkkkkkkggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggkggggggkkkkkkkkkkkk
.........kkkkgkkggkkkkkkkkkkggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggkkggggkkkkkkkkkkk
..........kkkgggkkkkkkkkkkkkgggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggkkkggkkkkgkkkkkkk
..........kkkkgkkkkkkgkkkkkkkggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggkkkkkkkkkgkkkkkkk
..........kkkkkggggggkkkkkkkkgggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggkkkkkkkkkkgkkkkkkk
...........kkkkkkkggkkkkkkkkkgggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggkkkkkkkkkkgkkkkkkk
............kkkkkkkkkkkkkkkkkggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggkkkkkkkkkkkgkkkkkkk
..............kkkkkkkkkkkkkkkkgggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggkkkkkkkkkkkkkkkkkkk
...............kkkkkkkkkkgkkkkkgggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggkkkkkkkkkkkkkkkkkkkkk
..................kkkkkgkkkkkkkgggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggkkkkkkkkkkkkkkkkkkkkk
....................kkkkkkkkkkkkggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggkkkkkkkkkkkkkkkkkkkk
......................kkkkkkkkkkgggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggkkkkkkkkkkkkkkkkkkkkk
........................kkkkkkkkkggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggkkkkkkkkkkgkkkkkkkkkk
...........................kk..kkkggggggggggggggggggggggggggggggggggggggggggggggggggggggggggkkkkgkkgkkkkkkkkkkkkk
................................kkkggggggggggggggggggggggggggggggggggggggggggggggggggggggggkkkkkgkgggkkkkkkkkkkk
.................................kkkgggggggggggggggggggggggggggggggggggggggggggggggggggggggkkkkgkkgggkkkkkkkkk
..................................kkkggggggggggggggggggggggggggggggggggggggggggggggggggggkkkkkgkkkggkkkkkkkk
...................................kkkkgggggggggggggggggggggggggggggggggggggggggggggggggkkkkkkkgkkkkkkkkkk
....................................kkkggggggggggggggggggggggggggggggggggggggggggggggggkkkkkkkkkkkkkkkkk
.....................................kkkkgggggggggggggggggggggggggggggggggggggggggggggkkkkkkkkkkkkkkkk
......................................kkkkkgggggggggggggggggggggggggggggggggggggggggkkkkkkkkkkkkkkk
.......................................kkkkkkkkggggggggggggggggggggggggggggggggggggkkkkk....kkkkkk
........................................kkkkkkkkggggggggggggggggggggggggggggggggkkkkkkk
..........................................kkkkkkkkkggggggggggggggggggggggggggkkkkkkkk
...........................................kkkkkkkkkggggggggggggggggggggkkkkkkkkkkkk
.............................................kkkkkkkkkkggggggggggggggggkkkkkkkkkkk
...............................................kkkkkkkkkggggggggggggkkkkkkkkkkkk
................................................kkkkkkkkkkkkggggkgkkkkkkkkkkkk
....................................................kkkkkkkkkkkkkkkkkkkkk
........................................................kkkkkkkkkkkkkk
............................................................kkkkkk`

const HAND_AT = [36, 146]
const HAND = `
.......kkkkkkkkkkkk
......kkkkkkkkkkkkkk
.....kkkggkkkkkkkkkkk
.....kkgggkkgggkkkkkkk
.....kkggggkggggkkkkkk
.....kkggggkkgggkkkkkk
.....kkgggggkggggkkkkk
.....kkgggggkggggkkkkkk
.....kkgggggkggggkkkkkk
.....kkgggggkkggggkkkkk
.....kkgggggkkggggkkkkkk
.....kkgggggkkggggkkkkkk
.....kkgggggkkgggggkkkkk
.....kkgggggkkgggggkkkkkk.kkkkkkkk
.....kkgggggkkgggggkkkkkkkkkkkkkkkk
.....kkggggggkkgggggkkkkkkkkkkggkkkk
.....kkkgggggkkgggggkkkkkkkkkggggkkk
.....kkkggggggkgggggkkkkkkkkgggggkkk
.....kkkggggggkggggggkkkkkkkgggggkkk
.....kkkkggggggkgggggkkkkkkggggggkkk
.....kkkkggggggkggggggkkkkkggggggkkk
....kkkkkkkggggkkkkgggkkkkkggggggkkk
....kkkkkkkkgggkkggggggkkkkgggggkkkk
...kkkgggggkkkkkgggggggkkkkgggggkkkk
..kkkgggggggkkkgggggggggkkkgggggkkkk
.kkkgggggggggkkgggggggggkkkgggggkkkk
kkkkkggggggggggkgggggggggkkgggggkkkk
kkkkkgggggggggggkgggggggkkkgggggkkkk
kkkkkkkgggggggggkkgggggkkkkgggggkkkk
kkkkggkkkkgggggggkkgggkkkgggggggkkkk
kkkgggggkkkgggggggkgkgkkggggggggkkkk
kkggggggggkkkgggggkggkkggggggggggkkk
kkgggggggggkkkggggkggkgggggggggggkkk
kkgggggggggggkgggkkgkkgggggggggggkkk
kkgggggggggggkkkkkkgkkgggggggggggkkk
kkgggkgggggggkkkkgggkggggggggggggkkk
kkggggkgggggggkkggggkggggggggggggkkk
.kkggkkkkgggggkkggggkgggggggggggkkkk
.kkggggkkkkgggkkggggkgggggggggggkkkk
.kkggggggkkkgkkgggggkgggggggggggkkgkk
.kkkgggggggkkkgggggggggggggggggkkkkk
..kkgggggggggggggggggggggggggggkkgkk
...kkgggggggggggggggggggggggggkkkkk
...kkkggggggggggggggggggggggggkkkk
....kkgggggggggggggggggggggggkkkgkk
.....kkkggggggggggggggggggggkkkkkk
......kkgggggggggggggggggggkkkkkk
......kkkggggggggggggggggggkggkk
.......kkkgggggggggggggggggggkkk
........kkkggggggggggggggggggkgkk
.........kkkkgggggkkggggggggggkk
.........kkkkkkkgkkggggggggggkkk
..........kkkkkkkkgggggggggggkgkk
...........kkggkgggggggggggggkgkk
...........kkgggggggggggggggkkgkk
...........kkggggggggggggggkggkk
...........kkkggggggggggggkgggkk
...........kkkkggggggggggkgggkk
...........kkkkkgggggggkkggggkk
..........kkgkkkkggggggkgggggkk
..........kkggkkkkkkkkggggggkk
...........kkggggggggggggkgkkk
...........kkgggggggggggkgkkk
...........kkgggggggggkkgkkgkk
............kkgggggggggggggkk
............kkkgggkkggggggkk
............kkkgggggggggggkk
............kkkkgggggggkgkk
............kkkkkggkgkkggkk
............kkkkkgkggkggkk
.............kkkkkggggggkk
.............kkkkkkgkggkk
............kkgkkkkkkkkkk
.............kkkkkgkkkkk
..............kkkkkkkkk
..................k`

const SLEEVE_AT = [39, 188]
const SLEEVE = `
................................k
...............................kgk
.............................kkkgk
............................kggkk
............................kgggk
.............................kgggk
.............................kgggk
.............................kggggk
..............................kgggk
......k.......................kgggk
.....kgk......................kggggk
....kggk......................kggggk
....kggk......................kggggk
....kggk......................kggggk
...kgggk.....................kggggggk
...kgggk.....................kggggggk
...kgggk.....................kggggggk
...kgggk.....................kggggggk
..kggggk..................k.kgggggggk
..kgggk..................kgkkgggggggk
..kggkgk..................kkggggggggk
..kggkgk...................kggggggggk
..kggkgk...................kggggggggk
..kggkgk..................kgggggggggk.k
.kggggkgk.................kggggggkgk.kgk
kgggggkk.................kgggggggkgk..kgk
kgggggk..................kgggggggkgk..kgk
kgggggk.................kgggggggkkgk.kkgk
kggggggk..k.............kgggggggkkk.kgggk
kggggggk.kgk...........kggggggggkgkkgggggk
kgggggggk.k............kggggggggkk.kgggggk
kgggggggk.............kgggggggggkk.kgggggk
kgggggggk............kggggggggggkgkkgggggk
kgggggggk............kgggggggggkkgkkggggggk
kgggggggk..........kkgggggggggkkggkkggggggk
kggggkgggk......k.kgggggggggggkgggkkggggggk...k
.kggggkgggkk.kkkgkgggggggggggkkgggkkggggggk..kgk
.kggggkgggggkgggkkgggggggggggkkgggkgggggggk.kgk
..kgggkggggkgkkkggggggggggggkkggggkgggggggk..k
...kgggkgggkggggggggggggggggkgggggkgggggkgk.k
....kgggkkgkkggggggggggggggkkgggggkggggkggkkgk
.....kggggggggggggggggggggkkggggggkkgggkggkkgk
......kkgggggggggggggggkgggggggggkkggggggkkggk
........kkggggggggggggkkgggggggggkgggggkgkkgk
..........kggggkkgggkkkgggggggggkkggggkkgkggk
...........kggggggkkkkgggggggggggggggkggkkgk
......k.....kggggkkkggggggggggggggggkkgkkggk
.....kgk.kk..kkkkkgggggggggggggggkggkkggkggk
......k.kggkk....kkkggggggggggggkgkkkgkgkgk
........kkgggkk.kgkkkkggggggggkkgk.kgkgkkk
.......kggkkgggkkgggk.kkkggggkggkgkgkggkgk
........kgggkkgggkkkkkggggggkgkkggggkggkk
.........kgk.kgkgggggggkkkkgkkgggggkkggk
..........kk..kgggkkkkkkgggkgkkgggkkggk
..........kgk..kkkkggggggggggkggkgkggk
..........kggkkgkkgkggggggggkggkgkkggk
...........kggggggkkkkkgggkkggggkkgkk
............kgggggggkkgkkkkgggggkgk
.............kggggkkggggggggggkkgk
..............kkkgggkkggkkggkkggk
.................kkkkgkgggkgkkgk
.....................k.kkk.kkggk
.............................kk`

const N = 256
const FACE_X = 132 // ось лица

const parse = (s) => s.trim().split("\n").map((r) => [...r.trim()])
const layerOf = (s, at) => ({ rows: parse(s), at })
const LAYERS = {
  body: layerOf(BODY, BODY_AT),
  head: layerOf(HEAD, HEAD_AT),
  hand: layerOf(HAND, HAND_AT),
  sleeve: layerOf(SLEEVE, SLEEVE_AT),
}
const lay = (c, { rows, at }, [dx, dy] = [0, 0]) => rows.forEach((r, y) => r.forEach((k, x) => {
  if (k !== ".") c.px(at[0] + x + dx, at[1] + y + dy, k)
}))
// Патч на лицо: # — тёмный, остальное не трогать. flip зеркалит правый глаз.
const patch = (c, s, x0, y0, flip) => s.trim().split("\n").forEach((r, y) => {
  const row = [...r.trim()]
  row.forEach((ch, x) => { if (ch === "#") c.px(x0 + (flip ? row.length - 1 - x : x), y0 + y, "k") })
})

// ───────────── Лицо ─────────────
// Крупная радужка под дугой века, маленький нос и рот, уголки чуть подняты.
const BROW = `
........########.......
....#################..
..######.........######
.###................##.`
const EYE = {
  open: `
.......#########.......
.....#############.....
...####.........####...
..###...#######...###..
.###...#########...###.
.##...###########...##.
##....###########....#.
......###########......
......###########......
......###########......
.......#########.......
........#######........
.......................
......###.....###......`,
  half: `
.......................
........#######........
.....###.......###.....
.......................
.......................
......###########......
..###################..
#######################
###...###########...##.
......###########......
.......#########.......
........#######........
....#.............#....
.....###.......###.....`,
  shut: `
.......................
.......................
.......................
........#######........
.....###.......###.....
.......................
.......................
.......................
##...................##
####...............####
..######.......######..
....###############....
........#######........
.......................`,
}
const NOSE = `
##........##
.###....###.
....####....`
const MOUTH = `
##..................##
.###......##......###.
...################...
......##########......
......................
......................
........######........`

// ───────────── Нимб ─────────────
// Кольцо и лучи нарисованы заново вокруг выпрямленной головы: двойная рваная линия
// и лучи-шипы, как в исходном рисунке. phase меняет длину лучей и зажигает звёзды.
const HALO = { x: 131, y: 98, r: 73 }
const RAYS = [ // угол от верха по часовой стрелке, длина, толщина у основания
  [-112, 22, 3], [-98, 9, 1], [-86, 32, 4], [-74, 10, 1], [-62, 28, 3], [-51, 9, 1], [-40, 26, 3], [-27, 12, 1], [-16, 18, 2],
  [16, 18, 2], [27, 12, 1], [40, 34, 4], [51, 10, 1], [62, 25, 3], [74, 9, 1], [86, 34, 4], [98, 10, 1], [112, 24, 3], [128, 22, 2],
]
const STARS = [[45, 126, 4, 0], [204, 24, 6, 1], [226, 62, 3, 2], [52, 22, 5, 2], [30, 66, 2, 1], [216, 152, 3, 0]]

function halo(c, phase) {
  const dot = (x, y) => { x = Math.round(x); y = Math.round(y); if (x >= 0 && x < N && y >= 0 && y < N) c.px(x, y, "g") }
  const at = (deg, r) => { const a = (deg * Math.PI) / 180; return [HALO.x + Math.sin(a) * r, HALO.y - Math.cos(a) * r] }
  for (let d = -138; d <= 138; d += 0.3) {
    const wear = hash(Math.floor(d / 4), 7, 1)
    if (wear > 0.07) dot(...at(d, HALO.r))
    if (wear > 0.16) dot(...at(d, HALO.r - 1))
    if (hash(Math.floor(d / 9), 3, 2) > 0.42) dot(...at(d, HALO.r + 4))
  }
  RAYS.forEach(([deg, len, wide], i) => {
    const long = len + [0, 4, 2][(phase + i) % 3] * (len > 14 ? 1 : 0.5)
    const from = HALO.r - (len > 14 ? 5 : 0)
    for (let r = from; r <= HALO.r + long; r += 0.4) {
      const w = (wide * Math.max(0, 1 - Math.abs(r - HALO.r) / long)) / 2
      const [x, y] = at(deg, r), a = (deg * Math.PI) / 180
      for (let s = -w; s <= w; s += 0.5) dot(x + Math.cos(a) * s, y + Math.sin(a) * s)
    }
  })
  STARS.forEach(([x, y, r, own]) => {
    const size = (phase + own) % 3 === 0 ? r : (phase + own) % 3 === 1 ? Math.ceil(r / 2) : 1
    for (let i = -size; i <= size; i++) { dot(x + i, y); dot(x, y + i) }
  })
}

// ───────────── Кадр ─────────────
// hand — сдвиг кисти; рукав идёт за ней вполовину. head — кивок. eyes — веки.
function draw(c, { hand = [0, 0], head = 0, eyes = "open" }, phase) {
  halo(c, phase)
  lay(c, LAYERS.body)
  lay(c, LAYERS.head, [0, head])
  patch(c, BROW, FACE_X - 30, 100 + head)
  patch(c, BROW, FACE_X + 8, 100 + head, true)
  patch(c, EYE[eyes], FACE_X - 30, 108 + head)
  patch(c, EYE[eyes], FACE_X + 8, 108 + head, true)
  // Блик с одной стороны в обоих глазах: взгляд живой и направлен на зрителя.
  if (eyes !== "shut") [FACE_X - 21, FACE_X + 17].forEach((x) => {
    const y = (eyes === "open" ? 113 : 116) + head
    for (let j = 0; j < 2; j++) for (let i = 0; i < 2; i++) c.px(x + i, y + j, "g")
  })
  patch(c, NOSE, FACE_X - 6, 131 + head)
  patch(c, MOUTH, FACE_X - 11, 142 + head)
  lay(c, LAYERS.hand, hand)
  lay(c, LAYERS.sleeve, hand.map((v) => Math.trunc(v / 2)))
}

// Католическое благословение: крест открытой ладонью — вверх, вниз, затем
// от левого плеча благословляющего к правому, то есть для зрителя справа налево.
const POSES = [
  { ms: 900 },
  { ms: 90, eyes: "half" },
  { ms: 120, eyes: "shut" },
  { ms: 80, eyes: "half" },
  { ms: 700 },
  { ms: 90, hand: [2, -4] },
  { ms: 90, hand: [4, -9] },
  { ms: 320, hand: [4, -12] },
  { ms: 80, hand: [4, -7], head: 1 },
  { ms: 80, hand: [4, 0], head: 1 },
  { ms: 320, hand: [4, 6], head: 2 },
  { ms: 80, hand: [4, 2], head: 1 },
  { ms: 90, hand: [8, -2], head: 1 },
  { ms: 320, hand: [14, -3] },
  { ms: 80, hand: [8, -3] },
  { ms: 80, hand: [0, -3] },
  { ms: 320, hand: [-8, -3] },
  { ms: 90, hand: [-4, -1] },
  { ms: 500 },
  { ms: 260, eyes: "shut", head: 1 },
  { ms: 500 },
  { ms: 400 },
]

let t = 0
const phases = POSES.map(({ ms }) => { const p = Math.floor(t / 420) % 3; t += ms; return p })
anim("infant-jesus_idle", { w: N, h: N, frames: POSES.length, ms: POSES.map((p) => p.ms), pivot: "bottom" }, (c) => {
  draw(c, POSES[c.frame], phases[c.frame])
})
sprite("infant-jesus", { w: N, h: N, pivot: "bottom" }, (c) => draw(c, {}, 0))
sheet("infant-jesus_anims", ["infant-jesus_*"], { pad: 0 })
