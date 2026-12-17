/*
 * Secret Santa Mini App client.
 *
 * Screens are server-rendered HTML fragments (Thymeleaf) loaded into #view. Each screen's root
 * <section class="screen"> describes Telegram's native controls with data attributes:
 *   data-back="/path"                 show Telegram's Back button, it loads /path
 *   data-main-text="Label"            show Telegram's Main button with this label
 *   data-main-action="get:/path" | "post:/path" | "submit:<formId>" | "reload"
 *   data-main-confirm="Question?"     ask with a native confirm dialog first
 *   data-main-write-access="true"     ask permission for the bot to message the user first
 *   data-haptic="success|warning|error"
 * Inside screens: [data-get] links, [data-share] share buttons, [data-copy] copy buttons, .reveal cards.
 * Every request carries Telegram's signed initData, which the server verifies.
 */
(function () {
    'use strict';

    var tg = window.Telegram && window.Telegram.WebApp;
    var view = document.getElementById('view');
    var toastEl = document.getElementById('toast');
    var mainHandler = null;
    var backHandler = null;
    var busy = false;

    function supports(version) {
        return tg && typeof tg.isVersionAtLeast === 'function' && tg.isVersionAtLeast(version);
    }

    function haptic(type) {
        if (supports('6.1') && tg.HapticFeedback) {
            try {
                if (type === 'success' || type === 'warning' || type === 'error') {
                    tg.HapticFeedback.notificationOccurred(type);
                } else {
                    tg.HapticFeedback.impactOccurred(type || 'light');
                }
            } catch (ignored) { /* older clients */ }
        }
    }

    function toast(text) {
        toastEl.textContent = text;
        toastEl.hidden = false;
        clearTimeout(toast.timer);
        toast.timer = setTimeout(function () { toastEl.hidden = true; }, 1800);
    }

    function showTemplate(id) {
        render(document.getElementById(id).innerHTML);
    }

    // ------------------------------------------------------------------ requests

    function request(method, path, body) {
        if (busy) { return; }
        busy = true;
        view.classList.add('is-loading');
        if (tg && tg.MainButton.isVisible) { tg.MainButton.showProgress(true); }

        var headers = { 'X-Telegram-Init-Data': tg ? tg.initData : '' };
        if (body !== undefined) { headers['Content-Type'] = 'application/x-www-form-urlencoded'; }

        fetch(path, { method: method, headers: headers, body: body })
            .then(function (res) {
                if (res.status === 401) { return showTemplate('tpl-unauthorized'); }
                return res.text().then(render);
            })
            .catch(function () {
                lastFailed = { method: method, path: path, body: body };
                showTemplate('tpl-offline');
            })
            .then(function () {
                busy = false;
                view.classList.remove('is-loading');
                if (tg) { tg.MainButton.hideProgress(); }
            });
    }

    var lastFailed = null;

    function go(path) { request('GET', path); }

    function post(path, body) { request('POST', path, body || ''); }

    // ------------------------------------------------------------------ rendering

    function render(html) {
        view.innerHTML = html;
        window.scrollTo(0, 0);
        var screen = view.querySelector('.screen');
        if (screen) { setUp(screen); }
    }

    function setUp(screen) {
        var data = screen.dataset;

        // Back button
        if (tg) {
            if (data.back) {
                backHandler = function () { haptic('light'); go(data.back); };
                tg.BackButton.show();
            } else {
                backHandler = null;
                tg.BackButton.hide();
            }
        }

        // Main button
        if (tg) {
            if (data.mainText && data.mainAction) {
                mainHandler = function () { runMain(data); };
                tg.MainButton.setParams({ text: data.mainText, is_visible: true, is_active: true });
            } else {
                mainHandler = null;
                tg.MainButton.hide();
            }
        }

        if (data.haptic) { haptic(data.haptic); }

        var input = screen.querySelector('input[autofocus]');
        if (input) { setTimeout(function () { input.focus(); }, 150); }
    }

    function runMain(data) {
        var run = function () {
            withWriteAccess(data.mainWriteAccess === 'true', function () { runAction(data.mainAction); });
        };
        if (data.mainConfirm && supports('6.2')) {
            tg.showConfirm(data.mainConfirm, function (ok) { if (ok) { run(); } });
        } else if (data.mainConfirm) {
            if (window.confirm(data.mainConfirm)) { run(); }
        } else {
            run();
        }
    }

    function runAction(action) {
        var i = action.indexOf(':');
        var kind = i < 0 ? action : action.substring(0, i);
        var arg = i < 0 ? '' : action.substring(i + 1);
        haptic('medium');
        if (kind === 'get') {
            go(arg);
        } else if (kind === 'post') {
            post(arg);
        } else if (kind === 'submit') {
            submitForm(document.getElementById(arg));
        } else if (kind === 'reload') {
            if (lastFailed) { request(lastFailed.method, lastFailed.path, lastFailed.body); } else { start(); }
        }
    }

    function submitForm(form) {
        if (!form) { return; }
        if (typeof form.reportValidity === 'function' && !form.reportValidity()) {
            haptic('error');
            return;
        }
        post(form.dataset.post, new URLSearchParams(new FormData(form)).toString());
    }

    /** The bot can only message users who started it or allowed it; ask before joining/creating. */
    function withWriteAccess(needed, callback) {
        var user = tg && tg.initDataUnsafe && tg.initDataUnsafe.user;
        if (needed && user && !user.allows_write_to_pm && supports('6.9')) {
            tg.requestWriteAccess(function () { callback(); });
        } else {
            callback();
        }
    }

    // ------------------------------------------------------------------ in-page controls

    document.addEventListener('click', function (e) {
        var el = e.target.closest('[data-get], [data-share], [data-copy], .reveal');
        if (!el) { return; }
        e.preventDefault();

        if (el.hasAttribute('data-get')) {
            haptic('light');
            go(el.getAttribute('data-get'));
        } else if (el.hasAttribute('data-share')) {
            haptic('light');
            if (tg) { tg.openTelegramLink(el.getAttribute('data-share')); }
        } else if (el.hasAttribute('data-copy')) {
            copy(el.getAttribute('data-copy'));
        } else if (el.classList.contains('reveal') && !el.classList.contains('revealed')) {
            el.classList.add('revealed');
            haptic('success');
        }
    });

    // Enter in a form submits it the same way as the Main button
    document.addEventListener('submit', function (e) {
        e.preventDefault();
        var screen = view.querySelector('.screen');
        if (screen && screen.dataset.mainAction === 'submit:' + e.target.id) {
            runMain(screen.dataset);
        }
    });

    function copy(text) {
        var done = function () { haptic('success'); toast('Посилання скопійовано'); };
        if (navigator.clipboard && navigator.clipboard.writeText) {
            navigator.clipboard.writeText(text).then(done, function () { fallbackCopy(text, done); });
        } else {
            fallbackCopy(text, done);
        }
    }

    function fallbackCopy(text, done) {
        var area = document.createElement('textarea');
        area.value = text;
        area.setAttribute('readonly', '');
        area.style.position = 'fixed';
        area.style.opacity = '0';
        document.body.appendChild(area);
        area.select();
        try { document.execCommand('copy'); done(); } catch (ignored) { toast(text); }
        document.body.removeChild(area);
    }

    // ------------------------------------------------------------------ start

    function start() {
        if (!tg || !tg.initData) {
            showTemplate('tpl-unauthorized');
            return;
        }
        var event = (tg.initDataUnsafe && tg.initDataUnsafe.start_param)
            || new URLSearchParams(window.location.search).get('event');
        go(event && /^[A-Za-z0-9_-]{1,64}$/.test(event) ? '/app/ui/events/' + event : '/app/ui/home');
    }

    if (tg) {
        tg.ready();
        tg.expand();
        if (supports('6.1')) {
            try {
                tg.setHeaderColor('secondary_bg_color');
                tg.setBackgroundColor('secondary_bg_color');
            } catch (ignored) { /* older clients */ }
        }
        tg.MainButton.onClick(function () { if (mainHandler && !busy) { mainHandler(); } });
        tg.BackButton.onClick(function () { if (backHandler && !busy) { backHandler(); } });
    }
    start();
})();
