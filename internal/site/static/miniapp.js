/* Mini App: мост Telegram Web App, личное состояние и анкета после встречи. */
(function () {
    "use strict";

    var webApp = window.Telegram && window.Telegram.WebApp;
    var BRAND_BG = "#050f04";
    var BRAND_ACCENT = "#ee080e";
    var BRAND_INK = "#ffffff";

    function supports(version) {
        return !!(webApp && typeof webApp.isVersionAtLeast === "function" && webApp.isVersionAtLeast(version));
    }

    function session(key, value) {
        try {
            if (value === undefined) {
                return window.sessionStorage.getItem(key);
            }
            window.sessionStorage.setItem(key, value);
        } catch (error) {
            /* Хранилище запрещено: работаем без памяти между страницами. */
        }
        return null;
    }

    // Telegram присылает отступы уже после загрузки страницы. Чтобы экран не прыгал
    // при каждом переходе, до ответа действуют отступы предыдущей страницы.
    function restoreInsets() {
        if (!supports("8.0")) {
            return;
        }
        var root = document.documentElement;
        var names = ["--tg-safe-area-inset-top", "--tg-safe-area-inset-bottom", "--tg-content-safe-area-inset-top"];
        var saved = (session("misk.insets") || "").split(" ");
        if (saved.length === names.length) {
            names.forEach(function (name, index) {
                root.style.setProperty(name, saved[index]);
            });
        }
        function save() {
            var screen = webApp.safeAreaInset;
            session("misk.insets", screen.top + "px " + screen.bottom + "px " + webApp.contentSafeAreaInset.top + "px");
        }
        webApp.onEvent("safeAreaChanged", save);
        webApp.onEvent("contentSafeAreaChanged", save);
    }

    // На телефоне приложение раскрывается на весь экран. Один раз за запуск:
    // если пользователь свернул режим, следующая страница его не навязывает.
    function openFullscreen() {
        var phone = webApp.platform === "ios" || webApp.platform === "android";
        if (!phone || !supports("8.0") || webApp.isFullscreen || session("misk.fullscreen")) {
            return;
        }
        session("misk.fullscreen", "asked");
        webApp.requestFullscreen();
    }

    if (webApp) {
        try {
            webApp.ready();
            webApp.expand();
            // Шапка и фон Telegram в цветах сайта, а не темы клиента.
            if (supports("6.1")) {
                webApp.setHeaderColor(BRAND_BG);
                webApp.setBackgroundColor(BRAND_BG);
            }
            if (supports("7.10") && typeof webApp.setBottomBarColor === "function") {
                webApp.setBottomBarColor(BRAND_BG);
            }
            restoreInsets();
            openFullscreen();
        } catch (error) {
            /* Публичные страницы должны работать и без Telegram bridge. */
        }
    }

    function haptic(kind) {
        if (!supports("6.1") || !webApp.HapticFeedback) {
            return;
        }
        try {
            if (kind === "select") {
                webApp.HapticFeedback.selectionChanged();
            } else {
                webApp.HapticFeedback.notificationOccurred(kind);
            }
        } catch (error) {
            /* Отклик необязателен. */
        }
    }

    // Системная MainButton в цветах бренда. Возвращает false, если её нет.
    function useMainButton(text, onClick) {
        if (!supports("6.1") || !webApp.MainButton) {
            return false;
        }
        var button = webApp.MainButton;
        button.setParams({
            text: text,
            color: BRAND_ACCENT,
            text_color: BRAND_INK,
            is_visible: true,
            is_active: true
        });
        button.onClick(onClick);
        document.documentElement.classList.add("has-tg-main");
        return true;
    }

    // Внутренние экраны получают системную кнопку «Назад».
    function initBackButton() {
        var path = window.location.pathname.replace(/\/+$/, "");
        var fallback = "";
        if (path.indexOf("/app/meetings/") === 0) {
            fallback = "/app/archive";
        } else if (path.indexOf("/app/survey/") === 0) {
            fallback = "/app/me";
        } else if (path === "/app/games/knowledge") {
            fallback = "/app/games";
        }
        if (!fallback || !supports("6.1") || !webApp.BackButton) {
            return;
        }
        webApp.BackButton.onClick(function () {
            // Игра перехватывает «Назад» внутри активного раунда.
            var event = new CustomEvent("misk:back", {cancelable: true});
            if (!document.dispatchEvent(event)) {
                return;
            }
            var sameOrigin = document.referrer && document.referrer.indexOf(window.location.origin + "/app") === 0;
            if (sameOrigin && window.history.length > 1) {
                window.history.back();
            } else {
                window.location.href = fallback;
            }
        });
        webApp.BackButton.show();
        document.documentElement.classList.add("has-tg-back");
    }

    // Масштаб пиксельных персонажей (--s): наибольший, при котором пиксель рисунка
    // занимает целое число физических. Атрибут — ширина блока в пикселях рисунка.
    function layoutPixels() {
        var nodes = document.querySelectorAll("[data-pixel-scale]");
        var dpr = window.devicePixelRatio || 1;
        for (var index = 0; index < nodes.length; index += 1) {
            var node = nodes[index];
            var scale = node.clientWidth / Number(node.getAttribute("data-pixel-scale"));
            node.style.setProperty("--s", Math.max(1, Math.floor(scale * dpr + 0.001)) / dpr);
        }
    }
    layoutPixels();
    window.addEventListener("resize", layoutPixels);
    document.addEventListener("misk:layout", layoutPixels);

    // Баннер игры: кто уже играл, видит «Результат» и «Переиграть». Признак хранится
    // локально, чтобы плашка стояла сразу; ответ API его сверяет.
    function initGamesBanner() {
        var play = document.querySelector("[data-games-play]");
        var split = document.querySelector("[data-games-played]");
        if (!play || !split || !webApp || !webApp.initData) {
            return;
        }
        var KEY = "misk.games.played";

        function show(played) {
            play.hidden = played;
            split.hidden = !played;
        }

        var known = false;
        try {
            known = window.localStorage.getItem(KEY) === "yes";
        } catch (error) {
            /* Хранилище запрещено: дождёмся ответа API. */
        }
        show(known);
        fetch("/api/miniapp/games/knowledge", {
            method: "GET",
            headers: {"X-Telegram-Init-Data": webApp.initData},
            cache: "no-store",
            credentials: "same-origin"
        }).then(function (response) {
            return response.ok ? response.json() : null;
        }).then(function (data) {
            if (!data) {
                return;
            }
            var played = (data.levels || []).some(function (level) {
                return level.rank > 0;
            });
            split.classList.toggle("is-late", played && !known);
            show(played);
            try {
                window.localStorage.setItem(KEY, played ? "yes" : "no");
            } catch (error) {
                /* Признак необязателен. */
            }
        }).catch(function () {
            /* Нет связи: остаётся то, что показано. */
        });
    }
    initGamesBanner();

    var telegramLinks = document.querySelectorAll("a[data-telegram-link]");
    for (var i = 0; i < telegramLinks.length; i += 1) {
        telegramLinks[i].addEventListener("click", function (event) {
            if (!webApp || typeof webApp.openTelegramLink !== "function") {
                return;
            }
            event.preventDefault();
            webApp.openTelegramLink(this.href);
        });
    }

    // Вне Telegram Mini App (нет initData) страницы /app не показывают содержимое.
    if (!webApp || typeof webApp.initData !== "string" || webApp.initData === "") {
        var appContent = document.querySelector("[data-app-content]");
        var unauthorized = document.querySelector("[data-unauthorized]");
        if (appContent && unauthorized) {
            appContent.hidden = true;
            unauthorized.hidden = false;
            return;
        }
    }

    function startParam() {
        // Telegram передаёт startapp и в поле start_param, и в GET-параметре.
        // Используем только URL, чтобы повторный переход на /app не возвращал
        // пользователя на анкету из сохранённого поля сессии.
        try {
            return new URLSearchParams(window.location.search).get("tgWebAppStartParam") || "";
        } catch (error) {
            return "";
        }
    }

    // Direct Link открывает Main Mini App по адресу /app с параметром startapp.
    // Параметр используется только для навигации; сервер заново проверяет initData.
    if (window.location.pathname.replace(/\/+$/, "") === "/app") {
        var match = /^survey_([0-9]+)$/.exec(startParam() || "");
        if (match) {
            window.location.replace("/app/survey/" + match[1]);
            return;
        }
    }

    function setText(selector, value, root) {
        var node = (root || document).querySelector(selector);
        if (node) {
            node.textContent = value || "";
        }
    }

    function renderSummary(listSelector, ratingSelector, summary) {
        var list = document.querySelector(listSelector);
        if (list) {
            list.textContent = "";
            var topics = summary.topics || [];
            for (var index = 0; index < topics.length; index += 1) {
                var item = document.createElement("li");
                item.textContent = topics[index].text + " — " + topics[index].count;
                list.appendChild(item);
            }
        }
        setText(ratingSelector, summary.rating_label);
    }

    initBackButton();

    var meRoot = document.querySelector("[data-miniapp-me]");
    if (meRoot) {
        initMe(meRoot);
    } else {
        initApplyVisibility();
    }

    var surveyRoot = document.querySelector("[data-miniapp-survey]");
    if (surveyRoot) {
        initSurvey(surveyRoot);
    }

    // Кнопка «Подать заявку» нужна только тем, кого ещё нет в чате или канале.
    // Статус берём из уже существующего /api/miniapp/me; гостю без Telegram
    // кнопка показывается сразу.
    function initApplyVisibility() {
        var buttons = document.querySelectorAll("a[data-apply]");
        if (!buttons.length) {
            return;
        }
        var mainButtonShown = false;
        function setVisible(visible) {
            // В Telegram заявку подаём системной MainButton, в странице кнопку прячем.
            if (visible && !mainButtonShown) {
                var link = buttons[0];
                mainButtonShown = useMainButton(link.textContent, function () {
                    haptic("success");
                    webApp.openTelegramLink(link.href);
                });
            }
            for (var index = 0; index < buttons.length; index += 1) {
                buttons[index].hidden = !visible || mainButtonShown;
            }
        }
        if (!webApp || !webApp.initData) {
            setVisible(true);
            return;
        }
        fetch("/api/miniapp/me", {
            method: "GET",
            headers: {"X-Telegram-Init-Data": webApp.initData},
            cache: "no-store",
            credentials: "same-origin"
        })
            .then(function (response) {
                if (!response.ok) {
                    return null;
                }
                return response.json();
            })
            .then(function (data) {
                setVisible(!(data && data.status === "member"));
            })
            .catch(function () {
                setVisible(true);
            });
    }

    function initMe(root) {
        function show(state) {
            var states = root.querySelectorAll("[data-state]");
            for (var index = 0; index < states.length; index += 1) {
                states[index].hidden = states[index].getAttribute("data-state") !== state;
            }
        }

        if (!webApp || !webApp.initData) {
            show("telegram-required");
            return;
        }

        show("checking");

        fetch("/api/miniapp/me", {
            method: "GET",
            headers: {"X-Telegram-Init-Data": webApp.initData},
            cache: "no-store",
            credentials: "same-origin"
        })
            .then(function (response) {
                if (response.status === 401) {
                    show("expired");
                    return null;
                }
                if (!response.ok) {
                    throw new Error("mini app request failed");
                }
                return response.json();
            })
            .then(function (data) {
                if (!data) {
                    return;
                }
                if (data.status === "member") {
                    show("member");
                    renderMember(root, data);
                } else if (data.status === "non_member") {
                    show("nonmember");
                } else {
                    show("error");
                }
            })
            .catch(function () {
                show("error");
            });
    }

    function renderMember(root, data) {
        // Статус по старшей роли в чате или канале: владелец, администратор, участник.
        var roleLabel = root.querySelector("[data-role-label='" + (data.role || "member") + "']");
        if (roleLabel) {
            setText("[data-member-status]", roleLabel.textContent, root);
        }
        var rsvp = data.rsvp;
        if (rsvp && rsvp.available) {
            // Блоки без данных не показываются.
            var block = root.querySelector("[data-rsvp]");
            if (block) {
                block.hidden = false;
            }
            setText("[data-rsvp-meeting]", rsvp.meeting_label, root);
            var label = root.querySelector("[data-rsvp-state-label='" + rsvp.state + "']");
            setText("[data-rsvp-state]", label ? label.textContent : "", root);
            setText("[data-rsvp-date]", rsvp.date, root);
            setText("[data-rsvp-when]", rsvp.when, root);
            root.querySelector("[data-rsvp-state]").setAttribute("data-value", rsvp.state);
        }
        renderGames(root, data.games);

        var survey = data.survey;
        if (!survey || !survey.available) {
            return;
        }
        var surveyBlock = root.querySelector("[data-survey]");
        if (surveyBlock) {
            surveyBlock.hidden = false;
        }
        var open = root.querySelector("[data-survey-open]");
        if (open) {
            open.hidden = survey.state !== "open" || survey.answered;
            // Анкета, которая ждёт ответа, важнее результатов игр.
            var games = root.querySelector("[data-games]");
            if (!open.hidden && games && surveyBlock) {
                games.parentNode.insertBefore(surveyBlock, games);
            }
        }
        var link = root.querySelector("[data-survey-link]");
        if (link) {
            link.href = "/app/survey/" + survey.id;
            link.hidden = survey.state !== "open" || survey.answered;
        }
        var available = root.querySelector("[data-summary-available]");
        var locked = root.querySelector("[data-summary-locked]");
        var blockSummary = root.querySelector("[data-summary-block]");
        if (survey.summary_available && survey.summary) {
            if (available) {
                available.hidden = false;
            }
            if (locked) {
                locked.hidden = true;
            }
            if (blockSummary) {
                blockSummary.hidden = false;
            }
            renderSummary("[data-summary-topics]", "[data-summary-rating]", survey.summary);
        } else {
            if (available) {
                available.hidden = true;
            }
            if (locked) {
                locked.hidden = false;
            }
            if (blockSummary) {
                blockSummary.hidden = true;
            }
        }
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

    // Имя из игры — по букве в ячейке; результаты — строка на уровень.
    function renderGames(root, games) {
        if (!games || !games.levels || !games.levels.length) {
            return;
        }
        var name = root.querySelector("[data-me-name]");
        if (games.name) {
            var letters = Array.from(games.name);
            name.textContent = "";
            for (var index = 0; index < 4; index += 1) {
                var cell = element("span", "", letters[index] || "");
                cell.setAttribute("aria-hidden", "true");
                name.appendChild(cell);
            }
            name.setAttribute("aria-label", games.name);
            name.hidden = false;
            root.querySelector("[data-me-id]").classList.remove("me-id--noname");
        }

        var rows = root.querySelector("[data-games-rows]");
        rows.textContent = "";
        function number(value, total) {
            var cell = element("td");
            cell.appendChild(element("span", "me-games__num", String(value)));
            cell.appendChild(element("span", "me-games__of", "/" + total));
            return cell;
        }
        function link(className, text) {
            var node = element("a", className, text);
            node.href = "/app/games/knowledge";
            return node;
        }
        games.levels.forEach(function (level) {
            var row = element("tr");
            var title = element("th");
            title.scope = "row";
            title.appendChild(link("me-games__level", level.title));
            row.appendChild(title);
            if (level.rank > 0) {
                row.appendChild(number(level.best_score, level.max_score));
                row.appendChild(number(level.rank, level.players));
            } else {
                var play = element("td", "me-games__play");
                play.colSpan = 2;
                play.appendChild(link("", rows.getAttribute("data-play-text")));
                row.appendChild(play);
            }
            rows.appendChild(row);
        });
        root.querySelector("[data-games]").hidden = false;
    }

    function initSurvey(root) {
        var id = root.getAttribute("data-survey-id");
        var form = root.querySelector("[data-survey-form]");
        var submit = root.querySelector("[data-survey-submit]");
        var topics = root.querySelector("[data-survey-topics]");
        var rating = root.querySelector("[data-survey-rating]");
        var comment = root.querySelector("[data-survey-comment]");
        var submitText = submit ? submit.textContent : "";
        var submitting = false;

        var mainButton = false;
        function setStatus(status) {
            var states = root.querySelectorAll("[data-survey-status]");
            for (var index = 0; index < states.length; index += 1) {
                states[index].hidden = states[index].getAttribute("data-survey-status") !== status;
            }
            if (form) {
                form.hidden = status !== "form";
            }
            if (status === "form" && !mainButton && form && submit) {
                mainButton = useMainButton(submitText, function () {
                    if (typeof form.requestSubmit === "function") {
                        form.requestSubmit();
                    } else {
                        form.dispatchEvent(new Event("submit", {cancelable: true}));
                    }
                });
            } else if (status !== "form" && mainButton) {
                webApp.MainButton.hide();
            } else if (status === "form" && mainButton) {
                webApp.MainButton.show();
            }
        }

        if (form) {
            form.addEventListener("change", function (event) {
                if (event.target && event.target.tagName === "INPUT") {
                    haptic("select");
                }
            });
        }

        function clearValidation() {
            var nodes = root.querySelectorAll("[data-survey-validation]");
            for (var index = 0; index < nodes.length; index += 1) {
                nodes[index].hidden = true;
            }
        }

        function showValidation(kind) {
            var node = root.querySelector("[data-survey-validation='" + kind + "']");
            if (node) {
                node.hidden = false;
            }
        }

        function renderSurveySummary(data) {
            var section = root.querySelector("[data-survey-summary]");
            var locked = root.querySelector("[data-survey-summary-locked]");
            if (data.summary_available && data.summary) {
                if (section) {
                    section.hidden = false;
                }
                if (locked) {
                    locked.hidden = true;
                }
                renderSummary("[data-survey-summary-topics]", "[data-survey-summary-rating]", data.summary);
            } else {
                if (section) {
                    section.hidden = true;
                }
                if (locked) {
                    locked.hidden = false;
                }
            }
        }

        function populateTopics(availableTopics) {
            if (!topics) {
                return;
            }
            topics.textContent = "";
            var list = availableTopics || [];
            for (var index = 0; index < list.length; index += 1) {
                var label = document.createElement("label");
                label.className = "app-survey__option";
                var input = document.createElement("input");
                input.type = "checkbox";
                input.name = "survey-topic";
                input.value = String(list[index].option_id);
                var text = document.createElement("span");
                text.textContent = list[index].text;
                label.appendChild(input);
                label.appendChild(text);
                topics.appendChild(label);
            }
        }

        function loadSurvey() {
            fetch("/api/miniapp/survey/" + encodeURIComponent(id), {
                method: "GET",
                headers: {"X-Telegram-Init-Data": webApp.initData},
                cache: "no-store",
                credentials: "same-origin"
            })
                .then(function (response) {
                    if (response.status === 401) {
                        setStatus("expired");
                        return null;
                    }
                    if (response.status === 403) {
                        setStatus("member-required");
                        return null;
                    }
                    if (!response.ok) {
                        throw new Error("survey request failed");
                    }
                    return response.json();
                })
                .then(function (data) {
                    if (!data) {
                        return;
                    }
                    renderSurveySummary(data);
                    if (data.status === "closed") {
                        setStatus("closed");
                        return;
                    }
                    if (data.answered) {
                        setStatus("accepted");
                        return;
                    }
                    populateTopics(data.topics);
                    clearValidation();
                    setStatus("form");
                })
                .catch(function () {
                    setStatus("error");
                });
        }

        if (!webApp || !webApp.initData) {
            setStatus("telegram");
            return;
        }
        setStatus("checking");

        if (form) {
            form.addEventListener("submit", function (event) {
                event.preventDefault();
                if (submitting) {
                    return;
                }
                clearValidation();
                var selected = [];
                var inputs = root.querySelectorAll("input[name='survey-topic']:checked");
                for (var index = 0; index < inputs.length; index += 1) {
                    selected.push(parseInt(inputs[index].value, 10));
                }
                if (selected.length === 0) {
                    showValidation("topics");
                    haptic("error");
                    return;
                }
                var checked = rating ? rating.querySelector("input[name='survey-rating']:checked") : null;
                var score = checked ? parseInt(checked.value, 10) : NaN;
                if (!score || score < 1 || score > 10) {
                    showValidation("rating");
                    haptic("error");
                    return;
                }
                submitting = true;
                if (submit) {
                    submit.disabled = true;
                    submit.textContent = submit.getAttribute("data-sending-text") || submitText;
                }
                if (mainButton) {
                    webApp.MainButton.showProgress(false);
                }
                fetch("/api/miniapp/survey/" + encodeURIComponent(id), {
                    method: "POST",
                    headers: {
                        "Content-Type": "application/json",
                        "X-Telegram-Init-Data": webApp.initData
                    },
                    cache: "no-store",
                    credentials: "same-origin",
                    body: JSON.stringify({
                        option_ids: selected,
                        rating: score,
                        comment: comment ? comment.value : ""
                    })
                })
                    .then(function (response) {
                        if (response.status === 401) {
                            setStatus("expired");
                            return null;
                        }
                        if (response.status === 403) {
                            setStatus("member-required");
                            return null;
                        }
                        if (response.status === 409) {
                            return response.json().then(function (body) {
                                setStatus(body.error === "survey_closed" ? "closed" : "accepted");
                                return null;
                            });
                        }
                        if (response.status === 422) {
                            return response.json().then(function (body) {
                                showValidation(body.error === "invalid_options" ? "topics" : "rating");
                                return null;
                            });
                        }
                        if (response.status === 413) {
                            showValidation("too_large");
                            return null;
                        }
                        if (!response.ok) {
                            throw new Error("survey submit failed");
                        }
                        return response.json();
                    })
                    .then(function (data) {
                        if (data && data.status === "accepted") {
                            haptic("success");
                            loadSurvey();
                        }
                    })
                    .catch(function () {
                        setStatus("error");
                    })
                    .then(function () {
                        submitting = false;
                        if (mainButton) {
                            webApp.MainButton.hideProgress();
                        }
                        if (submit) {
                            submit.disabled = false;
                            submit.textContent = submitText;
                        }
                    });
            });
        }

        loadSurvey();
    }
})();
