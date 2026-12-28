(function () {
    'use strict';

    var i18nReady = false;
    var lang = 'zh';
    var SVG_C = '<svg width="W" height="W" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="9" y="9" width="13" height="13" rx="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/></svg>';
    var SVG_K = '<svg width="W" height="W" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round"><polyline points="20 6 9 17 4 12"/></svg>';
    var WEB3 = '/checkout/sm/assets/web3icons';
    var ethereumIconVersion = '42906673b5d1';
    var chainNetworkIcons = { aptos: true, arbitrum: true, bsc: true, plasma: true, solana: true, ton: true, tron: true };
    var iconCache = {};
    var methods = [], currencies = [], networkSort = '';
    var selCur = '', selMethod = null;
    var cfg = {}, tradeId = '';
    var cdTimer = null, stTimer = null;

    function detectLang() {
        try {
            return ((navigator.language || navigator.userLanguage || 'en').toLowerCase().indexOf('zh') === 0) ? 'zh' : 'en';
        } catch (e) { return 'en'; }
    }

    function loadLocale(language) {
        var versions = { zh: '0a4ff5d388e1', en: 'ad8814051fa3' };
        return fetch('/checkout/sm/assets/locales/' + language + '.json?v=' + versions[language])
            .then(function (response) { return response.json(); });
    }

    function checkoutError(res, key, fallback) {
        if (lang === 'zh' && res.error_code === 'updateFailed' && res.message) return res.message;
        var message = t(key, fallback);
        return res.error_code ? t('errors.' + res.error_code, message) : message;
    }

    function initI18n() {
        lang = detectLang();
        return new Promise(function (resolve) {
            if (typeof i18next === 'undefined') return resolve();
            i18next.init({ lng: lang, debug: false, resources: {} }, function (err) {
                if (err) return resolve();
                loadLocale(lang)
                    .then(function (d) {
                        i18next.addResourceBundle(lang, 'translation', d);
                        i18nReady = true;
                        applyI18n();
                        resolve();
                    })
                    .catch(function () { resolve(); });
            });
        });
    }

    function t(key, def) {
        if (i18nReady && typeof i18next !== 'undefined') {
            var v = i18next.t(key);
            if (v && v !== key) return v;
        }
        return def != null ? def : key;
    }

    function applyI18n() {
        if (!i18nReady || typeof i18next === 'undefined') return;
        document.querySelectorAll('[data-i18n]').forEach(function (el) {
            var k = el.getAttribute('data-i18n');
            if (!k) return;
            if (k.charAt(0) === '[') {
                var m = k.match(/\[(.+?)\](.+)/);
                if (!m) return;
                var v = i18next.t(m[2]);
                el.setAttribute(m[1], v);
                if (m[1] === 'title' && el.tagName === 'BUTTON') el.setAttribute('aria-label', v);
                return;
            }
            var tr = i18next.t(k);
            if (el.tagName === 'INPUT' || el.tagName === 'TEXTAREA') el.placeholder = tr;
            else el.innerHTML = tr;
        });
        try {
            document.title = i18next.t('pageTitle');
            document.documentElement.lang = lang === 'zh' ? 'zh-CN' : 'en';
        } catch (e) {}
    }

    function switchLang(l) {
        if (l !== 'zh' && l !== 'en') { console.warn('Use "zh" or "en"'); return; }
        if (typeof i18next === 'undefined') return;
        return loadLocale(l)
            .then(function (d) {
                i18next.addResourceBundle(l, 'translation', d, true, true);
                return i18next.changeLanguage(l);
            })
            .then(function () {
                lang = l;
                i18nReady = true;
                applyI18n();
                if (orderData && cfg.status === 1) {
                    if (document.getElementById('paymentStage').style.display === 'block') renderPaymentDetails(orderData);
                    else {
                        renderOrderAmount('orderAmountS', orderData);
                        renderCurrencyCards(currencies);
                        renderNetworkCards();
                    }
                }
            })
            .catch(function (e) { console.error(e); });
    }

    function showToast(msg, type, persistent) {
        var el = document.getElementById('cmusToast');
        if (!el) return;
        el.textContent = msg;
        el.className = 'toast ' + (type || '');
        el.classList.add('show');
        clearTimeout(el._t);
        if (!persistent) el._t = setTimeout(function () { el.classList.remove('show'); }, 3000);
    }

    function copyText(text, msg, iconEl, sm, labelEl) {
        if (!text) return;
        var sz = sm ? 14 : 16;
        var ok = function () {
            showToast(msg || t('toastCopied'), 'success');
            if (iconEl) {
                iconEl.innerHTML = SVG_K.replace(/W/g, sz);
                iconEl.classList.add('copied');
                clearTimeout(iconEl._r);
                iconEl._r = setTimeout(function () {
                    iconEl.innerHTML = SVG_C.replace(/W/g, sz);
                    iconEl.classList.remove('copied');
                }, 1500);
            }
            if (labelEl) {
                labelEl.textContent = t('toastCopied', '已复制');
                clearTimeout(labelEl._r);
                labelEl._r = setTimeout(function () {
                    labelEl.textContent = labelEl.dataset.defaultLabel;
                }, 1500);
            }
        };
        var fb = function () {
            var ta = document.createElement('textarea');
            ta.value = text;
            ta.style.cssText = 'position:fixed;opacity:0;top:0;left:0;';
            document.body.appendChild(ta);
            ta.select();
            try {
                if (document.execCommand('copy')) ok();
                else showToast(t('toastCopyFailed', '复制失败'), 'error');
            }
            catch (e) { showToast(t('toastCopyFailed', '复制失败'), 'error'); }
            document.body.removeChild(ta);
        };
        if (navigator.clipboard && navigator.clipboard.writeText) {
            navigator.clipboard.writeText(text).then(ok).catch(fb);
        } else fb();
    }

    function tokenIcon(c) {
        var key = (c || '').toUpperCase();
        if (key === 'ETH') return WEB3 + '/token/ETH.png?v=' + ethereumIconVersion;
        return WEB3 + '/token/' + key + '.svg';
    }
    function netIcon(n) {
        var key = (n || '').toLowerCase();
        if (key === 'binance') return WEB3 + '/network/binance.png?v=crypto-logo-2';
        if (key === 'bsc') return WEB3 + '/network/bsc.png?v=crypto-logo-2';
        if (key === 'ethereum') return WEB3 + '/network/ethereum.png?v=' + ethereumIconVersion;
        if (key === 'okx') return WEB3 + '/network/okx.png?v=sm-okx-brand-1';
        if (key === 'polygon') return WEB3 + '/network/polygon.png?v=7e965e9f8c16';
        if (chainNetworkIcons[key]) return WEB3 + '/network/' + key + '.png?v=crypto-logo-2';
        return WEB3 + '/network/' + key + '.svg';
    }

    function splitWalletAddress(value) {
        var address = value == null || value === '' ? '--' : String(value);
        if (address === '--') return [{ text: address, emphasized: false }];
        if (address.length <= 10) return [{ text: address, emphasized: true }];
        return [
            { text: address.slice(0, 4), emphasized: true },
            { text: address.slice(4, -6), emphasized: false },
            { text: address.slice(-6), emphasized: true }
        ];
    }

    function updateQrPaymentLogo(currencyValue, networkValue) {
        var badge = document.getElementById('qrPaymentLogo');
        var tokenLogo = document.getElementById('qrTokenLogo');
        var networkLogo = document.getElementById('qrNetworkLogo');
        if (!badge || !tokenLogo || !networkLogo) return;

        var currency = currencyValue == null ? '' : String(currencyValue).trim().toUpperCase();
        var network = networkValue == null ? '' : String(networkValue).trim().toLowerCase();
        badge.style.display = 'none';
        tokenLogo.removeAttribute('src');
        networkLogo.style.display = 'none';
        networkLogo.removeAttribute('src');
        tokenLogo.onload = null;
        tokenLogo.onerror = null;
        networkLogo.onload = null;
        networkLogo.onerror = null;
        if (!currency) return;

        tokenLogo.onerror = function () {
            badge.style.display = 'none';
            tokenLogo.removeAttribute('src');
        };
        tokenLogo.onload = function () {
            badge.style.display = 'flex';
        };
        tokenLogo.src = tokenIcon(currency);

        if (!network) return;
        networkLogo.onerror = function () {
            networkLogo.style.display = 'none';
            networkLogo.removeAttribute('src');
        };
        networkLogo.onload = function () {
            networkLogo.style.display = 'block';
        };
        networkLogo.src = netIcon(network);
    }

    function networkName(network) {
        var names = {
            arbitrum: 'ARBITRUM',
            aptos: 'APTOS',
            bsc: 'BSC',
            ethereum: 'ETHEREUM',
            plasma: 'PLASMA',
            polygon: 'POLYGON',
            solana: 'SOLANA',
            ton: 'TON',
            tron: 'TRON'
        };
        var key = (network || '').toLowerCase();
        return names[key] || key.replace(/[-_]+/g, ' ').toUpperCase();
    }

    function networkDetail(method) {
        var descriptions = {
            okx: '欧易用户内部提币',
            binance: '币安用户站内转账',
            arbitrum: 'Arbitrum 主网',
            aptos: 'Aptos 主网',
            bsc: 'BNB 智能链',
            ethereum: '以太坊主网',
            plasma: 'Plasma 主网',
            polygon: 'USDT0',
            solana: 'Solana 主网',
            ton: 'TON 主网',
            tron: '波场网络'
        };
        var key = String(method.network || '').toLowerCase();
        if (descriptions[key]) return t('networkDetails.' + key, descriptions[key]);
        var protocol = method.token_custom_name || method.token_net_name || '';
        return protocol && protocol.toUpperCase() !== networkName(key) ? protocol : '';
    }

    function buildOptionCard(options) {
        var button = document.createElement('button');
        button.type = 'button';
        button.className = 'payment-option-card' + (options.selected ? ' selected' : '');
        button.setAttribute('aria-pressed', options.selected ? 'true' : 'false');
        button.setAttribute('aria-label', options.ariaLabel || options.name);

        var check = document.createElement('span');
        check.className = 'payment-option-check';
        check.setAttribute('aria-hidden', 'true');
        check.innerHTML = SVG_K.replace(/W/g, 12);

        var icon = document.createElement('img');
        icon.className = 'payment-option-icon' + (options.iconClass ? ' ' + options.iconClass : '');
        icon.src = options.iconSrc;
        icon.alt = '';
        icon.addEventListener('error', function () { icon.classList.add('missing'); });

        var name = document.createElement('span');
        name.className = 'payment-option-name';
        name.textContent = options.name;

        var frame = document.createElement('span');
        frame.className = 'payment-option-icon-frame';
        frame.setAttribute('aria-hidden', 'true');
        frame.appendChild(icon);

        var text = document.createElement('span');
        text.className = 'payment-option-text';
        text.appendChild(name);
        button.appendChild(check);
        button.appendChild(frame);
        button.appendChild(text);

        if (options.detail) {
            var detail = document.createElement('span');
            detail.className = 'payment-option-detail';
            detail.textContent = options.detail;
            text.appendChild(detail);
        }
        else {
            var placeholder = document.createElement('span');
            placeholder.className = 'payment-option-detail placeholder';
            placeholder.textContent = '\u00a0';
            text.appendChild(placeholder);
        }
        if (options.badge) {
            var badge = document.createElement('span');
            badge.className = 'payment-option-badge';
            badge.textContent = options.badge;
            button.appendChild(badge);
        }

        button.addEventListener('click', options.onClick);
        return button;
    }

    function preloadIcons(srcs, cb) {
        var pending = srcs.length;
        if (!pending) return cb();
        srcs.forEach(function (src) {
            if (iconCache[src]) { if (--pending === 0) cb(); return; }
            fetch(src)
                .then(function (r) { return r.ok ? r.blob() : null; })
                .then(function (blob) {
                    if (blob) {
                        var reader = new FileReader();
                        reader.onload = function () { iconCache[src] = reader.result; if (--pending === 0) cb(); };
                        reader.readAsDataURL(blob);
                    } else { iconCache[src] = src; if (--pending === 0) cb(); }
                })
                .catch(function () { iconCache[src] = src; if (--pending === 0) cb(); });
        });
    }
    function cached(src) { return iconCache[src] || src; }

    function sortMethodsByNetwork(list, sortValue) {
        if (!Array.isArray(list) || typeof sortValue !== 'string' || !sortValue.trim()) return list;

        var sortIndex = Object.create(null);
        var rank = 0;
        sortValue.split(',').forEach(function (network) {
            var key = network.trim().toLowerCase();
            if (!key || Object.prototype.hasOwnProperty.call(sortIndex, key)) return;
            sortIndex[key] = rank++;
        });
        if (!rank) return list;

        return list.map(function (method, index) {
            var network = method && typeof method.network === 'string' ? method.network.trim().toLowerCase() : '';
            var configured = Object.prototype.hasOwnProperty.call(sortIndex, network);
            return {
                method: method,
                index: index,
                configured: configured,
                rank: configured ? sortIndex[network] : -1
            };
        }).sort(function (a, b) {
            if (a.configured !== b.configured) return a.configured ? -1 : 1;
            if (a.configured && a.rank !== b.rank) return a.rank - b.rank;
            return a.index - b.index;
        }).map(function (item) { return item.method; });
    }

    function renderNetworkTag(el, label, network) {
        if (!el) return;
        el.textContent = '';
        if (!label) return;

        var wrap = document.createElement('span');
        wrap.className = 'network-tag-name';

        var img = document.createElement('img');
        var iconKey = String(network || label || '').toLowerCase().replace(/[^a-z0-9]+/g, '-');
        img.className = 'network-tag-icon network-icon-' + iconKey;
        img.alt = '';
        img.src = cached(netIcon(network || label));
        img.onerror = function () { img.style.display = 'none'; };

        var text = document.createElement('span');
        text.textContent = label;

        wrap.appendChild(img);
        wrap.appendChild(text);
        el.appendChild(wrap);
    }

    function initSelectionUI() {
        if (!methods.length) return;
        currencies = Array.from(new Set(methods.map(function (m) { return m.currency; })));
        currencies.sort(function (a, b) {
            if (a === 'USDT') return -1;
            if (b === 'USDT') return 1;
            return 0;
        });
        var srcs = currencies.map(tokenIcon).concat(methods.map(function (m) { return netIcon(m.network); }));
        preloadIcons(srcs, function () {
            selCur = '';
            selMethod = null;
            renderCurrencyCards(currencies);
            renderNetworkCards();
            updatePayBtn();
        });
    }

    function renderCurrencyCards(currencies) {
        var grid = document.getElementById('currencyGrid');
        if (!grid) return;
        grid.textContent = '';
        currencies.forEach(function (currency) {
            grid.appendChild(buildOptionCard({
                name: currency,
                detail: currency === 'USDT' ? t('usdtDetail', '泰达币') : (currency === 'USDC' ? t('usdcDetail', '美元币') : ''),
                iconSrc: cached(tokenIcon(currency)),
                iconClass: currency === 'USDT' ? 'payment-option-icon-usdt' : '',
                selected: currency === selCur,
                ariaLabel: t('currencyLabel', '货币') + ' ' + currency,
                onClick: function () {
                    if (selCur === currency) return;
                    selCur = currency;
                    selMethod = null;
                    renderCurrencyCards(currencies);
                    renderNetworkCards();
                    updatePayBtn();
                }
            }));
        });
    }

    function renderNetworkCards() {
        var grid = document.getElementById('networkGrid');
        if (!grid) return;
        grid.textContent = '';
        var label = document.getElementById('networkSectionLabel');
        if (label) label.style.display = selCur ? '' : 'none';
        grid.style.display = selCur ? '' : 'none';
        if (!selCur) return;
        var available = sortMethodsByNetwork(methods.filter(function (m) { return m.currency === selCur; }), networkSort);
        if (!available.length) {
            var empty = document.createElement('div');
            empty.className = 'payment-options-empty';
            empty.textContent = t('toastLoadFailed', '暂无可用付款网络');
            grid.appendChild(empty);
            return;
        }
        available.forEach(function (method) {
            var name = networkName(method.network);
            var detail = networkDetail(method);
            grid.appendChild(buildOptionCard({
                name: name,
                detail: detail,
                iconSrc: cached(netIcon(method.network)),
                iconClass: 'network-icon-' + String(method.network || '').toLowerCase().replace(/[^a-z0-9]+/g, '-'),
                badge: method.is_popular ? t('hotBadge', '热门') : '',
                selected: method === selMethod,
                ariaLabel: t('networkLabel', '网络') + ' ' + name + (detail ? ' ' + detail : ''),
                onClick: function () {
                    selMethod = method;
                    renderNetworkCards();
                    updatePayBtn();
                }
            }));
        });
    }

    function updatePayBtn() {
        var b = document.getElementById('payBtn');
        if (b) b.disabled = !selMethod || cfg.status !== 1;
    }

    document.addEventListener('visibilitychange', function () {
        if (!document.hidden && stTimer) checkStatus();
    });

    function checkStatus() {
        if (!tradeId || document.hidden || !stTimer) return;
        var current = cfg;
        fetch('/api/v1/pay/info', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ trade_id: tradeId })
        })
            .then(function (r) { return r.json(); })
            .then(function (res) {
                if (current !== cfg || !stTimer || res.status_code !== 200 || !res.data) return;
                applyStatus(res.data);
            })
            .catch(function (e) { console.error(e); });
    }

    // Expiry closes payment instructions. A transfer made in time may still settle.
    function applyStatus(data) {
        var status = data.status;
        if (![2, 3, 4, 5, 6].includes(status) || (cfg.status === 5 && status === 3)) return;
        if (status === 5 && cfg.status === 5) return;
        if (status === 3 && cfg.status === 3 && cfg.manual_tx_submit === data.manual_tx_submit) return;
        cfg.manual_tx_submit = data.manual_tx_submit;
        cfg.status = status;
        clearInterval(cdTimer);
        cdTimer = null;
        hideCheckoutStages();
        document.getElementById('timeoutModal').style.display = 'none';
        hideConfirming();
        if (status !== 3 || !data.manual_tx_submit) bindManualTxSubmit(null);
        if (status === 5) {
            showConfirming();
            return;
        }
        if (status === 3) {
            showTimeout(data);
            if (!data.trade_type && !data.manual_tx_submit && orderData && !orderData.trade_type) stopTimers();
            return;
        }
        stopTimers();
        if (status === 2) showSuccess(data);
        else if (status === 4) showCanceled(data);
        else if (status === 6) showTimeout(data);
    }

    function startOrder(data, timerId) {
        stopTimers();
        tradeId = data.trade_id;
        cfg = { return_url: safeHttpsUrl(data.redirect_url, ''), status: 1 };
        stTimer = setInterval(checkStatus, 5000);
        if (data.status !== 1) {
            applyStatus(data);
            return;
        }
        startCountdown(document.getElementById(timerId), Number(data.expired_at), Number(data.created_at), function () {
            applyStatus(Object.assign({}, data, { status: 3 }));
        });
    }

    function stopTimers() {
        if (stTimer) {
            clearInterval(stTimer);
            stTimer = null;
        }
        if (cdTimer) {
            clearInterval(cdTimer);
            cdTimer = null;
        }
    }

    function hideCheckoutStages() {
        var selection = document.getElementById('selectionStage');
        var payment = document.getElementById('paymentStage');
        if (selection) selection.style.display = 'none';
        if (payment) payment.style.display = 'none';
    }

    function startCountdown(timerEl, expiredAt, createdAt, onExpire) {
        if (cdTimer) clearInterval(cdTimer);
        var total = expiredAt - createdAt;
        if (total <= 0) total = 1;
        var wrap = timerEl ? timerEl.closest('.timer-badge-wrap') : null;
        var bar = wrap ? wrap.querySelector('.timer-ring-bar') : null;

        function tick() {
            var rem = Math.max(0, expiredAt - Math.floor(Date.now() / 1000));
            var hh = Math.floor(rem / 3600);
            var mm = Math.floor((rem % 3600) / 60);
            var ss = rem % 60;
            if (timerEl) timerEl.textContent = ('0' + hh).slice(-2) + ':' + ('0' + mm).slice(-2) + ':' + ('0' + ss).slice(-2);
            var pct = rem / total;
            if (bar) {
                bar.style.strokeDashoffset = (1 - pct) * 100;
                bar.classList.toggle('danger', pct <= 0.10);
                bar.classList.toggle('warn', pct > 0.10 && pct <= 0.30);
            }
            if (timerEl) {
                timerEl.classList.toggle('danger', pct <= 0.10);
                timerEl.classList.toggle('warn', pct > 0.10 && pct <= 0.30);
            }
            if (rem <= 0) {
                clearInterval(cdTimer);
                if (onExpire) onExpire();
            }
        }
        cdTimer = setInterval(tick, 1000);
        tick();
    }

    function showConfirming() {
        var m = document.getElementById('confirmingModal');
        if (m && m.style.display === 'none') m.style.display = 'flex';
    }
    function hideConfirming() {
        var m = document.getElementById('confirmingModal');
        if (m) m.style.display = 'none';
    }

    function safeHttpsUrl(value, fallback) {
        var raw = String(value || '').trim();
        if (!raw) return fallback || '';
        try {
            var parsed = new URL(raw);
            if (parsed.protocol !== 'https:' || !parsed.host) return fallback || '';
            return parsed.href;
        } catch (e) {
            return fallback || '';
        }
    }

    function showSuccess(data) {
        var modal = document.getElementById('successModal');
        if (!modal) return;
        modal.style.display = 'flex';
        if (data.trade_url) {
            var sec = document.getElementById('txHashSection');
            if (sec) sec.style.display = 'block';
            var link = document.getElementById('txHashLink');
            if (link) link.href = data.trade_url;
            var disp = document.getElementById('txHashDisplayText');
            if (disp) {
                var u = data.trade_url;
                disp.textContent = u.length > 40 ? u.slice(0, 20) + '...' + u.slice(-16) : u;
            }
        }
        var ret = safeHttpsUrl(data.redirect_url || (cfg && cfg.return_url), '');
        var btn = document.getElementById('returnBtn');
        if (btn) {
            if (ret) {
                btn.href = ret;
                btn.style.display = '';
            }
            else btn.style.display = 'none';
        }
        showToast(t('paymentSuccessToast', '支付成功'), 'success');
    }

    function showCanceled(data) {
        var ret = (data && data.redirect_url) || (cfg && cfg.return_url) || '/';
        var modal = document.getElementById('canceledModal');
        if (!modal) {
            modal = document.createElement('div');
            modal.id = 'canceledModal';
            modal.className = 'modal-overlay';
            modal.innerHTML =
                '<div class="modal-card"><div class="modal-body">' +
                '<div style="margin-bottom:16px;display:flex;justify-content:center;">' +
                    '<svg width="64" height="64" viewBox="0 0 24 24" fill="none" stroke="#64748b" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">' +
                        '<circle cx="12" cy="12" r="10"/>' +
                        '<path d="M15 9l-6 6"/>' +
                        '<path d="M9 9l6 6"/>' +
                    '</svg>' +
                '</div>' +
                '<div class="modal-title" style="color:#475569;">' + t('canceledTitle', '订单已取消') + '</div>' +
                '<p class="modal-subtitle">' + t('canceledMessage', '该订单已取消，不能继续付款。<br>如需支付，请重新发起订单。') + '</p>' +
                '<a href="/" class="return-btn">' + t('returnBtn', '返回商户平台') + '</a>' +
                '</div></div>';
            document.body.appendChild(modal);
        }
        var canceledReturn = modal.querySelector('.return-btn');
        if (canceledReturn) canceledReturn.href = safeHttpsUrl(ret, '/');
        modal.style.display = 'flex';
        showToast(t('orderCanceledToast', '订单已取消'), 'error');
    }

    function showTimeout(data) {
        var failed = data.status === 6;
        if (failed) {
            document.getElementById('timeoutTitle').setAttribute('data-i18n', 'failedTitle');
            document.getElementById('timeoutMessage').setAttribute('data-i18n', 'failedMessage');
            document.getElementById('timeoutTitle').textContent = t('failedTitle', '交易确认失败');
            document.getElementById('timeoutMessage').textContent = t('failedMessage', '请联系商户核对交易，切勿重复支付。');
        } else if (data.manual_tx_submit) {
            bindManualTxSubmit(data);
            document.getElementById('timeoutActions').prepend(document.getElementById('manualTxSection'));
        }
        document.getElementById('timeoutReturn').href = cfg.return_url || '/';
        document.getElementById('timeoutModal').style.display = 'flex';
    }

    function createTransaction() {
        if (cfg.status !== 1) {
            showToast(t('toastOrderNotPayable', '当前订单状态不允许继续付款'), 'error');
            return;
        }
        if (!selMethod) return;
        fetch('/api/v1/pay/update-order', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ trade_id: tradeId, currency: selMethod.currency, network: selMethod.network })
        })
            .then(function (r) { return r.json(); })
            .then(function (res) {
                if (cfg.status !== 1) return;
                if (res.status_code === 200 && res.data && res.data.payment_url) {
                    window.location.href = res.data.payment_url;
                } else showToast(checkoutError(res, 'toastCreateFailed', '创建交易失败'), 'error');
            })
            .catch(function () { showToast(t('toastNetworkError', '网络错误'), 'error'); });
    }

    window.Payment = {
        refreshStatus: checkStatus,
        init: function (config) {
            startOrder(config, 'timerDisplay');
            if (cfg.status !== 1) return;
            var payBtn = document.getElementById('payBtn');
            if (payBtn && !payBtn.dataset.bound) {
                payBtn.dataset.bound = '1';
                payBtn.addEventListener('click', createTransaction);
            }
            fetch('/api/v1/pay/methods', {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ trade_id: tradeId })
            })
                .then(function (r) { return r.json(); })
                .then(function (res) {
                    if (cfg.status !== 1) return;
                    if (res.status_code === 200 && res.data && Array.isArray(res.data.methods) && res.data.methods.length) {
                        methods = res.data.methods;
                        networkSort = typeof res.data.network_sort === 'string' ? res.data.network_sort : '';
                        initSelectionUI();
                    } else {
                        methods = [];
                        networkSort = '';
                        showToast(checkoutError(res, 'toastLoadFailed', '无法加载付款网络'), 'error');
                    }
                })
                .catch(function () { showToast(t('toastNetworkError', '网络错误'), 'error'); });
        },
        initQrPage: function (config) {
            startOrder(config, 'timerDisplayQ');
            if (cfg.status !== 1) return;
            var caBtn = document.getElementById('copyAmountQBtn');
            var caIcon = document.getElementById('copyAmountQIcon');
            if (caBtn) caBtn.addEventListener('click', function () {
                if (window._qrAmount) copyText(window._qrAmount, t('toastAmountCopied', '金额已复制'), caIcon, false);
            });
            var adBtn = document.getElementById('copyAddressBtn');
            var adIcon = document.getElementById('copyAddressIcon');
            if (adBtn) adBtn.addEventListener('click', function () {
                var el = document.getElementById('walletAddress');
                var hint = document.getElementById('copyAddressHint');
                var msg = config.provider === 'okx' ? t('uidCopied', 'UID 已复制') :
                    config.provider === 'binance' ? t('idCopied', 'ID 已复制') : t('toastAddressCopied', '地址已复制');
                if (el && el.textContent !== '--') copyText(el.textContent, msg, adIcon, true, hint);
            });
        },
        initI18n: initI18n,
        applyI18n: applyI18n,
        t: t,
        safeHttpsUrl: safeHttpsUrl,
        splitWalletAddress: splitWalletAddress,
        updateQrPaymentLogo: updateQrPaymentLogo,
        switchLang: switchLang
    };

    var orderData = null, gTradeId = '';
    window._qrAmount = '';

    function renderWalletAddress(value) {
        var el = document.getElementById('walletAddress');
        if (!el) return;

        el.textContent = '';
        splitWalletAddress(value).forEach(function (item) {
            var part = document.createElement('span');
            part.textContent = item.text;
            if (item.emphasized) part.className = 'address-emphasis';
            el.appendChild(part);
        });
    }

    function isZero(value) {
        return /^0+(?:\.0+)?$/.test(String(value));
    }

    function renderOrderAmount(id, data) {
        document.getElementById(id).textContent = isZero(data.money)
            ? t('anyAmount', '任意金额')
            : (data.money || '--') + (data.fiat ? ' ' + data.fiat : '');
    }

    function renderPaymentNotice(el, provider, network, openAmount) {
        if (provider !== 'okx' && provider !== 'binance') {
            var notice = openAmount
                ? t('openNotice', '请仅通过 {{network}} 网络转账，金额由您填写，按实际到账金额入账。')
                : t('paymentNotice', '请仅通过 {{network}} 网络转账，其他网络无法到账，并严格按照上方应付金额支付');
            el.textContent = notice.replace('{{network}}', network);
            return;
        }

        var transfer = provider === 'okx'
            ? t('okxNotice', '请在欧易 App 使用 **通过UID向欧易用户进行内部提币**。请勿使用链上提币。')
            : t('binanceNotice', '请在币安 App 使用“币安站内转账” **通过ID转账给币安用户**。请勿使用链上提币。');
        transfer += openAmount ? t('openTransfer', '金额由您填写，按实际到账金额入账。') : t('exactTransfer', '请严格按照**应付金额**支付。');
        el.textContent = '';
        transfer.split('**').forEach(function (part, index) {
            var span = document.createElement('span');
            if (index % 2) span.className = 'notice-highlight';
            span.textContent = part;
            el.appendChild(span);
        });
    }

    function showSelection() {
        document.getElementById('selectionStage').style.display = 'block';
        document.getElementById('paymentStage').style.display = 'none';
        renderOrderAmount('orderAmountS', orderData);
        document.getElementById('orderIdS').textContent = orderData.order_id || '--';
        bindHelp('helpBtnS', orderData.support_url);
        Payment.init(orderData);
    }

    function updateReselectButton() {
        var btn = document.getElementById('reselectPaymentBtn');
        if (!btn) return;
        btn.style.display = orderData && orderData.reselect ? 'inline-flex' : 'none';
        if (!btn.dataset.bound) {
            btn.dataset.bound = '1';
            btn.addEventListener('click', function () {
                showSelection();
            });
        }
    }

    function bindManualTxSubmit(data) {
        var section = document.getElementById('manualTxSection');
        var modal = document.getElementById('manualTxModal');
        var form = document.getElementById('manualTxForm');
        var toggle = document.getElementById('manualTxToggle');
        var close = document.getElementById('manualTxClose');
        var cancel = document.getElementById('manualTxCancel');
        var input = document.getElementById('manualTxInput');
        var submit = document.getElementById('manualTxSubmit');
        var message = document.getElementById('manualTxMessage');
        if (!section || !modal || !form || !toggle || !close || !cancel || !input || !submit || !message) return;

        function resetModal() {
            form._manualTxRequestId = (form._manualTxRequestId || 0) + 1;
            input.value = '';
            input.disabled = false;
            submit.disabled = false;
            message.textContent = '';
            message.className = 'manual-tx-message';
        }

        function closeModal(restoreFocus) {
            modal.style.display = 'none';
            toggle.setAttribute('aria-expanded', 'false');
            resetModal();
            if (restoreFocus) toggle.focus();
        }

        function openModal() {
            modal.style.display = 'flex';
            toggle.setAttribute('aria-expanded', 'true');
            setTimeout(function () { input.focus(); }, 0);
        }

        var provider = String((data && data.provider) || '').toLowerCase();
        var available = !!(data && data.manual_tx_submit) &&
            data.payment_kind !== 'exchange' && provider !== 'binance' && provider !== 'okx';
        section.hidden = !available;
        if (!available) {
            closeModal(false);
            return;
        }

        if (!toggle.dataset.bound) {
            toggle.dataset.bound = '1';
            toggle.addEventListener('click', openModal);
        }
        if (!close.dataset.bound) {
            close.dataset.bound = '1';
            close.addEventListener('click', function () { closeModal(true); });
        }
        if (!cancel.dataset.bound) {
            cancel.dataset.bound = '1';
            cancel.addEventListener('click', function () { closeModal(true); });
        }
        if (!modal.dataset.bound) {
            modal.dataset.bound = '1';
            modal.addEventListener('click', function (event) {
                if (event.target === modal) closeModal(true);
            });
            document.addEventListener('keydown', function (event) {
                if (event.key === 'Escape' && modal.style.display === 'flex') closeModal(true);
            });
        }
        if (form.dataset.bound) return;
        form.dataset.bound = '1';
        form.addEventListener('submit', function (event) {
            event.preventDefault();
            var txHash = input.value.trim();
            message.className = 'manual-tx-message';
            if (!txHash) {
                message.textContent = t('manualTxRequired', '请输入交易哈希');
                message.classList.add('error');
                return;
            }

            var requestId = (form._manualTxRequestId || 0) + 1;
            form._manualTxRequestId = requestId;
            submit.disabled = true;
            message.textContent = t('manualTxVerifying', '正在验证链上交易...');
            fetch('/api/v1/pay/submit-tx-hash', {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({
                    trade_id: (orderData && orderData.trade_id) || gTradeId,
                    tx_hash: txHash
                })
            })
                .then(function (response) { return response.json(); })
                .then(function (res) {
                    if (form._manualTxRequestId !== requestId) return;
                    if (res.status_code !== 200) {
                        submit.disabled = false;
                        message.textContent = checkoutError(res, 'manualTxFailed', '交易验证失败');
                        message.classList.add('error');
                        return;
                    }
                    input.disabled = true;
                    message.textContent = t('manualTxAccepted', '链上交易已验证，订单已入账');
                    message.classList.add('success');
                    closeModal(false);
                    Payment.refreshStatus();
                })
                .catch(function () {
                    if (form._manualTxRequestId !== requestId) return;
                    submit.disabled = false;
                    message.textContent = t('toastNetworkError', '网络错误');
                    message.classList.add('error');
                });
        });
    }

    function renderPaymentDetails(d) {
        var provider = d.provider;
        var isExchange = provider === 'binance' || provider === 'okx';
        var network = d.network;
        var name = isExchange ? t('exchangeNames.' + provider, networkName(provider)) : network.name;
        var openAmount = isZero(d.actual_amount);
        renderOrderAmount('orderAmountQ', d);
        document.getElementById('payAmountNumberQ').textContent = openAmount ? t('anyAmount', '任意金额') : d.actual_amount;
        document.getElementById('payAmountCurrencyQ').textContent = network.crypto;
        var currencyLogo = document.getElementById('payAmountTokenLogo');
        if (currencyLogo) {
            currencyLogo.onerror = function () {
                currencyLogo.hidden = true;
                currencyLogo.removeAttribute('src');
            };
            currencyLogo.onload = function () { currencyLogo.hidden = false; };
            currencyLogo.hidden = false;
            currencyLogo.src = tokenIcon(network.crypto);
        }
        var copyAmount = document.getElementById('copyAmountQBtn');
        if (copyAmount) copyAmount.hidden = openAmount;
        var caption = document.getElementById('networkCaption');
        if (caption) caption.textContent = isExchange ? t('exchange', '交易所') : t('blockNetwork', '区块网络');
        renderNetworkTag(document.getElementById('payNetworkQ'), name || '--', network.network || provider);
        var notice = document.getElementById('paymentNoticeQ');
        if (notice) {
            notice.hidden = !name;
            if (name) renderPaymentNotice(document.getElementById('paymentNoticeTextQ'), provider, name, openAmount);
        }
        var label = document.getElementById('addressLabelQ');
        if (label) label.textContent = isExchange
            ? (provider === 'okx' ? t('okxLabel', '欧易 UID') : t('binanceLabel', '币安 ID'))
            : t('receivingAddress', '收款地址');
        var copyLabel = isExchange
            ? (provider === 'binance' ? t('copyID', '复制 ID') : t('copyUID', '复制 UID'))
            : t('copyAddressTitle', '复制地址');
        var hint = document.getElementById('copyAddressHint');
        if (hint) {
            hint.hidden = !isExchange;
            hint.dataset.defaultLabel = copyLabel;
            hint.textContent = copyLabel;
        }
        var copyAddress = document.getElementById('copyAddressBtn');
        if (copyAddress) {
            copyAddress.title = copyLabel;
            copyAddress.setAttribute('aria-label', copyLabel);
        }
    }

    function showPayment() {
        var d = orderData;
        if (!d.network || !d.network.crypto || !/^\d+(?:\.\d+)?$/.test(String(d.actual_amount)) || (isZero(d.actual_amount) && !isZero(d.money))) {
            showToast(t('amountUnavailable', '无法读取付款金额，请刷新页面或联系商户。'), 'error', true);
            return;
        }
        document.getElementById('selectionStage').style.display = 'none';
        document.getElementById('paymentStage').style.display = 'block';
        var isExchangePayment = d.payment_kind === 'exchange' || d.provider === 'binance' || d.provider === 'okx';
        window._qrAmount = isZero(d.actual_amount) ? '' : String(d.actual_amount);
        renderPaymentDetails(d);
        document.getElementById('orderIdQ').textContent = d.order_id || '--';
        var paymentAddress = d.token;
        if (isExchangePayment) document.getElementById('walletAddress').textContent = paymentAddress;
        else renderWalletAddress(paymentAddress);
        var paymentQrQ = document.getElementById('paymentQrQ');
        if (paymentQrQ) paymentQrQ.style.display = isExchangePayment ? 'none' : '';
        $('#qrcode').empty();
        if (!isExchangePayment) {
            $('#qrcode').qrcode({ text: paymentAddress, width: 170, height: 170 });
        }
        updateQrPaymentLogo(isExchangePayment ? '' : d.network.crypto, isExchangePayment ? '' : d.network.network);
        updateReselectButton();
        bindManualTxSubmit(d);
        bindHelp('helpBtnQ', d.support_url);
        Payment.initQrPage(d);
    }

    function bindHelp(id, url) {
        var el = document.getElementById(id);
        if (!el) return;
        var safeUrl = safeHttpsUrl(url, '');
        if (safeUrl) {
            el.href = safeUrl;
            el.removeAttribute('aria-disabled');
            el.style.pointerEvents = '';
            el.style.opacity = '';
        } else {
            el.href = '#';
            el.setAttribute('aria-disabled', 'true');
            el.style.pointerEvents = 'none';
            el.style.opacity = '0.35';
        }
    }

    function loadOrder() {
        fetch('/api/v1/pay/info', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ trade_id: gTradeId })
        })
            .then(function (r) { return r.json(); })
            .then(function (res) {
                if (res.status_code !== 200) {
                    showToast(checkoutError(res, 'toastLoadOrderFailed', '加载订单失败'), 'error', true);
                    return;
                }
                orderData = res.data;
                orderData.provider = String(orderData.provider || '').toLowerCase();
                if (orderData.status !== 1) {
                    startOrder(orderData);
                    return;
                }
                if (!orderData.trade_type || !orderData.token) showSelection();
                else showPayment();
            })
            .catch(function () { showToast(t('toastNetworkError', '网络错误'), 'error', true); });
    }

    document.addEventListener('DOMContentLoaded', function () {
        var parts = window.location.pathname.split('/');
        gTradeId = parts[parts.length - 1];
        if (!gTradeId) return;
        initI18n().then(loadOrder);
    });
})();
