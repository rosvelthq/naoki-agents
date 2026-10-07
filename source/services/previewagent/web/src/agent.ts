/*
 * Naoki preview agent.
 *
 * The environment proxy injects it into the HTML documents of a preview session
 * that opted in with tools=1:
 *   <script src="/_naoki/agent.js?v=..." data-naoki-agent defer></script>
 * It lets the Naoki app, which embeds this page in a cross-origin iframe, pick
 * elements and anchor comment pins. Messages: protocol.ts. Contract:
 * lapiz-protocolo.md.
 *
 * Security rules (do not relax them):
 *   - Silent until a valid hello. A window message is handled only when
 *     event.source === window.parent and event.origin is in ALLOWED_ORIGINS.
 *     The hello pins that origin: later messages must come from it, and every
 *     message the agent posts names it as targetOrigin, never a wildcard.
 *   - No dynamic code evaluation, no string timers, no cookie or storage
 *     access, no full HTML: text <= TEXT_MAX chars, outer snippet <=
 *     SNIPPET_MAX chars. No dependencies.
 *   - Electron transport: the app calls window.__naokiAgent.receive(msg) via
 *     executeJavaScript and reads console lines CONSOLE_PREFIX + JSON.
 *     That channel is also closed until it receives a hello of its own.
 *
 * The proxy fills the two placeholders below when it serves the bundle
 * (previewagent.New): __NAOKI_ALLOWED_ORIGINS__ becomes a JSON array literal,
 * __NAOKI_AGENT_VERSION__ the content hash of the rendered script.
 */
import {
  ANCHORS_MAX,
  ATTR_MAX,
  CONSOLE_PREFIX,
  ID_MAX,
  NAME_MAX,
  PROTOCOL_VERSION,
  ROUTES_MAX,
  SNIPPET_MAX,
  SNIPPET_TEXT_MAX,
  TEXT_MAX,
  type AgentPayloads,
  type AgentType,
  type Anchor,
  type ClickPayload,
  type DocRect,
  type ElementType,
  type Envelope,
  type HoverPayload,
  type NavDirection,
  type Viewport,
} from './protocol';

// Replaced at serve time by the JSON array of allowed app origins. Left as a
// free identifier so minification keeps it verbatim; an unrendered bundle
// throws instead of running with an empty list.
declare const __NAOKI_ALLOWED_ORIGINS__: readonly string[];

interface AgentHandle {
  readonly version: string;
  receive(data: unknown): void;
}

declare global {
  interface Window {
    __naokiAgent?: AgentHandle;
  }
}

type Channel = 'post' | 'console';

interface Parsed {
  type: string;
  id: string | undefined;
  payload: Record<string, unknown>;
}

const VERSION = '__NAOKI_AGENT_VERSION__';
const ALLOWED_ORIGINS: readonly string[] = __NAOKI_ALLOWED_ORIGINS__;

const CAPTURE_ID = '__naoki-picker-capture';
const CURSOR_STYLE_ID = '__naoki-picker-cursor';
const ACTIVE_CLASS = '__naoki-picker-active';
const CURSOR_SVG =
  '<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24">' +
  '<path d="M12 5v14M5 12h14" stroke="#000" stroke-width="3" stroke-linecap="round"/>' +
  '<path d="M12 5v14M5 12h14" stroke="#fff" stroke-width="1.5" stroke-linecap="round"/></svg>';
// Mouse movement under this many px does not take a keyboard highlight back.
const KB_JITTER = 4;
// Boxes within this many px count as the same box when walking the tree.
const SAME_BOX_PX = 2;
const NON_VISUAL = ['script', 'style', 'link', 'meta', 'noscript', 'template', 'head', 'title', 'base'];
const CURSOR = 'url("data:image/svg+xml,' + encodeURIComponent(CURSOR_SVG) + '") 12 12, crosshair';

function install(): void {
  // ---- Transports ----------------------------------------------------------
  // postOrigin: the allowed parent origin that said hello over postMessage.
  // consoleOpen: the Electron channel said hello through receive().
  let postOrigin: string | null = null;
  let consoleOpen = false;
  let started = false;

  function envelope<T extends AgentType>(type: T, payload?: AgentPayloads[T], id?: string): Envelope<T, AgentPayloads[T]> {
    const msg: Envelope<T, AgentPayloads[T]> = { naoki: PROTOCOL_VERSION, type: type };
    if (id !== undefined) msg.id = id;
    if (payload !== undefined) msg.payload = payload;
    return msg;
  }

  function sendTo(channel: Channel, msg: Envelope): void {
    if (channel === 'post') {
      if (postOrigin !== null) window.parent.postMessage(msg, postOrigin);
    } else if (channel === 'console') {
      if (consoleOpen) console.log(CONSOLE_PREFIX + JSON.stringify(msg));
    }
  }

  function broadcast<T extends AgentType>(type: T, payload: AgentPayloads[T]): void {
    const msg = envelope(type, payload);
    sendTo('post', msg);
    sendTo('console', msg);
  }

  function reply(channel: Channel, id: string | undefined, ok: boolean, result?: unknown, error?: string): void {
    if (id === undefined) return;
    const payload: AgentPayloads['reply'] = { id: id, ok: ok };
    if (result !== undefined) payload.result = result;
    if (error !== undefined) payload.error = error;
    sendTo(channel, envelope('reply', payload, id));
  }

  function isAllowedOrigin(origin: unknown): boolean {
    return typeof origin === 'string' && ALLOWED_ORIGINS.indexOf(origin) !== -1;
  }

  function parse(data: unknown): Parsed | null {
    if (!data || typeof data !== 'object') return null;
    const d = data as { naoki?: unknown; type?: unknown; id?: unknown; payload?: unknown };
    if (d.naoki !== PROTOCOL_VERSION || typeof d.type !== 'string') return null;
    if (d.id !== undefined && (typeof d.id !== 'string' || d.id.length > ID_MAX)) return null;
    let payload = d.payload;
    if (payload === undefined || payload === null) payload = {};
    else if (typeof payload !== 'object' || Array.isArray(payload)) return null;
    return { type: d.type, id: d.id as string | undefined, payload: payload as Record<string, unknown> };
  }

  window.addEventListener('message', function (event: MessageEvent) {
    if (window.parent === window || event.source !== window.parent) return;
    if (!isAllowedOrigin(event.origin)) return;
    const msg = parse(event.data);
    if (!msg) return;
    if (msg.type === 'hello') postOrigin = event.origin;
    else if (event.origin !== postOrigin) return;
    handle(msg, 'post');
  });

  function receive(data: unknown): void {
    const msg = parse(data);
    if (!msg) return;
    if (msg.type === 'hello') consoleOpen = true;
    else if (!consoleOpen) return;
    handle(msg, 'console');
  }

  Object.defineProperty(window, '__naokiAgent', {
    value: Object.freeze({ version: VERSION, receive: receive }),
    configurable: false,
    enumerable: false,
    writable: false,
  });

  function handle(msg: Parsed, channel: Channel): void {
    const p = msg.payload;
    switch (msg.type) {
      case 'hello':
        start();
        lastRoute = currentRoute();
        sendTo(channel, envelope('ready', { version: VERSION, route: lastRoute }, msg.id));
        scheduleScroll();
        return;
      case 'picker.set':
        setPicker(p.active === true);
        break;
      case 'picker.unlock':
        unlockPicker();
        break;
      case 'picker.nav':
        navigate(p.dir);
        break;
      case 'picker.confirm':
        confirmPick();
        break;
      case 'pins.set':
        setAnchors(p.anchors);
        break;
      case 'rect.get': {
        const r = rectOf(p.selector);
        reply(channel, msg.id, r.ok, r.result, r.error);
        return;
      }
      case 'scroll.to':
        scrollToPoint(p.x, p.y);
        break;
      case 'routes.get':
        reply(channel, msg.id, true, discoverRoutes());
        return;
      default:
        reply(channel, msg.id, false, undefined, 'unknown type');
        return;
    }
    reply(channel, msg.id, true);
  }

  function start(): void {
    if (started) return;
    started = true;
    window.addEventListener('scroll', scheduleScroll, true);
    window.addEventListener('resize', scheduleScroll, true);
    window.addEventListener('keydown', onPickerKey, true);
  }

  // ---- Geometry ------------------------------------------------------------
  function scrollOffset(): { x: number; y: number } {
    return {
      x: window.scrollX || window.pageXOffset || 0,
      y: window.scrollY || window.pageYOffset || 0,
    };
  }

  function viewport(): Viewport {
    const doc = document.documentElement;
    return {
      width: (doc && doc.clientWidth) || window.innerWidth,
      height: (doc && doc.clientHeight) || window.innerHeight,
    };
  }

  // Document coordinates: scroll-independent, so the host maps them through
  // the live scroll offset.
  function docRect(el: Element): DocRect {
    const r = el.getBoundingClientRect();
    const s = scrollOffset();
    return { x: r.left + s.x, y: r.top + s.y, width: r.width, height: r.height };
  }

  function rectOf(selector: unknown): { ok: boolean; result?: DocRect | null; error?: string } {
    if (typeof selector !== 'string' || selector === '') return { ok: false, error: 'invalid selector' };
    let el: Element | null;
    try {
      el = document.querySelector(selector);
    } catch (e) {
      return { ok: false, error: 'invalid selector' };
    }
    return { ok: true, result: el ? docRect(el) : null };
  }

  function scrollToPoint(x: unknown, y: unknown): void {
    if (typeof x !== 'number' || typeof y !== 'number' || !isFinite(x) || !isFinite(y)) return;
    // The host sends the final offset, margin included.
    const left = Math.max(0, Math.round(x));
    const top = Math.max(0, Math.round(y));
    try {
      window.scrollTo({ left: left, top: top, behavior: 'smooth' });
    } catch (e) {
      window.scrollTo(left, top);
    }
  }

  // ---- Scroll reporter -----------------------------------------------------
  // Streams scroll offset + viewport, plus the live document rect of every pin
  // anchor measured in the same frame. That pairing keeps a pin on a sticky or
  // fixed element glued to it: its document position moves with the scroll, so
  // a rect from an earlier frame would drift by exactly the scroll delta.
  let anchors: Pick<Anchor, 'id' | 'selector'>[] = [];
  let scrollRaf = 0;

  function setAnchors(list: unknown): void {
    if (!Array.isArray(list)) return;
    const next: Pick<Anchor, 'id' | 'selector'>[] = [];
    for (let i = 0; i < list.length && next.length < ANCHORS_MAX; i++) {
      const a = list[i] as { id?: unknown; selector?: unknown } | null;
      if (a && typeof a.id === 'string' && typeof a.selector === 'string' && a.selector !== '') {
        next.push({ id: a.id, selector: a.selector });
      }
    }
    anchors = next;
    scheduleScroll();
  }

  function pinRects(): Record<string, DocRect> {
    const out: Record<string, DocRect> = {};
    for (let i = 0; i < anchors.length; i++) {
      try {
        const el = document.querySelector(anchors[i].selector);
        if (el) out[anchors[i].id] = docRect(el);
      } catch (e) {
        // Bad selector: the pin keeps its last-known rect on the host.
      }
    }
    return out;
  }

  function scheduleScroll(): void {
    if (!scrollRaf) scrollRaf = requestAnimationFrame(reportScroll);
  }

  function reportScroll(): void {
    scrollRaf = 0;
    const s = scrollOffset();
    broadcast('scroll', { scrollX: s.x, scrollY: s.y, viewport: viewport(), pins: pinRects() });
  }

  // ---- Routes --------------------------------------------------------------
  // Same shape the app derives from a frame URL: path + query + hash, with the
  // bootstrap access_token removed.
  function currentRoute(): string {
    try {
      const u = new URL(location.href);
      u.searchParams.delete('access_token');
      return (u.pathname + u.search + u.hash) || '/';
    } catch (e) {
      return location.pathname || '/';
    }
  }

  function discoverRoutes(): string[] {
    try {
      const seen = [location.pathname || '/'];
      const links = document.querySelectorAll('a[href]');
      for (let i = 0; i < links.length && seen.length < ROUTES_MAX; i++) {
        try {
          const u = new URL(links[i].getAttribute('href') as string, location.href);
          if (u.origin !== location.origin) continue;
          const path = u.pathname || '/';
          if (seen.indexOf(path) === -1) seen.push(path);
        } catch (e) {
          // Unparseable href: skip it.
        }
      }
      return seen;
    } catch (e) {
      return [];
    }
  }

  // Hooked at load, not at hello, so a router that keeps a reference to
  // history.pushState still goes through the wrapper. Nothing is emitted before
  // a hello because broadcast() has no open channel yet.
  let lastRoute = currentRoute();

  function checkRoute(): void {
    const route = currentRoute();
    if (route === lastRoute) return;
    lastRoute = route;
    broadcast('navigated', { route: route });
  }

  (['pushState', 'replaceState'] as const).forEach(function (name) {
    const original = history[name];
    if (typeof original !== 'function') return;
    history[name] = function (this: History, ...args: Parameters<History['pushState']>) {
      const result = original.apply(this, args);
      checkRoute();
      return result;
    };
  });
  window.addEventListener('popstate', checkRoute);
  window.addEventListener('hashchange', checkRoute);
  const navigation = (window as { navigation?: { addEventListener?: unknown } }).navigation;
  if (navigation && typeof navigation.addEventListener === 'function') {
    (navigation as EventTarget).addEventListener('currententrychange', checkRoute);
  }

  // ---- Element picker ------------------------------------------------------
  // A transparent full-viewport capture layer receives every pointer event:
  // disabled form controls swallow mouse events, so listening on document would
  // miss them. Hit-testing briefly turns the layer's pointer-events off to read
  // the real element underneath; wheel is forwarded to the actual scroll
  // container so the page still scrolls while picking.
  const picker: {
    active: boolean;
    locked: boolean;
    cap: HTMLDivElement | null;
    current: Element | null;
    raf: number;
    pointer?: { x: number; y: number };
    // Pointer position when the keyboard last moved the highlight; mouse
    // jitter around it does not take the highlight back.
    kb: { x: number; y: number } | null;
    // Elements left by "parent", so "child" walks back down the same path.
    trail: Element[];
  } = { active: false, locked: false, cap: null, current: null, raf: 0, kb: null, trail: [] };

  function setPicker(active: boolean): void {
    picker.active = active;
    picker.locked = false;
    picker.current = null;
    picker.kb = null;
    picker.trail = [];
    if (active) {
      ensureCursorStyle();
      ensureCapture();
      document.documentElement.classList.add(ACTIVE_CLASS);
    } else {
      document.documentElement.classList.remove(ACTIVE_CLASS);
    }
    syncCapture();
  }

  function unlockPicker(): void {
    picker.locked = false;
    picker.current = null;
    picker.kb = null;
    picker.trail = [];
    if (picker.active) {
      ensureCapture();
      document.documentElement.classList.add(ACTIVE_CLASS);
    }
    syncCapture();
  }

  function ensureCursorStyle(): void {
    if (document.getElementById(CURSOR_STYLE_ID)) return;
    const style = document.createElement('style');
    style.id = CURSOR_STYLE_ID;
    style.textContent = 'html.' + ACTIVE_CLASS + ', html.' + ACTIVE_CLASS + ' * { cursor: ' + CURSOR + ' !important; }';
    (document.head || document.documentElement).appendChild(style);
  }

  function ensureCapture(): void {
    if (picker.cap) {
      // A framework re-render may have dropped the layer from the DOM.
      if (!picker.cap.isConnected) (document.body || document.documentElement).appendChild(picker.cap);
      return;
    }
    const cap = document.createElement('div');
    cap.id = CAPTURE_ID;
    cap.style.cssText = 'position:fixed;inset:0;z-index:2147483647;background:transparent;';
    (document.body || document.documentElement).appendChild(cap);
    picker.cap = cap;

    cap.addEventListener(
      'mousemove',
      function (e: MouseEvent) {
        const kb = picker.kb;
        if (kb && Math.abs(e.clientX - kb.x) < KB_JITTER && Math.abs(e.clientY - kb.y) < KB_JITTER) return;
        picker.kb = null;
        if (picker.raf) cancelAnimationFrame(picker.raf);
        picker.raf = requestAnimationFrame(function () {
          pickAt(e.clientX, e.clientY);
        });
      },
      true,
    );

    cap.addEventListener(
      'click',
      function (e: MouseEvent) {
        if (!picker.active || picker.locked) return;
        e.preventDefault();
        e.stopPropagation();
        e.stopImmediatePropagation();
        const el = hitTest(e.clientX, e.clientY);
        if (el && el !== cap) lockOn(el, e.clientX, e.clientY);
      },
      true,
    );

    cap.addEventListener(
      'wheel',
      function (e: WheelEvent) {
        const box = scrollableAncestor(hitTest(e.clientX, e.clientY));
        if (box) {
          box.scrollTop += e.deltaY;
          box.scrollLeft += e.deltaX;
        } else {
          window.scrollBy(e.deltaX, e.deltaY);
        }
        e.preventDefault();
        if (picker.raf) cancelAnimationFrame(picker.raf);
        picker.raf = requestAnimationFrame(function () {
          // A keyboard highlight survives the scroll; only its box moves.
          if (picker.kb && picker.current && picker.current.isConnected) {
            broadcast('pick.hover', hoverPayload(picker.current, true));
          } else {
            pickAt(e.clientX, e.clientY);
          }
        });
      },
      { passive: false },
    );

    // Leaving the document is not "over nothing": the host keeps the hover
    // badge so the pointer can reach it. pick.leave comes from pickAt only.
    cap.addEventListener('mouseleave', function () {
      if (picker.locked) return;
      picker.current = null;
    });
  }

  function syncCapture(): void {
    if (!picker.cap) return;
    const on = picker.active && !picker.locked;
    picker.cap.style.display = on ? 'block' : 'none';
    picker.cap.style.pointerEvents = on ? 'auto' : 'none';
  }

  // The element under (x, y), ignoring the capture layer itself.
  function hitTest(x: number, y: number): Element | null {
    const cap = picker.cap as HTMLDivElement;
    const prev = cap.style.pointerEvents;
    cap.style.pointerEvents = 'none';
    const el = document.elementFromPoint(x, y);
    cap.style.pointerEvents = prev;
    return el;
  }

  // Nearest scrollable ancestor, so wheel forwarding scrolls the right box.
  function scrollableAncestor(el: Element | null): Element | null {
    let node = el;
    while (node && node !== document.body && node !== document.documentElement) {
      const s = getComputedStyle(node);
      if ((s.overflowY === 'auto' || s.overflowY === 'scroll') && node.scrollHeight > node.clientHeight) return node;
      if ((s.overflowX === 'auto' || s.overflowX === 'scroll') && node.scrollWidth > node.clientWidth) return node;
      node = node.parentElement;
    }
    return null;
  }

  function pickAt(x: number, y: number): void {
    if (!picker.active || picker.locked) return;
    picker.pointer = { x: x, y: y };
    const el = hitTest(x, y);
    if (!el || el === picker.cap || el === document.body || el === document.documentElement) {
      if (picker.current) {
        picker.current = null;
        broadcast('pick.leave', {});
      }
      return;
    }
    if (el !== picker.current) picker.trail = [];
    picker.current = el;
    broadcast('pick.hover', hoverPayload(el));
  }

  function lockOn(el: Element, x: number, y: number): void {
    picker.locked = true;
    picker.kb = null;
    document.documentElement.classList.remove(ACTIVE_CLASS);
    syncCapture();
    broadcast('pick.click', clickPayload(el, x, y));
  }

  // ---- Keyboard walk -------------------------------------------------------
  // Up/down climb to the parent and back to the child, left/right step through
  // siblings; Enter picks, Escape asks the host to leave the mode. Wrappers that
  // draw exactly the same box are skipped, so every press visibly moves the
  // highlight.
  function onPickerKey(e: KeyboardEvent): void {
    if (!picker.active || picker.locked || e.metaKey || e.ctrlKey || e.altKey) return;
    switch (e.key) {
      case 'ArrowUp':
        navigate('parent');
        break;
      case 'ArrowDown':
        navigate('child');
        break;
      case 'ArrowRight':
        navigate('next');
        break;
      case 'ArrowLeft':
        navigate('prev');
        break;
      case 'Enter':
        confirmPick();
        break;
      case 'Escape':
        broadcast('pick.cancel', {});
        break;
      default:
        return;
    }
    e.preventDefault();
    e.stopPropagation();
    e.stopImmediatePropagation();
  }

  function isRoot(el: Element | null): boolean {
    return !el || el === document.body || el === document.documentElement || el === picker.cap;
  }

  function hasBox(el: Element): boolean {
    const r = el.getBoundingClientRect();
    return r.width > 0 && r.height > 0;
  }

  function sameBox(a: Element, b: Element): boolean {
    const ra = a.getBoundingClientRect();
    const rb = b.getBoundingClientRect();
    return (
      Math.abs(ra.left - rb.left) <= SAME_BOX_PX &&
      Math.abs(ra.top - rb.top) <= SAME_BOX_PX &&
      Math.abs(ra.width - rb.width) <= SAME_BOX_PX &&
      Math.abs(ra.height - rb.height) <= SAME_BOX_PX
    );
  }

  // Children that draw a box, looking through box-less wrappers
  // (display: contents) instead of stopping at them.
  function visibleChildren(el: Element, depth?: number): Element[] {
    const out: Element[] = [];
    const level = depth || 0;
    for (let i = 0; i < el.children.length; i++) {
      const c = el.children[i];
      if (c === picker.cap || NON_VISUAL.indexOf(c.tagName.toLowerCase()) !== -1) continue;
      if (hasBox(c)) out.push(c);
      else if (level < 4) out.push.apply(out, visibleChildren(c, level + 1));
    }
    return out;
  }

  function underPointer(list: Element[]): Element {
    const p = picker.pointer;
    if (p) {
      for (let i = 0; i < list.length; i++) {
        const r = list[i].getBoundingClientRect();
        if (p.x >= r.left && p.x <= r.right && p.y >= r.top && p.y <= r.bottom) return list[i];
      }
    }
    return list[0];
  }

  function parentOf(el: Element): Element | null {
    let p = el.parentElement;
    while (p && !isRoot(p) && (!hasBox(p) || sameBox(p, el))) p = p.parentElement;
    return isRoot(p) ? null : p;
  }

  function childOf(el: Element): Element | null {
    while (picker.trail.length) {
      const back = picker.trail.pop() as Element;
      if (back.isConnected && back !== el && el.contains(back)) return back;
    }
    let kids = visibleChildren(el);
    if (!kids.length) return null;
    let pick = underPointer(kids);
    while (sameBox(pick, el)) {
      kids = visibleChildren(pick);
      if (!kids.length) break;
      pick = underPointer(kids);
    }
    return pick;
  }

  function siblingOf(el: Element, step: number): Element | null {
    const parent = el.parentElement;
    if (!parent) return null;
    const list = visibleChildren(parent);
    const i = list.indexOf(el);
    if (i === -1) return null;
    return list[i + step] || null;
  }

  function navigate(dir: unknown): void {
    if (!picker.active || picker.locked || !picker.cap) return;
    let from = picker.current && picker.current.isConnected ? picker.current : null;
    if (!from) {
      // Nothing highlighted yet: the first press only highlights, under the
      // pointer if the page knows it, else at the centre of the viewport.
      const v = viewport();
      const p = picker.pointer;
      let start = p ? hitTest(p.x, p.y) : null;
      if (isRoot(start)) start = hitTest(v.width / 2, v.height / 2);
      if (!isRoot(start)) selectByKeyboard(start as Element);
      return;
    }
    let next: Element | null = null;
    const d = dir as NavDirection;
    if (d === 'parent') {
      next = parentOf(from);
      if (next) picker.trail.push(from);
    } else if (d === 'child') {
      next = childOf(from);
    } else if (d === 'next' || d === 'prev') {
      next = siblingOf(from, d === 'next' ? 1 : -1);
      if (next) picker.trail = [];
    }
    if (next) selectByKeyboard(next);
  }

  function selectByKeyboard(el: Element): void {
    picker.current = el;
    picker.kb = picker.pointer ? { x: picker.pointer.x, y: picker.pointer.y } : { x: -KB_JITTER, y: -KB_JITTER };
    const r = el.getBoundingClientRect();
    const v = viewport();
    if (r.bottom < 0 || r.top > v.height || r.right < 0 || r.left > v.width) {
      try {
        el.scrollIntoView({ block: 'nearest', inline: 'nearest' });
      } catch (e) {
        el.scrollIntoView(false);
      }
    }
    broadcast('pick.hover', hoverPayload(el, true));
  }

  // Picks the highlighted element: at the pointer when it is over it, else at
  // the visible centre of its box.
  function confirmPick(): void {
    if (!picker.active || picker.locked) return;
    const el = picker.current;
    if (!el || !el.isConnected) return;
    const r = el.getBoundingClientRect();
    const p = picker.pointer;
    if (p && p.x >= r.left && p.x <= r.right && p.y >= r.top && p.y <= r.bottom) {
      lockOn(el, p.x, p.y);
      return;
    }
    const v = viewport();
    const x = (Math.max(r.left, 0) + Math.min(r.right, v.width)) / 2;
    const y = (Math.max(r.top, 0) + Math.min(r.bottom, v.height)) / 2;
    lockOn(el, x, y);
  }

  function cssEscape(s: string): string {
    return window.CSS && typeof CSS.escape === 'function' ? CSS.escape(s) : String(s).replace(/[^a-zA-Z0-9_-]/g, '\\$&');
  }

  function selectorFor(el: Element): string {
    if (el.id) return '#' + cssEscape(el.id);
    const parts: string[] = [];
    let node: Element | null = el;
    while (node && node !== document.body && node.parentElement !== null) {
      if (node.id) {
        parts.unshift('#' + cssEscape(node.id));
        break;
      }
      let seg = node.tagName.toLowerCase();
      const parent: Element = node.parentElement;
      const same: Element[] = [];
      for (let i = 0; i < parent.children.length; i++) {
        if (parent.children[i].tagName === node.tagName) same.push(parent.children[i]);
      }
      if (same.length > 1) seg += ':nth-of-type(' + (same.indexOf(node) + 1) + ')';
      parts.unshift(seg);
      node = parent;
    }
    return parts.join(' > ');
  }

  function clip(s: string | null | undefined, max: number): string {
    s = s || '';
    return s.length > max ? s.slice(0, max) : s;
  }

  function elementMeta(el: Element): { elementType: ElementType; src: string; href: string; alt: string } {
    const tag = el.tagName.toLowerCase();
    const meta: { elementType: ElementType; src: string; href: string; alt: string } = { elementType: 'text', src: '', href: '', alt: '' };
    const any = el as Element & { src?: string; alt?: string; href?: string };
    if (tag === 'img') {
      meta.elementType = 'image';
      meta.src = any.src || '';
      meta.alt = any.alt || '';
    } else if (tag === 'svg' || el.closest('svg')) {
      meta.elementType = 'icon';
    } else if (tag === 'a') {
      meta.elementType = 'link';
      meta.href = any.href || '';
    } else if (tag === 'button' || tag === 'input' || tag === 'select' || tag === 'textarea') {
      meta.elementType = 'interactive';
    } else if (tag === 'video' || tag === 'audio') {
      meta.elementType = 'media';
      meta.src = any.src || '';
    } else if (/^h[1-6]$/.test(tag)) {
      meta.elementType = 'heading';
    }
    return meta;
  }

  // The element's own tag with a short text sample, never its subtree.
  function outerSnippet(el: Element): string {
    const clone = el.cloneNode(false) as Element;
    const inner = (el.textContent || '').trim().slice(0, SNIPPET_TEXT_MAX);
    if (inner) clone.textContent = inner;
    const html = clone.outerHTML || '';
    return html.length > SNIPPET_MAX ? html.slice(0, SNIPPET_MAX - 1) + '…' : html;
  }

  function hoverPayload(el: Element, keyboard?: boolean): HoverPayload {
    const r = el.getBoundingClientRect();
    const s = scrollOffset();
    const v = viewport();
    const data: HoverPayload = {
      selector: selectorFor(el),
      tag: el.tagName.toLowerCase(),
      text: clip((el.textContent || '').trim(), TEXT_MAX),
      rect: { top: r.top, left: r.left, width: r.width, height: r.height },
      viewport: v,
      scrollX: s.x,
      scrollY: s.y,
      clientX: picker.pointer ? picker.pointer.x : undefined,
      clientY: picker.pointer ? picker.pointer.y : undefined,
    };
    const component = componentName(el);
    if (component) data.component = component;
    else {
      const hint = idOrClass(el);
      if (hint) data.hint = hint;
    }
    const radius = cornerRadii(el, r);
    if (radius) data.radius = radius;
    if (keyboard) {
      // The badge follows the box, not a pointer that may be elsewhere.
      data.clientX = Math.min(Math.max(r.left, 0), v.width);
      data.clientY = Math.min(Math.max(r.top, 0), v.height);
      data.keyboard = true;
    }
    return data;
  }

  // ---- Highlight details -----------------------------------------------------
  // Names only, read from what a dev build already hangs on the element:
  // React's fiber (__reactFiber$…) or Vue's __vueParentComponent. A name must
  // look like a component (capitalised identifier), which also drops the
  // one-letter names of minified builds.
  function isComponentName(n: unknown): n is string {
    if (typeof n !== 'string' || n.length < 2 || n.length > NAME_MAX) return false;
    const c = n.charCodeAt(0);
    if (c < 65 || c > 90) return false;
    for (let i = 1; i < n.length; i++) {
      const ch = n.charCodeAt(i);
      const ok = (ch >= 48 && ch <= 57) || (ch >= 65 && ch <= 90) || (ch >= 97 && ch <= 122) || ch === 95 || ch === 36 || ch === 46;
      if (!ok) return false;
    }
    return true;
  }

  function typeName(t: unknown, depth: number): string {
    if (!t || depth > 3) return '';
    let n: unknown = '';
    if (typeof t === 'function') {
      const f = t as { displayName?: unknown; name?: unknown };
      n = f.displayName || f.name;
    } else if (typeof t === 'object') {
      // memo / forwardRef wrappers
      const o = t as { displayName?: unknown; render?: unknown; type?: unknown };
      n = o.displayName || typeName(o.render, depth + 1) || typeName(o.type, depth + 1);
    }
    return isComponentName(n) ? n : '';
  }

  function componentName(el: Element): string {
    try {
      const bag = el as unknown as Record<string, unknown>;
      const keys = Object.keys(el);
      for (let i = 0; i < keys.length; i++) {
        const k = keys[i];
        if (k.indexOf('__reactFiber$') !== 0 && k.indexOf('__reactInternalInstance$') !== 0) continue;
        let fiber = bag[k] as { type?: unknown; return?: unknown } | null;
        for (let hops = 0; fiber && hops < 40; hops++) {
          const n = typeName(fiber.type, 0);
          if (n) return n;
          fiber = fiber.return as { type?: unknown; return?: unknown } | null;
        }
      }
      const vue = bag.__vueParentComponent as { type?: { name?: unknown; __name?: unknown } } | undefined;
      if (vue && vue.type) {
        const n = vue.type.name || vue.type.__name;
        if (isComponentName(n)) return n;
      }
    } catch (e) {
      // Exotic page objects: no name.
    }
    return '';
  }

  function idOrClass(el: Element): string {
    if (el.id) return clip('#' + el.id, NAME_MAX);
    const cls = el.classList && el.classList.length ? el.classList[0] : '';
    return cls ? clip('.' + cls, NAME_MAX) : '';
  }

  function cornerRadii(el: Element, r: DOMRect): [number, number, number, number] | undefined {
    let s: CSSStyleDeclaration;
    try {
      s = getComputedStyle(el);
    } catch (e) {
      return undefined;
    }
    const side = Math.min(r.width, r.height);
    const px = function (raw: string | undefined): number {
      const v = raw || '';
      const n = parseFloat(v) || 0;
      const out = v.indexOf('%') !== -1 ? (n * side) / 100 : n;
      return Math.max(0, Math.min(Math.round(out), Math.ceil(side / 2)));
    };
    const radii: [number, number, number, number] = [
      px(s.borderTopLeftRadius),
      px(s.borderTopRightRadius),
      px(s.borderBottomRightRadius),
      px(s.borderBottomLeftRadius),
    ];
    return radii[0] || radii[1] || radii[2] || radii[3] ? radii : undefined;
  }

  function clickPayload(el: Element, x: number, y: number): ClickPayload {
    // Filled in the protocol's key order: hover fields, snippet, type, the
    // optional attributes, then the click point.
    const data = hoverPayload(el) as ClickPayload;
    const meta = elementMeta(el);
    data.outerSnippet = outerSnippet(el);
    data.elementType = meta.elementType;
    if (meta.src) data.src = clip(meta.src, ATTR_MAX);
    if (meta.href) data.href = clip(meta.href, ATTR_MAX);
    if (meta.alt) data.alt = clip(meta.alt, SNIPPET_MAX);
    data.clickX = x;
    data.clickY = y;
    return data;
  }
}

if (!window.__naokiAgent) install();
