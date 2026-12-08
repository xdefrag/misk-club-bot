/* Mini App: мост Telegram Web App и загрузка защищённого состояния «Моё». */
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

    var root = document.querySelector("[data-miniapp-me]");
    if (!root) {
        return;
    }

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
            } else if (data.status === "non_member") {
                show("nonmember");
            } else {
                show("error");
            }
        })
        .catch(function () {
            show("error");
        });
})();
