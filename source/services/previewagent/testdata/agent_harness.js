// Behavioral check for the rendered preview agent. It runs the bundle in a
// minimal fake DOM and exercises the v3 host contract and agent-owned UI.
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
  const attrs = Object.assign({}, opts.attrs || {});
  const classes = new Set(opts.className ? opts.className.split(/\s+/).filter(Boolean) : []);
  const el = {
    tagName: tag.toUpperCase(), id: opts.id || '', className: opts.className || '',
    style: {}, children: [], parentElement: null, isConnected: true,
    textContent: opts.text || '', value: '', disabled: false, listeners: {},
    classList: {
      set: classes,
      get length() { return this.set.size; },
      add(c) { this.set.add(c); el.className = Array.from(this.set).join(' '); },
      remove(c) { this.set.delete(c); el.className = Array.from(this.set).join(' '); },
      toggle(c, force) {
        const on = force === undefined ? !this.set.has(c) : !!force;
        on ? this.add(c) : this.remove(c);
        return on;
      },
      item(i) { return Array.from(this.set)[i] || null; },
    },
    addEventListener(type, fn) { (this.listeners[type] = this.listeners[type] || []).push(fn); },
    appendChild(child) { child.parentElement = this; this.children.push(child); return child; },
    remove() {
      if (!this.parentElement) return;
      const i = this.parentElement.children.indexOf(this);
      if (i >= 0) this.parentElement.children.splice(i, 1);
      this.parentElement = null;
      this.isConnected = false;
    },
    getBoundingClientRect() { return { top: 10, left: 20, right: 50, bottom: 50, width: 30, height: 40 }; },
    get offsetWidth() { return tag === 'button' ? 34 : 0; },
    get offsetHeight() { return tag === 'button' ? 34 : 0; },
    getAttribute(name) { return Object.prototype.hasOwnProperty.call(attrs, name) ? attrs[name] : null; },
    setAttribute(name, value) { attrs[name] = String(value); },
    querySelector(selector) {
      if (selector[0] !== '.') return null;
      const cls = selector.slice(1);
      return walk(this).find((child) => child.className.split(/\s+/).includes(cls)) || null;
    },
    closest() { return null; },
    contains(other) { for (let p = other; p; p = p.parentElement) if (p === this) return true; return false; },
    focus() {},
    scrollIntoView() { el.scrolled = true; },
    attachShadow(init) {
      const root = makeElement('shadow-root');
      root.host = this; root.mode = init.mode; this._closedShadow = root;
      this.shadowRoot = init.mode === 'open' ? root : null;
      return root;
    },
    cloneNode() { return makeElement(tag, { id: opts.id }); },
    get outerHTML() { return '<' + tag + ' class="' + 'c'.repeat(300) + '">' + this.textContent + '</' + tag + '>'; },
  };
  return el;
}

function walk(root) {
  const out = [];
  for (const child of root.children || []) {
    out.push(child);
    out.push(...walk(child));
    if (child._closedShadow) out.push(...walk(child._closedShadow));
  }
  return out;
}

function fire(el, type, event) {
  for (const fn of (el.listeners[type] || [])) fn(Object.assign({
    target: el, preventDefault() {}, stopPropagation() {}, stopImmediatePropagation() {},
    metaKey: false, ctrlKey: false, altKey: false, shiftKey: false,
  }, event || {}));
}

const posted = [];
const logged = [];
const rafQueue = [];
const fetchCalls = [];
const parentWin = { postMessage(msg, targetOrigin) { posted.push({ msg: JSON.parse(JSON.stringify(msg)), targetOrigin }); } };
const strangerWin = {};

const html = makeElement('html');
html.clientWidth = 800; html.clientHeight = 600;
const head = makeElement('head');
const body = makeElement('body');
html.appendChild(head); html.appendChild(body);
const wrapper = makeElement('article', { id: 'card', className: 'shell extra' });
const target = makeElement('p', { id: 'target', text: 'Product card text' });
body.appendChild(wrapper); wrapper.appendChild(target);
target['__reactFiber$x1'] = { type: 'p', return: { type: 'div', return: { type: function PriceCard() {} } } };
const links = [makeElement('a', { attrs: { href: '/about' } }), makeElement('a', { attrs: { href: 'docs/intro?q=1' } })];

const author = { accountId: 'account-1', name: 'Ada' };
const pin = {
  id: 'pin-1', route: '/p?a=1#h', endpoint: 'web:3000', selector: '#target', label: 'PriceCard.p',
  anchorX: 5, anchorY: 6, pageX: 25, pageY: 16, resolved: false,
  createdAt: '2026-10-08T12:00:00.000Z',
  messages: [{ id: 'message-1', text: 'Initial comment', createdAt: '2026-10-08T12:00:00.000Z', author }],
};
let pins = [pin];

class FakeHeaders {
  constructor() { this.values = {}; }
  set(name, value) { this.values[name.toLowerCase()] = value; }
}

function response(body, ok) {
  return Promise.resolve({ ok: ok !== false, json: () => Promise.resolve(body) });
}

function mockFetch(path, init) {
  fetchCalls.push({ path, init: init || {} });
  if (path.startsWith('/_naoki/pins?')) return response({ me: author, endpoint: 'web:3000', pins });
  if (path === '/_naoki/pins' && init && init.method === 'POST') {
    const body = JSON.parse(init.body);
    const created = Object.assign({}, pin, { id: 'pin-created', label: body.label, messages: [{ id: 'message-created', text: body.message, createdAt: pin.createdAt, author }] });
    pins = pins.concat(created);
    return response(created);
  }
  if (/\/messages$/.test(path)) return response({ id: 'reply-created' });
  if (init && init.method === 'PATCH') return response(Object.assign({}, pin, { resolved: true }));
  return response({}, false);
}

const location = new URL('https://preview.naoki.localhost/p?access_token=secret&a=1#h');
const listeners = {};
const window = {
  scrollX: 0, scrollY: 0, innerWidth: 800, innerHeight: 600, parent: parentWin, location,
  addEventListener(type, fn) { (listeners[type] = listeners[type] || []).push(fn); },
  removeEventListener() {},
  requestAnimationFrame(fn) { rafQueue.push(fn); return rafQueue.length; },
  cancelAnimationFrame() {}, scrollTo() {}, scrollBy() {},
  getComputedStyle(el) {
    const r = el === target ? '8px' : '0px';
    return { overflowX: 'visible', overflowY: 'visible', borderTopLeftRadius: r, borderTopRightRadius: r, borderBottomRightRadius: r, borderBottomLeftRadius: '50%' };
  },
  CSS: { escape: (s) => s }, setInterval() { return 1; },
  setTimeout, clearTimeout, fetch: mockFetch,
};
window.window = window;
window.history = {
  pushState(_s, _t, url) { location.href = new URL(url, location.href).href; },
  replaceState(_s, _t, url) { location.href = new URL(url, location.href).href; },
};
window.document = {
  documentElement: html, head, body,
  createElement(tag) { return makeElement(tag); },
  createElementNS(_ns, tag) { return makeElement(tag); },
  addEventListener(type, fn) { (listeners['document:' + type] = listeners['document:' + type] || []).push(fn); },
  visibilityState: 'visible',
  querySelector(sel) { if (sel === '!!') throw new Error('SyntaxError'); return sel === '#target' ? target : null; },
  querySelectorAll(sel) { return sel === 'a[href]' ? links : []; },
  elementFromPoint() { return target; },
};
window.MutationObserver = function (fn) { this.observe = function () {}; this.disconnect = function () {}; this.fn = fn; };
window.ResizeObserver = function (fn) { this.observe = function () {}; this.disconnect = function () {}; this.fn = fn; };
window.navigator = { platform: 'Linux x86_64' };
window.console = { log: (line) => logged.push(line) };
window.URL = URL; window.Headers = FakeHeaders; window.Object = Object; window.JSON = JSON;
window.Math = Math; window.Array = Array; window.String = String; window.isFinite = isFinite;
window.encodeURIComponent = encodeURIComponent; window.getComputedStyle = window.getComputedStyle;
window.requestAnimationFrame = window.requestAnimationFrame; window.cancelAnimationFrame = window.cancelAnimationFrame;

const ctx = vm.createContext(window);
vm.runInContext(source, ctx);

function dispatch(data, origin, sourceWindow) {
  for (const fn of listeners.message || []) fn({ data, origin, source: sourceWindow });
}
function flushFrames() { while (rafQueue.length) rafQueue.shift()(); }
function flushAsync() { return new Promise((resolve) => setImmediate(resolve)); }
function last() { return posted[posted.length - 1]; }
function lastOf(type) { return posted.map((item) => item.msg).reverse().find((msg) => msg.type === type); }
function fireWindow(type, event) {
  for (const fn of listeners[type] || []) fn(Object.assign({
    target: body, preventDefault() {}, stopPropagation() {}, stopImmediatePropagation() {},
    metaKey: false, ctrlKey: false, altKey: false, shiftKey: false,
  }, event || {}));
}
function uiNodes() {
  const host = html.children.find((child) => child.id === '__naoki-pencil');
  return host ? walk(host._closedShadow) : [];
}
function byLabel(label) { return uiNodes().find((el) => el.getAttribute('aria-label') === label); }
function byClass(name) { return uiNodes().find((el) => el.className.split(/\s+/).includes(name)); }

(async function run() {
  dispatch({ naoki: 1, type: 'routes.get', id: 'before' }, ALLOWED, parentWin);
  dispatch({ naoki: 1, type: 'hello' }, 'https://evil.example', parentWin);
  dispatch({ naoki: 1, type: 'hello' }, ALLOWED, strangerWin);
  check(posted.length === 0, 'silent before a valid hello');

  dispatch({ naoki: 1, type: 'hello', id: 'hello-none' }, ALLOWED, parentWin);
  const firstReady = lastOf('ready');
  check(firstReady && firstReady.type === 'ready', 'ready answers hello');
  check(JSON.stringify(firstReady.payload.features) === JSON.stringify(['pencil', 'tools.remote']), 'ready advertises remote tools');
  check(firstReady.payload.route === '/p?a=1#h', 'ready route drops access_token');
  check(last().targetOrigin === ALLOWED, 'ready uses the pinned target origin');
  await flushAsync();
  flushFrames();

  const host = html.children.find((child) => child.id === '__naoki-pencil');
  check(host && host.shadowRoot === null, 'UI uses one closed shadow root');
  check(!!byLabel('Navigate') && !!byLabel('Comment') && !!byLabel('Hide comments'), 'standalone toolbar stays visible without embedded hello');
  check(byLabel('Design').style.display === 'none', 'Design is hidden without capability');

  dispatch({ naoki: 1, type: 'pin.focus', payload: { id: 'pin-1' } }, ALLOWED, parentWin);
  await flushAsync();
  check(target.scrolled === true, 'pin.focus scrolls to the anchor');
  check(!!uiNodes().find((el) => el.getAttribute('data-pin-id') === 'pin-1' && el.className.includes('panel')), 'pin.focus opens the thread');
  check(!byLabel('Fix with AI'), 'Fix with AI is hidden without capability');

  dispatch({ naoki: 1, type: 'tools.set', id: 'design-denied', payload: { tool: 'design' } }, ALLOWED, parentWin);
  check(last().msg.type === 'reply' && !last().msg.payload.ok && last().msg.payload.error === 'design not allowed', 'tools.set rejects design without capability');

  const beforeUnknown = posted.length;
  dispatch({ naoki: 1, type: 'picker.set', id: 'removed', payload: { active: true } }, ALLOWED, parentWin);
  check(posted.length === beforeUnknown + 1 && last().msg.type === 'reply' && last().msg.payload.ok === false && last().msg.payload.error === 'unknown type', 'removed message gets unknown type reply');

  const beforeEmbeddedHello = posted.length;
  dispatch({ naoki: 1, type: 'hello', id: 'hello-capabilities', payload: { embedded: true, capabilities: ['design', 'ai.resolve', 'bogus'] } }, ALLOWED, parentWin);
  await flushAsync();
  check(posted[beforeEmbeddedHello].msg.type === 'ready' && posted[beforeEmbeddedHello + 1].msg.type === 'tools.changed' && posted[beforeEmbeddedHello + 2].msg.type === 'pins.visibility', 'ready is followed by current tool and pins state');
  check(byLabel('Navigate').parentElement.parentElement.style.display === 'none', 'embedded hello hides the agent toolbar');
  check(byLabel('Design').style.display === 'grid', 'Design is shown with capability');
  dispatch({ naoki: 1, type: 'pin.focus', payload: { id: 'pin-1' } }, ALLOWED, parentWin);
  await flushAsync();
  check(!!byLabel('Fix with AI'), 'Fix with AI is shown with capability');

  const beforeCommentTool = posted.length;
  dispatch({ naoki: 1, type: 'tools.set', id: 'comment-tool', payload: { tool: 'comment' } }, ALLOWED, parentWin);
  check(posted.slice(beforeCommentTool).some((item) => item.msg.type === 'tools.changed' && item.msg.payload.tool === 'comment'), 'tools.set switches to comment and emits tools.changed');
  check(last().msg.type === 'reply' && last().msg.payload.ok, 'tools.set replies ok');
  const capture = uiNodes().find((el) => el.id === '__naoki-picker-capture');
  check(capture && capture.style.display === 'block', 'comment mode activates the picker');
  fire(capture, 'mousemove', { clientX: 25, clientY: 20 });
  flushFrames();
  fire(capture, 'click', { clientX: 25, clientY: 20 });
  let composer = byClass('panel');
  let textarea = walk(composer).find((el) => el.tagName === 'TEXTAREA');
  textarea.value = 'Please fix this';
  const postsBeforeCreate = posted.length;
  fire(textarea, 'keydown', { key: 'Enter' });
  await flushAsync(); await flushAsync();
  const createCall = fetchCalls.find((call) => call.path === '/_naoki/pins' && call.init.method === 'POST');
  const createBody = createCall && JSON.parse(createCall.init.body);
  check(createBody && createBody.context.component === 'PriceCard' && createBody.context.ancestors.length === 1 && createBody.context.text === 'Product card text', 'create POST includes bounded element context');
  check(posted.slice(postsBeforeCreate).some((item) => item.msg.type === 'pins.changed'), 'create emits pins.changed');

  const beforeShortcut = posted.length;
  fireWindow('keydown', { altKey: true, code: 'KeyC', key: 'c' });
  check(posted.slice(beforeShortcut).some((item) => item.msg.type === 'tools.changed' && item.msg.payload.tool === 'comment'), 'comment shortcut emits tools.changed');
  fireWindow('keydown', { code: 'Escape', key: 'Escape' });
  check(last().msg.type === 'tools.changed' && last().msg.payload.tool === 'navigate', 'Escape emits navigate tools.changed');

  fireWindow('keydown', { altKey: true, code: 'KeyC', key: 'c' });
  fireWindow('keydown', { altKey: true, code: 'KeyC', key: 'c' });
  check(last().msg.type === 'tools.changed' && last().msg.payload.tool === 'navigate', 'pressing Alt+C again leaves the comment picker');

  const beforeForward = posted.length;
  fireWindow('keydown', { altKey: true, code: 'KeyR', key: 'r' });
  fireWindow('keydown', { altKey: true, shiftKey: true, code: 'KeyR', key: 'R' });
  fireWindow('keydown', { altKey: true, code: 'KeyX', key: 'x' });
  const forwarded = posted.slice(beforeForward).filter((item) => item.msg.type === 'shortcut.forwarded');
  check(forwarded.length === 2 && forwarded[0].msg.payload.code === 'KeyR' && forwarded[1].msg.payload.shiftKey === true, 'embedded agent forwards the host toolbar shortcuts, and only those');

  const beforePinsSet = posted.length;
  dispatch({ naoki: 1, type: 'pins.set', id: 'pins-hide', payload: { visible: false } }, ALLOWED, parentWin);
  check(posted.slice(beforePinsSet).some((item) => item.msg.type === 'pins.visibility' && item.msg.payload.visible === false), 'pins.set hides pins and emits pins.visibility');
  check(last().msg.type === 'reply' && last().msg.payload.ok, 'pins.set replies ok');

  const beforeCommentShow = posted.length;
  dispatch({ naoki: 1, type: 'tools.set', id: 'comment-shows', payload: { tool: 'comment' } }, ALLOWED, parentWin);
  check(posted.slice(beforeCommentShow).some((item) => item.msg.type === 'pins.visibility' && item.msg.payload.visible === true), 'entering comment mode shows hidden pins');
  dispatch({ naoki: 1, type: 'tools.set', id: 'comment-off', payload: { tool: 'navigate' } }, ALLOWED, parentWin);
  dispatch({ naoki: 1, type: 'pins.set', id: 'pins-rehide', payload: { visible: false } }, ALLOWED, parentWin);

  dispatch({ naoki: 1, type: 'tools.set', id: 'design-tool', payload: { tool: 'design' } }, ALLOWED, parentWin);
  check(last().msg.type === 'reply' && last().msg.payload.ok, 'design tools.set replies ok when allowed');
  fire(capture, 'click', { clientX: 25, clientY: 20 });
  composer = byClass('panel');
  textarea = walk(composer).find((el) => el.tagName === 'TEXTAREA');
  textarea.value = 'Use a green border';
  fire(textarea, 'keydown', { key: 'Enter' });
  await flushAsync();
  const designRequest = posted.map((item) => item.msg).reverse().find((msg) => msg.type === 'design.submit');
  check(designRequest && designRequest.id && designRequest.payload.text === 'Use a green border' && designRequest.payload.element.ancestors[0].tag === 'article', 'design.submit carries request id, element, ancestors and text');
  dispatch({ naoki: 1, type: 'reply', id: designRequest.id, payload: { id: designRequest.id, ok: true, result: 'Enviado' } }, ALLOWED, parentWin);
  await flushAsync();
  check(!byClass('panel'), 'design.submit success closes the composer (the host shows its own confirmation)');

  dispatch({ naoki: 1, type: 'routes.get', id: 'routes' }, ALLOWED, parentWin);
  check(last().msg.type === 'reply' && last().msg.payload.ok && JSON.stringify(last().msg.payload.result) === JSON.stringify(['/p', '/about', '/docs/intro']), 'routes.get still replies');
  window.history.pushState(null, '', '/next?x=1');
  check(last().msg.type === 'navigated' && last().msg.payload.route === '/next?x=1', 'navigation still emits navigated');

  check(logged.length === 0, 'Electron transport is silent before its hello');
  window.__naokiAgent.receive({ naoki: 1, type: 'hello', id: 'electron' });
  const electronMessages = logged.map((line) => JSON.parse(line.slice('__NAOKI_AGENT__:'.length)));
  check(electronMessages.slice(-3).map((msg) => msg.type).join(',') === 'ready,tools.changed,pins.visibility', 'Electron hello receives ready and state');
  check(posted.every((item) => item.targetOrigin === ALLOWED), 'postMessage never uses a wildcard target');
  check(fetchCalls.every((call) => call.path.startsWith('/_naoki/pins')), 'all data uses /_naoki/pins');

  if (failures) process.exit(1);
  console.log('ok ' + posted.length + ' posts, ' + fetchCalls.length + ' fetches');
})().catch((error) => {
  console.error(error && error.stack || error);
  process.exit(1);
});
