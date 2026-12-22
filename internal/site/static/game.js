/* Игра «Секретные знания»: уровни, раунд, результат, имя и таблица. */
(function () {
    "use strict";

    var root = document.querySelector("[data-game]");
    if (!root) {
        return;
    }

    var API = "/api/miniapp/games/";
    var LEVELS_URL = API + "knowledge";
    // Въезд и выезд персонажей, см. .is-entering в miniapp.css.
    var ENTER_MS = 640;
    // Дальше этого расстояния от букв касание не считается нажатием.
    var TAP_RADIUS = 28;
    // Столько виден итог нажатия, даже если время реплики уже вышло.
    var RESULT_MS = 1200;
    // Дольше этого ответ на нажатие реплику не держит.
    var TAP_WAIT_MS = 4000;
    // Сколько строк таблица показывает всегда: пустые места заштрихованы.
    var TABLE_ROWS = 10;

    var webApp = window.Telegram && window.Telegram.WebApp;
    var initData = webApp && typeof webApp.initData === "string" ? webApp.initData : "";
    var texts = root.dataset;
    var reducedMotion = !!window.matchMedia && window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    var enterDelay = reducedMotion ? 0 : ENTER_MS;

    function find(name) {
        return root.querySelector("[data-game-" + name + "]");
    }

    var views = root.querySelectorAll("[data-game-view]");
    var play = root.querySelector('[data-game-view="play"]');
    var stage = find("stage");
    var stageTitle = find("stage-title");
    var stamp = find("stamp");
    var speakerNode = find("speaker");
    var timeNode = find("time");
    var paper = find("paper");
    var textNode = find("text");
    var scoreNode = find("score");
    var runError = find("run-error");
    var finishError = find("finish-error");
    var characters = {
        burroughs: root.querySelector('[data-game-char="burroughs"]'),
        mission: root.querySelector('[data-game-char="mission"]')
    };

    var view = "loading";
    var levels = [];
    var currentLevel = null;
    var starting = false;
    var player = {name: "", suggested: ""};
    var leaderboard = null;
    // Растёт при каждом сбросе раунда: ответы и таймеры прошлого раунда не действуют.
    var generation = 0;
    var timers = [];
    var run = null;

    function setView(next) {
        view = next;
        for (var i = 0; i < views.length; i += 1) {
            views[i].hidden = views[i].getAttribute("data-game-view") !== next;
        }
        // Иначе Enter нажимал бы скрытую кнопку прошлого экрана.
        if (document.activeElement && document.activeElement !== document.body) {
            document.activeElement.blur();
        }
        document.body.classList.toggle("is-immersive", next === "play" || next === "name");
        document.dispatchEvent(new CustomEvent("misk:layout"));
        window.scrollTo(0, 0);
    }

    function element(tag, className, text) {
        var node = document.createElement(tag);
        if (className) {
            node.className = className;
        }
        if (text !== undefined) {
            node.textContent = text;
        }
        return node;
    }

    function pad2(value) {
        return value < 10 ? "0" + value : String(value);
    }

    function later(fn, delay) {
        var mine = generation;
        timers.push(window.setTimeout(function () {
            if (mine === generation) {
                fn();
            }
        }, delay));
    }

    function clearTimers() {
        timers.forEach(window.clearTimeout);
        timers = [];
    }

    function haptic(kind) {
        if (!webApp || !webApp.HapticFeedback) {
            return;
        }
        try {
            if (typeof webApp.isVersionAtLeast === "function" && !webApp.isVersionAtLeast("6.1")) {
                return;
            }
            if (kind === "hit") {
                webApp.HapticFeedback.notificationOccurred("success");
            } else if (kind === "miss") {
                webApp.HapticFeedback.notificationOccurred("error");
            } else if (typeof webApp.HapticFeedback.selectionChanged === "function") {
                webApp.HapticFeedback.selectionChanged();
            }
        } catch (error) {
            /* Тактильный отклик необязателен. */
        }
    }

    /* Звук: Web Audio без файлов, модуль можно отключать и не иметь AudioContext. */

    var Sound = (function () {
        var gc = null;
        var enabled = true;
        var active = [];
        var master = null;

        try {
            enabled = window.localStorage.getItem("misk.games.sound") !== "off";
        } catch (error) {
            enabled = true;
        }

        function context() {
            if (gc) {
                return gc;
            }
            var Ctor = window.AudioContext || window.webkitAudioContext;
            if (!Ctor) {
                return null;
            }
            try {
                gc = new Ctor();
            } catch (error) {
                gc = null;
            }
            return gc;
        }

        function unlock() {
            if (!enabled) {
                return;
            }
            var ctx = context();
            if (!ctx) {
                return;
            }
            try {
                if (ctx.state !== "running" && typeof ctx.resume === "function") {
                    ctx.resume();
                }
            } catch (error) {
                /* Без разблокировки игра продолжает работать. */
            }
        }

        function save() {
            try {
                window.localStorage.setItem("misk.games.sound", enabled ? "on" : "off");
            } catch (error) {
                /* Настройка необязательна. */
            }
        }

        function stopAll() {
            for (var i = 0; i < active.length; i += 1) {
                try {
                    active[i].stop();
                } catch (error) {
                    /* Узел уже остановлен. */
                }
            }
            active = [];
        }

        // Общий выход: компрессор не даёт наложенным сигналам хрипеть.
        function output(ctx) {
            if (!master) {
                master = ctx.createGain();
                master.gain.value = 0.9;
                var limiter = ctx.createDynamicsCompressor();
                master.connect(limiter);
                limiter.connect(ctx.destination);
            }
            return master;
        }

        // Один сигнал: осциллятор, необязательный фильтр-«рот» и огибающая.
        function tone(options) {
            if (!enabled) {
                return;
            }
            var ctx = context();
            if (!ctx || ctx.state !== "running") {
                return;
            }
            try {
                var start = ctx.currentTime + (options.delay || 0);
                var end = start + options.duration;
                var oscillator = ctx.createOscillator();
                var gain = ctx.createGain();
                oscillator.type = options.type || "square";
                oscillator.frequency.setValueAtTime(options.frequency, start);
                if (options.toFrequency) {
                    oscillator.frequency.exponentialRampToValueAtTime(options.toFrequency, end);
                }
                gain.gain.setValueAtTime(0.0001, start);
                gain.gain.linearRampToValueAtTime(options.volume, start + 0.006);
                gain.gain.exponentialRampToValueAtTime(0.0001, end);
                if (options.formant) {
                    var filter = ctx.createBiquadFilter();
                    filter.type = "bandpass";
                    filter.frequency.value = options.formant;
                    filter.Q.value = options.q || 2;
                    oscillator.connect(filter);
                    filter.connect(gain);
                } else {
                    oscillator.connect(gain);
                }
                gain.connect(output(ctx));
                oscillator.start(start);
                oscillator.stop(end + 0.02);
                active.push(oscillator);
                oscillator.onended = function () {
                    var index = active.indexOf(oscillator);
                    if (index >= 0) {
                        active.splice(index, 1);
                    }
                };
            } catch (error) {
                /* Звук не должен ломать раунд. */
            }
        }

        // Голоса: гласная задаёт форманту, поэтому речь звучит как бормотание,
        // а не как стук одной ноты. К концу реплики высота немного падает.
        var FORMANTS = {
            "а": 850, "я": 900, "о": 520, "ё": 600, "у": 360, "ю": 420,
            "э": 700, "е": 760, "и": 1500, "ы": 1100
        };
        var VOICES = {
            burroughs: {type: "sawtooth", pitch: 92, spread: 0.08, duration: 0.055, volume: 0.32, shift: 0.85, q: 3},
            mission: {type: "triangle", pitch: 208, spread: 0.14, duration: 0.075, volume: 0.3, shift: 1.15, q: 1.2}
        };

        return {
            isEnabled: function () {
                return enabled;
            },
            setEnabled: function (value) {
                enabled = !!value;
                save();
                if (enabled) {
                    unlock();
                } else {
                    stopAll();
                }
            },
            unlock: unlock,
            stopAll: stopAll,
            // progress — доля напечатанной реплики, от 0 до 1.
            speak: function (speaker, character, progress) {
                var formant = FORMANTS[character.toLowerCase()];
                var voice = VOICES[speaker];
                if (!formant || !voice) {
                    return;
                }
                var pitch = voice.pitch * (1.08 - 0.16 * progress) * (1 + (Math.random() - 0.5) * 2 * voice.spread);
                tone({
                    type: voice.type,
                    frequency: pitch,
                    toFrequency: pitch * 0.92,
                    duration: voice.duration,
                    volume: voice.volume,
                    formant: formant * voice.shift,
                    q: voice.q
                });
            },
            hit: function () {
                tone({type: "square", frequency: 660, duration: 0.07, volume: 0.07});
                tone({type: "square", frequency: 990, duration: 0.16, volume: 0.07, delay: 0.07});
            },
            key: function () {
                tone({type: "square", frequency: 440, duration: 0.04, volume: 0.05});
            },
            miss: function () {
                tone({type: "sawtooth", frequency: 140, toFrequency: 55, duration: 0.26, volume: 0.1});
            },
            finish: function (hits) {
                var notes = hits > 0 ? [262, 330, 392, 523] : [262, 247, 233, 175];
                for (var i = 0; i < notes.length; i += 1) {
                    tone({type: "square", frequency: notes[i], duration: i === 3 ? 0.4 : 0.1, volume: 0.06, delay: i * 0.1});
                }
            }
        };
    })();

    var soundButton = find("sound");
    function syncSoundButton() {
        soundButton.setAttribute("aria-pressed", Sound.isEnabled() ? "true" : "false");
    }
    soundButton.addEventListener("click", function () {
        Sound.setEnabled(!Sound.isEnabled());
        syncSoundButton();
    });
    syncSoundButton();

    /* Сцена. */

    // Прописные и цифры акцидентного шрифта кеглем 100px: отступ сверху и высота.
    var CAP_TOP = 14;
    var CAP_HEIGHT = 66;

    // Растягивает строку точно в прямоугольник.
    function stretch(node, width, height) {
        if (node.offsetWidth && width && height) {
            node.style.transform = "scale(" + width / node.offsetWidth + "," + height / CAP_HEIGHT + ") translateY(" + -CAP_TOP + "px)";
        }
    }

    var positions = {burroughs: {speak: 0, listen: 0}, mission: {speak: 0, listen: 0}};

    // Крупный план вдвоём: говорящий впереди целиком, слушатель за ним у края.
    // Все числа — в пикселях рисунка, фигура занимает около 104 из 128.
    function layoutStage() {
        var width = stage.clientWidth;
        var height = stage.clientHeight;
        if (!width || !height) {
            return;
        }
        var dpr = window.devicePixelRatio || 1;
        var scale = Math.max(1, Math.floor(Math.min(width / 104, height / 104) * dpr + 0.001)) / dpr;
        var columns = width / scale;
        stage.style.setProperty("--s", scale);
        stage.style.setProperty("--sink", Math.max(0, Math.min(14, Math.ceil(119 - height / scale))));
        positions = {
            burroughs: {speak: -14, listen: Math.min(-14, Math.round(columns - 178))},
            mission: {speak: 8, listen: Math.max(8, Math.round(172 - columns))}
        };
        stretch(stageTitle, width, height);
    }

    function pose(speaker) {
        Object.keys(characters).forEach(function (id) {
            characters[id].style.setProperty("--x", positions[id][id === speaker ? "speak" : "listen"]);
            characters[id].classList.toggle("is-speaking", id === speaker);
        });
    }

    function offstage() {
        characters.burroughs.style.setProperty("--x", -110);
        characters.mission.style.setProperty("--x", 122);
    }

    // Длинная реплика уменьшается, пока не поместится на бумагу.
    function fitText() {
        textNode.style.fontSize = "";
        var size = parseFloat(window.getComputedStyle(textNode).fontSize);
        var paperStyle = window.getComputedStyle(paper);
        var room = paper.clientHeight - parseFloat(paperStyle.paddingTop) - parseFloat(paperStyle.paddingBottom);
        while (textNode.offsetHeight > room + 1 && size > 18) {
            size -= 1;
            textNode.style.fontSize = size + "px";
        }
    }

    window.addEventListener("resize", function () {
        if (view === "play") {
            layoutStage();
            if (run && run.index >= 0) {
                pose(run.lines[run.index].speaker);
                fitText();
            }
        } else if (view === "result") {
            stretchScore();
        }
    });

    /* Анимация персонажей: лента кадров 128×128 рисуется на canvas. */

    // ANIMS:начало — собирает scripts/character-anims.sh, руками не править.
    var ANIMS = {
        burroughs: {
            idle: {from: 0, ms: [700, 260, 700, 260, 520, 60, 110, 60, 480, 260, 380, 620, 260, 320]},
            talk: {from: 14, ms: [80, 90, 110, 80, 90, 70, 100, 80, 70, 90, 100, 110]},
            wink: {from: 26, ms: [60, 50, 80, 520, 60, 420, 80]},
            camera: {from: 33, ms: [70, 240, 90, 800, 70, 170, 70, 620, 80]}
        },
        mission: {
            idle: {from: 0, ms: [700, 260, 420, 120, 260, 260, 480, 70, 130, 70, 420, 260, 760, 260, 320]},
            talk: {from: 15, ms: [80, 100, 120, 90, 70, 110, 80, 70, 120, 90, 90, 110]},
            wink: {from: 27, ms: [60, 50, 80, 240, 280, 60, 420, 80]},
            camera: {from: 35, ms: [70, 240, 90, 800, 70, 170, 70, 620, 80]}
        }
    };
    // ANIMS:конец

    var FRAME = 128;

    // base — покой или речь по кругу; once — реакция, играет один раз поверх base.
    function createActor(id) {
        var context = characters[id].querySelector("canvas").getContext("2d");
        var sheet = null;
        var base = "idle";
        var once = "";
        var frame = 0;
        var left = 0;

        function clip() {
            return ANIMS[id][once || base];
        }

        function show() {
            var current = clip();
            // Без движения: покой и речь — неподвижный рисунок, реакция — один самый долгий кадр.
            if (reducedMotion) {
                frame = once ? current.ms.indexOf(Math.max.apply(null, current.ms)) : 0;
            }
            left += reducedMotion && once ? RESULT_MS : current.ms[frame];
            if (!sheet) {
                return;
            }
            var cell = reducedMotion && !once ? ANIMS[id].idle.from : current.from + frame;
            var columns = sheet.width / FRAME;
            context.clearRect(0, 0, FRAME, FRAME);
            context.drawImage(sheet, cell % columns * FRAME, Math.floor(cell / columns) * FRAME, FRAME, FRAME, 0, 0, FRAME, FRAME);
        }

        function restart() {
            frame = 0;
            left = 0;
            show();
        }

        return {
            setSheet: function (image) {
                sheet = image;
            },
            reset: function () {
                base = "idle";
                once = "";
                restart();
            },
            setBase: function (name) {
                if (base === name) {
                    return;
                }
                base = name;
                if (!once) {
                    restart();
                }
            },
            react: function (name) {
                once = name;
                restart();
            },
            stopReaction: function () {
                if (once) {
                    once = "";
                    restart();
                }
            },
            tick: function (elapsed) {
                left -= elapsed;
                while (left <= 0) {
                    frame += 1;
                    if (reducedMotion || frame >= clip().ms.length) {
                        frame = 0;
                        once = "";
                    }
                    show();
                }
            }
        };
    }

    var actors = {burroughs: createActor("burroughs"), mission: createActor("mission")};

    // Часы персонажей идут, пока открыт раунд.
    function animateActors() {
        var mine = generation;
        var last = window.performance.now();
        actors.burroughs.reset();
        actors.mission.reset();
        function step() {
            if (mine !== generation || view !== "play") {
                return;
            }
            // После свёрнутого окна анимация продолжается с того же места.
            var now = window.performance.now();
            var elapsed = Math.min(now - last, 250);
            last = now;
            actors.burroughs.tick(elapsed);
            actors.mission.tick(elapsed);
            window.requestAnimationFrame(step);
        }
        window.requestAnimationFrame(step);
    }

    // Рот движется, пока реплика печатается и звучит голос; остальные в покое.
    function setTalking(speaker) {
        Object.keys(actors).forEach(function (id) {
            actors[id].setBase(id === speaker ? "talk" : "idle");
        });
    }

    function loadImage(src) {
        return new Promise(function (resolve, reject) {
            var image = new Image();
            image.onload = function () {
                resolve(image);
            };
            image.onerror = reject;
            image.src = src;
        });
    }

    // Название уровня и счёт растягиваются по ширине строки, поэтому шрифт нужен заранее.
    var assetsReady = null;
    function loadAssets() {
        if (!assetsReady) {
            assetsReady = Promise.all([
                loadImage(texts.burroughsSrc),
                loadImage(texts.captainSrc),
                loadImage(texts.burroughsAnims).then(actors.burroughs.setSheet),
                loadImage(texts.captainAnims).then(actors.mission.setSheet),
                document.fonts ? document.fonts.load('900 100px "Sofia Sans Extra Condensed"', "Раз0").catch(function () {}) : null
            ]);
            assetsReady.catch(function () {
                assetsReady = null;
            });
        }
        return assetsReady;
    }

    /* Сеть. */

    // options: method, body, run — ключ попытки вместо initData.
    function api(url, options) {
        var headers = {};
        if (options.run) {
            headers["X-Game-Run"] = options.run;
        } else {
            headers["X-Telegram-Init-Data"] = initData;
        }
        if (options.body) {
            headers["Content-Type"] = "application/json";
        }
        return fetch(url, {
            method: options.method || "GET",
            headers: headers,
            body: options.body ? JSON.stringify(options.body) : undefined,
            cache: "no-store",
            credentials: "same-origin"
        }).then(function (response) {
            if (!response.ok) {
                var error = new Error("request failed");
                error.status = response.status;
                throw error;
            }
            return response.json();
        });
    }

    // Возвращает false, если дело не в доступе.
    function showAccessError(error) {
        if (error.status === 401) {
            setView("expired");
        } else if (error.status === 403) {
            setView("nonmember");
        } else {
            return false;
        }
        return true;
    }

    /* Обучение показывается один раз. Отметка лежит в CloudStorage Telegram, общем
       для устройств игрока; где его нет или он молчит — в localStorage. */

    var Tutorial = (function () {
        var KEY = "misk_games_tutorial";
        // Тестовая среда: обучение при каждом запуске, отметка не нужна.
        if (root.hasAttribute("data-tutorial-always")) {
            return {passed: Promise.resolve(false), pass: function () {}};
        }
        var cloud = webApp && webApp.isVersionAtLeast && webApp.isVersionAtLeast("6.9") ? webApp.CloudStorage : null;

        function local() {
            try {
                return window.localStorage.getItem(KEY) === "done";
            } catch (error) {
                return false;
            }
        }

        var tutorial = {
            passed: new Promise(function (resolve) {
                if (local() || !cloud || !initData) {
                    resolve(local());
                    return;
                }
                window.setTimeout(resolve, 1500, false);
                try {
                    cloud.getItem(KEY, function (error, value) {
                        resolve(!error && value === "done");
                    });
                } catch (error) {
                    resolve(false);
                }
            }),
            pass: function () {
                tutorial.passed = Promise.resolve(true);
                try {
                    window.localStorage.setItem(KEY, "done");
                } catch (error) {
                    // Хранилище запрещено: останется отметка в CloudStorage.
                }
                try {
                    if (cloud) {
                        cloud.setItem(KEY, "done");
                    }
                } catch (error) {
                    // Старый клиент: останется отметка в localStorage.
                }
            }
        };
        return tutorial;
    })();

    /* Уровни. */

    function loadLevels() {
        setView("loading");
        api(LEVELS_URL, {}).then(function (data) {
            levels = data.levels || [];
            player = {name: data.name, suggested: data.suggested_name};
            if (!levels.length) {
                setView("empty");
                return;
            }
            renderLevels();
            // «Моё» открывает игру с #name, чтобы сменить имя.
            if (window.location.hash === "#name") {
                window.history.replaceState(null, "", window.location.pathname);
                openName("me");
                return;
            }
            setView("levels");
        }).catch(function (error) {
            if (!showAccessError(error)) {
                setView("error");
            }
        });
    }

    function pixelEyes() {
        var eyes = element("span", "game-eyes");
        eyes.setAttribute("aria-hidden", "true");
        eyes.setAttribute("data-pixel-scale", "116");
        [["is-b", texts.burroughsSrc], ["is-m", texts.captainSrc]].forEach(function (item) {
            var image = element("img", "game-px " + item[0]);
            image.src = item[1];
            image.alt = "";
            var cell = element("span");
            cell.appendChild(image);
            eyes.appendChild(cell);
        });
        return eyes;
    }

    function renderLevels() {
        var list = find("levels");
        list.textContent = "";
        levels.forEach(function (level, index) {
            var played = level.rank > 0;
            var card = element(played ? "div" : "button", "game-level" + (played ? " game-level--played" : ""));
            var head = element("span", "game-level__head game-label");
            head.appendChild(element("span", "", texts.textLevel + " " + pad2(index + 1)));
            head.appendChild(element("span", "", texts.textLines + ": " + level.lines_total));
            var title = element("span", "game-level__title", level.title);
            // Шесть букв при 33.5cqi занимают всю ширину; длиннее — мельче.
            title.style.fontSize = Math.min(33.5, 201 / Array.from(level.title).length) + "cqi";
            [head, title, pixelEyes()].forEach(function (node) {
                card.appendChild(node);
            });
            if (played) {
                card.appendChild(playedActions(level));
            } else {
                var best = element("span", "game-level__best");
                best.appendChild(element("span", "game-label", texts.textBest));
                best.appendChild(element("b", "", texts.textNoScore));
                card.appendChild(best);
                card.appendChild(element("span", "game-cta", texts.textStart));
                card.type = "button";
                card.addEventListener("click", function () {
                    startLevel(level);
                });
            }
            list.appendChild(card);
        });
    }

    // Уровень пройден: результат с местом открывает таблицу, рядом — новая попытка.
    function playedActions(level) {
        var split = element("div", "game-split");
        var result = element("button", "game-split__result");
        result.type = "button";
        result.setAttribute("aria-label", texts.textResult + ": " + level.best_score + ", " + level.rank + "/" + level.players);
        var data = element("span", "game-split__data");
        data.appendChild(element("span", "game-split__score", String(level.best_score)));
        var place = element("span", "game-split__place", String(level.rank));
        place.appendChild(element("small", "", "/" + level.players));
        data.appendChild(place);
        result.appendChild(data);
        result.appendChild(document.createTextNode(texts.textResult));
        result.addEventListener("click", function () {
            openTable(level);
        });
        var replay = element("button", "game-split__replay", texts.textReplay);
        replay.type = "button";
        replay.addEventListener("click", function () {
            startLevel(level);
        });
        split.appendChild(result);
        split.appendChild(replay);
        return split;
    }

    // Таблица без новой попытки.
    function openTable(level) {
        stopRun();
        currentLevel = level;
        runError.hidden = true;
        var mine = generation;
        api(LEVELS_URL + "/levels/" + encodeURIComponent(level.slug) + "/leaderboard", {}).then(function (data) {
            if (mine === generation) {
                leaderboard = data;
                showTable();
            }
        }).catch(function (error) {
            if (mine === generation && !showAccessError(error)) {
                setView("error");
            }
        });
    }

    /* Раунд. */

    function stopRun() {
        generation += 1;
        clearTimers();
        Sound.stopAll();
        run = null;
        starting = false;
    }

    function backToLevels() {
        stopRun();
        runError.hidden = true;
        setView("levels");
    }

    function startLevel(level) {
        if (starting) {
            return;
        }
        // Сброс до разблокировки звука: нажатие на уровень — жест для браузера.
        stopRun();
        Sound.unlock();
        starting = true;
        currentLevel = level;
        runError.hidden = true;
        var mine = generation;
        Promise.all([Tutorial.passed, loadAssets()]).then(function (values) {
            var url = LEVELS_URL + "/levels/" + encodeURIComponent(level.slug) + "/runs" + (values[0] ? "" : "?tutorial=1");
            return mine === generation ? api(url, {method: "POST"}) : null;
        }).then(function (data) {
            if (mine !== generation) {
                return;
            }
            starting = false;
            beginRun(data);
        }).catch(function (error) {
            if (mine !== generation) {
                return;
            }
            starting = false;
            if (!showAccessError(error)) {
                setView("levels");
                runError.hidden = false;
            }
        });
    }

    function beginRun(data) {
        run = {
            key: data.run,
            typeMs: data.type_ms,
            lines: data.lines,
            index: -1,
            score: 0,
            marks: [],
            resolved: false,
            tutorial: data.tutorial || null,
            waiting: false,
            seenStep: 0,
            startedAt: 0,
            taps: [],
            finishing: false
        };
        finishError.hidden = true;
        play.className = "game-screen game-play is-entering";
        paper.className = "game-paper";
        textNode.textContent = "";
        stamp.hidden = true;
        speakerNode.hidden = true;
        stageTitle.textContent = currentLevel.title;
        setTimeBar(0);
        renderHud();
        setView("play");
        animateActors();
        layoutStage();
        offstage();
        void stage.offsetWidth; // положение за кадром должно попасть в отрисовку
        pose("");
        later(function () {
            play.classList.remove("is-entering");
            playLine(0);
        }, enterDelay);
    }

    function renderHud() {
        scoreNode.textContent = String(run.score);
        find("line").textContent = pad2(Math.max(run.index, 0) + 1) + "/" + pad2(run.lines.length);
        var pips = find("pips");
        pips.textContent = "";
        run.lines.forEach(function (line, index) {
            var mark = run.marks[index];
            pips.appendChild(element("i", mark ? "is-" + mark : index === run.index ? "is-now" : ""));
        });
    }

    // Полоса показывает время всей реплики: отсчёт от слова выдал бы, где оно.
    function setTimeBar(duration) {
        timeNode.className = "";
        if (duration > 0) {
            void timeNode.offsetWidth;
            timeNode.style.animationDuration = duration + "ms";
            timeNode.className = "is-running";
        }
    }

    function playLine(index) {
        var line = run.lines[index];
        var chars = Array.from(line.text);
        var duration = chars.length * run.typeMs + line.hold_ms;
        run.index = index;
        run.resolved = false;
        play.classList.remove("is-resolved", "is-hit");
        // Реакция на прошлое нажатие не мешает новой реплике; у слушателя она доиграет.
        actors[line.speaker].stopReaction();
        setTalking(line.speaker);
        play.setAttribute("data-speaker", line.speaker === "burroughs" ? "b" : "m");
        paper.className = "game-paper";
        stamp.hidden = true;
        speakerNode.hidden = false;
        speakerNode.textContent = line.speaker === "burroughs" ? texts.textBurroughs : texts.textMission;

        textNode.textContent = "";
        var word = null;
        var nodes = chars.map(function (char, position) {
            var node = element("span", "c" + (position > 0 ? " is-hidden" : ""), char);
            node.setAttribute("data-index", String(position));
            // Слово не рвётся при переносе: строка ломается только на пробелах.
            if (char === " ") {
                word = null;
                textNode.appendChild(node);
            } else {
                if (!word) {
                    word = element("span", "w");
                    textNode.appendChild(word);
                }
                word.appendChild(node);
            }
            return node;
        });
        fitText();
        pose(line.speaker);
        renderHud();
        setTimeBar(duration);
        run.startedAt = window.performance.now();
        run.nodes = nodes;
        run.lineOver = false;
        run.resultSeen = false;
        Sound.speak(line.speaker, chars[0], 0);
        if (index === 0 && run.tutorial) {
            typeChars(1, run.tutorial.end);
            later(waitForHintTap, (run.tutorial.end - 1) * run.typeMs);
            return;
        }
        typeToEnd(1);
    }

    // Печатает буквы [from, to), первую — через один шаг.
    function typeChars(from, to) {
        var speaker = run.lines[run.index].speaker;
        for (var i = from; i < to; i += 1) {
            later(showChar.bind(null, run.nodes[i], speaker, run.nodes[i].textContent, i / run.nodes.length), (i - from + 1) * run.typeMs);
        }
    }

    function typeToEnd(from) {
        var typing = (run.nodes.length - from + 1) * run.typeMs;
        setTalking(run.lines[run.index].speaker);
        typeChars(from, run.nodes.length);
        later(function () {
            setTalking("");
        }, typing);
        later(function () {
            run.lineOver = true;
            advance();
        }, typing + run.lines[run.index].hold_ms);
    }

    // Следующая реплика начинается, когда вышло время этой и игрок увидел итог нажатия.
    function advance() {
        if (!run.lineOver || (run.resolved && !run.resultSeen)) {
            return;
        }
        if (run.index + 1 < run.lines.length) {
            playLine(run.index + 1);
        } else {
            leaveStage();
            finishRun();
        }
    }

    // Новый вызов отменяет прежний срок.
    function allowAdvance(index, delay) {
        run.seenStep += 1;
        var step = run.seenStep;
        later(function () {
            if (run.index === index && run.seenStep === step) {
                run.resultSeen = true;
                advance();
            }
        }, delay);
    }

    // Обучение: слово появилось, время остановлено, слово мигает до нажатия.
    function waitForHintTap() {
        run.waiting = true;
        setTalking("");
        play.classList.add("is-waiting");
        markWord(run.tutorial, "is-hint", true);
    }

    function markWord(range, className, on) {
        for (var i = range.start; i < range.end; i += 1) {
            run.nodes[i].classList.toggle(className, on);
        }
    }

    function endTutorial() {
        var from = run.tutorial.end;
        markWord(run.tutorial, "is-hint", false);
        run.waiting = false;
        run.tutorial = null;
        play.classList.remove("is-waiting");
        typeToEnd(from);
    }

    function showChar(node, speaker, char, progress) {
        node.classList.remove("is-hidden");
        Sound.speak(speaker, char, progress);
    }

    function leaveStage() {
        play.classList.add("is-leaving");
        textNode.textContent = "";
        stamp.hidden = true;
        speakerNode.hidden = true;
        run.resolved = true;
        setTimeBar(0);
        offstage();
    }

    // Буквы узкие, палец широкий: берём ближайшую к касанию видимую букву.
    function nearestChar(x, y) {
        var nodes = textNode.querySelectorAll(".c:not(.is-hidden)");
        var best = null;
        var bestDistance = TAP_RADIUS * TAP_RADIUS;
        for (var i = 0; i < nodes.length; i += 1) {
            var box = nodes[i].getBoundingClientRect();
            var dx = Math.max(box.left - x, 0, x - box.right);
            var dy = Math.max(box.top - y, 0, y - box.bottom);
            var distance = dx * dx + dy * dy;
            if (distance < bestDistance) {
                bestDistance = distance;
                best = nodes[i];
            }
        }
        return best;
    }

    // pointerdown, а не click: реплика может смениться, пока палец на экране.
    paper.addEventListener("pointerdown", function (event) {
        if (!run || run.index < 0 || run.resolved || event.isPrimary === false || event.button > 0) {
            return;
        }
        var target = nearestChar(event.clientX, event.clientY);
        if (!target) {
            return;
        }
        var index = run.index;
        var charIndex = Number(target.getAttribute("data-index"));
        var elapsed = Math.max(0, Math.round(window.performance.now() - run.startedAt));
        if (run.tutorial) {
            // В обучении засчитывается только мигающее слово, время стоит на его появлении.
            if (!run.waiting || charIndex < run.tutorial.start || charIndex >= run.tutorial.end) {
                return;
            }
            elapsed = (run.tutorial.end - 1) * run.typeMs;
            endTutorial();
            Tutorial.pass();
        }
        var mine = generation;
        run.resolved = true;
        play.classList.add("is-resolved");
        allowAdvance(index, TAP_WAIT_MS);
        run.taps.push(api(API + "taps", {
            method: "POST",
            run: run.key,
            body: {
                position: run.lines[index].position,
                char_index: charIndex,
                elapsed_ms: elapsed
            }
        }).catch(function () {
            return {hit: false, score: run ? run.score : 0};
        }).then(function (result) {
            if (mine === generation) {
                showTap(index, result);
            }
        }));
    });

    function showTap(index, result) {
        run.marks[index] = result.hit ? "hit" : "miss";
        run.score = Math.max(run.score, result.score);
        renderHud();
        if (result.hit) {
            Sound.hit();
            scoreNode.classList.add("is-up");
            later(function () {
                scoreNode.classList.remove("is-up");
            }, 240);
        } else {
            Sound.miss();
        }
        haptic(result.hit ? "hit" : "miss");
        // Ответ мог прийти, когда на экране уже следующая реплика.
        if (run.index !== index || !textNode.firstChild) {
            return;
        }
        actors[run.lines[index].speaker].react(result.hit ? "wink" : "camera");
        stamp.hidden = false;
        stamp.className = "game-stamp" + (result.hit ? "" : " is-miss");
        stamp.textContent = result.hit ? "+" + result.points : texts.textMiss;
        if (result.hit) {
            play.classList.add("is-hit");
            markWord(result, "is-found", true);
        } else {
            paper.classList.add("is-miss");
        }
        allowAdvance(index, RESULT_MS);
    }

    function finishRun() {
        if (!run || run.finishing) {
            return;
        }
        run.finishing = true;
        finishError.hidden = true;
        var mine = generation;
        var exit = new Promise(function (resolve) {
            window.setTimeout(resolve, enterDelay);
        });
        var finished = Promise.all(run.taps).then(function () {
            return mine === generation ? api(API + "finish", {method: "POST", run: run.key}) : null;
        });
        Promise.all([finished, exit]).then(function (values) {
            if (mine === generation) {
                showResult(values[0]);
            }
        }).catch(function () {
            if (mine === generation) {
                run.finishing = false;
                finishError.hidden = false;
            }
        });
    }

    /* Результат. */

    var resultScore = find("result-score");

    function stretchScore() {
        // Ширина по итоговому числу, чтобы цифры не прыгали, пока счёт набегает.
        var shown = resultScore.textContent;
        resultScore.textContent = resultScore.getAttribute("data-total");
        stretch(resultScore, resultScore.parentNode.clientWidth, resultScore.parentNode.clientHeight);
        resultScore.textContent = shown;
    }

    function countUp(total) {
        resultScore.setAttribute("data-total", String(total));
        resultScore.textContent = String(total);
        stretchScore();
        if (reducedMotion || total === 0) {
            return;
        }
        var steps = 12;
        for (var i = 0; i <= steps; i += 1) {
            later(function (value) {
                resultScore.textContent = String(value);
            }.bind(null, Math.round(total * i / steps)), i * 60);
        }
    }

    function showResult(data) {
        Sound.finish(data.hits);
        leaderboard = data.leaderboard;
        player = {name: data.name, suggested: data.suggested_name};
        find("record").hidden = data.score <= currentLevel.best_score;
        find("found").textContent = data.hits + " " + texts.textOf + " " + data.lines_total;
        find("name-score").textContent = String(data.score);
        currentLevel.best_score = Math.max(currentLevel.best_score, data.score);
        var mine = leaderboard.me || leaderboard.rows.filter(function (row) {
            return row.me;
        })[0];
        if (!currentLevel.rank) {
            currentLevel.players += 1;
        }
        currentLevel.rank = mine ? mine.rank : 1;
        renderLevels();

        var words = find("words");
        words.textContent = "";
        run.lines.forEach(function (line) {
            var found = data.found.filter(function (item) {
                return item.position === line.position;
            })[0];
            var item = element("li", "game-word" + (found ? "" : " game-word--missed"), found ? found.label : "");
            if (found) {
                item.appendChild(element("b", "", "+" + found.points));
            } else {
                item.setAttribute("aria-hidden", "true");
            }
            words.appendChild(item);
        });
        setView("result");
        countUp(data.score);
    }

    /* Имя: четыре ячейки и сетка букв, как в аркадных автоматах. */

    var NAME_LENGTH = 4;
    var PAGES = [
        {label: "АБВ", chars: "АБВГДЕЁЖЗИЙКЛМНОПРСТУФХЦЧШЩЪЫЬЭЮЯ"},
        {label: "ABC", chars: "ABCDEFGHIJKLMNOPQRSTUVWXYZ"},
        {label: "123", chars: "1234567890"}
    ];
    var nameDone = find("name-done");
    var nameError = find("name-error");
    // fresh — на экране подсказка: первая же буква стирает её целиком.
    var entry = {letters: [], cursor: 0, page: 0, fresh: true, from: "", saving: false};

    // from — куда вернуться: "table" или "me".
    function openName(from) {
        var value = player.name || player.suggested;
        entry = {
            letters: value === "????" ? [] : Array.from(value),
            cursor: 0,
            page: /^[A-Z]/.test(value) ? 1 : 0,
            fresh: true,
            from: from,
            saving: false
        };
        nameError.hidden = true;
        if (from === "me") {
            find("name-score").textContent = "";
        }
        renderName();
        setView("name");
    }

    function typeLetter(char) {
        if (entry.saving) {
            return;
        }
        if (entry.fresh) {
            entry.letters = [];
            entry.cursor = 0;
            entry.fresh = false;
        }
        entry.cursor = Math.min(entry.cursor, NAME_LENGTH - 1);
        entry.letters[entry.cursor] = char;
        entry.cursor += 1;
        Sound.key();
        haptic("select");
        renderName();
    }

    function eraseLetter() {
        if (entry.saving) {
            return;
        }
        if (entry.fresh) {
            entry.cursor = entry.letters.length;
            entry.fresh = false;
        }
        entry.cursor = Math.max(0, Math.min(entry.cursor, entry.letters.length) - 1);
        entry.letters.splice(entry.cursor, 1);
        renderName();
    }

    function keyButton(parent, label, onClick, className) {
        var button = element("button", className, label);
        button.type = "button";
        button.addEventListener("click", onClick);
        parent.appendChild(button);
        return button;
    }

    function renderName() {
        var slots = find("slots");
        var tabs = find("tabs");
        var keys = find("keys");
        slots.textContent = "";
        tabs.textContent = "";
        keys.textContent = "";
        for (var i = 0; i < NAME_LENGTH; i += 1) {
            (function (index) {
                var letter = entry.letters[index] || "";
                keyButton(slots, letter, function () {
                    entry.cursor = Math.min(index, entry.letters.length);
                    entry.fresh = false;
                    renderName();
                }, "game-slot" + (index === entry.cursor ? " is-cursor" : "")).setAttribute("aria-label", texts.textSlot + " " + (index + 1) + ": " + (letter || "—"));
            })(i);
        }
        PAGES.forEach(function (page, index) {
            keyButton(tabs, page.label, function () {
                entry.page = index;
                renderName();
            }).setAttribute("aria-pressed", index === entry.page ? "true" : "false");
        });
        keyButton(tabs, "←", eraseLetter).setAttribute("aria-label", texts.textErase);
        keys.className = "game-keys" + (entry.page === 2 ? " game-keys--num" : "");
        Array.from(PAGES[entry.page].chars).forEach(function (char) {
            keyButton(keys, char, function () {
                typeLetter(char);
            });
        });
        nameDone.disabled = entry.saving || !entry.letters.length;
    }

    function leaveName() {
        if (entry.from === "me") {
            window.location.href = "/app/me";
        } else {
            showTable();
        }
    }

    function saveName() {
        if (entry.saving || !entry.letters.length) {
            return;
        }
        entry.saving = true;
        nameError.hidden = true;
        renderName();
        // После игры имя сохраняется по ключу попытки: initData мог истечь.
        api(API + "name", {method: "POST", run: run ? run.key : "", body: {name: entry.letters.join("")}}).then(function (data) {
            player.name = data.name;
            if (leaderboard) {
                leaderboard.rows.concat(leaderboard.me || []).forEach(function (row) {
                    if (row.me) {
                        row.name = data.name;
                    }
                });
            }
            Sound.hit();
            leaveName();
        }).catch(function () {
            entry.saving = false;
            nameError.hidden = false;
            renderName();
        });
    }

    nameDone.addEventListener("click", saveName);
    document.addEventListener("keydown", function (event) {
        if (view !== "name" || event.ctrlKey || event.metaKey || event.altKey) {
            return;
        }
        if (event.key === "Backspace") {
            event.preventDefault();
            eraseLetter();
        } else if (event.key === "Enter" && (event.target === document.body || event.target === nameDone)) {
            event.preventDefault();
            saveName();
        } else if (/^[а-яёa-z0-9]$/i.test(event.key)) {
            typeLetter(event.key.toUpperCase());
        }
    });

    /* Таблица: приходит вместе с результатом, отдельный запрос не нужен. */

    function tableRow(row) {
        var item = element("li", row.me ? "is-me" : "");
        [row.rank, row.name, row.score].forEach(function (value) {
            item.appendChild(element("span", "", String(value)));
        });
        if (row.me) {
            // Нажатие на свою строку меняет имя.
            var rename = element("button");
            rename.type = "button";
            rename.setAttribute("aria-label", texts.textRename);
            rename.addEventListener("click", function () {
                openName("table");
            });
            item.appendChild(rename);
        }
        return item;
    }

    function showTable() {
        var table = find("table");
        table.textContent = "";
        leaderboard.rows.forEach(function (row) {
            table.appendChild(tableRow(row));
        });
        for (var i = leaderboard.rows.length; i < TABLE_ROWS; i += 1) {
            var empty = element("li", "is-empty");
            empty.setAttribute("aria-hidden", "true");
            empty.appendChild(element("span", "", String(i + 1)));
            table.appendChild(empty);
        }
        if (leaderboard.me) {
            table.appendChild(tableRow(leaderboard.me));
        }
        setView("table");
    }

    /* Кнопки и выход. */

    find("retry").addEventListener("click", loadLevels);
    find("finish-retry").addEventListener("click", finishRun);
    find("next").addEventListener("click", function () {
        if (player.name) {
            showTable();
        } else {
            openName("table");
        }
    });
    find("play-again").addEventListener("click", function () {
        startLevel(currentLevel);
    });
    var backButtons = root.querySelectorAll("[data-game-back]");
    for (var b = 0; b < backButtons.length; b += 1) {
        backButtons[b].addEventListener("click", backToLevels);
    }

    // Системная кнопка «Назад», см. initBackButton в miniapp.js.
    document.addEventListener("misk:back", function (event) {
        if (view === "name" && entry.from === "table") {
            event.preventDefault();
            showTable();
        } else if (view === "play" || view === "result" || view === "table") {
            event.preventDefault();
            backToLevels();
        }
    });

    document.addEventListener("visibilitychange", function () {
        if (!document.hidden) {
            return;
        }
        if (view === "play" || starting) {
            backToLevels();
        } else {
            Sound.stopAll();
        }
    });
    window.addEventListener("pagehide", function () {
        if (view === "play" || starting) {
            backToLevels();
        }
    });

    if (!initData) {
        setView("telegram");
        return;
    }
    loadLevels();
})();
