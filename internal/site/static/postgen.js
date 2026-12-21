/* Генератор иллюстраций встреч: поиск, обработка и экспорт в браузере. */
(function () {
    "use strict";

    var root = document.querySelector("[data-postgen]");
    if (!root) {
        return;
    }

    var API_URL = "https://commons.wikimedia.org/w/api.php";
    var PAGE_SIZE = 5;
    var MAX_SIDE = 1600;
    var FORMATS = {
        "2x3": {width: 1080, height: 1620},
        "1x1": {width: 1080, height: 1080}
    };
    var PRESET_STORAGE_KEY = "misk.postgen.presets.v1";
    var COLOR_BG = [5, 15, 4, 255];
    var COLOR_RED = [238, 8, 14, 255];
    var COLOR_YELLOW = [238, 238, 97, 255];
    var BG_RGB = [5, 15, 4];
    var RED_RGB = [238, 8, 14];
    var YELLOW_RGB = [238, 238, 97];

    var DITHER = {
        o2x2: {ordered: true, divisor: 5, matrix: [[1, 3], [4, 2]]},
        o4x4: {ordered: true, divisor: 17, matrix: [[1, 9, 3, 11], [13, 5, 15, 7], [4, 12, 2, 10], [16, 8, 14, 6]]},
        o8x8: {ordered: true, divisor: 65, matrix: [
            [1, 49, 13, 61, 4, 52, 16, 64], [33, 17, 45, 29, 36, 20, 48, 32],
            [9, 57, 5, 53, 12, 60, 8, 56], [41, 25, 37, 21, 44, 28, 40, 24],
            [3, 51, 15, 63, 2, 50, 14, 62], [35, 19, 47, 31, 34, 18, 46, 30],
            [11, 59, 7, 55, 10, 58, 6, 54], [43, 27, 39, 23, 42, 26, 38, 22]
        ]},
        h4x4a: {ordered: true, divisor: 9, matrix: [[4, 2, 7, 5], [3, 1, 8, 6], [7, 5, 4, 2], [8, 6, 3, 1]]},
        h6x6a: {ordered: true, divisor: 19, matrix: [
            [14, 13, 10, 8, 2, 3], [16, 18, 12, 7, 1, 4], [15, 17, 11, 9, 6, 5],
            [8, 2, 3, 14, 13, 10], [7, 1, 4, 16, 18, 12], [9, 6, 5, 15, 17, 11]
        ]},
        h8x8a: {ordered: true, divisor: 33, matrix: [
            [13, 7, 8, 14, 17, 21, 22, 18], [6, 1, 3, 9, 28, 31, 29, 23],
            [5, 2, 4, 10, 27, 32, 30, 24], [16, 12, 11, 15, 20, 26, 25, 19],
            [17, 21, 22, 18, 13, 7, 8, 14], [28, 31, 29, 23, 6, 1, 3, 9],
            [27, 32, 30, 24, 5, 2, 4, 10], [20, 26, 25, 19, 16, 12, 11, 15]
        ]},
        threshold: {ordered: false},
        atkinson: {ordered: false},
        fs: {ordered: false}
    };
    var DITHER_LIST = ["o2x2", "o4x4", "o8x8", "h4x4a", "h6x6a", "h8x8a", "threshold", "atkinson", "fs"];
    var CHANNEL_LIST = ["luma", "r", "g", "b"];
    var INK_LIST = ["red", "mix"];
    var YELLOW_SOURCE_LIST = ["tone", "warm"];

    var BUILTIN_PRESETS = {
        pale: {invert: true, black: 24, white: 50, gamma: 1, dither: "o2x2", grain: 2},
        dark: {invert: true, black: 35, white: 80, gamma: 1, dither: "o2x2", grain: 2},
        photo: {invert: false, black: 0, white: 70, gamma: 1, dither: "h4x4a", grain: 2}
    };
    var PRESET_FIELDS = ["channel", "blur", "local", "invert", "black", "white", "gamma", "knock", "dither", "grain", "speck", "ink", "yellowSource", "yellowSplit"];
    var HASH_KEYS = [
        ["z", "zoom"], ["cx", "cx"], ["cy", "cy"], ["r", "rotate"], ["m", "flip"],
        ["ch", "channel"], ["bl", "blur"], ["lc", "local"], ["inv", "invert"],
        ["b", "black"], ["w", "white"], ["g", "gamma"], ["bg", "knock"],
        ["d", "dither"], ["gr", "grain"], ["sp", "speck"], ["ink", "ink"],
        ["ys", "yellowSource"], ["yt", "yellowSplit"]
    ];

    function formatSpec(name) {
        return FORMATS[name] || FORMATS["2x3"];
    }

    function defaultParams() {
        return {
            format: "2x3",
            zoom: 1,
            cx: 0.5,
            cy: 0.5,
            rotate: 0,
            flip: false,
            channel: "luma",
            blur: 0,
            local: 0,
            invert: true,
            black: 24,
            white: 50,
            gamma: 1,
            knock: 0,
            dither: "o2x2",
            grain: 2,
            speck: 0,
            ink: "red",
            yellowSource: "tone",
            yellowSplit: 50
        };
    }

    function clamp(value, min, max) {
        return value < min ? min : (value > max ? max : value);
    }

    function isOrderedDither(name) {
        return !!(DITHER[name] && DITHER[name].ordered);
    }

    function displayMatrix(w, h, rotate, flip) {
        var r = ((rotate % 360) + 360) % 360;
        var m = {Wr: w, Hr: h, a: 1, b: 0, c: 0, d: 1, e: 0, f: 0};
        if (r === 90) {
            m.Wr = h;
            m.Hr = w;
            m.a = 0;
            m.b = 1;
            m.c = -1;
            m.d = 0;
            m.e = h;
            m.f = 0;
        } else if (r === 180) {
            m.a = -1;
            m.b = 0;
            m.c = 0;
            m.d = -1;
            m.e = w;
            m.f = h;
        } else if (r === 270) {
            m.Wr = h;
            m.Hr = w;
            m.a = 0;
            m.b = -1;
            m.c = 1;
            m.d = 0;
            m.e = 0;
            m.f = w;
        }
        if (flip) {
            m.a = -m.a;
            m.c = -m.c;
            m.e = m.Wr - m.e;
        }
        return m;
    }

    function plainText(html) {
        if (!html) {
            return "";
        }
        var doc = new DOMParser().parseFromString(String(html), "text/html");
        return (doc.body.textContent || "").replace(/\s+/g, " ").trim();
    }

    function allowedLicense(value) {
        var normalized = String(value || "").replace(/\s+/g, " ").trim().toLowerCase();
        return normalized === "public domain";
    }

    function metaValue(meta, key) {
        return meta && meta[key] && meta[key].value ? String(meta[key].value) : "";
    }

    function thumbPreviewURL(info) {
        var url = String((info && (info.thumburl || info.url)) || "");
        if (url.indexOf("/1280px-") !== -1) {
            return url.replace("/1280px-", "/250px-");
        }
        return url;
    }

    function commonsCredit(title, info) {
        var meta = (info && info.extmetadata) || {};
        var objectName = plainText(metaValue(meta, "ObjectName"));
        var name = objectName || String(title || "").replace(/^File:/i, "").replace(/_/g, " ");
        var artist = plainText(metaValue(meta, "Artist"));
        if (!artist) {
            artist = "—";
        }
        var link = String((info && info.descriptionurl) || "");
        if (!link && title) {
            link = "https://commons.wikimedia.org/wiki/" + encodeURIComponent(String(title).replace(/ /g, "_"));
        }
        return name + " — " + artist + " — " + link;
    }

    function parseCommonsLink(raw) {
        var text = String(raw || "").trim();
        if (!text) {
            return null;
        }
        function decodeName(value) {
            if (value === null || value === undefined) {
                return null;
            }
            var decoded;
            try {
                decoded = decodeURIComponent(String(value));
            } catch (error) {
                return null;
            }
            decoded = decoded.replace(/_/g, " ").trim();
            return decoded ? decoded : null;
        }
        if (/^File:/i.test(text)) {
            return decodeName(text.slice(5));
        }
        var url;
        try {
            url = new URL(text);
        } catch (error) {
            return null;
        }
        if (url.protocol !== "https:" && url.protocol !== "http:") {
            return null;
        }
        var host = url.hostname.toLowerCase();
        if (host === "commons.wikimedia.org" || host === "www.commons.wikimedia.org") {
            if (url.pathname.indexOf("/wiki/File:") === 0) {
                return decodeName(url.pathname.slice("/wiki/File:".length));
            }
            if (url.pathname === "/w/index.php" || url.pathname.indexOf("/w/index.php") === 0) {
                var title = url.searchParams.get("title");
                if (!title || !/^File:/i.test(title)) {
                    return null;
                }
                return decodeName(title.slice(5));
            }
            return null;
        }
        if (host === "upload.wikimedia.org") {
            var segments = url.pathname.split("/").filter(function (part) {
                return part.length > 0;
            });
            if (segments.length < 4 || segments[0] !== "wikipedia" || segments[1] !== "commons") {
                return null;
            }
            if (segments[2] === "thumb") {
                if (segments.length < 6) {
                    return null;
                }
                var last = segments[segments.length - 1];
                var lastDecoded;
                try {
                    lastDecoded = decodeURIComponent(last);
                } catch (error) {
                    return null;
                }
                if (!/^\d+px-/.test(lastDecoded)) {
                    return null;
                }
                return decodeName(segments[segments.length - 2]);
            }
            return decodeName(segments[segments.length - 1]);
        }
        return null;
    }

    function sanitizeParams(raw) {
        raw = raw || {};
        var defaults = defaultParams();

        function rawValue(field) {
            if (Object.prototype.hasOwnProperty.call(raw, field)) {
                return raw[field];
            }
            return undefined;
        }

        function numberField(field, min, max, def, step) {
            var value = rawValue(field);
            if (value === undefined || value === null || value === "") {
                return def;
            }
            if (typeof value === "string") {
                value = value.trim();
                if (value === "") {
                    return def;
                }
            }
            var number = Number(value);
            if (!isFinite(number) || number < min || number > max) {
                return def;
            }
            if (step) {
                var steps = number / step;
                if (Math.abs(steps - Math.round(steps)) > 0.000001) {
                    return def;
                }
                number = Math.round(number / step) * step;
            }
            return Math.round(number * 1000000) / 1000000;
        }

        function integerField(field, min, max, def) {
            var number = numberField(field, min, max, def, 1);
            return Math.round(number);
        }

        function enumField(field, list, def) {
            var value = rawValue(field);
            return list.indexOf(value) !== -1 ? value : def;
        }

        function boolField(field, def) {
            var value = rawValue(field);
            if (value === true || value === 1 || value === "1") {
                return true;
            }
            if (value === false || value === 0 || value === "0") {
                return false;
            }
            return def;
        }

        var params = defaultParams();
        params.format = enumField("format", ["2x3", "1x1"], defaults.format);
        params.zoom = numberField("zoom", 1, 4, defaults.zoom, 0.01);
        params.cx = numberField("cx", 0, 1, defaults.cx, 0);
        params.cy = numberField("cy", 0, 1, defaults.cy, 0);
        var rotate = rawValue("rotate");
        var rotateNumber = Number(rotate);
        params.rotate = (rotate === 0 || rotate === "0" || rotate === 90 || rotate === "90" || rotate === 180 || rotate === "180" || rotate === 270 || rotate === "270") ? rotateNumber : defaults.rotate;
        params.flip = boolField("flip", defaults.flip);
        params.channel = enumField("channel", CHANNEL_LIST, defaults.channel);
        params.blur = numberField("blur", 0, 3, defaults.blur, 0.5);
        params.local = integerField("local", 0, 100, defaults.local);
        params.invert = boolField("invert", defaults.invert);
        params.black = integerField("black", 0, 99, defaults.black);
        params.white = integerField("white", 1, 100, defaults.white);
        params.gamma = numberField("gamma", 0.3, 3, defaults.gamma, 0.05);
        params.knock = integerField("knock", 0, 30, defaults.knock);
        params.dither = enumField("dither", DITHER_LIST, defaults.dither);
        var grainValue = rawValue("grain");
        var grainNumber = grainValue === undefined || grainValue === null || grainValue === "" ? NaN : Number(grainValue);
        params.grain = [1, 2, 3, 4].indexOf(grainNumber) !== -1 ? grainNumber : defaults.grain;
        var speckValue = rawValue("speck");
        var speckNumber = speckValue === undefined || speckValue === null || speckValue === "" ? NaN : Number(speckValue);
        params.speck = [0, 1, 2].indexOf(speckNumber) !== -1 ? speckNumber : defaults.speck;
        params.ink = enumField("ink", INK_LIST, defaults.ink);
        params.yellowSource = enumField("yellowSource", YELLOW_SOURCE_LIST, defaults.yellowSource);
        params.yellowSplit = integerField("yellowSplit", 50, 95, defaults.yellowSplit);
        if (params.white <= params.black) {
            params.white = defaults.white;
            if (params.white <= params.black) {
                params.black = defaults.black;
                params.white = defaults.white;
            }
        }
        if (isOrderedDither(params.dither)) {
            params.speck = 0;
        }
        return params;
    }

    function formatHashNumber(value, digits) {
        return Number(value).toFixed(digits);
    }

    function buildHash(params, source) {
        var query = new URLSearchParams();
        query.set("v", "2");
        query.set("f", params.format === "1x1" ? "1x1" : "2x3");
        if (source && source.kind === "commons" && source.title) {
            query.set("file", source.title);
        }
        query.set("z", formatHashNumber(params.zoom, 2));
        query.set("cx", formatHashNumber(params.cx, 4));
        query.set("cy", formatHashNumber(params.cy, 4));
        query.set("r", String(params.rotate));
        query.set("m", params.flip ? "1" : "0");
        query.set("ch", params.channel);
        query.set("bl", String(Math.round(params.blur * 2) / 2));
        query.set("lc", String(params.local));
        query.set("inv", params.invert ? "1" : "0");
        query.set("b", String(params.black));
        query.set("w", String(params.white));
        query.set("g", formatHashNumber(params.gamma, 2));
        query.set("bg", String(params.knock));
        query.set("d", params.dither);
        query.set("gr", String(params.grain));
        query.set("sp", String(params.speck));
        query.set("ink", params.ink);
        query.set("ys", params.yellowSource);
        query.set("yt", String(params.yellowSplit));
        return query.toString();
    }

    function hashToRawParams(query) {
        var raw = {};
        for (var i = 0; i < HASH_KEYS.length; i += 1) {
            var shortKey = HASH_KEYS[i][0];
            var field = HASH_KEYS[i][1];
            if (query.has(shortKey)) {
                raw[field] = query.get(shortKey);
            }
        }
        return raw;
    }

    function parsePageHash() {
        var hash = window.location.hash;
        if (!hash || hash.length < 2) {
            return null;
        }
        var query;
        try {
            query = new URLSearchParams(hash.slice(1));
        } catch (error) {
            return null;
        }
        var version = query.get("v");
        if (version !== "1" && version !== "2") {
            return null;
        }
        var hasFile = false;
        var hasParams = false;
        var i;
        for (i = 0; i < HASH_KEYS.length; i += 1) {
            if (query.has(HASH_KEYS[i][0])) {
                hasParams = true;
                break;
            }
        }
        var params;
        if (version === "1") {
            hasFile = query.has("f") && query.get("f") !== "";
            if (!hasFile && !hasParams) {
                return null;
            }
            params = sanitizeParams(hashToRawParams(query));
            params.format = "1x1";
            return {
                file: hasFile ? query.get("f") : "",
                params: params,
                hasParams: hasParams
            };
        }
        var format = query.get("f") === "1x1" ? "1x1" : "2x3";
        hasFile = query.has("file") && query.get("file") !== "";
        if (query.has("f")) {
            hasParams = true;
        }
        if (!hasFile && !hasParams) {
            return null;
        }
        var raw = hashToRawParams(query);
        raw.format = format;
        params = sanitizeParams(raw);
        return {
            file: hasFile ? query.get("file") : "",
            params: params,
            hasParams: hasParams
        };
    }

    // --- Обработка кадра ---

    function computeStageA(image, params) {
        var w = image.naturalWidth || image.width;
        var h = image.naturalHeight || image.height;
        var matrix = displayMatrix(w, h, params.rotate, params.flip);
        var Wr = matrix.Wr;
        var Hr = matrix.Hr;
        var format = formatSpec(params.format);
        var aspect = format.width / format.height;
        var baseW;
        var baseH;
        if (Wr / Hr > aspect) {
            baseH = Hr;
            baseW = Hr * aspect;
        } else {
            baseW = Wr;
            baseH = Wr / aspect;
        }
        var cropW = baseW / params.zoom;
        var cropH = baseH / params.zoom;
        var halfW = cropW / 2;
        var halfH = cropH / 2;
        var cx = clamp(params.cx, halfW / Wr, 1 - halfW / Wr);
        var cy = clamp(params.cy, halfH / Hr, 1 - halfH / Hr);
        params.cx = cx;
        params.cy = cy;
        var sx = cx * Wr - halfW;
        var sy = cy * Hr - halfH;
        var exact = Math.abs(cropW - Math.round(cropW)) < 0.000000001 &&
            Math.abs(cropH - Math.round(cropH)) < 0.000000001 &&
            cropW <= MAX_SIDE && cropH <= MAX_SIDE;
        var Nw;
        var Nh;
        if (exact) {
            Nw = Math.max(1, Math.round(cropW));
            Nh = Math.max(1, Math.round(cropH));
            sx = clamp(Math.round(sx), 0, Wr - Nw);
            sy = clamp(Math.round(sy), 0, Hr - Nh);
        } else {
            var scale = Math.min(1, MAX_SIDE / Math.max(cropW, cropH));
            Nw = Math.max(1, Math.min(MAX_SIDE, Math.round(cropW * scale)));
            Nh = Math.max(1, Math.min(MAX_SIDE, Math.round(cropH * scale)));
        }
        var scaleX = Nw / cropW;
        var scaleY = Nh / cropH;
        var canvas = document.createElement("canvas");
        canvas.width = Nw;
        canvas.height = Nh;
        var ctx = canvas.getContext("2d", {willReadFrequently: true});
        ctx.imageSmoothingEnabled = !exact;
        ctx.imageSmoothingQuality = "high";
        ctx.setTransform(
            matrix.a * scaleX,
            matrix.b * scaleY,
            matrix.c * scaleX,
            matrix.d * scaleY,
            (matrix.e - sx) * scaleX,
            (matrix.f - sy) * scaleY
        );
        ctx.drawImage(image, 0, 0);
        ctx.setTransform(1, 0, 0, 1, 0, 0);
        var imageData = ctx.getImageData(0, 0, Nw, Nh);
        var color = imageData.data;
        var gray = new Uint8ClampedArray(Nw * Nh);
        var channel = params.channel;
        var i;
        if (channel === "r" || channel === "g" || channel === "b") {
            var offset = channel === "r" ? 0 : (channel === "g" ? 1 : 2);
            for (i = 0; i < gray.length; i += 1) {
                gray[i] = color[i * 4 + offset];
            }
        } else {
            for (i = 0; i < gray.length; i += 1) {
                gray[i] = Math.round(0.2126 * color[i * 4] + 0.7152 * color[i * 4 + 1] + 0.0722 * color[i * 4 + 2]);
            }
        }
        return {width: Nw, height: Nh, Wr: Wr, Hr: Hr, gray: gray, color: color, colorCanvas: canvas};
    }

    function boxBlurH(src, dst, w, h, radius) {
        var win = radius * 2 + 1;
        for (var y = 0; y < h; y += 1) {
            var row = y * w;
            var sum = 0;
            for (var k = -radius; k <= radius; k += 1) {
                var index = clamp(k, 0, w - 1);
                sum += src[row + index];
            }
            for (var x = 0; x < w; x += 1) {
                dst[row + x] = Math.round(sum / win);
                var remove = clamp(x - radius, 0, w - 1);
                var add = clamp(x + radius + 1, 0, w - 1);
                sum += src[row + add] - src[row + remove];
            }
        }
    }

    function boxBlurV(src, dst, w, h, radius) {
        var win = radius * 2 + 1;
        for (var x = 0; x < w; x += 1) {
            var sum = 0;
            for (var k = -radius; k <= radius; k += 1) {
                var index = clamp(k, 0, h - 1);
                sum += src[index * w + x];
            }
            for (var y = 0; y < h; y += 1) {
                dst[y * w + x] = Math.round(sum / win);
                var remove = clamp(y - radius, 0, h - 1);
                var add = clamp(y + radius + 1, 0, h - 1);
                sum += src[add * w + x] - src[remove * w + x];
            }
        }
    }

    function boxesForGauss(sigma, count) {
        var wIdeal = Math.sqrt((12 * sigma * sigma / count) + 1);
        var wl = Math.floor(wIdeal);
        if (wl % 2 === 0) {
            wl -= 1;
        }
        var wu = wl + 2;
        var mIdeal = (12 * sigma * sigma - count * wl * wl - 4 * count * wl - 3 * count) / (-4 * wl - 4);
        var m = Math.round(mIdeal);
        var sizes = [];
        for (var i = 0; i < count; i += 1) {
            sizes.push(i < m ? wl : wu);
        }
        return sizes.map(function (size) {
            return Math.max(0, (size - 1) / 2);
        });
    }

    function gaussianBlur(src, width, height, sigma) {
        var current = new Uint8ClampedArray(src);
        if (!(sigma > 0)) {
            return current;
        }
        var radii = boxesForGauss(sigma, 3);
        for (var pass = 0; pass < radii.length; pass += 1) {
            var radius = radii[pass];
            if (radius <= 0) {
                continue;
            }
            var tmp = new Uint8ClampedArray(width * height);
            var out = new Uint8ClampedArray(width * height);
            boxBlurH(current, tmp, width, height, radius);
            boxBlurV(tmp, out, width, height, radius);
            current = out;
        }
        return current;
    }

    function computeStageB(gray, width, height, params) {
        var current = gray;
        var reference = Math.max(width, height);
        if (params.blur > 0) {
            current = gaussianBlur(current, width, height, params.blur * reference / 1080);
        }
        if (params.local > 0) {
            var base = gaussianBlur(current, width, height, 20 * reference / 1080);
            var k = params.local / 50;
            var out = new Uint8ClampedArray(width * height);
            for (var i = 0; i < out.length; i += 1) {
                var value = current[i] + k * (current[i] - base[i]);
                out[i] = clamp(Math.round(value), 0, 255);
            }
            current = out;
        }
        return current;
    }

    function buildKnockMask(signal, width, height, knock) {
        var total = width * height;
        var mask = new Uint8Array(total);
        var stack = new Int32Array(total);
        var tolerance = knock * 2.55;
        var corners = [0, width - 1, (height - 1) * width, total - 1];
        for (var c = 0; c < corners.length; c += 1) {
            var start = corners[c];
            if (mask[start]) {
                continue;
            }
            var seed = signal[start];
            var top = 0;
            mask[start] = 1;
            stack[top] = start;
            top += 1;
            while (top > 0) {
                top -= 1;
                var index = stack[top];
                var y = Math.floor(index / width);
                var x = index - y * width;
                var neighbors = [];
                if (x > 0) {
                    neighbors.push(index - 1);
                }
                if (x < width - 1) {
                    neighbors.push(index + 1);
                }
                if (y > 0) {
                    neighbors.push(index - width);
                }
                if (y < height - 1) {
                    neighbors.push(index + width);
                }
                for (var j = 0; j < neighbors.length; j += 1) {
                    var next = neighbors[j];
                    if (!mask[next] && Math.abs(signal[next] - seed) <= tolerance) {
                        mask[next] = 1;
                        stack[top] = next;
                        top += 1;
                    }
                }
            }
        }
        return mask;
    }

    function computeStageC(gray, width, height, params) {
        var length = width * height;
        var signal = new Uint8ClampedArray(length);
        var i;
        if (params.invert) {
            for (i = 0; i < length; i += 1) {
                signal[i] = 255 - gray[i];
            }
        } else {
            signal.set(gray);
        }
        var histogram = new Uint32Array(256);
        for (i = 0; i < length; i += 1) {
            histogram[signal[i]] += 1;
        }
        var mask = null;
        if (params.knock > 0) {
            mask = buildKnockMask(signal, width, height, params.knock);
        }
        var black = params.black * 2.55;
        var range = (params.white - params.black) * 2.55;
        var exponent = 1 / params.gamma;
        var out = new Uint8ClampedArray(length);
        for (i = 0; i < length; i += 1) {
            if (mask && mask[i]) {
                out[i] = 0;
                continue;
            }
            var t = (signal[i] - black) / range;
            if (t < 0) {
                t = 0;
            } else if (t > 1) {
                t = 1;
            }
            if (params.gamma !== 1) {
                t = Math.pow(t, exponent);
            }
            out[i] = Math.round(t * 255);
        }
        return {signal: out, histogram: histogram};
    }

    var dSourceCanvas = document.createElement("canvas");
    var dSourceCtx = dSourceCanvas.getContext("2d", {willReadFrequently: true});
    var dTargetCanvas = document.createElement("canvas");
    var dTargetCtx = dTargetCanvas.getContext("2d", {willReadFrequently: true});

    function computeStageD(signal, inW, inH, outW, outH) {
        dSourceCanvas.width = inW;
        dSourceCanvas.height = inH;
        var imageData = dSourceCtx.createImageData(inW, inH);
        var rgba = imageData.data;
        for (var i = 0; i < signal.length; i += 1) {
            var value = signal[i];
            rgba[i * 4] = value;
            rgba[i * 4 + 1] = value;
            rgba[i * 4 + 2] = value;
            rgba[i * 4 + 3] = 255;
        }
        dSourceCtx.putImageData(imageData, 0, 0);
        dTargetCanvas.width = outW;
        dTargetCanvas.height = outH;
        dTargetCtx.imageSmoothingEnabled = true;
        dTargetCtx.imageSmoothingQuality = "high";
        dTargetCtx.clearRect(0, 0, outW, outH);
        dTargetCtx.drawImage(dSourceCanvas, 0, 0, inW, inH, 0, 0, outW, outH);
        var target = dTargetCtx.getImageData(0, 0, outW, outH).data;
        var out = new Uint8ClampedArray(outW * outH);
        for (var j = 0; j < out.length; j += 1) {
            out[j] = target[j * 4];
        }
        return out;
    }

    function nearestToneIndex(value, tones) {
        var bestIndex = 0;
        var bestDistance = Math.abs(value - tones[0]);
        for (var i = 1; i < tones.length; i += 1) {
            var distance = Math.abs(value - tones[i]);
            if (distance < bestDistance) {
                bestDistance = distance;
                bestIndex = i;
            }
        }
        return bestIndex;
    }

    function orderedRaster(signal, W, H, params, tones) {
        var out = new Uint8Array(W * H);
        var spec = DITHER[params.dither];
        var matrix = spec.matrix;
        var rows = matrix.length;
        var cols = matrix[0].length;
        var divisor = spec.divisor;
        var three = tones.length === 3;
        var split = three ? tones[1] : 0;
        for (var y = 0; y < H; y += 1) {
            var row = matrix[y % rows];
            var base = y * W;
            for (var x = 0; x < W; x += 1) {
                var v = signal[base + x] / 255;
                var m = row[x % cols];
                var index;
                if (three) {
                    if (v < split) {
                        var uLow = split > 0 ? v / split : 0;
                        index = (uLow * divisor >= m) ? 1 : 0;
                    } else {
                        var uHigh = split < 1 ? (v - split) / (1 - split) : 1;
                        index = (uHigh * divisor >= m) ? 2 : 1;
                    }
                } else {
                    index = (v * divisor >= m) ? 1 : 0;
                }
                out[base + x] = index;
            }
        }
        return out;
    }

    function thresholdRaster(signal, W, H, tones) {
        var out = new Uint8Array(W * H);
        for (var i = 0; i < out.length; i += 1) {
            out[i] = nearestToneIndex(signal[i] / 255, tones);
        }
        return out;
    }

    function atkinsonRaster(signal, W, H, tones) {
        var length = W * H;
        var buffer = new Float32Array(length);
        var out = new Uint8Array(length);
        var i;
        for (i = 0; i < length; i += 1) {
            buffer[i] = signal[i] / 255;
        }
        for (var y = 0; y < H; y += 1) {
            for (var x = 0; x < W; x += 1) {
                var index = y * W + x;
                var value = buffer[index];
                var toneIndex = nearestToneIndex(value, tones);
                var tone = tones[toneIndex];
                out[index] = toneIndex;
                var error = (value - tone) / 8;
                var neighbors = [
                    [x + 1, y], [x + 2, y], [x - 1, y + 1],
                    [x, y + 1], [x + 1, y + 1], [x, y + 2]
                ];
                for (var n = 0; n < neighbors.length; n += 1) {
                    var nx = neighbors[n][0];
                    var ny = neighbors[n][1];
                    if (nx >= 0 && nx < W && ny >= 0 && ny < H) {
                        buffer[ny * W + nx] += error;
                    }
                }
            }
        }
        return out;
    }

    function floydSteinbergRaster(signal, W, H, tones) {
        var length = W * H;
        var buffer = new Float32Array(length);
        var out = new Uint8Array(length);
        var i;
        for (i = 0; i < length; i += 1) {
            buffer[i] = signal[i] / 255;
        }
        for (var y = 0; y < H; y += 1) {
            var leftToRight = y % 2 === 0;
            for (var step = 0; step < W; step += 1) {
                var x = leftToRight ? step : W - 1 - step;
                var index = y * W + x;
                var value = buffer[index];
                var toneIndex = nearestToneIndex(value, tones);
                var tone = tones[toneIndex];
                out[index] = toneIndex;
                var error = value - tone;
                var nextY = y + 1;
                var dir = leftToRight ? 1 : -1;
                var moves = [
                    [x + dir, y, 7 / 16],
                    [x - dir, nextY, 3 / 16],
                    [x, nextY, 5 / 16],
                    [x + dir, nextY, 1 / 16]
                ];
                for (var m = 0; m < moves.length; m += 1) {
                    var nx = moves[m][0];
                    var ny = moves[m][1];
                    if (nx >= 0 && nx < W && ny >= 0 && ny < H) {
                        buffer[ny * W + nx] += error * moves[m][2];
                    }
                }
            }
        }
        return out;
    }

    function computeWarmMask(color, width, height) {
        var mask = new Uint8Array(width * height);
        for (var i = 0; i < mask.length; i += 1) {
            var r = color[i * 4] / 255;
            var g = color[i * 4 + 1] / 255;
            var b = color[i * 4 + 2] / 255;
            var max = Math.max(r, Math.max(g, b));
            if (max < 0.2) {
                continue;
            }
            var min = Math.min(r, Math.min(g, b));
            var delta = max - min;
            var saturation = max === 0 ? 0 : delta / max;
            if (saturation < 0.35) {
                continue;
            }
            var hue = 0;
            if (delta !== 0) {
                if (max === r) {
                    hue = 60 * (((g - b) / delta) % 6);
                } else if (max === g) {
                    hue = 60 * (((b - r) / delta) + 2);
                } else {
                    hue = 60 * (((r - g) / delta) + 4);
                }
                if (hue < 0) {
                    hue += 360;
                }
            }
            if (hue >= 20 && hue <= 70) {
                mask[i] = 1;
            }
        }
        return mask;
    }

    function applyWarm(indices, W, H, color, inW, inH, warmMask) {
        if (!warmMask) {
            warmMask = computeWarmMask(color, inW, inH);
        }
        for (var y = 0; y < H; y += 1) {
            var sy = Math.min(inH - 1, Math.floor((y + 0.5) * inH / H));
            var base = y * W;
            for (var x = 0; x < W; x += 1) {
                var index = base + x;
                if (indices[index] !== 1) {
                    continue;
                }
                var sx = Math.min(inW - 1, Math.floor((x + 0.5) * inW / W));
                if (warmMask[sy * inW + sx]) {
                    indices[index] = 2;
                }
            }
        }
    }

    function removeSpeckles(indices, W, H, speck) {
        if (!speck) {
            return indices;
        }
        var limit = speck === 1 ? 1 : 4;
        var total = W * H;
        var visited = new Uint8Array(total);
        var stack = new Int32Array(total);
        var component = new Int32Array(total);
        for (var start = 0; start < total; start += 1) {
            if (visited[start] || indices[start] === 0) {
                continue;
            }
            var top = 0;
            var count = 0;
            visited[start] = 1;
            stack[top] = start;
            top += 1;
            while (top > 0) {
                top -= 1;
                var index = stack[top];
                component[count] = index;
                count += 1;
                var y = Math.floor(index / W);
                var x = index - y * W;
                for (var dy = -1; dy <= 1; dy += 1) {
                    var ny = y + dy;
                    if (ny < 0 || ny >= H) {
                        continue;
                    }
                    for (var dx = -1; dx <= 1; dx += 1) {
                        if (dx === 0 && dy === 0) {
                            continue;
                        }
                        var nx = x + dx;
                        if (nx < 0 || nx >= W) {
                            continue;
                        }
                        var neighbor = ny * W + nx;
                        if (!visited[neighbor] && indices[neighbor] !== 0) {
                            visited[neighbor] = 1;
                            stack[top] = neighbor;
                            top += 1;
                        }
                    }
                }
            }
            if (count <= limit) {
                for (var j = 0; j < count; j += 1) {
                    indices[component[j]] = 0;
                }
            }
        }
        return indices;
    }

    function computeStageE(signalD, W, H, params, colorA, inW, inH, warmMask) {
        var warm = params.ink === "mix" && params.yellowSource === "warm";
        var three = params.ink === "mix" && params.yellowSource === "tone";
        var split = params.yellowSplit / 100;
        var tones = three ? [0, split, 1] : [0, 1];
        var indices;
        if (isOrderedDither(params.dither)) {
            indices = orderedRaster(signalD, W, H, params, three ? tones : [0, 1]);
        } else if (params.dither === "threshold") {
            indices = thresholdRaster(signalD, W, H, tones);
        } else if (params.dither === "atkinson") {
            indices = atkinsonRaster(signalD, W, H, tones);
        } else {
            indices = floydSteinbergRaster(signalD, W, H, tones);
        }
        if (warm) {
            applyWarm(indices, W, H, colorA, inW, inH, warmMask);
        }
        if (!isOrderedDither(params.dither)) {
            removeSpeckles(indices, W, H, params.speck);
        }
        return indices;
    }

    function expandIndices(indices, W, H, grain) {
        var outW = W * grain;
        var outH = H * grain;
        var out = new Uint8Array(outW * outH);
        for (var y = 0; y < H; y += 1) {
            for (var x = 0; x < W; x += 1) {
                var value = indices[y * W + x];
                var startY = y * grain;
                var startX = x * grain;
                for (var dy = 0; dy < grain; dy += 1) {
                    var row = (startY + dy) * outW + startX;
                    for (var dx = 0; dx < grain; dx += 1) {
                        out[row + dx] = value;
                    }
                }
            }
        }
        return out;
    }

    function paletteColorCount(indices) {
        for (var i = 0; i < indices.length; i += 1) {
            if (indices[i] === 2) {
                return 3;
            }
        }
        return 2;
    }

    function colorForIndex(index) {
        if (index === 2) {
            return COLOR_YELLOW;
        }
        if (index === 1) {
            return COLOR_RED;
        }
        return COLOR_BG;
    }

    // --- PNG-кодировщик ---

    var crcTable = (function () {
        var table = new Uint32Array(256);
        for (var n = 0; n < 256; n += 1) {
            var c = n;
            for (var k = 0; k < 8; k += 1) {
                c = (c & 1) ? (0xedb88320 ^ (c >>> 1)) : (c >>> 1);
            }
            table[n] = c >>> 0;
        }
        return table;
    }());

    function crc32Parts(type, data) {
        var crc = 0xffffffff;
        var i;
        for (i = 0; i < type.length; i += 1) {
            crc = crcTable[(crc ^ type.charCodeAt(i)) & 0xff] ^ (crc >>> 8);
        }
        for (i = 0; i < data.length; i += 1) {
            crc = crcTable[(crc ^ data[i]) & 0xff] ^ (crc >>> 8);
        }
        return (crc ^ 0xffffffff) >>> 0;
    }

    function writeUint32(bytes, offset, value) {
        bytes[offset] = (value >>> 24) & 0xff;
        bytes[offset + 1] = (value >>> 16) & 0xff;
        bytes[offset + 2] = (value >>> 8) & 0xff;
        bytes[offset + 3] = value & 0xff;
    }

    function makePNGChunk(type, data) {
        var bytes = new Uint8Array(12 + data.length);
        writeUint32(bytes, 0, data.length);
        var i;
        for (i = 0; i < 4; i += 1) {
            bytes[4 + i] = type.charCodeAt(i);
        }
        bytes.set(data, 8);
        writeUint32(bytes, 8 + data.length, crc32Parts(type, data));
        return bytes;
    }

    function concatBytes(parts) {
        var total = 0;
        var i;
        for (i = 0; i < parts.length; i += 1) {
            total += parts[i].length;
        }
        var out = new Uint8Array(total);
        var offset = 0;
        for (i = 0; i < parts.length; i += 1) {
            out.set(parts[i], offset);
            offset += parts[i].length;
        }
        return out;
    }

    function packIndexedScanlines(indices, width, height, bitDepth) {
        var rowBytes = Math.ceil(width * bitDepth / 8);
        var raw = new Uint8Array(height * (rowBytes + 1));
        for (var y = 0; y < height; y += 1) {
            var rowOffset = y * (rowBytes + 1);
            raw[rowOffset] = 0;
            for (var x = 0; x < width; x += 1) {
                var value = indices[y * width + x];
                if (bitDepth === 1) {
                    if (value) {
                        raw[rowOffset + 1 + (x >> 3)] |= 1 << (7 - (x & 7));
                    }
                } else {
                    raw[rowOffset + 1 + (x >> 2)] |= (value & 3) << (6 - (x & 3) * 2);
                }
            }
        }
        return raw;
    }

    function deflateZlib(data) {
        return new Promise(function (resolve, reject) {
            var stream = new CompressionStream("deflate");
            var writer = stream.writable.getWriter();
            var reading = new Response(stream.readable).arrayBuffer().then(function (buffer) {
                resolve(new Uint8Array(buffer));
            }, reject);
            writer.write(data).then(function () {
                return writer.close();
            }).catch(function () {
                /* Ошибка чтения уже отклонит промис. */
            });
            reading.catch(function () {});
        });
    }

    function encodeIndexedPNG(indices, width, height, colorCount) {
        var bitDepth = colorCount === 3 ? 2 : 1;
        var ihdr = new Uint8Array(13);
        writeUint32(ihdr, 0, width);
        writeUint32(ihdr, 4, height);
        ihdr[8] = bitDepth;
        ihdr[9] = 3;
        ihdr[10] = 0;
        ihdr[11] = 0;
        ihdr[12] = 0;
        var palette = new Uint8Array(colorCount * 3);
        var colors = [BG_RGB, RED_RGB, YELLOW_RGB];
        for (var i = 0; i < colorCount; i += 1) {
            palette[i * 3] = colors[i][0];
            palette[i * 3 + 1] = colors[i][1];
            palette[i * 3 + 2] = colors[i][2];
        }
        var raw = packIndexedScanlines(indices, width, height, bitDepth);
        return deflateZlib(raw).then(function (compressed) {
            var signature = new Uint8Array([137, 80, 78, 71, 13, 10, 26, 10]);
            return concatBytes([
                signature,
                makePNGChunk("IHDR", ihdr),
                makePNGChunk("PLTE", palette),
                makePNGChunk("IDAT", compressed),
                makePNGChunk("IEND", new Uint8Array(0))
            ]);
        });
    }

    // --- DOM и состояние ---

    var form = root.querySelector("[data-postgen-form]");
    var queryInput = root.querySelector("[data-postgen-query]");
    var searchSubmit = root.querySelector("[data-postgen-search-submit]");
    var searchStatus = root.querySelector("[data-postgen-search-status]");
    var resultsList = root.querySelector("[data-postgen-results]");
    var moreButton = root.querySelector("[data-postgen-more]");
    var suggestionButtons = root.querySelectorAll("[data-postgen-suggestion]");
    var linkForm = root.querySelector("[data-postgen-link-form]");
    var linkInput = root.querySelector("[data-postgen-link]");
    var linkStatus = root.querySelector("[data-postgen-link-status]");
    var fileInput = root.querySelector("[data-postgen-file]");

    var stageWell = root.querySelector("[data-postgen-drop]");
    var stageFrame = root.querySelector("[data-postgen-frame]");
    var stageEmpty = root.querySelector("[data-postgen-stage-empty]");
    var stageError = root.querySelector("[data-postgen-stage-error]");
    var dragHint = root.querySelector("[data-postgen-drag-hint]");
    var fileInfo = root.querySelector("[data-postgen-file-info]");
    var imageStatus = root.querySelector("[data-postgen-image-status]");
    var zoomInput = root.querySelector("[data-postgen-zoom]");
    var zoomValue = root.querySelector("[data-postgen-zoom-value]");
    var rotateButton = root.querySelector("[data-postgen-rotate]");
    var flipButton = root.querySelector("[data-postgen-flip]");
    var resetCropButton = root.querySelector("[data-postgen-reset-crop]");
    var tabButtons = root.querySelectorAll('[role="tab"]');
    var panelPanes = root.querySelectorAll('[role="tabpanel"]');
    var readout = root.querySelector("[data-postgen-readout]");
    var readoutSize = root.querySelector("[data-postgen-readout-size]");
    var readoutGrain = root.querySelector("[data-postgen-readout-grain]");
    var readoutRaster = root.querySelector("[data-postgen-readout-raster]");
    var readoutInk = root.querySelector("[data-postgen-readout-ink]");
    var formatButtons = root.querySelectorAll("[data-postgen-format]");
    var safeOverlay = root.querySelector("[data-postgen-safe]");

    var presetButtons = root.querySelectorAll("[data-postgen-preset]");
    var userPresetsGroup = root.querySelector("[data-postgen-user-presets]");
    var presetSelect = root.querySelector("[data-postgen-preset-select]");
    var presetApplyButton = root.querySelector("[data-postgen-preset-apply]");
    var presetDeleteButton = root.querySelector("[data-postgen-preset-delete]");
    var presetNameInput = root.querySelector("[data-postgen-preset-name]");
    var presetSaveButton = root.querySelector("[data-postgen-preset-save]");
    var channelButtons = root.querySelectorAll("[data-postgen-channel]");
    var invertButtons = root.querySelectorAll("[data-postgen-invert]");
    var histogramCanvas = root.querySelector("[data-postgen-histogram]");
    var histogramCtx = histogramCanvas.getContext("2d");
    var blackInput = root.querySelector("[data-postgen-black]");
    var blackValue = root.querySelector("[data-postgen-black-value]");
    var whiteInput = root.querySelector("[data-postgen-white]");
    var whiteValue = root.querySelector("[data-postgen-white-value]");
    var gammaInput = root.querySelector("[data-postgen-gamma]");
    var gammaValue = root.querySelector("[data-postgen-gamma-value]");
    var autoButton = root.querySelector("[data-postgen-auto]");

    var blurInput = root.querySelector("[data-postgen-blur]");
    var blurValue = root.querySelector("[data-postgen-blur-value]");
    var localInput = root.querySelector("[data-postgen-local]");
    var localValue = root.querySelector("[data-postgen-local-value]");
    var knockInput = root.querySelector("[data-postgen-knock]");
    var knockValue = root.querySelector("[data-postgen-knock-value]");

    var ditherSelect = root.querySelector("[data-postgen-dither]");
    var grainButtons = root.querySelectorAll("[data-postgen-grain]");
    var speckButtons = root.querySelectorAll("[data-postgen-speck]");

    var inkButtons = root.querySelectorAll("[data-postgen-ink]");
    var yellowSourceGroup = root.querySelector("[data-postgen-yellow-source-group]");
    var yellowSourceButtons = root.querySelectorAll("[data-postgen-yellow-source]");
    var yellowSplitGroup = root.querySelector("[data-postgen-yellow-split-group]");
    var yellowSplitInput = root.querySelector("[data-postgen-yellow-split]");
    var yellowSplitValue = root.querySelector("[data-postgen-yellow-split-value]");

    var outputCanvas = root.querySelector("[data-postgen-output]");
    var outputCtx = outputCanvas.getContext("2d", {willReadFrequently: true});
    var previewCanvas = root.querySelector("[data-postgen-preview-canvas]");
    var previewCtx = previewCanvas ? previewCanvas.getContext("2d") : null;
    var tgCanvas = root.querySelector("[data-postgen-tg-canvas]");
    var tgCtx = tgCanvas ? tgCanvas.getContext("2d") : null;
    var tgTitleInput = root.querySelector("[data-postgen-tg-title]");
    var creditInput = root.querySelector("[data-postgen-credit]");
    var copyButton = root.querySelector("[data-postgen-copy]");
    var copyStatus = root.querySelector("[data-postgen-copy-status]");
    var compareButton = root.querySelector("[data-postgen-compare]");
    var downloadButton = root.querySelector("[data-postgen-download]");
    var copyLinkButton = root.querySelector("[data-postgen-copy-link]");
    var creditEmptyPlaceholder = creditInput.getAttribute("placeholder") || "";

    var state = {
        params: defaultParams(),
        source: null,
        image: null,
        sourceVersion: 0,
        objectURL: null,
        loadSeq: 0,
        searchBusy: false,
        searchSeq: 0,
        nextOffset: null,
        hashTimer: null,
        renderFrame: 0,
        cropKey: "",
        histKey: "",
        outputKey: "",
        expandKey: "",
        stageA: null,
        stageB: null,
        stageC: null,
        stageD: null,
        stageE: null,
        stageVersion: 0,
        resultExpanded: null,
        compareHeld: false,
        drag: null,
        dragSlow: false,
        dragHintDismissed: false,
        storageAvailable: true,
        userPresets: []
    };
    var outputImageData = null;
    var tgFontsReady = false;

    function outputSize() {
        return formatSpec(state.params.format);
    }

    function configureOutput() {
        var size = outputSize();
        outputCanvas.width = size.width;
        outputCanvas.height = size.height;
        outputImageData = outputCtx.createImageData(size.width, size.height);
        if (previewCanvas) {
            previewCanvas.width = size.width;
            previewCanvas.height = size.height;
        }
        stageFrame.setAttribute("data-format", state.params.format);
        if (safeOverlay) {
            safeOverlay.hidden = state.params.format !== "2x3";
        }
        if (readoutSize) {
            readoutSize.textContent = size.width + "×" + size.height;
        }
        drawTelegramPreview();
    }

    function message(name) {
        return root.getAttribute("data-msg-" + name) || "";
    }

    function setStatus(node, text) {
        if (!node) {
            return;
        }
        node.textContent = text || "";
        node.hidden = !text;
    }

    function setLinkStatus(text) {
        setStatus(linkStatus, text);
    }

    function setImageStatus(text) {
        setStatus(imageStatus, text);
        setStatus(stageError, text === message("image-error") && !state.image ? text : "");
    }

    function resetPipelineCache() {
        state.stageA = null;
        state.stageB = null;
        state.stageC = null;
        state.stageD = null;
        state.stageE = null;
        state.resultExpanded = null;
        state.cropKey = "";
        state.histKey = "";
        state.outputKey = "";
        state.expandKey = "";
    }

    function loadJSON(url) {
        return fetch(url, {method: "GET", mode: "cors", credentials: "omit", cache: "no-store"})
            .then(function (response) {
                if (response.status === 429) {
                    var limited = new Error("rate_limited");
                    limited.code = "rate_limited";
                    throw limited;
                }
                if (!response.ok) {
                    var httpError = new Error("http_" + response.status);
                    httpError.code = "search_error";
                    throw httpError;
                }
                return response.json().then(null, function () {
                    var parseError = new Error("parse_error");
                    parseError.code = "search_error";
                    throw parseError;
                });
            }, function () {
                var network = new Error("network_error");
                network.code = "network_error";
                throw network;
            });
    }

    function searchURL(query, offset) {
        var params = [
            "origin=*",
            "action=query",
            "format=json",
            "generator=search",
            "gsrnamespace=6",
            "gsrlimit=" + PAGE_SIZE,
            "gsrsearch=" + encodeURIComponent(query + " haswbstatement:P6216=Q19652 filetype:bitmap"),
            "prop=imageinfo",
            "iiprop=" + encodeURIComponent("url|size|extmetadata"),
            "iiurlwidth=1280"
        ];
        if (offset) {
            params.splice(6, 0, "gsroffset=" + encodeURIComponent(offset));
        }
        return API_URL + "?" + params.join("&");
    }

    function buildItem(page, info, license) {
        var meta = (info && info.extmetadata) || {};
        var rawTitle = String(page.title || "");
        var objectName = plainText(metaValue(meta, "ObjectName"));
        var displayTitle = objectName || rawTitle.replace(/^File:/i, "").replace(/_/g, " ");
        var artist = plainText(metaValue(meta, "Artist"));
        if (!artist) {
            artist = "—";
        }
        return {
            rawTitle: rawTitle,
            displayTitle: displayTitle,
            artist: artist,
            license: String(license || "").trim(),
            previewURL: thumbPreviewURL(info),
            info: info
        };
    }

    function renderResult(item) {
        var li = document.createElement("li");
        li.className = "postgen__result";

        var image = document.createElement("img");
        image.className = "postgen__thumb";
        image.alt = "";
        image.loading = "lazy";
        image.src = item.previewURL;

        var body = document.createElement("div");
        body.className = "postgen__result-body";

        var title = document.createElement("p");
        title.className = "postgen__result-title";
        title.textContent = item.displayTitle;

        var meta = document.createElement("p");
        meta.className = "meta postgen__result-meta";
        var artist = document.createElement("span");
        artist.textContent = item.artist;
        var license = document.createElement("span");
        license.textContent = item.license;
        meta.appendChild(artist);
        meta.appendChild(license);

        var pick = document.createElement("button");
        pick.type = "button";
        pick.className = "key";
        pick.textContent = message("pick");
        pick.addEventListener("click", function () {
            chooseItem(item);
        });

        body.appendChild(title);
        body.appendChild(meta);
        body.appendChild(pick);
        li.appendChild(image);
        li.appendChild(body);
        return li;
    }

    function setSearchBusy(busy) {
        state.searchBusy = busy;
        searchSubmit.disabled = busy;
        moreButton.disabled = busy;
        for (var i = 0; i < suggestionButtons.length; i += 1) {
            suggestionButtons[i].disabled = busy;
        }
    }

    function runSearch(append) {
        if (state.searchBusy) {
            return;
        }
        var query = queryInput.value.trim();
        if (!query) {
            setStatus(searchStatus, message("query-required"));
            return;
        }
        if (append && state.nextOffset === null) {
            return;
        }
        var offset = append ? state.nextOffset : "";
        var seq = state.searchSeq + 1;
        state.searchSeq = seq;
        if (!append) {
            resultsList.textContent = "";
            resultsList.hidden = true;
            moreButton.hidden = true;
            state.nextOffset = null;
        }
        setSearchBusy(true);
        setStatus(searchStatus, message("loading"));

        loadJSON(searchURL(query, offset))
            .then(function (data) {
                if (seq !== state.searchSeq) {
                    return;
                }
                if (data && data.error) {
                    var apiError = new Error(String(data.error.code || "api_error"));
                    apiError.code = /rate|limit|too many/i.test(apiError.message) ? "rate_limited" : "search_error";
                    throw apiError;
                }
                var pages = [];
                if (data && data.query && data.query.pages) {
                    Object.keys(data.query.pages).forEach(function (key) {
                        pages.push(data.query.pages[key]);
                    });
                }
                pages.sort(function (a, b) {
                    return (a.index || 0) - (b.index || 0);
                });
                var added = 0;
                pages.forEach(function (page) {
                    var info = page && page.imageinfo && page.imageinfo[0];
                    if (!info) {
                        return;
                    }
                    var license = plainText(metaValue(info.extmetadata, "LicenseShortName"));
                    if (!allowedLicense(license)) {
                        return;
                    }
                    resultsList.appendChild(renderResult(buildItem(page, info, license)));
                    added += 1;
                });
                if (data && data.continue && data.continue.gsroffset !== undefined) {
                    state.nextOffset = String(data.continue.gsroffset);
                } else {
                    state.nextOffset = null;
                }
                moreButton.hidden = state.nextOffset === null;
                resultsList.hidden = resultsList.children.length === 0;
                if (added === 0) {
                    setStatus(searchStatus, message("empty"));
                } else {
                    setStatus(searchStatus, "");
                }
            })
            .catch(function (error) {
                if (seq !== state.searchSeq) {
                    return;
                }
                if (error && error.code === "rate_limited") {
                    setStatus(searchStatus, message("rate-limited"));
                } else if (error && error.code === "network_error") {
                    setStatus(searchStatus, message("network-error"));
                } else {
                    setStatus(searchStatus, message("search-error"));
                }
            })
            .then(function () {
                if (seq === state.searchSeq) {
                    setSearchBusy(false);
                }
            });
    }

    form.addEventListener("submit", function (event) {
        event.preventDefault();
        runSearch(false);
    });
    moreButton.addEventListener("click", function () {
        runSearch(true);
    });
    for (var s = 0; s < suggestionButtons.length; s += 1) {
        suggestionButtons[s].addEventListener("click", function () {
            queryInput.value = this.getAttribute("data-postgen-suggestion") || "";
            runSearch(false);
        });
    }

    function highResURL(info) {
        if (!info || !(info.width > 1280)) {
            return null;
        }
        if (info.width < 2560) {
            var original = String(info.url || "");
            var clean = original.split("?")[0].split("#")[0];
            if (/\.(jpe?g|png|gif|webp)$/i.test(clean)) {
                return original;
            }
            return null;
        }
        var thumb = String(info.thumburl || "");
        if (thumb.indexOf("/1280px-") !== -1) {
            return thumb.replace("/1280px-", "/2560px-");
        }
        return null;
    }

    function maybeLoadHighRes() {
        if (!state.source || state.source.kind !== "commons" || !state.image) {
            return;
        }
        if (state.params.zoom <= 2) {
            return;
        }
        if (state.source.highResState && state.source.highResState !== "none") {
            return;
        }
        var info = state.source.info || {};
        if (!(info.width > 1280)) {
            state.source.highResState = "skip";
            return;
        }
        var url = highResURL(info);
        if (!url) {
            state.source.highResState = "skip";
            return;
        }
        state.source.highResState = "loading";
        var sourceToken = state.source;
        var image = new Image();
        image.crossOrigin = "anonymous";
        image.onload = function () {
            if (state.source !== sourceToken) {
                return;
            }
            if (!image.naturalWidth || !image.naturalHeight) {
                sourceToken.highResState = "failed";
                return;
            }
            sourceToken.highResState = "loaded";
            state.image = image;
            state.sourceVersion += 1;
            resetPipelineCache();
            scheduleRender();
        };
        image.onerror = function () {
            if (state.source === sourceToken) {
                sourceToken.highResState = "failed";
            }
        };
        image.src = url;
    }

    function updateAttributionForSource() {
        if (!state.source) {
            creditInput.readOnly = true;
            creditInput.value = "";
            creditInput.placeholder = creditEmptyPlaceholder;
            return;
        }
        if (state.source.kind === "commons") {
            creditInput.readOnly = true;
            creditInput.value = commonsCredit(state.source.title, state.source.info);
            creditInput.placeholder = creditEmptyPlaceholder;
        } else {
            creditInput.readOnly = false;
            creditInput.value = "";
            creditInput.placeholder = message("credit-local");
        }
    }

    function updateFileInfo() {
        if (!fileInfo) {
            return;
        }
        fileInfo.textContent = "";
        if (!state.source) {
            return;
        }
        var title = "";
        var tail = "";
        if (state.source.kind === "commons") {
            var meta = (state.source.info && state.source.info.extmetadata) || {};
            title = plainText(metaValue(meta, "ObjectName")) || String(state.source.title || "").replace(/^File:/i, "").replace(/_/g, " ");
            var artist = plainText(metaValue(meta, "Artist"));
            var license = plainText(metaValue(meta, "LicenseShortName"));
            if (artist) {
                tail += " / " + artist;
            }
            if (license) {
                tail += " / " + license;
            }
        } else {
            title = state.source.name || "";
        }
        var bold = document.createElement("b");
        bold.textContent = title;
        fileInfo.appendChild(bold);
        if (tail) {
            var rest = document.createElement("span");
            rest.textContent = tail;
            fileInfo.appendChild(rest);
        }
    }

    var TAB_NAMES = ["source", "tone", "clean", "raster", "color", "export"];

    function selectTab(name, focus) {
        for (var i = 0; i < tabButtons.length; i += 1) {
            var selected = tabButtons[i].getAttribute("data-postgen-tab") === name;
            tabButtons[i].setAttribute("aria-selected", selected ? "true" : "false");
            tabButtons[i].tabIndex = selected ? 0 : -1;
            if (selected && focus) {
                tabButtons[i].focus();
            }
        }
        for (var j = 0; j < panelPanes.length; j += 1) {
            panelPanes[j].hidden = panelPanes[j].getAttribute("data-postgen-pane") !== name;
        }
        if (name === "export") {
            drawTelegramPreview();
        }
    }

    for (var tabIndex = 0; tabIndex < tabButtons.length; tabIndex += 1) {
        tabButtons[tabIndex].addEventListener("click", function () {
            selectTab(this.getAttribute("data-postgen-tab"));
        });
        tabButtons[tabIndex].addEventListener("keydown", function (event) {
            var current = TAB_NAMES.indexOf(this.getAttribute("data-postgen-tab"));
            var next = -1;
            if (event.key === "ArrowRight") {
                next = (current + 1) % TAB_NAMES.length;
            } else if (event.key === "ArrowLeft") {
                next = (current - 1 + TAB_NAMES.length) % TAB_NAMES.length;
            } else if (event.key === "Home") {
                next = 0;
            } else if (event.key === "End") {
                next = TAB_NAMES.length - 1;
            } else {
                return;
            }
            event.preventDefault();
            selectTab(TAB_NAMES[next], true);
        });
    }

    function updateActionAvailability() {
        compareButton.disabled = !state.image;
        downloadButton.disabled = !state.resultExpanded;
        copyButton.disabled = !state.image;
    }

    function activateSource(source, image, pendingParams, newObjectURL) {
        var previousURL = state.objectURL;
        state.objectURL = newObjectURL || null;
        if (previousURL && previousURL !== newObjectURL) {
            URL.revokeObjectURL(previousURL);
        }
        source.highResState = "none";
        state.source = source;
        state.image = image;
        state.sourceVersion += 1;
        state.dragSlow = false;
        resetPipelineCache();
        if (pendingParams) {
            state.params = pendingParams;
        }
        configureOutput();
        outputCanvas.hidden = false;
        stageEmpty.hidden = true;
        stageFrame.setAttribute("data-empty", "false");
        stageFrame.removeAttribute("data-dragover");
        setStatus(stageError, "");
        if (dragHint) {
            dragHint.hidden = state.dragHintDismissed;
        }
        if (previewCanvas) {
            previewCanvas.hidden = false;
        }
        updateFileInfo();
        updateAttributionForSource();
        updateActionAvailability();
        syncControls();
        selectTab("tone");
        scheduleRender();
        scheduleHashUpdate();
    }

    function loadCommonsSource(source, pendingParams) {
        setImageStatus(message("image-loading"));
        var seq = state.loadSeq + 1;
        state.loadSeq = seq;
        var info = source.info || {};
        var url = info.thumburl || info.url || "";
        var image = new Image();
        image.crossOrigin = "anonymous";
        image.onload = function () {
            if (seq !== state.loadSeq) {
                return;
            }
            if (!image.naturalWidth || !image.naturalHeight) {
                setImageStatus(message("image-error"));
                return;
            }
            setImageStatus("");
            activateSource(source, image, pendingParams, null);
        };
        image.onerror = function () {
            if (seq !== state.loadSeq) {
                return;
            }
            setImageStatus(message("image-error"));
        };
        image.src = url;
    }

    function chooseItem(item) {
        setLinkStatus("");
        loadCommonsSource({kind: "commons", title: item.rawTitle, info: item.info}, null);
    }

    function fetchCommonsByName(name, pendingParams) {
        var query = new URLSearchParams();
        query.set("action", "query");
        query.set("titles", "File:" + name);
        query.set("prop", "imageinfo");
        query.set("iiprop", "url|size|extmetadata");
        query.set("iiurlwidth", "1280");
        query.set("origin", "*");
        query.set("format", "json");
        loadJSON(API_URL + "?" + query.toString())
            .then(function (data) {
                if (data && data.error) {
                    throw new Error("search_error");
                }
                var pages = data && data.query && data.query.pages ? data.query.pages : {};
                var keys = Object.keys(pages);
                var page = keys.length ? pages[keys[0]] : null;
                var info = page && page.imageinfo && page.imageinfo[0];
                if (!page || page.missing !== undefined || !info) {
                    setLinkStatus(message("link-not-found"));
                    return;
                }
                var license = plainText(metaValue(info.extmetadata, "LicenseShortName"));
                if (!allowedLicense(license)) {
                    setLinkStatus(message("link-license"));
                    return;
                }
                setLinkStatus("");
                loadCommonsSource({
                    kind: "commons",
                    title: page.title || ("File:" + name),
                    info: info
                }, pendingParams);
            })
            .catch(function (error) {
                if (error && error.code === "rate_limited") {
                    setLinkStatus(message("rate-limited"));
                } else if (error && error.code === "network_error") {
                    setLinkStatus(message("network-error"));
                } else {
                    setLinkStatus(message("search-error"));
                }
            });
    }

    function openCommonsLinkValue(raw, pendingParams) {
        var name = parseCommonsLink(raw);
        if (!name) {
            setLinkStatus(message("link-invalid"));
            return;
        }
        setLinkStatus("");
        fetchCommonsByName(name, pendingParams);
    }

    linkForm.addEventListener("submit", function (event) {
        event.preventDefault();
        openCommonsLinkValue(linkInput.value, null);
    });

    function loadLocalFile(file) {
        if (!file) {
            return;
        }
        var objectURL = URL.createObjectURL(file);
        var seq = state.loadSeq + 1;
        state.loadSeq = seq;
        setImageStatus(message("image-loading"));
        var image = new Image();
        image.onload = function () {
            if (seq !== state.loadSeq) {
                URL.revokeObjectURL(objectURL);
                return;
            }
            if (!image.naturalWidth || !image.naturalHeight) {
                URL.revokeObjectURL(objectURL);
                setImageStatus(message("image-error"));
                return;
            }
            setImageStatus("");
            setLinkStatus("");
            activateSource({kind: "local", name: file.name || "file"}, image, null, objectURL);
        };
        image.onerror = function () {
            URL.revokeObjectURL(objectURL);
            if (seq !== state.loadSeq) {
                return;
            }
            setImageStatus(message("image-error"));
        };
        image.src = objectURL;
    }

    fileInput.addEventListener("change", function () {
        if (fileInput.files && fileInput.files[0]) {
            loadLocalFile(fileInput.files[0]);
        }
        fileInput.value = "";
    });

    stageFrame.addEventListener("dragover", function (event) {
        event.preventDefault();
        stageFrame.setAttribute("data-dragover", "true");
    });
    stageFrame.addEventListener("dragenter", function (event) {
        event.preventDefault();
        stageFrame.setAttribute("data-dragover", "true");
    });
    stageFrame.addEventListener("dragleave", function (event) {
        if (!stageFrame.contains(event.relatedTarget)) {
            stageFrame.removeAttribute("data-dragover");
        }
    });
    stageFrame.addEventListener("drop", function (event) {
        event.preventDefault();
        stageFrame.removeAttribute("data-dragover");
        if (event.dataTransfer && event.dataTransfer.files && event.dataTransfer.files[0]) {
            loadLocalFile(event.dataTransfer.files[0]);
        }
    });

    // --- Контролы ---

    function signedNumber(value) {
        return value > 0 ? "+" + value : String(value);
    }

    function syncControls() {
        var params = state.params;
        if (isOrderedDither(params.dither)) {
            params.speck = 0;
        }
        zoomInput.value = String(params.zoom);
        zoomValue.textContent = Math.round(params.zoom * 100) + "%";
        flipButton.setAttribute("aria-pressed", params.flip ? "true" : "false");
        for (var fb = 0; fb < formatButtons.length; fb += 1) {
            var formatName = formatButtons[fb].getAttribute("data-postgen-format");
            formatButtons[fb].setAttribute("aria-pressed", formatName === params.format ? "true" : "false");
        }

        for (var p = 0; p < presetButtons.length; p += 1) {
            var presetName = presetButtons[p].getAttribute("data-postgen-preset");
            var preset = BUILTIN_PRESETS[presetName];
            var active = !!preset &&
                params.invert === preset.invert &&
                params.black === preset.black &&
                params.white === preset.white &&
                Math.abs(params.gamma - preset.gamma) < 0.000001 &&
                params.dither === preset.dither &&
                params.grain === preset.grain;
            presetButtons[p].setAttribute("aria-pressed", active ? "true" : "false");
        }

        for (var c = 0; c < channelButtons.length; c += 1) {
            var channel = channelButtons[c].getAttribute("data-postgen-channel");
            channelButtons[c].setAttribute("aria-pressed", channel === params.channel ? "true" : "false");
        }
        for (var ib = 0; ib < invertButtons.length; ib += 1) {
            var invertValue = invertButtons[ib].getAttribute("data-postgen-invert");
            var invertOn = invertValue === "on" || invertValue === "1" || invertValue === "true";
            invertButtons[ib].setAttribute("aria-pressed", invertOn === params.invert ? "true" : "false");
        }

        blackInput.max = String(Math.max(0, params.white - 1));
        whiteInput.min = String(Math.min(100, params.black + 1));
        blackInput.value = String(params.black);
        whiteInput.value = String(params.white);
        blackValue.textContent = params.black + "%";
        whiteValue.textContent = params.white + "%";
        gammaInput.value = String(params.gamma);
        gammaValue.textContent = formatHashNumber(params.gamma, 2);

        blurInput.value = String(params.blur);
        blurValue.textContent = Number(params.blur).toFixed(1);
        localInput.value = String(params.local);
        localValue.textContent = params.local + "%";
        knockInput.value = String(params.knock);
        knockValue.textContent = params.knock === 0 ? message("off") : String(params.knock);

        ditherSelect.value = params.dither;
        var ordered = isOrderedDither(params.dither);
        for (var g = 0; g < grainButtons.length; g += 1) {
            var grain = Number(grainButtons[g].getAttribute("data-postgen-grain"));
            grainButtons[g].setAttribute("aria-pressed", grain === params.grain ? "true" : "false");
        }
        for (var sp = 0; sp < speckButtons.length; sp += 1) {
            var speck = Number(speckButtons[sp].getAttribute("data-postgen-speck"));
            speckButtons[sp].disabled = ordered;
            speckButtons[sp].setAttribute("aria-pressed", speck === params.speck ? "true" : "false");
        }

        for (var ink = 0; ink < inkButtons.length; ink += 1) {
            var inkName = inkButtons[ink].getAttribute("data-postgen-ink");
            inkButtons[ink].setAttribute("aria-pressed", inkName === params.ink ? "true" : "false");
        }
        yellowSourceGroup.hidden = params.ink !== "mix";
        yellowSplitGroup.hidden = !(params.ink === "mix" && params.yellowSource === "tone");
        for (var ys = 0; ys < yellowSourceButtons.length; ys += 1) {
            var sourceName = yellowSourceButtons[ys].getAttribute("data-postgen-yellow-source");
            yellowSourceButtons[ys].setAttribute("aria-pressed", sourceName === params.yellowSource ? "true" : "false");
        }
        yellowSplitInput.value = String(params.yellowSplit);
        yellowSplitValue.textContent = params.yellowSplit + "%";

        presetApplyButton.disabled = state.userPresets.length === 0;
        presetDeleteButton.disabled = state.userPresets.length === 0;
        updateActionAvailability();
    }

    function scheduleHashUpdate() {
        if (state.hashTimer) {
            clearTimeout(state.hashTimer);
        }
        state.hashTimer = window.setTimeout(function () {
            state.hashTimer = null;
            updateHashNow();
        }, 300);
    }

    function updateHashNow() {
        var hash = buildHash(state.params, state.source);
        var url = window.location.pathname + window.location.search + "#" + hash;
        window.history.replaceState(null, "", url);
    }

    function scheduleRender() {
        if (state.renderFrame) {
            return;
        }
        state.renderFrame = window.requestAnimationFrame(function () {
            state.renderFrame = 0;
            renderNow();
        });
    }

    // --- Стадии и вывод ---

    function ensureStageA() {
        var params = state.params;
        var key = state.sourceVersion + "|" + params.format + "|" + params.zoom + "|" + params.cx + "|" + params.cy + "|" + params.rotate + "|" + params.flip + "|" + params.channel;
        if (state.stageA && state.stageA.key === key) {
            return state.stageA;
        }
        var result = computeStageA(state.image, params);
        result.key = key;
        result.version = (state.stageVersion += 1);
        result.warmMask = null;
        state.stageA = result;
        return result;
    }

    function ensureStageB(stageA) {
        var params = state.params;
        var key = stageA.version + "|" + params.blur + "|" + params.local;
        if (state.stageB && state.stageB.key === key) {
            return state.stageB;
        }
        var result = {
            key: key,
            version: (state.stageVersion += 1),
            signal: computeStageB(stageA.gray, stageA.width, stageA.height, params)
        };
        state.stageB = result;
        return result;
    }

    function ensureStageC(stageA, stageB) {
        var params = state.params;
        var key = stageB.version + "|" + (params.invert ? 1 : 0) + "|" + params.black + "|" + params.white + "|" + params.gamma + "|" + params.knock;
        if (state.stageC && state.stageC.key === key) {
            return state.stageC;
        }
        var computed = computeStageC(stageB.signal, stageA.width, stageA.height, params);
        var result = {
            key: key,
            version: (state.stageVersion += 1),
            signal: computed.signal,
            histogram: computed.histogram
        };
        state.stageC = result;
        return result;
    }

    function ensureStageD(stageA, stageC) {
        var params = state.params;
        var size = outputSize();
        var W = size.width / params.grain;
        var H = size.height / params.grain;
        var key = stageC.version + "|" + params.grain + "|" + params.format;
        if (state.stageD && state.stageD.key === key) {
            return state.stageD;
        }
        var result = {
            key: key,
            version: (state.stageVersion += 1),
            signal: computeStageD(stageC.signal, stageA.width, stageA.height, W, H),
            W: W,
            H: H
        };
        state.stageD = result;
        return result;
    }

    function getWarmMask(stageA) {
        if (!stageA.warmMask) {
            stageA.warmMask = computeWarmMask(stageA.color, stageA.width, stageA.height);
        }
        return stageA.warmMask;
    }

    function ensureStageE(stageA, stageC, stageD) {
        var params = state.params;
        var key = stageD.version + "|" + stageA.version + "|" + params.dither + "|" + params.ink + "|" + params.yellowSource + "|" + params.yellowSplit + "|" + params.speck;
        if (state.stageE && state.stageE.key === key) {
            return state.stageE;
        }
        var warmMask = null;
        if (params.ink === "mix" && params.yellowSource === "warm") {
            warmMask = getWarmMask(stageA);
        }
        var result = {
            key: key,
            version: (state.stageVersion += 1),
            indices: computeStageE(stageD.signal, stageD.W, stageD.H, params, stageA.color, stageA.width, stageA.height, warmMask),
            W: stageD.W,
            H: stageD.H
        };
        state.stageE = result;
        return result;
    }

    function drawHistogram(histogram) {
        var width = histogramCanvas.width;
        var height = histogramCanvas.height;
        var styles = window.getComputedStyle(document.documentElement);
        var accent = styles.getPropertyValue("--color-accent-text").trim();
        var ink = styles.getPropertyValue("--color-ink").trim();
        histogramCtx.clearRect(0, 0, width, height);
        if (histogram) {
            var max = 0;
            for (var m = 0; m < histogram.length; m += 1) {
                if (histogram[m] > max) {
                    max = histogram[m];
                }
            }
            if (max > 0) {
                histogramCtx.fillStyle = accent;
                for (var i = 0; i < 256; i += 1) {
                    if (!histogram[i]) {
                        continue;
                    }
                    var barHeight = Math.round(Math.sqrt(histogram[i] / max) * height);
                    if (barHeight > 0) {
                        histogramCtx.fillRect(i, height - barHeight, 1, barHeight);
                    }
                }
            }
        }
        histogramCtx.fillStyle = ink;
        var blackX = Math.round(state.params.black * 2.55);
        var whiteX = Math.round(state.params.white * 2.55);
        histogramCtx.fillRect(clamp(blackX, 0, width - 1), 0, 1, height);
        histogramCtx.fillRect(clamp(whiteX, 0, width - 1), 0, 1, height);
    }

    function copyOutputToPreview() {
        if (previewCanvas && previewCtx && !previewCanvas.hidden) {
            previewCtx.imageSmoothingEnabled = false;
            previewCtx.clearRect(0, 0, previewCanvas.width, previewCanvas.height);
            previewCtx.drawImage(outputCanvas, 0, 0, previewCanvas.width, previewCanvas.height);
        }
        drawTelegramPreview();
    }

    function drawColorCompare(stageA) {
        var size = outputSize();
        outputCtx.imageSmoothingEnabled = true;
        outputCtx.imageSmoothingQuality = "high";
        outputCtx.clearRect(0, 0, size.width, size.height);
        outputCtx.drawImage(stageA.colorCanvas, 0, 0, size.width, size.height);
        copyOutputToPreview();
    }

    function drawIndicesToOutput(indices) {
        if (!outputImageData) {
            return;
        }
        var data = outputImageData.data;
        for (var i = 0; i < indices.length; i += 1) {
            var color = colorForIndex(indices[i]);
            var offset = i * 4;
            data[offset] = color[0];
            data[offset + 1] = color[1];
            data[offset + 2] = color[2];
            data[offset + 3] = 255;
        }
        outputCtx.putImageData(outputImageData, 0, 0);
        copyOutputToPreview();
    }

    function updateReadout(stageE) {
        if (!readout) {
            return;
        }
        if (!state.image || !stageE) {
            readout.hidden = true;
            return;
        }
        readout.hidden = false;
        if (readoutGrain) {
            readoutGrain.textContent = state.params.grain + "×";
        }
        if (readoutRaster) {
            var option = ditherSelect.options[ditherSelect.selectedIndex];
            readoutRaster.textContent = option ? option.textContent : "";
        }
        if (readoutInk) {
            var count = 0;
            var indices = stageE.indices;
            for (var i = 0; i < indices.length; i += 1) {
                if (indices[i] !== 0) {
                    count += 1;
                }
            }
            var percent = indices.length ? Math.round(count / indices.length * 100) : 0;
            readoutInk.textContent = percent + " %";
        }
    }

    function renderNow() {
        if (!state.image || !state.source) {
            updateReadout(null);
            return;
        }
        var startTime = performance.now();
        var stageA = ensureStageA();
        maybeLoadHighRes();
        if (state.drag && state.dragSlow) {
            var colorKey = "c|" + stageA.version;
            if (state.outputKey !== colorKey) {
                drawColorCompare(stageA);
                state.outputKey = colorKey;
            }
            return;
        }
        var stageB = ensureStageB(stageA);
        var stageC = ensureStageC(stageA, stageB);
        var histKey = stageC.version + "|" + state.params.black + "|" + state.params.white;
        if (state.histKey !== histKey) {
            drawHistogram(stageC.histogram);
            state.histKey = histKey;
        }
        var stageD = ensureStageD(stageA, stageC);
        var stageE = ensureStageE(stageA, stageC, stageD);
        var grain = state.params.grain;
        var expandKey = stageE.version + "|" + grain;
        if (state.expandKey !== expandKey) {
            state.resultExpanded = expandIndices(stageE.indices, stageE.W, stageE.H, grain);
            state.expandKey = expandKey;
            updateActionAvailability();
        }
        updateReadout(stageE);
        var elapsed = performance.now() - startTime;
        if (state.drag && elapsed > 50) {
            state.dragSlow = true;
            drawColorCompare(stageA);
            state.outputKey = "c|" + stageA.version;
            return;
        }
        var outputKey = state.compareHeld ? ("c|" + stageA.version) : ("r|" + stageE.version + "|" + grain);
        if (state.outputKey !== outputKey) {
            if (state.compareHeld) {
                drawColorCompare(stageA);
            } else {
                drawIndicesToOutput(state.resultExpanded);
            }
            state.outputKey = outputKey;
        }
    }

    // --- События контролов ---

    function changed() {
        syncControls();
        scheduleRender();
        scheduleHashUpdate();
    }

    zoomInput.addEventListener("input", function () {
        var value = parseFloat(zoomInput.value);
        if (isNaN(value)) {
            value = state.params.zoom;
        }
        state.params.zoom = clamp(value, 1, 4);
        changed();
    });

    blackInput.addEventListener("input", function () {
        var value = parseInt(blackInput.value, 10);
        if (isNaN(value)) {
            value = state.params.black;
        }
        value = clamp(value, 0, 99);
        if (value >= state.params.white) {
            value = Math.max(0, state.params.white - 1);
        }
        state.params.black = value;
        changed();
    });

    whiteInput.addEventListener("input", function () {
        var value = parseInt(whiteInput.value, 10);
        if (isNaN(value)) {
            value = state.params.white;
        }
        value = clamp(value, 1, 100);
        if (value <= state.params.black) {
            value = Math.min(100, state.params.black + 1);
        }
        state.params.white = value;
        changed();
    });

    gammaInput.addEventListener("input", function () {
        var value = parseFloat(gammaInput.value);
        if (isNaN(value)) {
            value = state.params.gamma;
        }
        state.params.gamma = clamp(value, 0.3, 3);
        changed();
    });

    blurInput.addEventListener("input", function () {
        var value = parseFloat(blurInput.value);
        if (isNaN(value)) {
            value = state.params.blur;
        }
        state.params.blur = clamp(Math.round(value * 2) / 2, 0, 3);
        changed();
    });

    localInput.addEventListener("input", function () {
        var value = parseInt(localInput.value, 10);
        if (isNaN(value)) {
            value = state.params.local;
        }
        state.params.local = clamp(value, 0, 100);
        changed();
    });

    knockInput.addEventListener("input", function () {
        var value = parseInt(knockInput.value, 10);
        if (isNaN(value)) {
            value = state.params.knock;
        }
        state.params.knock = clamp(value, 0, 30);
        changed();
    });

    yellowSplitInput.addEventListener("input", function () {
        var value = parseInt(yellowSplitInput.value, 10);
        if (isNaN(value)) {
            value = state.params.yellowSplit;
        }
        state.params.yellowSplit = clamp(value, 50, 95);
        changed();
    });

    ditherSelect.addEventListener("change", function () {
        state.params.dither = ditherSelect.value;
        if (isOrderedDither(state.params.dither)) {
            state.params.speck = 0;
        }
        changed();
    });

    function bindToggleButtons(nodes, attr, apply) {
        for (var i = 0; i < nodes.length; i += 1) {
            nodes[i].addEventListener("click", function () {
                apply(this.getAttribute(attr));
            });
        }
    }

    bindToggleButtons(presetButtons, "data-postgen-preset", function (name) {
        var preset = BUILTIN_PRESETS[name];
        if (!preset) {
            return;
        }
        state.params.invert = preset.invert;
        state.params.black = preset.black;
        state.params.white = preset.white;
        state.params.gamma = preset.gamma;
        state.params.dither = preset.dither;
        state.params.grain = preset.grain;
        if (isOrderedDither(state.params.dither)) {
            state.params.speck = 0;
        }
        changed();
    });
    bindToggleButtons(channelButtons, "data-postgen-channel", function (name) {
        state.params.channel = name;
        changed();
    });
    bindToggleButtons(grainButtons, "data-postgen-grain", function (value) {
        state.params.grain = Number(value);
        changed();
    });
    bindToggleButtons(speckButtons, "data-postgen-speck", function (value) {
        if (isOrderedDither(state.params.dither)) {
            return;
        }
        state.params.speck = Number(value);
        changed();
    });
    bindToggleButtons(inkButtons, "data-postgen-ink", function (value) {
        state.params.ink = value;
        changed();
    });
    bindToggleButtons(yellowSourceButtons, "data-postgen-yellow-source", function (value) {
        state.params.yellowSource = value;
        changed();
    });

    bindToggleButtons(invertButtons, "data-postgen-invert", function (value) {
        state.params.invert = value === "on" || value === "1" || value === "true";
        changed();
    });

    bindToggleButtons(formatButtons, "data-postgen-format", function (name) {
        if ((name !== "2x3" && name !== "1x1") || state.params.format === name) {
            return;
        }
        state.params.format = name;
        configureOutput();
        resetPipelineCache();
        changed();
    });

    rotateButton.addEventListener("click", function () {
        if (!state.image) {
            state.params.rotate = (state.params.rotate + 90) % 360;
            changed();
            return;
        }
        var w = state.image.naturalWidth || state.image.width;
        var h = state.image.naturalHeight || state.image.height;
        var oldMatrix = displayMatrix(w, h, state.params.rotate, state.params.flip);
        var cx = state.params.cx;
        var cy = state.params.cy;
        var tx = cx * oldMatrix.Wr;
        var ty = cy * oldMatrix.Hr;
        var det = oldMatrix.a * oldMatrix.d - oldMatrix.b * oldMatrix.c;
        var dx = tx - oldMatrix.e;
        var dy = ty - oldMatrix.f;
        var ox = (oldMatrix.d * dx - oldMatrix.c * dy) / det;
        var oy = (-oldMatrix.b * dx + oldMatrix.a * dy) / det;
        var newRotate = (state.params.rotate + 90) % 360;
        var newMatrix = displayMatrix(w, h, newRotate, state.params.flip);
        var newTx = newMatrix.a * ox + newMatrix.c * oy + newMatrix.e;
        var newTy = newMatrix.b * ox + newMatrix.d * oy + newMatrix.f;
        state.params.rotate = newRotate;
        state.params.cx = clamp(newTx / newMatrix.Wr, 0, 1);
        state.params.cy = clamp(newTy / newMatrix.Hr, 0, 1);
        changed();
    });

    flipButton.addEventListener("click", function () {
        state.params.flip = !state.params.flip;
        changed();
    });

    resetCropButton.addEventListener("click", function () {
        state.params.zoom = 1;
        state.params.cx = 0.5;
        state.params.cy = 0.5;
        state.params.rotate = 0;
        state.params.flip = false;
        changed();
    });

    autoButton.addEventListener("click", function () {
        if (!state.stageC) {
            return;
        }
        var histogram = state.stageC.histogram;
        var total = 0;
        var i;
        for (i = 0; i < histogram.length; i += 1) {
            total += histogram[i];
        }
        if (!total) {
            return;
        }
        function percentile(ratio) {
            var target = total * ratio;
            var sum = 0;
            for (var v = 0; v < 256; v += 1) {
                sum += histogram[v];
                if (sum >= target) {
                    return v;
                }
            }
            return 255;
        }
        var black = clamp(Math.round(percentile(0.01) / 2.55), 0, 99);
        var white = clamp(Math.round(percentile(0.99) / 2.55), 1, 100);
        if (white - black < 2) {
            return;
        }
        state.params.black = black;
        state.params.white = white;
        changed();
    });

    function finishDrag(event) {
        if (!state.drag || state.drag.id !== event.pointerId) {
            return;
        }
        var wasSlow = state.dragSlow;
        state.drag = null;
        state.dragSlow = false;
        try {
            outputCanvas.releasePointerCapture(event.pointerId);
        } catch (error) {
            /* Захват уже снят. */
        }
        if (wasSlow) {
            scheduleRender();
        }
    }

    outputCanvas.addEventListener("pointerdown", function (event) {
        if (!state.image || !state.stageA) {
            return;
        }
        state.drag = {id: event.pointerId, x: event.clientX, y: event.clientY, moved: false};
        state.dragSlow = false;
        try {
            outputCanvas.setPointerCapture(event.pointerId);
        } catch (error) {
            /* Захват указателя необязателен. */
        }
        event.preventDefault();
    });

    outputCanvas.addEventListener("pointermove", function (event) {
        if (!state.drag || state.drag.id !== event.pointerId || !state.image) {
            return;
        }
        var rect = outputCanvas.getBoundingClientRect();
        if (!rect.width || !rect.height) {
            return;
        }
        var dx = event.clientX - state.drag.x;
        var dy = event.clientY - state.drag.y;
        state.drag.x = event.clientX;
        state.drag.y = event.clientY;
        if (dx === 0 && dy === 0) {
            return;
        }
        if (!state.dragHintDismissed) {
            state.dragHintDismissed = true;
            if (dragHint) {
                dragHint.hidden = true;
            }
        }
        var w = state.image.naturalWidth || state.image.width;
        var h = state.image.naturalHeight || state.image.height;
        var matrix = displayMatrix(w, h, state.params.rotate, state.params.flip);
        var format = formatSpec(state.params.format);
        var aspect = format.width / format.height;
        var cropW;
        var cropH;
        if (matrix.Wr / matrix.Hr > aspect) {
            cropH = matrix.Hr / state.params.zoom;
            cropW = cropH * aspect;
        } else {
            cropW = matrix.Wr / state.params.zoom;
            cropH = cropW / aspect;
        }
        state.params.cx -= (dx / rect.width) * cropW / matrix.Wr;
        state.params.cy -= (dy / rect.height) * cropH / matrix.Hr;
        changed();
    });
    outputCanvas.addEventListener("pointerup", finishDrag);
    outputCanvas.addEventListener("pointercancel", finishDrag);

    outputCanvas.addEventListener("keydown", function (event) {
        if (!state.image) {
            return;
        }
        var handled = true;
        var step = 20 / 540;
        if (event.key === "ArrowLeft") {
            state.params.cx += step;
        } else if (event.key === "ArrowRight") {
            state.params.cx -= step;
        } else if (event.key === "ArrowUp") {
            state.params.cy += step;
        } else if (event.key === "ArrowDown") {
            state.params.cy -= step;
        } else if (event.key === "+" || event.key === "=") {
            state.params.zoom = clamp(Math.round((state.params.zoom + 0.05) * 100) / 100, 1, 4);
        } else if (event.key === "-" || event.key === "_") {
            state.params.zoom = clamp(Math.round((state.params.zoom - 0.05) * 100) / 100, 1, 4);
        } else {
            handled = false;
        }
        if (handled) {
            event.preventDefault();
            changed();
        }
    });

    stageFrame.addEventListener("wheel", function (event) {
        if (!state.image) {
            return;
        }
        event.preventDefault();
        var delta = event.deltaY < 0 ? 0.05 : -0.05;
        state.params.zoom = clamp(Math.round((state.params.zoom + delta) * 100) / 100, 1, 4);
        changed();
    }, {passive: false});

    // --- Сравнение ---

    function startCompare(event) {
        if (compareButton.disabled) {
            return;
        }
        if (event && event.type === "pointerdown") {
            event.preventDefault();
            try {
                compareButton.setPointerCapture(event.pointerId);
            } catch (error) {
                /* Захват необязателен. */
            }
        }
        state.compareHeld = true;
        scheduleRender();
    }

    function stopCompare() {
        if (!state.compareHeld) {
            return;
        }
        state.compareHeld = false;
        scheduleRender();
    }

    compareButton.addEventListener("pointerdown", startCompare);
    compareButton.addEventListener("pointerup", stopCompare);
    compareButton.addEventListener("pointercancel", stopCompare);
    compareButton.addEventListener("pointerleave", stopCompare);
    compareButton.addEventListener("keydown", function (event) {
        if (event.key === " " || event.key === "Enter") {
            event.preventDefault();
            startCompare(event);
        }
    });
    compareButton.addEventListener("keyup", function (event) {
        if (event.key === " " || event.key === "Enter") {
            event.preventDefault();
            stopCompare();
        }
    });
    window.addEventListener("blur", stopCompare);

    // --- Пресеты пользователя ---

    function hideUserPresets() {
        state.storageAvailable = false;
        userPresetsGroup.hidden = true;
    }

    function renderUserPresetOptions() {
        var previous = presetSelect.value;
        presetSelect.textContent = "";
        for (var i = 0; i < state.userPresets.length; i += 1) {
            var option = document.createElement("option");
            option.value = state.userPresets[i].name;
            option.textContent = state.userPresets[i].name;
            presetSelect.appendChild(option);
        }
        if (previous && state.userPresets.some(function (item) { return item.name === previous; })) {
            presetSelect.value = previous;
        } else if (state.userPresets.length) {
            presetSelect.value = state.userPresets[0].name;
        }
        presetApplyButton.disabled = state.userPresets.length === 0;
        presetDeleteButton.disabled = state.userPresets.length === 0;
    }

    function storeUserPresets() {
        if (!state.storageAvailable) {
            return false;
        }
        try {
            window.localStorage.setItem(PRESET_STORAGE_KEY, JSON.stringify(state.userPresets));
            return true;
        } catch (error) {
            hideUserPresets();
            return false;
        }
    }

    function loadUserPresets() {
        var list = [];
        var raw = null;
        try {
            raw = window.localStorage.getItem(PRESET_STORAGE_KEY);
        } catch (error) {
            hideUserPresets();
            return;
        }
        if (raw) {
            try {
                var parsed = JSON.parse(raw);
                if (Array.isArray(parsed)) {
                    list = parsed.filter(function (item) {
                        return item &&
                            typeof item.name === "string" &&
                            item.name.trim().length >= 1 &&
                            item.name.trim().length <= 40 &&
                            item.params &&
                            typeof item.params === "object";
                    }).slice(0, 20).map(function (item) {
                        return {name: item.name.trim(), params: item.params};
                    });
                }
            } catch (error) {
                list = [];
            }
        }
        state.userPresets = list;
        renderUserPresetOptions();
    }

    presetSaveButton.addEventListener("click", function () {
        if (!state.storageAvailable) {
            return;
        }
        var name = presetNameInput.value.trim();
        if (name.length < 1 || name.length > 40) {
            return;
        }
        var presetParams = {};
        for (var i = 0; i < PRESET_FIELDS.length; i += 1) {
            presetParams[PRESET_FIELDS[i]] = state.params[PRESET_FIELDS[i]];
        }
        var index = -1;
        for (var j = 0; j < state.userPresets.length; j += 1) {
            if (state.userPresets[j].name === name) {
                index = j;
                break;
            }
        }
        if (index >= 0) {
            state.userPresets[index] = {name: name, params: presetParams};
        } else if (state.userPresets.length < 20) {
            state.userPresets.push({name: name, params: presetParams});
        } else {
            return;
        }
        if (!storeUserPresets()) {
            return;
        }
        renderUserPresetOptions();
        presetSelect.value = name;
        presetNameInput.value = "";
    });

    presetApplyButton.addEventListener("click", function () {
        var name = presetSelect.value;
        if (!name) {
            return;
        }
        var preset = null;
        for (var i = 0; i < state.userPresets.length; i += 1) {
            if (state.userPresets[i].name === name) {
                preset = state.userPresets[i];
                break;
            }
        }
        if (!preset) {
            return;
        }
        var sanitized = sanitizeParams(preset.params);
        for (var j = 0; j < PRESET_FIELDS.length; j += 1) {
            state.params[PRESET_FIELDS[j]] = sanitized[PRESET_FIELDS[j]];
        }
        if (isOrderedDither(state.params.dither)) {
            state.params.speck = 0;
        }
        changed();
    });

    presetDeleteButton.addEventListener("click", function () {
        var name = presetSelect.value;
        if (!name) {
            return;
        }
        var next = state.userPresets.filter(function (item) {
            return item.name !== name;
        });
        if (next.length === state.userPresets.length) {
            return;
        }
        state.userPresets = next;
        if (!storeUserPresets()) {
            return;
        }
        renderUserPresetOptions();
    });

    // --- Превью афиши для Telegram ---

    function shortWeekday(full) {
        var map = {
            "воскресенье": "ВС",
            "понедельник": "ПН",
            "вторник": "ВТ",
            "среда": "СР",
            "четверг": "ЧТ",
            "пятница": "ПТ",
            "суббота": "СБ"
        };
        var key = String(full || "").trim().toLowerCase();
        return map[key] || key.slice(0, 2).toUpperCase();
    }

    function previewPlace(raw) {
        var place = String(raw || "").trim();
        if (!place) {
            place = "Чердак Чая";
        }
        var comma = place.indexOf(",");
        if (comma >= 0) {
            place = place.slice(0, comma).trim();
        }
        if (!place) {
            place = "Чердак Чая";
        }
        return place.toUpperCase();
    }

    function measureCanvasTracked(ctx, text, tracking) {
        var chars = Array.from(text);
        var width = 0;
        for (var i = 0; i < chars.length; i += 1) {
            if (i > 0) {
                width += tracking;
            }
            width += ctx.measureText(chars[i]).width;
        }
        return width;
    }

    function drawCanvasTracked(ctx, text, x, baseline, tracking, colorFor) {
        var chars = Array.from(text);
        var pen = x;
        for (var i = 0; i < chars.length; i += 1) {
            if (i > 0) {
                pen += tracking;
            }
            ctx.fillStyle = colorFor(chars[i]);
            ctx.fillText(chars[i], pen, baseline);
            pen += ctx.measureText(chars[i]).width;
        }
    }

    function layoutCanvasTitle(ctx, raw) {
        var words = String(raw || "").trim().toUpperCase().split(/\s+/).filter(function (word) {
            return word.length > 0;
        });
        if (!words.length) {
            return {lines: [], size: 150};
        }
        function measureLine(text, size) {
            ctx.font = '900 ' + size + 'px "Sofia Sans Extra Condensed", "IBM Plex Mono", sans-serif';
            return measureCanvasTracked(ctx, text, -0.01 * size);
        }
        var single = words.join(" ");
        var size = 150;
        while (size > 2 && measureLine(single, size) > 984) {
            size -= 2;
        }
        if (size >= 93 || words.length === 1) {
            return {lines: [single], size: size};
        }
        var bestSize = 0;
        var bestLines = null;
        for (var breakAt = 1; breakAt < words.length; breakAt += 1) {
            var first = words.slice(0, breakAt).join(" ");
            var second = words.slice(breakAt).join(" ");
            var candidate = 86;
            while (candidate > 2 && (measureLine(first, candidate) > 984 || measureLine(second, candidate) > 984)) {
                candidate -= 2;
            }
            if (candidate > bestSize) {
                bestSize = candidate;
                bestLines = [first, second];
            }
        }
        return {lines: bestLines || [single], size: bestSize || size};
    }

    function drawTelegramPreview() {
        if (!tgCtx || !tgCanvas) {
            return;
        }
        var ctx = tgCtx;
        var width = 1080;
        var height = 1350;
        ctx.setTransform(1, 0, 0, 1, 0, 0);
        ctx.globalAlpha = 1;
        ctx.fillStyle = "#050f04";
        ctx.fillRect(0, 0, width, height);

        var titleText = tgTitleInput ? tgTitleInput.value : "";
        var titleLayout = layoutCanvasTitle(ctx, titleText);
        var titleLines = titleLayout.lines;
        var titleSize = titleLayout.size;
        var titleHeight = titleLines.length * titleSize * 0.86;

        var weekday = shortWeekday(root.getAttribute("data-preview-weekday"));
        var date = String(root.getAttribute("data-preview-date") || "");
        var time = String(root.getAttribute("data-preview-time") || "");
        var place = previewPlace(root.getAttribute("data-preview-place"));
        var dataLine = weekday + " " + date + " / " + time + " / " + place;
        var dataSize = 52;
        ctx.font = '400 ' + dataSize + 'px "IBM Plex Mono", monospace';
        while (dataSize > 2 && measureCanvasTracked(ctx, dataLine, 0.04 * dataSize) > 984) {
            dataSize -= 2;
            ctx.font = '400 ' + dataSize + 'px "IBM Plex Mono", monospace';
        }
        var dataLineHeight = dataSize * 1.3;
        var gap = titleLines.length ? 18 : 0;
        var stripHeight = Math.floor(3 + 34 + titleHeight + gap + dataLineHeight + 38);
        var stripTop = height - stripHeight;
        if (stripTop < 0) {
            stripTop = 0;
        }

        if (state.image && outputCanvas.width && outputCanvas.height) {
            var outW = outputCanvas.width;
            var outH = outputCanvas.height;
            var side = Math.min(outW, outH);
            var srcX = (outW - side) / 2;
            var srcY = (outH - side) / 2;
            var targetSide = Math.max(width, stripTop);
            var offsetX = (width - targetSide) / 2;
            var offsetY = (stripTop - targetSide) / 2;
            ctx.imageSmoothingEnabled = false;
            ctx.drawImage(outputCanvas, srcX, srcY, side, side, offsetX, offsetY, targetSide, targetSide);
        }

        ctx.fillStyle = "#050f04";
        ctx.fillRect(0, stripTop, width, height - stripTop);
        ctx.fillStyle = "#ee080e";
        ctx.fillRect(0, stripTop, width, 3);

        var contentTop = stripTop + 3 + 34;
        var contentLeft = 48;
        ctx.textBaseline = "alphabetic";
        ctx.textAlign = "left";
        if (titleLines.length) {
            ctx.font = '900 ' + titleSize + 'px "Sofia Sans Extra Condensed", "IBM Plex Mono", sans-serif';
            var lineHeight = titleSize * 0.86;
            var ascent = titleSize * 0.9;
            var descent = titleSize * 0.3;
            var halfLeading = (lineHeight - (ascent + descent)) / 2;
            for (var i = 0; i < titleLines.length; i += 1) {
                var lineTop = contentTop + i * lineHeight;
                var baseline = lineTop + halfLeading + ascent;
                drawCanvasTracked(ctx, titleLines[i], contentLeft, baseline, -0.01 * titleSize, function () {
                    return "#ffffff";
                });
            }
        }

        ctx.font = '400 ' + dataSize + 'px "IBM Plex Mono", monospace';
        var dataTop = contentTop + titleHeight + gap;
        var dataBaseline = dataTop + dataSize * 1.025;
        drawCanvasTracked(ctx, dataLine, contentLeft, dataBaseline, 0.04 * dataSize, function (ch) {
            return ch === "/" ? "#ffffff" : "#ff1e24";
        });
    }

    function ensureTgFonts() {
        if (tgFontsReady || !document.fonts || typeof document.fonts.load !== "function") {
            tgFontsReady = true;
            return;
        }
        Promise.all([
            document.fonts.load('900 150px "Sofia Sans Extra Condensed"', "АСТРОЛЯБИЯ"),
            document.fonts.load('400 52px "IBM Plex Mono"', "ЧТ 21.01 / 19:00 / ЧЕРДАК ЧАЯ")
        ]).then(function () {
            tgFontsReady = true;
            drawTelegramPreview();
        }, function () {
            tgFontsReady = true;
            drawTelegramPreview();
        });
    }

    if (tgTitleInput) {
        tgTitleInput.addEventListener("input", function () {
            drawTelegramPreview();
        });
    }

    // --- Копирование и скачивание ---

    function copyText(text) {
        if (!text) {
            return;
        }
        function finish(ok) {
            setStatus(copyStatus, message(ok ? "copied" : "copy-error"));
        }
        function fallback() {
            var area = document.createElement("textarea");
            area.value = text;
            area.setAttribute("readonly", "");
            area.style.position = "fixed";
            area.style.left = "-9999px";
            document.body.appendChild(area);
            area.select();
            var ok = false;
            try {
                ok = document.execCommand("copy");
            } catch (error) {
                ok = false;
            }
            area.remove();
            finish(ok);
        }
        if (navigator.clipboard && typeof navigator.clipboard.writeText === "function") {
            navigator.clipboard.writeText(text).then(function () {
                finish(true);
            }, fallback);
        } else {
            fallback();
        }
    }

    copyButton.addEventListener("click", function () {
        copyText(creditInput.value);
    });

    copyLinkButton.addEventListener("click", function () {
        if (state.hashTimer) {
            clearTimeout(state.hashTimer);
            state.hashTimer = null;
        }
        updateHashNow();
        copyText(window.location.href);
    });

    function renderIndicesToTempCanvas(indices, width, height) {
        var canvas = document.createElement("canvas");
        canvas.width = width;
        canvas.height = height;
        var ctx = canvas.getContext("2d");
        var imageData = ctx.createImageData(width, height);
        var data = imageData.data;
        for (var i = 0; i < indices.length; i += 1) {
            var color = colorForIndex(indices[i]);
            var offset = i * 4;
            data[offset] = color[0];
            data[offset + 1] = color[1];
            data[offset + 2] = color[2];
            data[offset + 3] = 255;
        }
        ctx.putImageData(imageData, 0, 0);
        return canvas;
    }

    function saveBlob(blob, filename) {
        if (!blob) {
            return;
        }
        var url = URL.createObjectURL(blob);
        var link = document.createElement("a");
        link.href = url;
        link.download = filename;
        document.body.appendChild(link);
        link.click();
        link.remove();
        window.setTimeout(function () {
            URL.revokeObjectURL(url);
        }, 1000);
    }

    function downloadResult() {
        if (!state.image || !state.resultExpanded) {
            return;
        }
        var size = outputSize();
        var indices = state.resultExpanded;
        var colorCount = paletteColorCount(indices);
        var filename = "misk-poster.png";
        if (typeof CompressionStream === "undefined") {
            var canvas = renderIndicesToTempCanvas(indices, size.width, size.height);
            canvas.toBlob(function (blob) {
                saveBlob(blob, filename);
            }, "image/png");
            return;
        }
        encodeIndexedPNG(indices, size.width, size.height, colorCount).then(function (bytes) {
            saveBlob(new Blob([bytes], {type: "image/png"}), filename);
        }).catch(function () {
            var fallbackCanvas = renderIndicesToTempCanvas(indices, size.width, size.height);
            fallbackCanvas.toBlob(function (blob) {
                saveBlob(blob, filename);
            }, "image/png");
        });
    }

    downloadButton.addEventListener("click", function () {
        downloadResult();
    });

    // --- Запуск ---

    loadUserPresets();
    configureOutput();
    ensureTgFonts();
    syncControls();
    drawHistogram(null);
    updateAttributionForSource();
    updateFileInfo();
    selectTab("source");

    var initialHash = parsePageHash();
    if (initialHash && initialHash.file) {
        selectTab("tone");
        openCommonsLinkValue(initialHash.file, initialHash.params);
    } else if (initialHash && initialHash.hasParams) {
        state.params = initialHash.params;
        configureOutput();
        syncControls();
        drawHistogram(null);
        scheduleRender();
    }
})();
