const assert = require('node:assert/strict');
const crypto = require('node:crypto');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const vm = require('node:vm');

class FakeElement {
    constructor() {
        this.style = {};
        this.attributes = new Map();
        this.textContent = '';
        this.className = '';
        this.children = [];
    }

    appendChild(child) {
        this.children.push(child);
        return child;
    }

    setAttribute(name, value) {
        this.attributes.set(name, String(value));
    }

    getAttribute(name) {
        return this.attributes.has(name) ? this.attributes.get(name) : null;
    }

    removeAttribute(name) {
        this.attributes.delete(name);
        if (name === 'src') this.src = '';
    }
}

function loadPayment(elements = new Map(), globals = {}) {
    const document = {
        body: new FakeElement(),
        createElement: () => new FakeElement(),
        getElementById: (id) => elements.get(id) || null,
        querySelectorAll: () => [],
        addEventListener: () => {},
        documentElement: {}
    };
    const window = {
        location: { pathname: '' },
        navigator: { language: 'zh-CN' }
    };
    const context = {
        window,
        document,
        navigator: window.navigator,
        console,
        Promise,
        setTimeout,
        clearTimeout,
        ...globals
    };
    const source = fs.readFileSync(path.join(__dirname, 'assets/js/checkout.js'), 'utf8');
    vm.runInNewContext(source, context, { filename: 'checkout.js' });
    context.Payment = context.window.Payment;
    return context.window.Payment;
}

function plain(value) {
    return JSON.parse(JSON.stringify(value));
}

test('splitWalletAddress emphasizes the first 4 and last 6 characters', () => {
    const payment = loadPayment();
    assert.deepEqual(plain(payment.splitWalletAddress('0x1234567890abcdef')), [
        { text: '0x12', emphasized: true },
        { text: '34567890', emphasized: false },
        { text: 'abcdef', emphasized: true }
    ]);
});

test('splitWalletAddress keeps short addresses intact', () => {
    const payment = loadPayment();
    assert.deepEqual(plain(payment.splitWalletAddress('1234567890')), [
        { text: '1234567890', emphasized: true }
    ]);
    assert.deepEqual(plain(payment.splitWalletAddress('')), [
        { text: '--', emphasized: false }
    ]);
});

test('updateQrPaymentLogo reveals loaded token and network logos', () => {
    const badge = new FakeElement();
    const token = new FakeElement();
    const network = new FakeElement();
    const payment = loadPayment(new Map([
        ['qrPaymentLogo', badge],
        ['qrTokenLogo', token],
        ['qrNetworkLogo', network]
    ]));

    payment.updateQrPaymentLogo('usdt', 'polygon');
    assert.equal(token.src, '/checkout/sm/assets/web3icons/token/USDT.svg');
    const polygon = fs.readFileSync(path.join(__dirname, 'assets/web3icons/network/polygon.png'));
    const version = crypto.createHash('sha256').update(polygon).digest('hex').slice(0, 12);
    assert.equal(network.src, '/checkout/sm/assets/web3icons/network/polygon.png?v=' + version);
    assert.equal(badge.style.display, 'none');
    assert.equal(network.style.display, 'none');

    token.onload();
    network.onload();
    assert.equal(badge.style.display, 'flex');
    assert.equal(network.style.display, 'block');
});

test('Ethereum and ETH use the same artwork and current cache version across checkout and admin', () => {
    const elements = new Map(['qrPaymentLogo', 'qrTokenLogo', 'qrNetworkLogo'].map(id => [id, new FakeElement()]));
    const payment = loadPayment(elements);
    payment.updateQrPaymentLogo('ETH', 'ethereum');
    const admin = path.join(__dirname, '../../../web/src/assets');
    const artwork = fs.readFileSync(path.join(admin, 'networks/ethereum.png'));
    const version = crypto.createHash('sha256').update(artwork).digest('hex').slice(0, 12);
    for (const [id, group, name] of [['qrTokenLogo', 'token', 'ETH'], ['qrNetworkLogo', 'network', 'ethereum']]) {
        const checkout = 'assets/web3icons/' + group + '/' + name;
        assert.equal(elements.get(id).src, '/checkout/sm/' + checkout + '.png?v=' + version);
        for (const file of [path.join(__dirname, checkout), path.join(admin, group + 's', name)]) {
            assert.ok(fs.readFileSync(file + '.png').equals(artwork), file);
            assert.ok(fs.readFileSync(file + '.svg', 'utf8').includes(artwork.toString('base64')), file);
        }
    }
});

test('updateQrPaymentLogo hides images that fail to load', () => {
    const badge = new FakeElement();
    const token = new FakeElement();
    const network = new FakeElement();
    const payment = loadPayment(new Map([
        ['qrPaymentLogo', badge],
        ['qrTokenLogo', token],
        ['qrNetworkLogo', network]
    ]));

    payment.updateQrPaymentLogo('usdc', 'polygon');
    token.onerror();
    network.onerror();
    assert.equal(badge.style.display, 'none');
    assert.equal(token.src, '');
    assert.equal(network.style.display, 'none');
    assert.equal(network.src, '');
});

test('payment amount separates number and currency without changing copied precision', async () => {
    const elements = new Map([
        'selectionStage', 'paymentStage', 'orderAmountQ', 'payAmountNumberQ',
        'payAmountCurrencyQ', 'payAmountTokenLogo', 'orderIdQ', 'walletAddress', 'cmusToast'
    ].map((id) => [id, new FakeElement()]));
    const copied = [];
    let onReady;
    let onCopy;
    elements.set('copyAmountQBtn', {
        addEventListener: (event, handler) => { if (event === 'click') onCopy = handler; }
    });
    const order = {
        status: 1,
        trade_type: 'usdt.bsc',
        token: '0x1234567890abcdef',
        actual_amount: '48.636400',
        network: { crypto: 'USDT', name: 'Bsc', key: 'bsc' },
        money: '321',
        fiat: 'CNY',
        order_id: 'PAY20261001110952',
        expired_at: Math.floor(Date.now() / 1000) + 3600
    };
    const window = {
        location: { pathname: '/pay/amount-test' },
        navigator: {
            language: 'zh-CN',
            clipboard: { writeText: async (text) => { copied.push(text); } }
        }
    };
    loadPayment(elements, {
        window,
        navigator: window.navigator,
        document: {
            getElementById: (id) => elements.get(id) || null,
            createElement: () => new FakeElement(),
            addEventListener: (event, handler) => { if (event === 'DOMContentLoaded') onReady = handler; }
        },
        fetch: async () => ({ json: async () => ({ status_code: 200, data: order }) }),
        $: () => ({ empty: () => {}, qrcode: () => {} }),
        setInterval: () => 1,
        clearInterval: () => {},
        setTimeout: () => 1
    });
    onReady();
    await new Promise(setImmediate);

    assert.equal(elements.get('paymentStage').style.display, 'block');
    assert.equal(elements.get('payAmountNumberQ').textContent, '48.636400');
    assert.equal(elements.get('payAmountCurrencyQ').textContent, 'USDT');
    assert.equal(elements.get('payAmountTokenLogo').src, '/checkout/sm/assets/web3icons/token/USDT.svg');
    assert.equal(window._qrAmount, '48.636400');
    assert.equal(elements.get('cmusToast').textContent, '');
    assert.equal(typeof onCopy, 'function');

    elements.delete('cmusToast');
    onCopy();
    await new Promise(setImmediate);
    assert.deepEqual(copied, ['48.636400']);
});

test('payment amount markup retains separate number and currency elements', () => {
    const html = fs.readFileSync(path.join(__dirname, 'views/checkout.html'), 'utf8');
    assert.match(html, /id="payAmountQ"><span class="amount-crypto-number" id="payAmountNumberQ"><\/span> <span class="amount-crypto-currency"><img class="amount-crypto-token-icon" id="payAmountTokenLogo"[^>]*><span id="payAmountCurrencyQ"><\/span><\/span><\/span>/);
});

test('payment amount aligns the exchange label with the amount and sizes token logos to currency text', () => {
    const css = fs.readFileSync(path.join(__dirname, 'assets/css/checkout.css'), 'utf8');
    const js = fs.readFileSync(path.join(__dirname, 'assets/js/checkout.js'), 'utf8');
    assert.match(css, /.payment-amount-block .amount-network-line\s*\{[^}]*align-self:\s*stretch/);
    assert.match(css, /.payment-amount-block .network-tag\s*\{[^}]*height:\s*100%;[^}]*justify-content:\s*center/);
    assert.match(css, /.amount-crypto-token-icon\s*\{[^}]*width:\s*20px;[^}]*height:\s*20px;[\s\S]*?transform:\s*translateY\(1px\)/);
    assert.match(css, /.payment-option-icon-frame\s*\{[^}]*border-radius:\s*50%/);
    assert.match(css, /.payment-option-icon\s*\{[^}]*border-radius:\s*50%/);
    assert.match(css, /.amount-crypto-token-icon\s*\{[^}]*border-radius:\s*50%/);
    assert.match(css, /.qr-token-logo\s*\{[^}]*border-radius:\s*50%/);
    assert.match(css, /.qr-network-logo\s*\{[^}]*border-radius:\s*50%/);
    assert.match(css, /\.network-tag-icon\.network-icon-ethereum,\s*\.network-tag-icon\.network-icon-polygon\s*\{[^}]*border-radius:\s*50%/);
    assert.match(css, /.payment-option-icon-usdt\s*\{[^}]*transform:\s*scaleY\(1\.25\)/);
    assert.match(css, /.amount-crypto-token-icon\[src\$="\/USDT\.svg"\]\s*\{[^}]*scaleY\(1\.25\)/);
    assert.match(js, /iconClass:\s*currency\s*===\s*'USDT'\s*\?\s*'payment-option-icon-usdt'/);
});

test('OKX payment logo is circular and matches Binance display sizing', () => {
    const css = fs.readFileSync(path.join(__dirname, 'assets/css/checkout.css'), 'utf8');
    assert.match(css, /\.network-tag-icon\.network-icon-okx\s*\{[^}]*width:\s*20px;[^}]*height:\s*20px;[^}]*flex-basis:\s*20px;[^}]*border-radius:\s*50%/);
    assert.match(css, /@media \(max-width:\s*520px\)[\s\S]*?\.network-tag-icon\.network-icon-okx\s*\{[^}]*width:\s*18px;[^}]*height:\s*18px;[^}]*flex-basis:\s*18px/);
});

test('checkout script cache key matches its content hash', () => {
    const html = fs.readFileSync(path.join(__dirname, 'views/checkout.html'), 'utf8');
    const script = fs.readFileSync(path.join(__dirname, 'assets/js/checkout.js'), 'utf8').replace(/\r\n/g, '\n');
    const contentHash = crypto.createHash('sha256').update(script, 'utf8').digest('hex').slice(0, 12);

    assert.match(html, new RegExp('checkout\\.js\\?v=' + contentHash));
});

test('timeout return button uses the checkout theme colors', () => {
    const html = fs.readFileSync(path.join(__dirname, 'views/checkout.html'), 'utf8');
    const css = fs.readFileSync(path.join(__dirname, 'assets/css/checkout.css'), 'utf8');
    assert.match(html, /<a [^>]*class="timeout-return-link" id="timeoutReturn"/);
    assert.match(css, /\.timeout-return-link\s*\{[^}]*background:\s*var\(--color-btn\)[^}]*color:\s*#fff/);
    assert.match(css, /\.timeout-return-link:hover\s*\{[^}]*background:\s*var\(--color-btn-hover\)/);
});

test('checkout stylesheet cache key matches its content hash', () => {
    const html = fs.readFileSync(path.join(__dirname, 'views/checkout.html'), 'utf8');
    const stylesheet = fs.readFileSync(path.join(__dirname, 'assets/css/checkout.css'), 'utf8').replace(/\r\n/g, '\n');
    const contentHash = crypto.createHash('sha256').update(stylesheet, 'utf8').digest('hex').slice(0, 12);

    assert.match(html, new RegExp('checkout\\.css\\?v=' + contentHash));
});

test('sm metadata and asset references use the retained sm paths', () => {
    const info = JSON.parse(fs.readFileSync(path.join(__dirname, 'checkout.json'), 'utf8'));
    assert.equal(info.name, 'sm');
    for (const file of ['views/checkout.html', 'assets/js/checkout.js']) {
        const source = fs.readFileSync(path.join(__dirname, file), 'utf8');
        assert.doesNotMatch(source, /\/checkout\/sm[23]\//);
        assert.match(source, /\/checkout\/sm\/assets\//);
    }
    const html = fs.readFileSync(path.join(__dirname, 'views/checkout.html'), 'utf8');
    for (const match of html.matchAll(/(?:src|href)="\/checkout\/sm\/([^"?]+)(?:\?[^"]*)?"/g)) {
        assert.ok(fs.existsSync(path.join(__dirname, match[1])), match[1]);
    }
});

test('sm option builder groups the fixed icon frame and left-aligned text', () => {
    const source = fs.readFileSync(path.join(__dirname, 'assets/js/checkout.js'), 'utf8');
    const builder = source.match(/    function buildOptionCard\(options\) \{[\s\S]*?(?=\n    function preloadIcons)/)[0];
    const document = {
        createElement: () => Object.assign(new FakeElement(), { addEventListener() {} })
    };
    const card = vm.runInNewContext(builder + '\nbuildOptionCard(options);', {
        document,
        SVG_K: '<svg width="W"></svg>',
        options: { name: 'TRON', detail: '波场网络', iconSrc: '/tron.svg', selected: true, onClick() {} }
    });
    assert.equal(card.getAttribute('aria-pressed'), 'true');
    assert.equal(card.children[1].className, 'payment-option-icon-frame');
    assert.equal(card.children[1].children[0].src, '/tron.svg');
    assert.equal(card.children[2].className, 'payment-option-text');
    assert.deepEqual(Array.from(card.children[2].children, (el) => el.textContent), ['TRON', '波场网络']);
});

function networkDetailSource() {
    const source = fs.readFileSync(path.join(__dirname, 'assets/js/checkout.js'), 'utf8');
    return source.match(/    function networkName\(network\) \{[\s\S]*?(?=\n    function buildOptionCard)/)[0];
}

test('sm provides localized network subtitles even when backend labels repeat the name', () => {
    for (const lang of ['zh', 'en']) {
        const locale = JSON.parse(fs.readFileSync(path.join(__dirname, 'assets/locales/' + lang + '.json'), 'utf8'));
        for (const [network, expected] of Object.entries(locale.networkDetails)) {
            const actual = vm.runInNewContext(networkDetailSource() + '\nnetworkDetail(method);', {
                method: { network, token_net_name: network, token_custom_name: network },
                t: (key, fallback) => locale.networkDetails[key.split('.')[1]] || fallback
            });
            assert.equal(actual, expected, lang + ': ' + network);
        }
    }
});

test('sm retains non-repeating custom labels for unknown networks', () => {
    for (const [label, expected] of [['Custom mainnet', 'Custom mainnet'], ['CUSTOM', ''], ['', '']]) {
        const actual = vm.runInNewContext(networkDetailSource() + '\nnetworkDetail(method);', {
            method: { network: 'custom', token_custom_name: label },
            t: (key, fallback) => fallback
        });
        assert.equal(actual, expected);
    }
});

test('sm uses Crypto.logo PNG icons for supported chain networks', () => {
    const source = fs.readFileSync(path.join(__dirname, 'assets/js/checkout.js'), 'utf8');
        assert.match(source, /chainNetworkIcons\[key\]\) return WEB3 \+ '\/network\/' \+ key \+ '\.png\?v=crypto-logo-2/);
    for (const network of ['aptos', 'arbitrum', 'bsc', 'ethereum', 'plasma', 'polygon', 'solana', 'ton', 'tron']) {
        assert.ok(fs.existsSync(path.join(__dirname, 'assets/web3icons/network/' + network + '.png')), network);
    }
});

test('checkout network and exchange PNGs match the admin artwork', () => {
    for (const group of ['networks', 'exchanges']) {
        const admin = path.join(__dirname, '../../../web/src/assets', group);
        for (const file of fs.readdirSync(admin).filter(name => name.endsWith('.png'))) {
            const checkout = fs.readFileSync(path.join(__dirname, 'assets/web3icons/network', file));
            assert.ok(checkout.equals(fs.readFileSync(path.join(admin, file))), group + '/' + file);
        }
    }
});

test('sm shows the same BSC artwork for Binance and the BSC network', () => {
    const elements = new Map(['qrPaymentLogo', 'qrTokenLogo', 'qrNetworkLogo'].map(id => [id, new FakeElement()]));
    const payment = loadPayment(elements);
    const icon = elements.get('qrNetworkLogo');
    for (const network of ['binance', 'bsc']) {
        payment.updateQrPaymentLogo('usdt', network);
        assert.equal(icon.src, '/checkout/sm/assets/web3icons/network/' + network + '.png?v=crypto-logo-2');
    }
    const iconDir = path.join(__dirname, 'assets/web3icons/network');
    assert.deepEqual(fs.readFileSync(path.join(iconDir, 'binance.png')), fs.readFileSync(path.join(iconDir, 'bsc.png')));
});

test('sm uses the supplied TON network logo', () => {
    const source = fs.readFileSync(path.join(__dirname, 'assets/js/checkout.js'), 'utf8');
    assert.match(source, /solana: true, ton: true, tron: true/);
    assert.ok(fs.existsSync(path.join(__dirname, 'assets/web3icons/network/ton.png')));
});

test('sm renders the selected design subtitles using production-style method data', () => {
    const source = fs.readFileSync(path.join(__dirname, 'assets/js/checkout.js'), 'utf8');
    const renderer = source.match(/    function renderNetworkCards\(\) \{[\s\S]*?(?=\n    function updatePayBtn)/)[0];
    const captured = [];
    const elements = new Map(['networkGrid', 'networkSectionLabel'].map(id => [id, new FakeElement()]));
    const methods = [
        ['okx', '欧易用户内部提币'], ['binance', '币安用户站内转账'],
        ['polygon', 'Polygon'], ['tron', 'Tron'], ['bsc', 'Bsc']
    ].map(([network, token_net_name]) => ({ network, token_net_name, currency: 'USDT', is_popular: false }));
    vm.runInNewContext(networkDetailSource() + renderer + '\nrenderNetworkCards();', {
        document: { getElementById: id => elements.get(id) },
        methods, selCur: 'USDT', selMethod: null, networkSort: '',
        sortMethodsByNetwork: list => list,
        netIcon: () => '', cached: value => value,
        t: (key, fallback) => fallback,
        buildOptionCard: options => { captured.push(options); return new FakeElement(); }
    });
    assert.deepEqual(captured.map(option => option.detail), [
        '欧易用户内部提币', '币安用户站内转账', 'USDT0', '波场网络', 'BNB 智能链'
    ]);
    assert.ok(captured.every(option => option.ariaLabel.includes(option.detail) && option.badge === ''));
});

test('checkout language bundles have matching keys and content-based versions', () => {
    const source = fs.readFileSync(path.join(__dirname, 'assets/js/checkout.js'), 'utf8');
    const bundles = ['en', 'zh'].map(lang => {
        const json = fs.readFileSync(path.join(__dirname, 'assets/locales', lang + '.json'), 'utf8').replace(/\r\n/g, '\n');
        const version = crypto.createHash('sha256').update(json).digest('hex').slice(0, 12);
        assert.ok(source.includes(lang + ": '" + version + "'"));
        return JSON.parse(json);
    });
    for (const section of [null, 'errors', 'networkDetails']) {
        const keys = bundles.map(bundle => Object.keys(section ? bundle[section] : bundle).sort());
        assert.deepEqual(keys[0], keys[1]);
    }
    assert.doesNotMatch(JSON.stringify(bundles[0]), /[\u4e00-\u9fff]/);
});

test('checkout uses accessible grouped options and native copy buttons', () => {
    const html = fs.readFileSync(path.join(__dirname, 'views/checkout.html'), 'utf8');
    const css = fs.readFileSync(path.join(__dirname, 'assets/css/checkout.css'), 'utf8');
    assert.doesNotMatch(html, /fonts\.googleapis\.com|fonts\.gstatic\.com/);
    assert.match(html, /data-i18n="expiresAtLabel">到期时间/);
    assert.match(html, /data-i18n="timerLabel">付款倒计时/);
    for (const name of ['currency', 'network']) {
        assert.ok(html.includes('id="' + name + 'SectionLabel"'));
        assert.ok(html.includes('id="' + name + 'Grid" role="group" aria-labelledby="' + name + 'SectionLabel"'));
    }
    for (const id of ['copyAmountQBtn', 'copyAddressBtn']) {
        assert.match(html, new RegExp('<button [^>]+id="' + id + '"'));
    }
    assert.match(css, /\[hidden\]\s*{\s*display:\s*none\s*!important/);
});

// Drive the production entry point with a local order, real translations and simulated timers.
async function checkoutPage(overrides, language = 'en') {
    const now = Math.floor(Date.now() / 1000);
    const order = {
        trade_id: 'test', trade_type: 'usdt.trc20', status: 1, token: 'test-address',
        created_at: now - 60, expired_at: now + 60, money: '7', actual_amount: '1.0000',
        network: { name: 'Tron', crypto: 'USDT', network: 'tron' }, ...overrides
    };
    const events = {}, timers = new Map(), copied = [];
    const elements = {};
    for (const id of [
        'selectionStage', 'paymentStage', 'orderAmountQ', 'payAmountNumberQ', 'payAmountCurrencyQ',
        'orderIdQ', 'walletAddress', 'paymentNoticeQ', 'paymentNoticeTextQ', 'payNetworkQ',
        'networkCaption', 'addressLabelQ', 'copyAmountQBtn', 'copyAddressBtn', 'copyAddressHint',
        'successModal', 'timeoutModal', 'timeoutTitle', 'timeoutMessage', 'timeoutReturn', 'confirmingModal', 'cmusToast'
    ]) {
        elements[id] = Object.assign(new FakeElement(), {
            style: { display: 'none' }, dataset: {}, classList: { add() {} },
            addEventListener(event, handler) { this[event] = handler; }
        });
    }
    const navigator = { language, clipboard: { writeText: async value => copied.push(value) } };
    const document = {
        documentElement: {}, querySelectorAll: () => [], getElementById: id => elements[id],
        createElement: () => new FakeElement(),
        addEventListener: (event, handler) => { events[event] = handler; }
    };
    const payment = loadPayment(new Map(), {
        window: { location: { pathname: '/pay/checkout/test' }, navigator }, navigator, document, URL,
        i18next: require('./assets/js/i18next.min.js').createInstance(),
        fetch: async url => ({ json: async () => {
            if (url.includes('/locales/')) return require('./assets/locales/' + language + '.json');
            return order.error || { status_code: 200, data: { ...order } };
        } }),
        $: () => ({ empty() {}, qrcode() {} }),
        setTimeout: () => 1,
        setInterval: (handler, period) => { timers.set(period, handler); return period; },
        clearInterval: id => timers.delete(id)
    });
    events.DOMContentLoaded();
    await new Promise(setImmediate);
    async function update(status) {
        order.status = status;
        payment.refreshStatus();
        await new Promise(setImmediate);
    }
    return { elements, timers, update, copied, document, events };
}

test('expiry continues checking for late confirmation and success, then stops', async () => {
    const { elements, timers, update } = await checkoutPage({ expired_at: 1 });
    assert.equal(elements.timeoutModal.style.display, 'flex');
    assert.equal(timers.has(1000), false);
    assert.equal(timers.has(5000), true);
    await update(5);
    assert.equal(elements.timeoutModal.style.display, 'none');
    assert.equal(elements.confirmingModal.style.display, 'flex');
    await update(3);
    assert.equal(elements.confirmingModal.style.display, 'flex');
    await update(2);
    assert.equal(elements.confirmingModal.style.display, 'none');
    assert.equal(elements.timeoutModal.style.display, 'none');
    assert.equal(elements.successModal.style.display, 'flex');
    assert.equal(timers.size, 0);
});

test('server expiry takes precedence over the local clock and payment can settle while hidden', async () => {
    const { elements, update, document, events } = await checkoutPage({});
    await update(3);
    assert.equal(elements.timeoutModal.style.display, 'flex');
    assert.equal(elements.paymentStage.style.display, 'none');
    document.hidden = true;
    await update(2);
    assert.equal(elements.successModal.style.display, 'none');
    document.hidden = false;
    events.visibilitychange();
    await new Promise(setImmediate);
    assert.equal(elements.timeoutModal.style.display, 'none');
    assert.equal(elements.successModal.style.display, 'flex');
});

test('opening a paid order past its deadline skips timeout and payment instructions', async () => {
    const { elements, timers } = await checkoutPage({ expired_at: 1, status: 2 });
    assert.equal(elements.timeoutModal.style.display, 'none');
    assert.equal(elements.successModal.style.display, 'flex');
    assert.equal(timers.size, 0);
});

test('open amount orders never copy zero or request an exact payment', async () => {
    for (const zero of ['0', '0.00', 0]) {
        const { elements, copied } = await checkoutPage({ actual_amount: zero, money: '0' });
        assert.equal(elements.payAmountNumberQ.textContent, 'Any amount');
        assert.equal(elements.orderAmountQ.textContent, 'Any amount');
        assert.equal(elements.copyAmountQBtn.hidden, true);
        assert.match(elements.paymentNoticeTextQ.textContent, /chosen amount using Tron/);
        elements.copyAmountQBtn.click();
        assert.deepEqual(copied, []);
    }
    const { elements } = await checkoutPage({ actual_amount: '' });
    assert.equal(elements.paymentStage.style.display, 'none');
    assert.match(elements.cmusToast.textContent, /amount unavailable/);
});

test('exchange labels, transfer instructions and copy feedback are localized', async () => {
    for (const provider of ['okx', 'binance']) {
        const { elements, copied } = await checkoutPage({
            provider, network: { crypto: 'USDT', name: '交易所', network: provider },
            money: '0', actual_amount: '0'
        });
        const notice = elements.paymentNoticeTextQ.children.map(el => el.textContent).join('');
        assert.match(notice, /internal (UID|ID) transfer/);
        assert.doesNotMatch(notice, /exact amount|[\u4e00-\u9fff]/);
        assert.equal(elements.payNetworkQ.children[0].children[1].textContent, provider === 'okx' ? 'OKX' : 'Binance');
        assert.equal(elements.addressLabelQ.textContent, provider === 'okx' ? 'OKX UID' : 'Binance ID');
        assert.equal(elements.copyAddressBtn.title, provider === 'okx' ? 'Copy UID' : 'Copy ID');
        elements.copyAddressBtn.click();
        await new Promise(setImmediate);
        assert.deepEqual(copied, ['test-address']);
        assert.equal(elements.copyAddressHint.textContent, 'Copied');
    }
});

test('Chinese exchange payment details use Chinese names and concise transfer instructions', async () => {
    for (const provider of ['okx', 'binance']) {
        const { elements } = await checkoutPage({
            provider, network: { crypto: 'USDT', name: '交易所', network: provider },
            money: '312', actual_amount: '48.1481'
        }, 'zh');
        const notice = elements.paymentNoticeTextQ.children.map(el => el.textContent).join('');
        assert.equal(elements.payNetworkQ.children[0].children[1].textContent, provider === 'okx' ? '欧易' : '币安');
        assert.doesNotMatch(notice, /向下方 (UID|ID) 付款/);
        assert.match(notice, provider === 'okx' ? /通过UID向欧易用户进行内部提币/ : /通过ID转账给币安用户/);
    }
});

test('English checkout translates server errors and falls back without exposing raw messages', async () => {
    const error = { status_code: 400, message: '订单不存在', error_code: 'orderNotFound' };
    const known = await checkoutPage({ error });
    assert.equal(known.elements.cmusToast.textContent, 'Order not found.');
    const unknown = await checkoutPage({ error: { ...error, error_code: 'unknown' } });
    assert.equal(unknown.elements.cmusToast.textContent, 'Failed to load order');
});
