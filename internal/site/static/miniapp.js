/* Mini App: мост Telegram Web App, личное состояние и анкета после встречи. */
(function () {
    "use strict";

    var webApp = window.Telegram && window.Telegram.WebApp;
    if (webApp) {
        try {
            webApp.ready();
            webApp.expand();
        } catch (error) {
            /* Публичные страницы должны работать и без Telegram bridge. */
        }
    }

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
        function setVisible(visible) {
            for (var index = 0; index < buttons.length; index += 1) {
                buttons[index].hidden = !visible;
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
        var rsvp = data.rsvp;
        if (rsvp && rsvp.available) {
            var empty = root.querySelector("[data-rsvp-empty]");
            var block = root.querySelector("[data-rsvp]");
            if (empty) {
                empty.hidden = true;
            }
            if (block) {
                block.hidden = false;
            }
            setText("[data-rsvp-meeting]", rsvp.meeting_label, root);
            var label = root.querySelector("[data-rsvp-state-label='" + rsvp.state + "']");
            setText("[data-rsvp-state]", label ? label.textContent : "", root);
        }

        var survey = data.survey;
        if (!survey || !survey.available) {
            return;
        }
        var surveyEmpty = root.querySelector("[data-survey-empty]");
        var surveyBlock = root.querySelector("[data-survey]");
        if (surveyEmpty) {
            surveyEmpty.hidden = true;
        }
        if (surveyBlock) {
            surveyBlock.hidden = false;
        }
        var open = root.querySelector("[data-survey-open]");
        if (open) {
            open.hidden = survey.state !== "open" || survey.answered;
        }
        var link = root.querySelector("[data-survey-link]");
        if (link) {
            link.href = "/app/survey/" + survey.id;
            link.hidden = false;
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

    function initSurvey(root) {
        var id = root.getAttribute("data-survey-id");
        var form = root.querySelector("[data-survey-form]");
        var submit = root.querySelector("[data-survey-submit]");
        var topics = root.querySelector("[data-survey-topics]");
        var rating = root.querySelector("[data-survey-rating]");
        var comment = root.querySelector("[data-survey-comment]");
        var submitText = submit ? submit.textContent : "";
        var submitting = false;

        function setStatus(status) {
            var states = root.querySelectorAll("[data-survey-status]");
            for (var index = 0; index < states.length; index += 1) {
                states[index].hidden = states[index].getAttribute("data-survey-status") !== status;
            }
            if (form) {
                form.hidden = status !== "form";
            }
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
                    return;
                }
                var score = rating ? parseInt(rating.value, 10) : NaN;
                if (!score || score < 1 || score > 10) {
                    showValidation("rating");
                    return;
                }
                submitting = true;
                if (submit) {
                    submit.disabled = true;
                    submit.textContent = submit.getAttribute("data-sending-text") || submitText;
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
                            loadSurvey();
                        }
                    })
                    .catch(function () {
                        setStatus("error");
                    })
                    .then(function () {
                        submitting = false;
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
