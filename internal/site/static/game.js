/* Игра «Секретные знания»: выбор уровня, раунд, результат и таблица. */
(function () {
    "use strict";

    var root = document.querySelector("[data-game]");
    if (!root) {
        return;
    }

    var webApp = window.Telegram && window.Telegram.WebApp;
    var initData = webApp && typeof webApp.initData === "string" ? webApp.initData : "";
    var levelsUrl = root.getAttribute("data-levels-url");
    var levelUrlBase = root.getAttribute("data-level-url");
    var tapUrl = root.getAttribute("data-tap-url");
    var finishUrl = root.getAttribute("data-finish-url");
    var burroughsSrc = root.getAttribute("data-burroughs-src");
    var captainSrc = root.getAttribute("data-captain-src");
    var texts = root.dataset;

    var reducedMotion = false;
    try {
        reducedMotion = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    } catch (error) {
        reducedMotion = false;
    }

    var timers = [];
    var generation = 0;
    var view = "loading";
    var levels = [];
    var currentLevel = null;
    var run = null;
    var lineIndex = -1;
    var tappedLines = {};
    var lineResults = {};
    var tapPromises = [];
    var finishing = false;
    var leaderboard = null;
    var starting = false;
    var exitDelay = reducedMotion ? 0 : 640;

    var stateNodes = root.querySelectorAll("[data-game-state]");
    var screenNodes = root.querySelectorAll("[data-game-screen]");
    var levelsList = root.querySelector("[data-game-levels-list]");
    var runError = root.querySelector("[data-game-run-error]");
    var finishError = root.querySelector("[data-game-finish-error]");
    var textNode = root.querySelector("[data-game-text]");
    var lineBlock = root.querySelector("[data-game-line-block]");
    var speakerNode = root.querySelector("[data-game-speaker]");
    var scoreNode = root.querySelector("[data-game-score]");
    var lineCounterNode = root.querySelector("[data-game-line]");
    var soundButton = root.querySelector("[data-game-sound]");
    var soundText = root.querySelector("[data-game-sound-text]");
    var stageNode = root.querySelector("[data-game-stage]");
    var scoreResultNode = root.querySelector("[data-game-result-score]");
    var foundResultNode = root.querySelector("[data-game-result-found]");
    var totalResultNode = root.querySelector("[data-game-result-total]");
    var wordsList = root.querySelector("[data-game-result-words]");
    var timeNode = root.querySelector("[data-game-time]");
    var stageTitle = root.querySelector("[data-game-stage-title]");
    var tableStatus = root.querySelector("[data-game-table-status]");
    var tableBody = root.querySelector("[data-game-table-rows]");
    var tableEmpty = root.querySelector("[data-game-table-empty]");
    var tableError = root.querySelector("[data-game-table-error]");
    var tableMe = root.querySelector("[data-game-table-me]");
    var tableMeRow = root.querySelector("[data-game-table-me-row]");
    var playAgainButton = root.querySelector("[data-game-play-again]");

    var STATES = ["loading", "telegram", "expired", "nonmember", "error", "empty"];
    var SCREENS = ["levels", "play", "result", "table"];

    function setView(next) {
        view = next;
        for (var i = 0; i < stateNodes.length; i += 1) {
            stateNodes[i].hidden = stateNodes[i].getAttribute("data-game-state") !== next;
        }
        for (var j = 0; j < screenNodes.length; j += 1) {
            screenNodes[j].hidden = screenNodes[j].getAttribute("data-game-screen") !== next;
        }
        if (next !== "levels" && runError) {
            runError.hidden = true;
        }
        if (next !== "play" && finishError) {
            finishError.hidden = true;
        }
    }

    function pad2(value) {
        return value < 10 ? "0" + value : String(value);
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

    function syncSoundButton() {
        if (!soundButton || !soundText) {
            return;
        }
        var enabled = Sound.isEnabled();
        soundText.textContent = enabled ? texts.textSoundOn : texts.textSoundOff;
        soundButton.setAttribute("aria-pressed", enabled ? "true" : "false");
        soundButton.setAttribute("aria-label", texts.textSoundToggle);
    }

    if (soundButton) {
        soundButton.addEventListener("click", function () {
            Sound.setEnabled(!Sound.isEnabled());
            syncSoundButton();
        });
    }
    syncSoundButton();

    /* Анимация персонажей: въезд и выезд ступенями, покачивание говорящего. */

    function characterSlots() {
        return {
            burroughs: root.querySelector('[data-game-char="burroughs"]'),
            mission: root.querySelector('[data-game-char="mission"]')
        };
    }

    function enterCharacters() {
        var slots = characterSlots();
        if (slots.burroughs) {
            slots.burroughs.classList.add("is-entered");
        }
        if (slots.mission) {
            slots.mission.classList.add("is-entered");
        }
    }

    function exitCharacters() {
        var slots = characterSlots();
        if (slots.burroughs) {
            slots.burroughs.classList.remove("is-entered", "is-speaking");
        }
        if (slots.mission) {
            slots.mission.classList.remove("is-entered", "is-speaking");
        }
    }

    function resetCharacters() {
        exitCharacters();
    }

    function setSpeaker(speaker) {
        var slots = characterSlots();
        if (slots.burroughs) {
            slots.burroughs.classList.toggle("is-speaking", speaker === "burroughs");
        }
        if (slots.mission) {
            slots.mission.classList.toggle("is-speaking", speaker === "mission");
        }
    }

    // Говорящий покачивается, пока реплика печатается, и замирает на паузе.
    function setTalking(talking) {
        if (stageNode) {
            stageNode.classList.toggle("is-talking", talking);
        }
    }

    // Полоса под репликой показывает, сколько времени осталось.
    function startTimeBar(duration) {
        if (!timeNode) {
            return;
        }
        timeNode.classList.remove("is-running");
        if (duration > 0) {
            void timeNode.offsetWidth; // перезапуск анимации
            timeNode.style.animationDuration = duration + "ms";
            timeNode.classList.add("is-running");
        }
    }

    function layoutCharacters() {
        if (!stageNode) {
            return;
        }
        var width = stageNode.clientWidth || root.clientWidth || 360;
        var dpr = window.devicePixelRatio || 1;
        var k = Math.floor((width * dpr) / (128 * 2));
        if (!isFinite(k) || k < 1) {
            k = 1;
        }
        var size = (128 * k) / dpr;
        stageNode.style.setProperty("--char-size", size + "px");
        stageNode.style.setProperty("--char-slide", Math.round(size) + "px");
    }

    window.addEventListener("resize", layoutCharacters);

    function loadImage(src) {
        return new Promise(function (resolve, reject) {
            var image = new Image();
            image.onload = function () {
                resolve(image);
            };
            image.onerror = function () {
                reject(new Error("character image failed"));
            };
            image.src = src;
        });
    }

    var charactersReady = Promise.all([loadImage(burroughsSrc), loadImage(captainSrc)]);

    /* Сеть. */

    function apiFetch(url, options) {
        var opts = options || {};
        opts.cache = "no-store";
        opts.credentials = "same-origin";
        return fetch(url, opts);
    }

    function levelRequestHeaders() {
        var headers = {};
        if (initData) {
            headers["X-Telegram-Init-Data"] = initData;
        }
        return headers;
    }

    function runHeaders(extra) {
        var headers = {"X-Game-Run": run ? run.key : ""};
        if (extra) {
            for (var key in extra) {
                if (Object.prototype.hasOwnProperty.call(extra, key)) {
                    headers[key] = extra[key];
                }
            }
        }
        return headers;
    }

    function routeAccessError(response) {
        if (response.status === 401) {
            setView("expired");
            return true;
        }
        if (response.status === 403) {
            setView("nonmember");
            return true;
        }
        return false;
    }

    /* Уровни. */

    function loadLevels() {
        setView("loading");
        return apiFetch(levelsUrl, {method: "GET", headers: levelRequestHeaders()})
            .then(function (response) {
                if (routeAccessError(response)) {
                    return null;
                }
                if (!response.ok) {
                    throw new Error("levels request failed");
                }
                return response.json();
            })
            .then(function (data) {
                if (!data) {
                    return;
                }
                levels = Array.isArray(data.levels) ? data.levels : [];
                if (levels.length === 0) {
                    setView("empty");
                    return;
                }
                renderLevels();
                setView("levels");
            })
            .catch(function () {
                setView("error");
            });
    }

    function findLevel(slug) {
        for (var i = 0; i < levels.length; i += 1) {
            if (levels[i].slug === slug) {
                return levels[i];
            }
        }
        return null;
    }

    function renderLevels() {
        if (!levelsList) {
            return;
        }
        levelsList.textContent = "";
        for (var i = 0; i < levels.length; i += 1) {
            var level = levels[i];
            var item = document.createElement("li");
            item.className = "game-levels__item";
            var button = document.createElement("button");
            button.type = "button";
            button.className = "game-level";
            button.setAttribute("data-level-slug", level.slug);
            var number = document.createElement("span");
            number.className = "game-level__number";
            number.textContent = pad2(i + 1);
            var title = document.createElement("span");
            title.className = "game-level__title";
            title.textContent = level.title;
            var best = document.createElement("span");
            best.className = "game-level__best";
            var bestLabel = document.createElement("span");
            bestLabel.className = "game-level__best-label";
            bestLabel.textContent = texts.textBest;
            var bestValue = document.createElement("span");
            bestValue.className = "game-level__best-value";
            bestValue.textContent = level.best_score > 0 ? String(level.best_score) : texts.textNoScore;
            best.appendChild(bestLabel);
            best.appendChild(bestValue);
            button.appendChild(number);
            button.appendChild(title);
            button.appendChild(best);
            button.addEventListener("click", function () {
                var slug = this.getAttribute("data-level-slug");
                var chosen = findLevel(slug);
                if (chosen) {
                    Sound.unlock();
                    startLevel(chosen);
                }
            });
            item.appendChild(button);
            levelsList.appendChild(item);
        }
    }

    /* Раунд. */

    function clearTimers() {
        for (var i = 0; i < timers.length; i += 1) {
            window.clearTimeout(timers[i]);
        }
        timers = [];
    }

    function addTimer(fn, delay) {
        var id = window.setTimeout(fn, delay);
        timers.push(id);
        return id;
    }

    function stopRun() {
        generation += 1;
        clearTimers();
        Sound.stopAll();
        resetCharacters();
        run = null;
        lineIndex = -1;
        tappedLines = {};
        lineResults = {};
        tapPromises = [];
        finishing = false;
        if (lineBlock) {
            lineBlock.classList.remove("is-miss", "is-resolved", "is-hit");
        }
        startTimeBar(0);
        if (textNode) {
            textNode.textContent = "";
        }
        if (finishError) {
            finishError.hidden = true;
        }
    }

    function abortToLevels() {
        starting = false;
        stopRun();
        if (runError) {
            runError.hidden = true;
        }
        if (levels.length > 0) {
            setView("levels");
        } else {
            setView("loading");
        }
    }

    function startLevel(level) {
        if (starting) {
            return;
        }
        starting = true;
        stopRun();
        currentLevel = level;
        setView("levels");
        if (runError) {
            runError.hidden = true;
        }
        Sound.unlock();
        var myGeneration = generation;
        charactersReady
            .then(function () {
                if (myGeneration !== generation) {
                    return null;
                }
                return apiFetch(levelUrlBase + encodeURIComponent(level.slug) + "/runs", {
                    method: "POST",
                    headers: levelRequestHeaders()
                });
            })
            .then(function (response) {
                if (!response) {
                    return null;
                }
                if (myGeneration !== generation) {
                    return null;
                }
                if (routeAccessError(response)) {
                    starting = false;
                    return null;
                }
                if (response.status === 404) {
                    throw new Error("level not found");
                }
                if (!response.ok) {
                    throw new Error("run start failed");
                }
                return response.json();
            })
            .then(function (data) {
                if (!data || myGeneration !== generation) {
                    return;
                }
                starting = false;
                beginRun(data);
            })
            .catch(function () {
                if (myGeneration !== generation) {
                    return;
                }
                starting = false;
                if (view === "levels" && runError) {
                    runError.hidden = false;
                } else if (view !== "expired" && view !== "nonmember") {
                    setView("levels");
                    if (runError) {
                        runError.hidden = false;
                    }
                }
            });
    }

    function beginRun(data) {
        run = {
            key: data.run,
            typeMs: data.type_ms > 0 ? data.type_ms : 35,
            maxScore: data.max_score,
            lines: data.lines || []
        };
        lineIndex = -1;
        tappedLines = {};
        lineResults = {};
        tapPromises = [];
        finishing = false;
        setView("play");
        layoutCharacters();
        if (scoreNode) {
            scoreNode.textContent = "0";
        }
        if (speakerNode) {
            speakerNode.textContent = "";
        }
        if (textNode) {
            textNode.textContent = "";
        }
        if (stageTitle) {
            stageTitle.textContent = currentLevel ? currentLevel.title : "";
        }
        if (lineCounterNode) {
            lineCounterNode.textContent = pad2(1) + " / " + pad2(run.lines.length);
        }
        // Начальное положение за краем экрана должно попасть в отрисовку,
        // иначе въезд проиграется без движения.
        if (stageNode) {
            void stageNode.offsetWidth;
        }
        enterCharacters();
        var myGeneration = generation;
        addTimer(function () {
            if (myGeneration !== generation) {
                return;
            }
            playLine(0);
        }, exitDelay);
    }

    function speakerLabel(speaker) {
        return speaker === "burroughs" ? texts.textBurroughs : texts.textMission;
    }

    function playLine(index) {
        if (!run || index < 0 || index >= run.lines.length) {
            return;
        }
        var myGeneration = generation;
        lineIndex = index;
        var line = run.lines[index];
        lineBlock.classList.remove("is-miss", "is-resolved", "is-hit");
        lineBlock.setAttribute("data-speaker", line.speaker);
        if (speakerNode) {
            speakerNode.textContent = speakerLabel(line.speaker);
        }
        if (lineCounterNode) {
            lineCounterNode.textContent = pad2(index + 1) + " / " + pad2(run.lines.length);
        }
        setSpeaker(line.speaker);
        setTalking(true);
        textNode.textContent = "";
        var chars = Array.from(line.text);
        var buttons = [];
        var word = null;
        for (var i = 0; i < chars.length; i += 1) {
            var button = document.createElement("button");
            button.type = "button";
            button.className = "game-char-btn" + (i === 0 ? "" : " is-hidden");
            button.setAttribute("data-char-index", String(i));
            button.textContent = chars[i];
            button.tabIndex = -1;
            // Слово не рвётся при переносе: строка ломается только на пробелах.
            if (chars[i] === " ") {
                word = null;
                textNode.appendChild(button);
            } else {
                if (!word) {
                    word = document.createElement("span");
                    word.className = "game-line__word";
                    textNode.appendChild(word);
                }
                word.appendChild(button);
            }
            buttons.push(button);
        }
        if (buttons.length === 0) {
            scheduleLineEnd(index, 0, line.hold_ms, myGeneration);
            return;
        }
        Sound.speak(line.speaker, chars[0], 0);
        startTimeBar(chars.length * run.typeMs + line.hold_ms);
        var typeMs = run.typeMs;
        for (var j = 1; j < chars.length; j += 1) {
            (function (charIndex) {
                addTimer(function () {
                    if (myGeneration !== generation || lineIndex !== index) {
                        return;
                    }
                    if (buttons[charIndex]) {
                        buttons[charIndex].classList.remove("is-hidden");
                    }
                    Sound.speak(line.speaker, chars[charIndex], charIndex / chars.length);
                    if (charIndex === chars.length - 1) {
                        setTalking(false);
                    }
                }, charIndex * typeMs);
            })(j);
        }
        scheduleLineEnd(index, chars.length * typeMs, line.hold_ms, myGeneration);
    }

    function scheduleLineEnd(index, typingTime, holdMs, myGeneration) {
        addTimer(function () {
            if (myGeneration !== generation || lineIndex !== index) {
                return;
            }
            if (index + 1 < run.lines.length) {
                playLine(index + 1);
            } else {
                setTalking(false);
                exitCharacters();
                textNode.textContent = "";
                speakerNode.textContent = "";
                finishRun();
            }
        }, typingTime + holdMs);
    }

    // Буквы узкие, палец широкий: берём ближайшую к касанию видимую букву.
    function nearestCharacter(x, y) {
        var buttons = textNode.querySelectorAll(".game-char-btn:not(.is-hidden)");
        var best = null;
        var bestDistance = 24 * 24;
        for (var i = 0; i < buttons.length; i += 1) {
            var box = buttons[i].getBoundingClientRect();
            var dx = Math.max(box.left - x, 0, x - box.right);
            var dy = Math.max(box.top - y, 0, y - box.bottom);
            var distance = dx * dx + dy * dy;
            if (distance < bestDistance) {
                bestDistance = distance;
                best = buttons[i];
            }
        }
        return best;
    }

    function handleCharacterTap(event) {
        if (view !== "play" || !run || lineIndex < 0) {
            return;
        }
        if (event.isPrimary === false || event.button > 0) {
            return;
        }
        var target = nearestCharacter(event.clientX, event.clientY);
        if (!target) {
            return;
        }
        var clickedIndex = lineIndex;
        var line = run.lines[clickedIndex];
        if (!line || tappedLines[line.position]) {
            return;
        }
        tappedLines[line.position] = true;
        lineBlock.classList.add("is-resolved");
        var charIndex = parseInt(target.getAttribute("data-char-index"), 10);
        if (isNaN(charIndex)) {
            return;
        }
        var myGeneration = generation;
        var promise = apiFetch(tapUrl, {
            method: "POST",
            headers: runHeaders({"Content-Type": "application/json"}),
            body: JSON.stringify({position: line.position, char_index: charIndex})
        })
            .then(function (response) {
                if (!response.ok) {
                    throw new Error("tap failed");
                }
                return response.json();
            })
            .then(function (data) {
                if (myGeneration !== generation || !run) {
                    return;
                }
                lineResults[line.position] = {
                    hit: !!data.hit,
                    label: data.label || "",
                    start: typeof data.start === "number" ? data.start : -1,
                    end: typeof data.end === "number" ? data.end : -1
                };
                if (scoreNode) {
                    scoreNode.textContent = String(data.score);
                }
                var stillCurrent = lineIndex === clickedIndex && run.lines[clickedIndex] && run.lines[clickedIndex].position === line.position;
                if (stillCurrent) {
                    if (data.hit) {
                        highlightAnswer(line.text, data.start, data.end);
                        lineBlock.classList.add("is-hit");
                    } else {
                        lineBlock.classList.add("is-miss");
                    }
                }
                if (data.hit) {
                    Sound.hit();
                    haptic("hit");
                } else {
                    Sound.miss();
                    haptic("miss");
                }
            })
            .catch(function () {
                if (myGeneration !== generation || !run) {
                    return;
                }
                lineResults[line.position] = {hit: false, label: "", start: -1, end: -1};
                if (lineIndex === clickedIndex) {
                    lineBlock.classList.add("is-miss");
                }
            });
        tapPromises.push(promise);
    }

    function highlightAnswer(text, start, end) {
        if (typeof start !== "number" || typeof end !== "number" || start < 0 || end <= start) {
            return;
        }
        var buttons = textNode.querySelectorAll(".game-char-btn");
        for (var i = start; i < end; i += 1) {
            if (buttons[i]) {
                buttons[i].classList.add("is-found");
            }
        }
    }

    if (textNode) {
        // pointerdown, а не click: реплика может смениться, пока палец на экране.
        textNode.addEventListener("pointerdown", handleCharacterTap);
    }

    function finishRun() {
        if (!run || finishing) {
            return;
        }
        finishing = true;
        var myGeneration = generation;
        var activeRun = run;
        if (finishError) {
            finishError.hidden = true;
        }
        clearTimers();
        var pending = tapPromises.slice();
        var exitWait = new Promise(function (resolve) {
            window.setTimeout(resolve, exitDelay);
        });
        var finishPromise = Promise.all(pending).then(function () {
            return apiFetch(finishUrl, {method: "POST", headers: runHeaders()});
        });
        Promise.all([finishPromise, exitWait])
            .then(function (values) {
                var response = values[0];
                if (!response) {
                    return null;
                }
                if (myGeneration !== generation) {
                    return null;
                }
                if (!response.ok) {
                    throw new Error("finish failed");
                }
                return response.json();
            })
            .then(function (data) {
                if (myGeneration !== generation) {
                    return;
                }
                finishing = false;
                if (!data) {
                    return;
                }
                Sound.finish(data.hits);
                leaderboard = data.leaderboard || null;
                if (currentLevel && data.score > currentLevel.best_score) {
                    currentLevel.best_score = data.score;
                    renderLevels();
                }
                showResult(data);
            })
            .catch(function () {
                if (myGeneration !== generation) {
                    return;
                }
                finishing = false;
                if (finishError) {
                    finishError.hidden = false;
                }
            })
            .catch(function () {
                /* страховка от необработанных ошибок */
            });
    }

    // Счёт набегает сотнями, по шагу на найденное слово.
    function countUp(node, total) {
        if (!node) {
            return;
        }
        if (reducedMotion || !(total > 0)) {
            node.textContent = String(total);
            return;
        }
        var value = 0;
        node.textContent = "0";
        (function step() {
            addTimer(function () {
                value = Math.min(total, value + 100);
                node.textContent = String(value);
                if (value < total) {
                    step();
                }
            }, 90);
        })();
    }

    function showResult(data) {
        if (!run) {
            return;
        }
        countUp(scoreResultNode, data.score);
        if (foundResultNode) {
            foundResultNode.textContent = String(data.hits);
        }
        if (totalResultNode) {
            totalResultNode.textContent = String(data.lines_total);
        }
        if (wordsList) {
            wordsList.textContent = "";
            var found = Array.isArray(data.found) ? data.found.slice() : [];
            var lines = run.lines || [];
            var localHits = 0;
            for (var key in lineResults) {
                if (Object.prototype.hasOwnProperty.call(lineResults, key) && lineResults[key].hit) {
                    localHits += 1;
                }
            }
            if (localHits === data.hits) {
                var foundCursor = 0;
                for (var i = 0; i < lines.length; i += 1) {
                    var line = lines[i];
                    var result = lineResults[line.position];
                    var item = document.createElement("li");
                    if (result && result.hit) {
                        item.className = "game-word";
                        var label = result.label || found[foundCursor] || "";
                        if (!result.label) {
                            foundCursor += 1;
                        }
                        item.textContent = label;
                    } else {
                        item.className = "game-word game-word--missed";
                        item.setAttribute("aria-hidden", "true");
                    }
                    wordsList.appendChild(item);
                }
            } else {
                for (var f = 0; f < found.length; f += 1) {
                    var foundItem = document.createElement("li");
                    foundItem.className = "game-word";
                    foundItem.textContent = found[f];
                    wordsList.appendChild(foundItem);
                }
                var missedCount = Math.max(0, (data.lines_total || 0) - found.length);
                for (var m = 0; m < missedCount; m += 1) {
                    var missedItem = document.createElement("li");
                    missedItem.className = "game-word game-word--missed";
                    missedItem.setAttribute("aria-hidden", "true");
                    wordsList.appendChild(missedItem);
                }
            }
        }
        setView("result");
    }

    /* Таблица. */

    function loadTable() {
        if (!currentLevel) {
            return;
        }
        setView("table");
        if (tableStatus) {
            tableStatus.hidden = false;
        }
        if (tableError) {
            tableError.hidden = true;
        }
        if (tableEmpty) {
            tableEmpty.hidden = true;
        }
        if (tableMe) {
            tableMe.hidden = true;
        }
        if (tableBody) {
            tableBody.textContent = "";
        }
        // Таблица уже пришла вместе с результатом: запрос не нужен и не зависит
        // от 15-минутного срока initData.
        if (leaderboard) {
            if (tableStatus) {
                tableStatus.hidden = true;
            }
            renderTable(leaderboard);
            return;
        }
        apiFetch(levelUrlBase + encodeURIComponent(currentLevel.slug) + "/leaderboard", {
            method: "GET",
            headers: levelRequestHeaders()
        })
            .then(function (response) {
                if (routeAccessError(response)) {
                    return null;
                }
                if (!response.ok) {
                    throw new Error("leaderboard request failed");
                }
                return response.json();
            })
            .then(function (data) {
                if (!data) {
                    return;
                }
                if (tableStatus) {
                    tableStatus.hidden = true;
                }
                renderTable(data);
            })
            .catch(function () {
                if (view !== "table") {
                    return;
                }
                if (tableStatus) {
                    tableStatus.hidden = true;
                }
                if (tableError) {
                    tableError.hidden = false;
                }
            });
    }

    function makeTableRow(row) {
        var tr = document.createElement("tr");
        if (row.me) {
            tr.className = "is-me";
        }
        var rank = document.createElement("td");
        rank.textContent = String(row.rank);
        var name = document.createElement("td");
        name.textContent = row.name || "";
        var score = document.createElement("td");
        score.textContent = String(row.score);
        tr.appendChild(rank);
        tr.appendChild(name);
        tr.appendChild(score);
        return tr;
    }

    function renderTable(data) {
        var rows = Array.isArray(data.rows) ? data.rows : [];
        if (tableBody) {
            tableBody.textContent = "";
            if (rows.length === 0 && tableEmpty) {
                tableEmpty.hidden = false;
            } else if (tableEmpty) {
                tableEmpty.hidden = true;
            }
            for (var i = 0; i < rows.length; i += 1) {
                tableBody.appendChild(makeTableRow(rows[i]));
            }
        }
        if (tableMe && tableMeRow) {
            tableMeRow.textContent = "";
            if (data.me) {
                tableMe.hidden = false;
                var table = document.createElement("table");
                table.className = "game-table";
                var body = document.createElement("tbody");
                body.appendChild(makeTableRow(data.me));
                table.appendChild(body);
                tableMeRow.appendChild(table);
            } else {
                tableMe.hidden = true;
            }
        }
    }

    /* Кнопки и состояния. */

    var retryButton = root.querySelector("[data-game-retry]");
    if (retryButton) {
        retryButton.addEventListener("click", function () {
            loadLevels();
        });
    }
    var runRetryButton = root.querySelector("[data-game-run-retry]");
    if (runRetryButton) {
        runRetryButton.addEventListener("click", function () {
            if (currentLevel) {
                Sound.unlock();
                startLevel(currentLevel);
            }
        });
    }
    var finishRetryButton = root.querySelector("[data-game-finish-retry]");
    if (finishRetryButton) {
        finishRetryButton.addEventListener("click", function () {
            if (run) {
                finishRun();
            }
        });
    }
    var backButtons = root.querySelectorAll("[data-game-back]");
    for (var b = 0; b < backButtons.length; b += 1) {
        backButtons[b].addEventListener("click", function () {
            abortToLevels();
        });
    }
    var toTableButton = root.querySelector("[data-game-to-table]");
    if (toTableButton) {
        toTableButton.addEventListener("click", function () {
            loadTable();
        });
    }
    var tableRetryButton = root.querySelector("[data-game-table-retry]");
    if (tableRetryButton) {
        tableRetryButton.addEventListener("click", function () {
            loadTable();
        });
    }
    if (playAgainButton) {
        playAgainButton.addEventListener("click", function () {
            if (currentLevel) {
                Sound.unlock();
                startLevel(currentLevel);
            }
        });
    }

    document.addEventListener("misk:back", function (event) {
        if (view === "play" || view === "result" || view === "table") {
            if (event && typeof event.preventDefault === "function") {
                event.preventDefault();
            }
            abortToLevels();
        }
    });

    document.addEventListener("visibilitychange", function () {
        if (document.hidden) {
            if (starting || (view === "play" && run)) {
                abortToLevels();
            } else {
                Sound.stopAll();
            }
        }
    });

    window.addEventListener("pagehide", function () {
        clearTimers();
        Sound.stopAll();
        if (view === "play" && run) {
            generation += 1;
        }
    });

    if (!initData) {
        setView("telegram");
        return;
    }
    setView("loading");
    loadLevels();
})();
