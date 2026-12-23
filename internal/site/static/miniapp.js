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
        } else if (path === "/app/me/meetings") {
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

    var meetingsRoot = document.querySelector("[data-miniapp-meetings]");
    if (meetingsRoot) {
        initMeetings(meetingsRoot);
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
        // На анкете MainButton занята отправкой: сбой запроса не должен подменить её заявкой.
        var onSurvey = !!document.querySelector("[data-miniapp-survey]");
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
                var status = data && data.status;
                setVisible(onSurvey ? status === "non_member" : status !== "member");
            })
            .catch(function () {
                setVisible(!onSurvey);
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
            setText("[data-rsvp-digest-date]", rsvp.date, root);
            setText("[data-rsvp-digest-label]", label ? label.textContent : "", root);
            root.querySelector("[data-rsvp-digest-state]").setAttribute("data-value", rsvp.state);
            initFold(root, "rsvp", rsvp.meeting_label);
        }
        renderGames(root, data.games);
        initFold(root, "games", "all");

        if (data.survey) {
            var surveyBody = root.querySelector("[data-survey-body]");
            surveyBody.appendChild(meetingCard(root, data.survey, lockedNote(root, data.survey)));
            if (!data.survey.answered) {
                surveyBody.appendChild(answerLink(root, data.survey));
            }
            root.querySelector("[data-survey]").hidden = false;
        }
        if (data.results) {
            var last = data.results;
            var canAnswer = last.open && !last.answered;
            var resultsBody = root.querySelector("[data-last-results-body]");
            resultsBody.appendChild(meetingCard(root, last, ""));
            if (last.results.rating) {
                resultsBody.appendChild(scoreBlock(root, last.results));
                var digest = root.querySelector("[data-results-digest]");
                digest.appendChild(element("span", "visually-hidden", textOf(root, "rating") + ": "));
                digest.appendChild(document.createTextNode(last.results.rating));
            }
            appendVotes(root, resultsBody, last.results);
            if (canAnswer) {
                // Вопрос без ответа остаётся на виду и при свёрнутых итогах.
                var ask = root.querySelector("[data-last-results-ask]");
                ask.appendChild(element("p", "me-ask", textOf(root, "still-open")));
                ask.appendChild(answerLink(root, last));
                ask.hidden = false;
            }
            initFold(root, "results", String(last.survey_id));
            root.querySelector("[data-last-results]").hidden = false;
        }
    }

    // Свёрнутые блоки «Моё» запоминаются на устройстве вместе с содержимым (key):
    // новая встреча или новые итоги снова раскрывают блок.
    function readFolds() {
        try {
            return JSON.parse(window.localStorage.getItem("misk.me.collapsed")) || {};
        } catch (error) {
            return {};
        }
    }

    function initFold(root, name, key) {
        var fold = root.querySelector("[data-fold='" + name + "']");
        fold.open = readFolds()[name] !== key;
        fold.addEventListener("toggle", function () {
            var folds = readFolds();
            if (fold.open) {
                delete folds[name];
            } else {
                folds[name] = key;
            }
            try {
                window.localStorage.setItem("misk.me.collapsed", JSON.stringify(folds));
            } catch (error) {
                /* Хранилище запрещено: блок сворачивается без памяти. */
            }
        });
    }

    // Подписи блоков встреч приходят в разметке: тексты хранятся в базе.
    function textOf(root, key) {
        return root.querySelector("[data-text='" + key + "']").textContent;
    }

    function lockedNote(root, meeting) {
        return (meeting.answered ? textOf(root, "accepted") + " " : "") + textOf(root, "locked");
    }

    function answerLink(root, meeting) {
        var link = element("a", "bar bar--link app-cta", textOf(root, "answer"));
        link.href = "/app/survey/" + meeting.survey_id;
        return link;
    }

    function meetingCard(root, meeting, note) {
        var card = element("div", "me-meeting");
        var when = element("p", "me-meeting__when");
        when.appendChild(element("span", "archive__date", meeting.date));
        when.appendChild(element("span", "", meeting.day));
        when.appendChild(element("span", "me-meeting__been", textOf(root, "attended")));
        card.appendChild(when);
        card.appendChild(element("h3", meeting.title ? "me-meeting__title" : "visually-hidden", meeting.title || meeting.label));
        if (note) {
            card.appendChild(element("p", "me-meeting__note", note));
        }
        return card;
    }

    // Средняя оценка и шкала из десяти делений; неполное закрашено на свою долю.
    function scoreBlock(root, results) {
        var block = element("div", "me-score");
        block.appendChild(element("p", "me-score__value", results.rating));
        block.appendChild(element("p", "me-score__label", textOf(root, "rating")));
        var pips = element("div", "game-pips");
        pips.setAttribute("aria-hidden", "true");
        for (var index = 0; index < 10; index += 1) {
            var part = Math.round((results.rating_value - index) * 100);
            var pip = element("i", part >= 100 ? "is-hit" : part > 0 ? "is-part" : "");
            if (part > 0 && part < 100) {
                pip.style.setProperty("--part", part + "%");
            }
            pips.appendChild(pip);
        }
        block.appendChild(pips);
        return block;
    }

    function appendVotes(root, parent, results) {
        var head = element("h3", "me-votes__head");
        head.appendChild(element("span", "", textOf(root, "votes")));
        if (results.shown_label) {
            head.appendChild(element("span", "", results.shown_label));
        }
        parent.appendChild(head);
        var list = element("ol", "me-votes");
        results.topics.forEach(function (topic) {
            var item = element("li");
            var count = element("span", "me-votes__num");
            count.appendChild(element("span", "visually-hidden", textOf(root, "votes-count") + " "));
            count.appendChild(document.createTextNode(String(topic.count)));
            item.appendChild(count);
            item.appendChild(element("span", "me-votes__text", topic.text));
            list.appendChild(item);
        });
        parent.appendChild(list);
    }

    // Строка «Всех итогов»: с итогами раскрывается на месте, без них объясняет почему.
    function historyRow(root, meeting, expanded) {
        var item = element("li");
        var results = meeting.results;
        var row = element(results ? "summary" : "div", "me-history__row");
        row.appendChild(element("span", "archive__date", meeting.date));
        row.appendChild(element("span", "me-history__day", meeting.day));
        if (results) {
            var score = element("span", "me-history__score");
            if (results.rating) {
                score.appendChild(element("span", "visually-hidden", textOf(root, "rating") + ": "));
                score.appendChild(document.createTextNode(results.rating));
            }
            row.appendChild(score);
            var mark = element("span", "me-history__mark");
            mark.setAttribute("aria-hidden", "true");
            row.appendChild(mark);
        } else {
            row.appendChild(element("span", "me-history__state", textOf(root, meeting.open ? "waiting" : "none")));
        }
        if (meeting.title) {
            row.appendChild(element("span", "me-history__title", meeting.title));
        }
        var body = item;
        if (results) {
            body = element("details");
            body.open = expanded;
            item.appendChild(body);
        } else {
            row.appendChild(element("span", "me-history__note", meeting.open ? lockedNote(root, meeting) : textOf(root, "none-note")));
        }
        body.appendChild(row);
        if (results) {
            appendVotes(root, body, results);
        }
        if (meeting.open && !meeting.answered) {
            body.appendChild(answerLink(root, meeting));
        }
        return item;
    }

    function initMeetings(root) {
        function show(state) {
            root.querySelectorAll("[data-state]").forEach(function (node) {
                node.hidden = node.getAttribute("data-state") !== state;
            });
        }
        fetch("/api/miniapp/me/meetings", {
            method: "GET",
            headers: {"X-Telegram-Init-Data": webApp.initData},
            cache: "no-store",
            credentials: "same-origin"
        })
            .then(function (response) {
                if (response.status === 401 || response.status === 403) {
                    show(response.status === 401 ? "expired" : "nonmember");
                    return null;
                }
                if (!response.ok) {
                    throw new Error("meetings request failed");
                }
                return response.json();
            })
            .then(function (data) {
                if (!data) {
                    return;
                }
                if (!data.meetings.length) {
                    show("empty");
                    return;
                }
                var list = root.querySelector("[data-meetings]");
                var year = 0;
                var expanded = false;
                data.meetings.forEach(function (meeting) {
                    if (meeting.year !== year) {
                        year = meeting.year;
                        list.appendChild(element("li", "archive__year", String(year)));
                    }
                    // Сразу раскрыта самая новая встреча с итогами.
                    list.appendChild(historyRow(root, meeting, !!meeting.results && !expanded));
                    expanded = expanded || !!meeting.results;
                });
                setText("[data-meetings-count]", String(data.meetings.length).padStart(2, "0"), root);
                show("member");
            })
            .catch(function () {
                show("error");
            });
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
            // Пока анкету загружают и заполняют, навигация не уводит с неё.
            document.documentElement.classList.toggle("is-survey-form", status === "form" || status === "checking");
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
                    if (data.status === "attendance_required") {
                        setStatus("attendance-required");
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
                            return response.json().then(function (body) {
                                setStatus(body.error === "attendance_required" ? "attendance-required" : "member-required");
                                return null;
                            });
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
