// Behavioral check for the built agent (dist/agent.min.js rendered by
// previewagent.New), run by TestProtocolInNode when node is on PATH. It loads
// the script into a vm context with a minimal fake window/document and drives
// the postMessage and Electron transports. Exit code 0 = all assertions held;
// failures print and exit 1.
'use strict';

const fs = require('fs');
const vm = require('vm');

const source = fs.readFileSync(process.argv[2], 'utf8');
const ALLOWED = 'https://app.example.com';
const OTHER_ALLOWED = 'http://localhost:5173';

let failures = 0;
function check(cond, what) {
  if (!cond) {
    failures++;
    console.error('FAIL: ' + what);
  }
}

function makeElement(tag, opts) {
  opts = opts || {};
  const el = {
    tagName: tag.toUpperCase(),
    id: opts.id || '',
    style: {},
    children: [],
    parentElement: null,
    isConnected: true,
    textContent: opts.text || '',
    listeners: {},
    classList: { set: new Set(), add(c) { this.set.add(c); }, remove(c) { this.set.delete(c); } },
    addEventListener(type, fn) { (this.listeners[type] = this.listeners[type] || []).push(fn); },
    appendChild(child) { child.parentElement = this; this.children.push(child); return child; },
    getBoundingClientRect() { return { top: 10, left: 20, width: 30, height: 40 }; },
    getAttribute(name) { return opts.attrs ? opts.attrs[name] : null; },
    closest() { return null; },
    cloneNode() { return makeElement(tag, { id: opts.id }); },
    get outerHTML() { return '<' + tag + ' class="' + 'c'.repeat(300) + '">' + this.textContent + '</' + tag + '>'; },
  };
  return el;
}

const posted = [];
const logged = [];
const rafQueue = [];
const parentWin = { postMessage(msg, targetOrigin) { posted.push({ msg: JSON.parse(JSON.stringify(msg)), targetOrigin }); } };
const strangerWin = {};

const html = makeElement('html');
html.clientWidth = 800;
html.clientHeight = 600;
const head = makeElement('head');
const body = makeElement('body');
html.appendChild(head);
html.appendChild(body);
const target = makeElement('p', { text: 'x'.repeat(500) });
body.appendChild(target);
const byId = {};
const links = [
  makeElement('a', { attrs: { href: '/about' } }),
  makeElement('a', { attrs: { href: 'https://elsewhere.example/x' } }),
  makeElement('a', { attrs: { href: 'docs/intro?q=1' } }),
];

const location = new URL('https://preview.naoki.localhost/p?access_token=secret&a=1#h');
const listeners = {};
const window = {
  scrollX: 0,
  scrollY: 0,
  innerWidth: 800,
  innerHeight: 600,
  parent: parentWin,
  location,
  addEventListener(type, fn) { (listeners[type] = listeners[type] || []).push(fn); },
  requestAnimationFrame(fn) { rafQueue.push(fn); return rafQueue.length; },
  cancelAnimationFrame() {},
  scrollTo() {},
  scrollBy() {},
  getComputedStyle(el) {
    const r = el === target ? '8px' : '0px';
    return { overflowX: 'visible', overflowY: 'visible', borderTopLeftRadius: r, borderTopRightRadius: r, borderBottomRightRadius: r, borderBottomLeftRadius: '50%' };
  },
  CSS: { escape: (s) => s },
};
window.window = window;
window.history = {
  pushState(_s, _t, url) { const u = new URL(url, location.href); location.href = u.href; },
  replaceState(_s, _t, url) { const u = new URL(url, location.href); location.href = u.href; },
};
window.document = {
  documentElement: html,
  head,
  body,
  createElement(tag) {
    const el = makeElement(tag);
    return el;
  },
  getElementById(id) { return byId[id] || null; },
  querySelector(sel) {
    if (sel === '!!') throw new Error('SyntaxError');
    if (sel === '#target') return target;
    return null;
  },
  querySelectorAll(sel) { return sel === 'a[href]' ? links : []; },
  elementFromPoint() { return target; },
};
window.console = { log: (line) => logged.push(line) };
window.URL = URL;
window.Object = Object;
window.JSON = JSON;
window.Math = Math;
window.Array = Array;
window.String = String;
window.isFinite = isFinite;
window.encodeURIComponent = encodeURIComponent;
window.getComputedStyle = window.getComputedStyle;
window.requestAnimationFrame = window.requestAnimationFrame;
window.cancelAnimationFrame = window.cancelAnimationFrame;

const ctx = vm.createContext(window);
vm.runInContext(source, ctx);

function dispatch(data, origin, source) {
  for (const fn of listeners.message || []) fn({ data, origin, source });
}
function flushFrames() {
  while (rafQueue.length) rafQueue.shift()();
}
function last() { return posted[posted.length - 1]; }

// 1. Silent before hello, whatever arrives.
dispatch({ naoki: 1, type: 'routes.get', id: 'r0' }, ALLOWED, parentWin);
dispatch({ naoki: 1, type: 'picker.set', payload: { active: true } }, ALLOWED, parentWin);
flushFrames();
check(posted.length === 0, 'no message before hello');

// 2. Hello from a disallowed origin, from a non-parent source, or malformed.
dispatch({ naoki: 1, type: 'hello' }, 'https://evil.example', parentWin);
dispatch({ naoki: 1, type: 'hello' }, ALLOWED, strangerWin);
dispatch({ naoki: 2, type: 'hello' }, ALLOWED, parentWin);
dispatch('hello', ALLOWED, parentWin);
flushFrames();
check(posted.length === 0, 'invalid hellos are ignored');

// 3. A valid hello gets ready, addressed to that origin only.
dispatch({ naoki: 1, type: 'hello', id: 'h1' }, ALLOWED, parentWin);
check(posted.length === 1 && last().msg.type === 'ready', 'ready answers hello');
check(last().targetOrigin === ALLOWED, 'ready targets the hello origin');
check(last().msg.payload.route === '/p?a=1#h', 'route drops access_token: ' + JSON.stringify(last().msg.payload));
check(typeof last().msg.payload.version === 'string', 'ready carries version');
flushFrames();
check(last().msg.type === 'scroll' && last().msg.payload.viewport.width === 800, 'first scroll report after hello');

// 4. Requests with ids get replies.
dispatch({ naoki: 1, type: 'routes.get', id: 'r1' }, ALLOWED, parentWin);
let r = last().msg;
check(r.type === 'reply' && r.payload.id === 'r1' && r.payload.ok === true, 'routes.get reply');
check(JSON.stringify(r.payload.result) === JSON.stringify(['/p', '/about', '/docs/intro']), 'same-origin routes: ' + JSON.stringify(r.payload.result));
dispatch({ naoki: 1, type: 'rect.get', id: 'q1', payload: { selector: '#target' } }, ALLOWED, parentWin);
r = last().msg;
check(r.payload.ok && r.payload.result.x === 20 && r.payload.result.height === 40, 'rect.get returns document rect');
dispatch({ naoki: 1, type: 'rect.get', id: 'q2', payload: { selector: '!!' } }, ALLOWED, parentWin);
check(last().msg.payload.ok === false, 'rect.get reports a bad selector');

// 5. After binding, another allowed origin cannot drive the agent without its own hello.
const before = posted.length;
dispatch({ naoki: 1, type: 'routes.get', id: 'r2' }, OTHER_ALLOWED, parentWin);
check(posted.length === before, 'non-hello from a different origin is ignored');

// 6. Pins are measured in the scroll report.
dispatch({ naoki: 1, type: 'pins.set', payload: { anchors: [{ id: 'p1', selector: '#target', pageX: 1, pageY: 2 }, { id: 'p2', selector: '#gone' }] } }, ALLOWED, parentWin);
flushFrames();
r = last().msg;
check(r.type === 'scroll' && r.payload.pins.p1 && !r.payload.pins.p2, 'scroll carries present pin rects: ' + JSON.stringify(r.payload));

// 7. History changes emit navigated.
window.history.pushState(null, '', '/next?x=1');
check(last().msg.type === 'navigated' && last().msg.payload.route === '/next?x=1', 'pushState emits navigated');

// 8. Picker: capture layer, click payload caps. A dev React page hangs its
// fiber on the element; the agent names the nearest component from it.
target['__reactFiber$x1'] = { type: 'p', return: { type: 'div', return: { type: function PriceCard() {} } } };
dispatch({ naoki: 1, type: 'picker.set', payload: { active: true } }, ALLOWED, parentWin);
const cap = body.children.find((c) => c.id === '__naoki-picker-capture');
check(!!cap && cap.style.display === 'block', 'picker shows capture layer');
let prevented = false;
cap.listeners.click[0]({ clientX: 5, clientY: 6, preventDefault() { prevented = true; }, stopPropagation() {}, stopImmediatePropagation() {} });
r = last().msg;
check(prevented && r.type === 'pick.click', 'click emits pick.click');
check(r.payload.text.length <= 80 && r.payload.outerSnippet.length <= 200, 'text/snippet caps');
check(r.payload.clickX === 5 && r.payload.clickY === 6 && r.payload.tag === 'p', 'click coordinates and tag');
check(cap.style.display === 'none', 'picker locks after a click');
check(r.payload.component === 'PriceCard' && r.payload.hint === undefined, 'names the nearest component: ' + r.payload.component);
check(Array.isArray(r.payload.radius) && r.payload.radius[0] === 8 && r.payload.radius[3] > 0, 'reports corner radii: ' + JSON.stringify(r.payload.radius));
dispatch({ naoki: 1, type: 'picker.unlock' }, ALLOWED, parentWin);
check(cap.style.display === 'block', 'unlock re-arms the capture layer');
dispatch({ naoki: 1, type: 'picker.set', payload: { active: false } }, ALLOWED, parentWin);
check(cap.style.display === 'none', 'picker.set inactive hides the layer');

// 9. Electron channel: silent until its own hello.
check(logged.length === 0, 'console silent before receive(hello)');
window.__naokiAgent.receive({ naoki: 1, type: 'routes.get', id: 'e0' });
check(logged.length === 0, 'console ignores requests before hello');
window.__naokiAgent.receive({ naoki: 1, type: 'hello', id: 'e1' });
check(logged.length === 1 && logged[0].startsWith('__NAOKI_AGENT__:'), 'console ready after receive(hello)');
check(JSON.parse(logged[0].slice('__NAOKI_AGENT__:'.length)).type === 'ready', 'console line is the ready envelope');

// 10. Never a wildcard target, and every post went to the bound origin.
check(posted.every((p) => p.targetOrigin === ALLOWED), 'all posts target the bound origin');

if (failures) process.exit(1);
console.log('ok ' + posted.length + ' posts, ' + logged.length + ' console lines');
