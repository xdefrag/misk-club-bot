/* Общий проигрыватель пиксельных персон: лента кадров рисуется на canvas. */
(function () {
    "use strict";

    var reducedMotion = !!(window.matchMedia && window.matchMedia("(prefers-reduced-motion: reduce)").matches);
    var sheets = new WeakMap();
    var loads = new WeakMap();

    // load(persona) загружает ленту кадров; createActor берёт её из кэша по объекту персоны.
    function load(persona) {
        if (!persona) {
            return Promise.reject(new Error("persona is required"));
        }
        if (sheets.has(persona)) {
            return Promise.resolve(sheets.get(persona));
        }
        if (loads.has(persona)) {
            return loads.get(persona);
        }
        var promise = new Promise(function (resolve, reject) {
            var image = new Image();
            image.onload = function () {
                sheets.set(persona, image);
                resolve(image);
            };
            image.onerror = function () {
                reject(new Error("persona sheet failed to load"));
            };
            image.src = persona.anims;
        });
        loads.set(persona, promise);
        promise.catch(function () {
            loads.delete(persona);
        });
        return promise;
    }

    // options.resultMs — сколько держать неподвижный кадр реакции при reduced motion.
    function createActor(canvas, persona, options) {
        options = options || {};
        var resultMs = options.resultMs || 1200;
        var frame = persona.frame;
        if (canvas.width !== frame.w) {
            canvas.width = frame.w;
        }
        if (canvas.height !== frame.h) {
            canvas.height = frame.h;
        }
        var context = canvas.getContext("2d");
        var clips = persona.clips || {};
        var sheet = sheets.get(persona) || null;
        var base = "idle";
        var once = "";
        var index = 0;
        var left = 0;

        function clip(name) {
            return clips[name] || clips.idle;
        }

        function current() {
            return clip(once || base);
        }

        function draw() {
            if (!sheet) {
                return;
            }
            var active = current();
            var idle = clip("idle");
            var cell = reducedMotion && !once ? idle.from : active.from + index;
            var columns = sheet.width / frame.w;
            context.clearRect(0, 0, frame.w, frame.h);
            context.drawImage(
                sheet,
                (cell % columns) * frame.w,
                Math.floor(cell / columns) * frame.h,
                frame.w,
                frame.h,
                0,
                0,
                frame.w,
                frame.h
            );
        }

        function show() {
            var active = current();
            // Без движения: покой и речь — неподвижный рисунок, реакция — один самый долгий кадр.
            if (reducedMotion) {
                index = once ? active.ms.indexOf(Math.max.apply(null, active.ms)) : 0;
            }
            left += reducedMotion && once ? resultMs : active.ms[index];
            draw();
        }

        function restart() {
            index = 0;
            left = 0;
            show();
        }

        if (!sheet) {
            load(persona).then(function (image) {
                sheet = image;
                restart();
            }).catch(function () {
                /* Без ленты персона просто не рисуется. */
            });
        }

        return {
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
                    index += 1;
                    if (reducedMotion || index >= current().ms.length) {
                        index = 0;
                        once = "";
                    }
                    show();
                }
            }
        };
    }

    window.MiskPersona = {
        load: load,
        createActor: createActor
    };
})();
