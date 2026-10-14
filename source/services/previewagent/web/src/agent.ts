/*
 * Naoki preview agent.
 *
 * The environment proxy injects it into the HTML documents of a preview session
 * that opted in with tools=1:
 *   <script src="/_naoki/agent.js?v=..." data-naoki-agent defer></script>
 * It owns the complete pencil UI in both a cross-origin iframe and a standalone
 * tab. The host only contributes optional capabilities and receives calls.
 * Messages: protocol.ts. Contract: lapiz-v3-contrato.md.
 *
 * Security rules (do not relax them):
 *   - Silent until a valid hello. A window message is handled only when
 *     event.source === window.parent and event.origin is in ALLOWED_ORIGINS.
 *     The hello pins that origin: later messages must come from it, and every
 *     message the agent posts names it as targetOrigin, never a wildcard.
 *   - No dynamic code evaluation, no string timers, no cookie access, and no
 *     storage except sessionStorage key __naoki_toolbar for the pencil
 *     toolbar position. No full HTML: text <= TEXT_MAX chars, outer snippet <=
 *     SNIPPET_MAX chars. No dependencies.
 *   - UI is built with createElement/createElementNS and textContent in one
 *     closed shadow root. Remote avatars must use https and fall back to a
 *     locally rendered identicon.
 *   - Electron transport: the app calls window.__naokiAgent.receive(msg) via
 *     executeJavaScript and reads console lines CONSOLE_PREFIX + JSON.
 *     That channel is also closed until it receives a hello of its own.
 *
 * The proxy fills the two placeholders below when it serves the bundle
 * (previewagent.New): __NAOKI_ALLOWED_ORIGINS__ becomes a JSON array literal,
 * __NAOKI_AGENT_VERSION__ the content hash of the rendered script.
 */
import {
  ACCOUNT_ID_MAX,
  ATTR_MAX,
  AUTHOR_MAX,
  AVATAR_URL_MAX,
  CONSOLE_PREFIX,
  ID_MAX,
  NAME_MAX,
  PINS_MAX,
  PREVIEW_MAX,
  PROTOCOL_VERSION,
  ROUTES_MAX,
  SNIPPET_MAX,
  SNIPPET_TEXT_MAX,
  SELECTOR_MAX,
  TEXT_MAX,
  type AgentPayloads,
  type AgentType,
  type Capability,
  type ClickPayload,
  type ElementType,
  type Envelope,
  type HoverPayload,
  type Tool,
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
const ACTIVE_CLASS = '__naoki-picker-active';
const UI_HOST_ID = '__naoki-pencil';
const DOC_HOST_ID = '__naoki-pencil-doc';
// Overrides for the document-anchored host: it scrolls with the page.
const DOC_CSS = ':host{position:absolute;inset:auto;left:0;top:0;width:0;height:0;overflow:visible;z-index:2147483645}.pin,.highlight,.tip{position:absolute}';
const TOOLBAR_KEY = '__naoki_toolbar';
const COMMENT_COLOR = '#4EA7FC';
const DESIGN_COLOR = '#00A651';
const FEATURES: ['pencil', 'tools.remote'] = ['pencil', 'tools.remote'];
const CURSOR_SVG =
  '<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24">' +
  '<path d="M12 5v14M5 12h14" stroke="#000" stroke-width="3" stroke-linecap="round"/>' +
  '<path d="M12 5v14M5 12h14" stroke="#fff" stroke-width="1.5" stroke-linecap="round"/></svg>';
// Mouse movement under this many px does not take a keyboard highlight back.
const KB_JITTER = 4;
// Pointer travel (px) before a press on the toolbar becomes a drag.
const DRAG_THRESHOLD = 4;
// How often the hosts may be re-attached after a page removes them.
const REMOUNT_BUDGET = 20;
const REMOUNT_WINDOW_MS = 10000;
// Speech bubble (circle r8 at 12.5,10.5) with its tail at the lower right.
const BUBBLE_PATH = 'M4.5 10.5A8 8 0 1 1 19.56 14.26L21 20.5L16.5 17.43A8 8 0 0 1 4.5 10.5Z';
// The same bubble left open at the lower left, where the comments toggle
// draws its eye: one stroke with a real gap, no mask.
const BUBBLE_OPEN_PATH = 'M4.53 9.85A8 8 0 1 1 19.56 14.26L21 20.5L16.5 17.43A8 8 0 0 1 14.36 18.28';
// Fold / unfold tween length (ms).
const FOLD_MS = 260;
// Boxes within this many px count as the same box when walking the tree.
const SAME_BOX_PX = 2;
const NON_VISUAL = ['script', 'style', 'link', 'meta', 'noscript', 'template', 'head', 'title', 'base'];
const CURSOR = 'url("data:image/svg+xml,' + encodeURIComponent(CURSOR_SVG) + '") 12 12, crosshair';

interface PinAuthor {
  accountId: string;
  name: string;
  avatarUrl?: string;
}

interface PinMessage {
  id: string;
  text: string;
  createdAt: string;
  author: PinAuthor;
}

interface Pin {
  id: string;
  route: string;
  endpoint: string | null;
  selector: string;
  label: string;
  anchorX: number;
  anchorY: number;
  pageX: number;
  pageY: number;
  resolved: boolean;
  createdAt: string;
  messages: PinMessage[];
}

interface PinView {
  id: string;
  selector: string;
  offsetX: number;
  offsetY: number;
  pageX: number;
  pageY: number;
  author: string;
  accountId: string;
  avatarUrl?: string;
  preview: string;
  count: number;
  resolved: boolean;
  createdAt: string;
}

const UI_CSS = `
:host{all:initial;position:fixed;inset:0;z-index:2147483646;pointer-events:none;color:#1a1a1a;font-family:Inter,ui-sans-serif,system-ui,-apple-system,BlinkMacSystemFont,"Segoe UI",sans-serif;font-size:13px;line-height:1.35}
*,*:before,*:after{box-sizing:border-box}
.layer{position:fixed;inset:0;pointer-events:none}
.capture{display:none;position:fixed;inset:0;z-index:10;background:transparent;pointer-events:auto}
.highlight{display:none;position:fixed;z-index:10;pointer-events:none;outline-style:solid;outline-width:1.5px;transition:opacity .1s}
.tip{display:none;position:fixed;z-index:11;height:28px;max-width:300px;padding:0 10px;align-items:center;white-space:nowrap;border-radius:8px;background:#fff;box-shadow:0 2px 10px rgb(0 0 0/.16);font-size:12px;line-height:28px;letter-spacing:-.01em;color:#1a1a1a;pointer-events:none}
.tip-strong{font-weight:600;overflow:hidden;text-overflow:ellipsis}.tip-soft{color:#8a8a8a;flex:none}.caret{position:absolute;width:8px;height:8px;background:#fff;transform:rotate(45deg)}
.pin{all:unset;position:fixed;z-index:20;width:24px;height:24px;transform:translate(-50%,-50%);border:2px solid #fff;border-radius:50%;box-shadow:0 2px 7px rgb(0 0 0/.32);cursor:pointer;pointer-events:auto}.pin.active{box-shadow:0 0 0 3px ${COMMENT_COLOR},0 2px 7px rgb(0 0 0/.32)}
.avatar{display:block;width:100%;height:100%;border-radius:50%;overflow:hidden;background:#e3e1dc}.avatar img,.avatar svg{display:block;width:100%;height:100%}
.hover-card{display:none;position:absolute;left:18px;top:18px;width:230px;padding:10px;border:1px solid #e6e6e6;border-radius:10px;background:#fff;box-shadow:0 6px 24px rgb(0 0 0/.18);color:#1a1a1a;text-align:left;cursor:default}.hover-card.open{display:block}
.hover-head{display:flex;align-items:center;gap:8px}.hover-head .avatar{width:28px;height:28px;flex:none}.hover-who{min-width:0}.author{display:block;font-weight:650;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}.time{display:block;font-size:11px;color:#777}.preview{display:-webkit-box;margin-top:8px;overflow:hidden;-webkit-box-orient:vertical;-webkit-line-clamp:2;white-space:normal;color:#333}.replies{display:block;margin-top:6px;font-size:11px;color:#68707a}
.toolbar{position:fixed;z-index:40;display:flex;align-items:center;gap:0;justify-content:center;padding:4px;border:1px solid rgb(0 0 0/.08);border-radius:14px;background:#fff;box-shadow:0 1px 2px rgb(0 0 0/.06),0 6px 20px rgb(0 0 0/.08);pointer-events:auto;user-select:none;-webkit-user-select:none;touch-action:none;transition:left .22s cubic-bezier(.2,.8,.2,1),top .22s cubic-bezier(.2,.8,.2,1),opacity .14s ease}.toolbar.dragging{transition:opacity .14s ease;cursor:grabbing}.toolbar.tweening{transition:none}.toolbar-main.clip{overflow:hidden;flex-shrink:0;white-space:nowrap}.toolbar.reflow{opacity:0}.toolbar.vertical,.toolbar.vertical .toolbar-main{flex-direction:column}.toolbar-main{display:flex;align-items:center;gap:2px;margin-right:2px}.toolbar.vertical .toolbar-main{margin-right:0;margin-bottom:2px}.toolbar.collapsed .toolbar-main{display:none}.control{all:unset;padding:7px 10px;border-radius:8px;background:#f1f3f5;color:#202124;font-family:inherit;font-size:12px;font-weight:600;line-height:1.2;cursor:pointer}.control:hover{background:#e8ebee}.icon-control,.fold{all:unset;position:relative;width:30px;height:30px;border-radius:9px;color:#3f3f46;cursor:pointer;display:grid;place-items:center;transition:background .12s,color .12s}.icon-control:hover,.fold:hover{background:rgb(0 0 0/.05)}.icon-control.navigate.on{background:rgb(0 0 0/.06);color:#18181b}.icon-control.comment.on{background:rgb(78 167 252/.16);color:${COMMENT_COLOR}}.icon-control.design.on{background:rgb(0 166 81/.14);color:${DESIGN_COLOR}}.icon-control svg{width:18px;height:18px}.fold svg{width:16px;height:16px;transition:transform .26s cubic-bezier(.65,0,.35,1)}.toolbar.folded .fold svg{transform:rotate(180deg)}.toolbar.vertical .fold svg{transform:rotate(-90deg)}.toolbar.vertical.right .fold svg{transform:rotate(90deg)}.toolbar.vertical.folded .fold svg{transform:rotate(90deg)}.toolbar.vertical.right.folded .fold svg{transform:rotate(-90deg)}.divider{width:1px;height:16px;margin:0 3px;background:rgb(0 0 0/.08)}.toolbar.vertical .divider{width:16px;height:1px;margin:3px 0}.icon-control:after,.fold:after{content:attr(data-tooltip);position:absolute;left:50%;bottom:calc(100% + 10px);transform:translate(-50%,2px);padding:4px 7px;border-radius:6px;background:#18181b;color:#fff;font:500 11px/1.2 Inter,ui-sans-serif,system-ui;white-space:nowrap;opacity:0;visibility:hidden;transition:opacity .12s,transform .12s,visibility .12s;pointer-events:none}.icon-control:hover:after,.fold:hover:after{opacity:1;visibility:visible;transform:translate(-50%,0);transition-delay:.35s}.toolbar.top .icon-control:after,.toolbar.top .fold:after{bottom:auto;top:calc(100% + 10px)}.toolbar.vertical .icon-control:after,.toolbar.vertical .fold:after{bottom:auto;top:50%;left:calc(100% + 10px);transform:translate(2px,-50%)}.toolbar.vertical .icon-control:hover:after,.toolbar.vertical .fold:hover:after{transform:translate(0,-50%)}.toolbar.vertical.right .icon-control:after,.toolbar.vertical.right .fold:after{left:auto;right:calc(100% + 10px)}.toolbar.dragging .icon-control:after,.toolbar.dragging .fold:after{display:none}
.panel{position:fixed;z-index:40;width:min(330px,calc(100vw - 16px));padding:12px;border:1px solid #dedede;border-radius:12px;background:#fff;box-shadow:0 10px 34px rgb(0 0 0/.22);pointer-events:auto;color:#1a1a1a}.panel textarea{all:unset;display:block;box-sizing:border-box;width:100%;min-height:76px;padding:9px;border:1px solid #d8dadd;border-radius:8px;background:#fff;color:#1a1a1a;font-family:inherit;font-size:13px;line-height:1.4;white-space:pre-wrap}.actions{display:flex;align-items:center;justify-content:flex-end;gap:7px;margin-top:8px}.primary{background:${COMMENT_COLOR};color:#fff}.primary.design{background:${DESIGN_COLOR}}.thread{max-height:min(430px,70vh);overflow:auto}.message{display:grid;grid-template-columns:28px 1fr;gap:8px;padding:8px 0;border-bottom:1px solid #eee}.message .avatar{width:28px;height:28px}.message-text{margin-top:3px;white-space:pre-wrap;overflow-wrap:anywhere}.thread-title{margin:0 0 4px;font-size:13px;font-weight:700}.status{margin-right:auto;color:#68707a;font-size:12px}.spinner{display:inline-block;width:12px;height:12px;margin-right:5px;border:2px solid currentColor;border-right-color:transparent;border-radius:50%;animation:spin .7s linear infinite;vertical-align:-2px}.error{margin-top:6px;color:#a52620;font-size:12px}@keyframes spin{to{transform:rotate(360deg)}}
`;

function install(): void {
  const host = document.createElement('div');
  host.id = UI_HOST_ID;
  const shadow = host.attachShadow({ mode: 'closed' });
  const style = document.createElement('style');
  style.textContent = UI_CSS;
  const layer = document.createElement('div');
  layer.className = 'layer';
  shadow.appendChild(style);
  shadow.appendChild(layer);
  document.documentElement.appendChild(host);

  // Pins and the highlight live in a second host anchored to the document
  // (absolute at 0,0 of <html>), so they move with the page's own scroll on
  // the compositor instead of being repositioned after each scroll event.
  const docHost = document.createElement('div');
  docHost.id = DOC_HOST_ID;
  const docShadow = docHost.attachShadow({ mode: 'closed' });
  const docStyle = document.createElement('style');
  docStyle.textContent = UI_CSS + DOC_CSS;
  docShadow.appendChild(docStyle);
  document.documentElement.appendChild(docHost);

  // Frameworks that hydrate the whole document (Next.js App Router renders
  // <html> itself) delete children of <html> they did not render, our hosts
  // included. Put them back whenever that happens; a budget stops a page
  // that keeps removing them from turning this into a loop.
  let remounts = 0;
  let remountWindowStart = Date.now();
  function ensureHosts(): void {
    if (host.isConnected && docHost.isConnected) return;
    const now = Date.now();
    if (now - remountWindowStart > REMOUNT_WINDOW_MS) {
      remountWindowStart = now;
      remounts = 0;
    }
    if (++remounts > REMOUNT_BUDGET) return;
    const root = document.documentElement;
    if (!host.isConnected) root.appendChild(host);
    if (!docHost.isConnected) root.appendChild(docHost);
    scheduleScroll();
  }
  if (typeof MutationObserver !== 'undefined') {
    new MutationObserver(ensureHosts).observe(document.documentElement, { childList: true });
  }
  document.addEventListener('DOMContentLoaded', ensureHosts);
  window.addEventListener('load', ensureHosts);

  function node<K extends keyof HTMLElementTagNameMap>(tag: K, className?: string, textValue?: string): HTMLElementTagNameMap[K] {
    const el = document.createElement(tag);
    if (className) el.className = className;
    if (textValue !== undefined) el.textContent = textValue;
    return el;
  }
  const highlight = node('div', 'highlight');
  const tooltip = node('div', 'tip');
  const caret = node('span', 'caret');
  const tipStrong = node('span', 'tip-strong');
  const tipSoft = node('span', 'tip-soft');
  tooltip.appendChild(caret);
  tooltip.appendChild(tipStrong);
  tooltip.appendChild(tipSoft);
  const pinsLayer = node('div');
  docShadow.appendChild(highlight);
  docShadow.appendChild(tooltip);
  docShadow.appendChild(pinsLayer);
  // Pins on position:fixed elements stay in the viewport host: they do not
  // move with the document, so anchoring them there would make them trail.
  const fixedPinsLayer = node('div');
  layer.appendChild(fixedPinsLayer);
  // ---- Transports ----------------------------------------------------------
  // postOrigin: the allowed parent origin that said hello over postMessage.
  // consoleOpen: the Electron channel said hello through receive().
  let postOrigin: string | null = null;
  let consoleOpen = false;
  let started = false;
  let embedded = false;
  let capabilities: Capability[] = [];
  let requestSequence = 0;
  const pending = new Map<string, { resolve: (value: unknown) => void; reject: (error: Error) => void; timer: number }>();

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

  function requestHost<T extends 'pin.resolveAi' | 'design.submit'>(type: T, payload: AgentPayloads[T]): Promise<unknown> {
    const channel: Channel | null = postOrigin !== null ? 'post' : consoleOpen ? 'console' : null;
    if (!channel) return Promise.reject(new Error('The host is not available.'));
    const id = 'pencil-' + Date.now().toString(36) + '-' + (++requestSequence).toString(36);
    return new Promise(function (resolve, reject) {
      const timer = window.setTimeout(function () {
        pending.delete(id);
        reject(new Error('The request timed out.'));
      }, 15000);
      pending.set(id, { resolve: resolve, reject: reject, timer: timer });
      sendTo(channel, envelope(type, payload, id));
    });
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
        capabilities = parseCapabilities(p.capabilities);
        setEmbedded(p.embedded === true);
        start();
        enablePencil();
        lastRoute = currentRoute();
        sendTo(channel, envelope('ready', { version: VERSION, route: lastRoute, features: FEATURES }, msg.id));
        sendTo(channel, envelope('tools.changed', { tool: activeTool() }));
        sendTo(channel, envelope('pins.visibility', { visible: pencil.showPins }));
        void fetchPins(false);
        scheduleScroll();
        return;
      case 'tools.set': {
        const tool = parseTool(p.tool);
        if (!tool) {
          reply(channel, msg.id, false, undefined, 'invalid tool');
          return;
        }
        if (tool === 'design' && !hasCapability('design')) {
          reply(channel, msg.id, false, undefined, 'design not allowed');
          return;
        }
        activateTool(tool);
        break;
      }
      case 'pins.set':
        if (typeof p.visible !== 'boolean') {
          reply(channel, msg.id, false, undefined, 'visible required');
          return;
        }
        setPinsVisible(p.visible);
        break;
      case 'pins.refresh':
        void fetchPins(false);
        break;
      case 'pin.focus':
        if (validString(p.id, ID_MAX)) focusPin(p.id);
        break;
      case 'reply': {
        const id = typeof p.id === 'string' ? p.id : msg.id;
        const waiting = id ? pending.get(id) : undefined;
        if (!waiting) return;
        window.clearTimeout(waiting.timer);
        pending.delete(id as string);
        if (p.ok === true) waiting.resolve(p.result);
        else waiting.reject(new Error(typeof p.error === 'string' && p.error ? p.error : 'The request failed.'));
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

  function parseCapabilities(value: unknown): Capability[] {
    if (!Array.isArray(value)) return [];
    const out: Capability[] = [];
    for (let i = 0; i < value.length; i++) {
      if ((value[i] === 'ai.resolve' || value[i] === 'design') && out.indexOf(value[i] as Capability) === -1) out.push(value[i] as Capability);
    }
    return out;
  }

  function parseTool(value: unknown): Tool | null {
    return value === 'navigate' || value === 'comment' || value === 'design' ? value : null;
  }

  function hasCapability(value: Capability): boolean {
    return capabilities.indexOf(value) !== -1;
  }

  function start(): void {
    if (started) return;
    started = true;
    window.addEventListener('scroll', scheduleScroll, true);
    window.addEventListener('resize', scheduleScroll, true);
    window.addEventListener('resize', function () { applyEdge(pencil.edge); });
    window.addEventListener('keydown', onForwardKey, true);
    window.addEventListener('keydown', onPencilKey, true);
    startLayoutObservers();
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

  // ---- Layout --------------------------------------------------------------
  let scrollRaf = 0;

  function scheduleScroll(): void {
    if (!scrollRaf) scrollRaf = requestAnimationFrame(reportScroll);
  }

  function reportScroll(): void {
    scrollRaf = 0;
    positionPins();
    positionToolbar();
    if (picker.active && picker.current && picker.current.isConnected) drawHighlight(hoverPayload(picker.current, !!picker.kb));
  }

  // ---- In-page pin rendering ----------------------------------------------
  let renderedPins: PinView[] = [];
  let activePinId: string | null = null;
  let pinButtons: HTMLButtonElement[] = [];
  let layoutObserver: MutationObserver | null = null;
  let resizeObserver: ResizeObserver | null = null;

  function finiteNumber(v: unknown): v is number {
    return typeof v === 'number' && isFinite(v);
  }

  function validString(v: unknown, max: number, allowEmpty?: boolean): v is string {
    return typeof v === 'string' && v.length <= max && (allowEmpty === true || v.length > 0);
  }

  function safeAvatarUrl(v: unknown): string | undefined {
    if (!validString(v, AVATAR_URL_MAX)) return undefined;
    try {
      const u = new URL(v);
      return u.protocol === 'https:' ? u.href : undefined;
    } catch (e) {
      return undefined;
    }
  }

  function parsePinView(v: unknown): PinView | null {
    if (!v || typeof v !== 'object' || Array.isArray(v)) return null;
    const p = v as Record<string, unknown>;
    if (
      !validString(p.id, ID_MAX) ||
      !validString(p.selector, SELECTOR_MAX) ||
      !finiteNumber(p.offsetX) ||
      !finiteNumber(p.offsetY) ||
      !finiteNumber(p.pageX) ||
      !finiteNumber(p.pageY) ||
      !validString(p.author, AUTHOR_MAX, true) ||
      !validString(p.accountId, ACCOUNT_ID_MAX, true) ||
      !validString(p.preview, PREVIEW_MAX, true) ||
      !finiteNumber(p.count) ||
      p.count < 0 ||
      Math.floor(p.count) !== p.count ||
      typeof p.resolved !== 'boolean' ||
      !validString(p.createdAt, ATTR_MAX) ||
      !isFinite(Date.parse(p.createdAt))
    ) return null;
    const out: PinView = {
      id: p.id,
      selector: p.selector,
      offsetX: p.offsetX,
      offsetY: p.offsetY,
      pageX: p.pageX,
      pageY: p.pageY,
      author: p.author,
      accountId: p.accountId,
      preview: p.preview,
      count: p.count,
      resolved: p.resolved,
      createdAt: p.createdAt,
    };
    const avatarUrl = safeAvatarUrl(p.avatarUrl);
    if (avatarUrl) out.avatarUrl = avatarUrl;
    return out;
  }

  function setRenderedPins(list: unknown, active: unknown): void {
    if (!Array.isArray(list)) return;
    const next: PinView[] = [];
    for (let i = 0; i < list.length && next.length < PINS_MAX; i++) {
      const pin = parsePinView(list[i]);
      if (pin) next.push(pin);
    }
    renderedPins = next;
    activePinId = active === null || active === undefined ? null : validString(active, ID_MAX) ? active : null;
    drawPins();
    observePinAnchors();
    scheduleScroll();
  }

  function removePinButtons(): void {
    for (let i = 0; i < pinButtons.length; i++) pinButtons[i].remove();
    pinButtons = [];
  }

  function drawPins(): void {
    removePinButtons();
    for (let i = 0; i < renderedPins.length; i++) {
      const pin = renderedPins[i];
      const button = node('button', 'pin' + (pin.id === activePinId ? ' active' : ''));
      button.type = 'button';
      button.setAttribute('data-pin-id', pin.id);
      button.setAttribute('aria-label', pin.author + ': ' + pin.preview);
      button.style.opacity = pin.resolved ? '0.45' : '1';
      button.appendChild(createAvatar(pin.accountId, pin.avatarUrl));
      const card = createHoverCard(pin);
      button.appendChild(card);
      let openTimer = 0;
      let closeTimer = 0;
      const openCard = function (): void {
        window.clearTimeout(closeTimer);
        openTimer = window.setTimeout(function () { card.classList.add('open'); }, 120);
      };
      const closeCard = function (): void {
        window.clearTimeout(openTimer);
        closeTimer = window.setTimeout(function () { card.classList.remove('open'); }, 200);
      };
      button.addEventListener('mouseenter', openCard);
      button.addEventListener('mouseleave', closeCard);
      button.addEventListener('focus', openCard);
      button.addEventListener('blur', closeCard);
      card.addEventListener('mouseenter', openCard);
      card.addEventListener('mouseleave', closeCard);
      button.addEventListener('click', function (e: MouseEvent) {
        e.preventDefault();
        // The thread replaces the preview card.
        window.clearTimeout(openTimer);
        card.classList.remove('open');
        e.stopPropagation();
        const r = button.getBoundingClientRect();
        const x = r.left + r.width / 2;
        const y = r.top + r.height / 2;
        openThread(pin.id, x, y);
      });
      pinsLayer.appendChild(button);
      pinButtons.push(button);
    }
    positionPins();
  }

  function pinPoint(pin: PinView): { x: number; y: number; el: Element | null } {
    try {
      const el = document.querySelector(pin.selector);
      if (el && el !== host && el !== docHost) {
        const r = el.getBoundingClientRect();
        return {
          x: r.left + Math.min(Math.max(pin.offsetX, 0), Math.max(r.width, 0)),
          y: r.top + Math.min(Math.max(pin.offsetY, 0), Math.max(r.height, 0)),
          el: el,
        };
      }
    } catch (e) {
      // Invalid selectors were already bounded; the document fallback wins.
    }
    const s = scrollOffset();
    return { x: pin.pageX - s.x, y: pin.pageY - s.y, el: null };
  }

  // Walks the anchor's ancestors once: is it inside a position:fixed box, and
  // is the point (viewport px) inside every clipping ancestor (overflow other
  // than visible)? A pin whose spot is scrolled out of its box is hidden
  // rather than drawn over whatever is outside the box.
  function pinPlacement(el: Element | null, x: number, y: number): { fixed: boolean; visible: boolean } {
    let fixed = false;
    let visible = true;
    for (let a: Element | null = el; a && a !== document.documentElement; a = a.parentElement) {
      let st: CSSStyleDeclaration;
      try {
        st = getComputedStyle(a);
      } catch (e) {
        break;
      }
      if (st.position === 'fixed') fixed = true;
      if (a !== el && visible && (st.overflowX !== 'visible' || st.overflowY !== 'visible')) {
        const r = a.getBoundingClientRect();
        if (x < r.left || x > r.right || y < r.top || y > r.bottom) visible = false;
      }
    }
    return { fixed: fixed, visible: visible };
  }

  function positionPins(): void {
    for (let i = 0; i < renderedPins.length && i < pinButtons.length; i++) {
      const p = pinPoint(renderedPins[i]);
      const place = pinPlacement(p.el, p.x, p.y);
      const button = pinButtons[i];
      button.style.visibility = place.visible ? '' : 'hidden';
      if (place.fixed) {
        if (button.parentNode !== fixedPinsLayer) fixedPinsLayer.appendChild(button);
        button.style.left = p.x + 'px';
        button.style.top = p.y + 'px';
      } else {
        if (button.parentNode !== pinsLayer) pinsLayer.appendChild(button);
        const so = scrollOffset();
        button.style.left = p.x + so.x + 'px';
        button.style.top = p.y + so.y + 'px';
      }
    }
    positionPencilPanels();
  }

  function createHoverCard(pin: PinView): HTMLSpanElement {
    const card = node('span', 'hover-card');
    const headRow = node('span', 'hover-head');
    headRow.appendChild(createAvatar(pin.accountId, pin.avatarUrl));
    const who = node('span', 'hover-who');
    who.appendChild(node('span', 'author', pin.author));
    who.appendChild(node('span', 'time', relativeTime(pin.createdAt)));
    headRow.appendChild(who);
    card.appendChild(headRow);
    card.appendChild(node('span', 'preview', pin.preview));
    if (pin.count > 1) card.appendChild(node('span', 'replies', pin.count - 1 + ' respuestas'));
    return card;
  }

  function relativeTime(iso: string): string {
    const seconds = Math.max(0, Math.floor((Date.now() - Date.parse(iso)) / 1000));
    if (seconds < 45) return 'now';
    const minutes = Math.floor(seconds / 60);
    if (minutes < 60) return minutes + ' min ago';
    const hours = Math.floor(minutes / 60);
    if (hours < 24) return hours + ' h ago';
    return Math.floor(hours / 24) + ' d ago';
  }

  function hashSeed(seed: string): number {
    let h1 = 0xdeadbeef;
    let h2 = 0x41c6ce57;
    for (let i = 0; i < seed.length; i++) {
      const ch = seed.charCodeAt(i);
      h1 = Math.imul(h1 ^ ch, 2654435761);
      h2 = Math.imul(h2 ^ ch, 1597334677);
    }
    h1 = Math.imul(h1 ^ (h1 >>> 16), 2246822507) ^ Math.imul(h2 ^ (h2 >>> 13), 3266489909);
    h2 = Math.imul(h2 ^ (h2 >>> 16), 2246822507) ^ Math.imul(h1 ^ (h1 >>> 13), 3266489909);
    return 4294967296 * (2097151 & h2) + (h1 >>> 0);
  }

  const IDENTICON_COLORS = [
    ['#CFDFF4', '#3C567B'], ['#D4EAE3', '#3A6B5F'], ['#E2D4F4', '#55458A'], ['#F8DDCB', '#8E502D'], ['#F2E7C8', '#726336'],
    ['#F5D0DE', '#884156'], ['#CCE9F2', '#306477'], ['#E7EBCF', '#596739'], ['#E3E1DC', '#58524B'], ['#D1D4F6', '#3D448D'],
  ];

  function createIdenticon(seed: string): SVGSVGElement {
    const ns = 'http://www.w3.org/2000/svg';
    const svg = document.createElementNS(ns, 'svg');
    const hash = hashSeed(seed || '?');
    const bits = hash % Math.pow(2, 15);
    const colors = IDENTICON_COLORS[Math.floor(hash / Math.pow(2, 15)) % IDENTICON_COLORS.length];
    svg.setAttribute('viewBox', '0 0 8 8');
    svg.setAttribute('aria-hidden', 'true');
    svg.setAttribute('shape-rendering', 'crispEdges');
    const bg = document.createElementNS(ns, 'circle');
    bg.setAttribute('cx', '4');
    bg.setAttribute('cy', '4');
    bg.setAttribute('r', '4');
    bg.setAttribute('fill', colors[0]);
    svg.appendChild(bg);
    let any = false;
    for (let row = 0; row < 5; row++) {
      for (let col = 0; col < 5; col++) {
        const mirrored = col < 3 ? col : 4 - col;
        if (((bits >> (mirrored * 5 + row)) & 1) !== 1 && !(bits === 0 && row === 2 && col === 2)) continue;
        any = true;
        const cell = document.createElementNS(ns, 'rect');
        cell.setAttribute('x', String(col + 1.5));
        cell.setAttribute('y', String(row + 1.5));
        cell.setAttribute('width', '1');
        cell.setAttribute('height', '1');
        cell.setAttribute('fill', colors[1]);
        svg.appendChild(cell);
      }
    }
    if (!any) {
      const center = document.createElementNS(ns, 'rect');
      center.setAttribute('x', '3.5');
      center.setAttribute('y', '3.5');
      center.setAttribute('width', '1');
      center.setAttribute('height', '1');
      center.setAttribute('fill', colors[1]);
      svg.appendChild(center);
    }
    return svg;
  }

  function createAvatar(accountId: string, avatarUrl?: string): HTMLSpanElement {
    const wrap = node('span', 'avatar');
    if (!avatarUrl) {
      wrap.appendChild(createIdenticon(accountId));
      return wrap;
    }
    const img = node('img');
    img.alt = '';
    img.referrerPolicy = 'no-referrer';
    img.addEventListener('error', function () {
      img.remove();
      wrap.appendChild(createIdenticon(accountId));
    }, { once: true });
    img.src = avatarUrl;
    wrap.appendChild(img);
    return wrap;
  }

  function startLayoutObservers(): void {
    if (!layoutObserver && typeof MutationObserver !== 'undefined') {
      layoutObserver = new MutationObserver(scheduleScroll);
      layoutObserver.observe(document.documentElement, { attributes: true, childList: true, subtree: true });
    }
    observePinAnchors();
  }

  function observePinAnchors(): void {
    if (typeof ResizeObserver === 'undefined') return;
    if (resizeObserver) resizeObserver.disconnect();
    resizeObserver = new ResizeObserver(scheduleScroll);
    resizeObserver.observe(document.documentElement);
    for (let i = 0; i < renderedPins.length; i++) {
      try {
        const el = document.querySelector(renderedPins[i].selector);
        if (el && el !== host && el !== docHost) resizeObserver.observe(el);
      } catch (e) {
        // Ignore selectors the page cannot parse.
      }
    }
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
    if (pencil.enabled) void fetchPins(false);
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
    color: string;
    mode: 'comment' | 'design';
  } = { active: false, locked: false, cap: null, current: null, raf: 0, kb: null, trail: [], color: COMMENT_COLOR, mode: 'comment' };

  function activeTool(): Tool {
    return picker.active ? picker.mode : 'navigate';
  }

  function setPicker(active: boolean, mode?: 'comment' | 'design'): void {
    const previousTool = activeTool();
    picker.mode = mode === 'design' ? 'design' : 'comment';
    picker.color = picker.mode === 'design' ? DESIGN_COLOR : COMMENT_COLOR;
    picker.active = active;
    picker.locked = false;
    picker.current = null;
    picker.kb = null;
    picker.trail = [];
    if (active) {
      // Commenting with pins hidden would create a pin the user cannot see.
      if (picker.mode === 'comment') setPinsVisible(true);
      ensureCapture();
      document.documentElement.classList.add(ACTIVE_CLASS);
    } else {
      document.documentElement.classList.remove(ACTIVE_CLASS);
      hideHighlight();
    }
    syncCapture();
    if (pencil.enabled) syncToolbar();
    const tool = activeTool();
    if (tool !== previousTool) broadcast('tools.changed', { tool: tool });
  }

  function activateTool(tool: Tool): void {
    closeAllPanels();
    setPicker(tool !== 'navigate', tool === 'navigate' ? picker.mode : tool);
  }

  function ensureCapture(): void {
    if (picker.cap) {
      // A framework re-render may have dropped the layer from the DOM.
      if (!picker.cap.isConnected) layer.appendChild(picker.cap);
      return;
    }
    const cap = document.createElement('div');
    cap.id = CAPTURE_ID;
    cap.className = 'capture';
    cap.style.cursor = CURSOR;
    layer.appendChild(cap);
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
            drawHighlight(hoverPayload(picker.current, true));
          } else {
            pickAt(e.clientX, e.clientY);
          }
        });
      },
      { passive: false },
    );

    // Leaving the document is not "over nothing": the host keeps the hover
    // badge so the pointer can reach it; moving out only clears the candidate.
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

  function hideHighlight(): void {
    highlight.style.display = 'none';
    tooltip.style.display = 'none';
  }

  function colorTint(hex: string): string {
    return 'rgba(' + parseInt(hex.slice(1, 3), 16) + ',' + parseInt(hex.slice(3, 5), 16) + ',' + parseInt(hex.slice(5, 7), 16) + ',.14)';
  }

  function drawHighlight(data: HoverPayload): void {
    const r = data.rect;
    const so = scrollOffset();
    highlight.style.display = 'block';
    highlight.style.left = r.left + so.x + 'px';
    highlight.style.top = r.top + so.y + 'px';
    highlight.style.width = Math.max(0, r.width) + 'px';
    highlight.style.height = Math.max(0, r.height) + 'px';
    highlight.style.outlineColor = picker.color;
    highlight.style.background = colorTint(picker.color);
    const radii = data.radius || [3, 3, 3, 3];
    highlight.style.borderRadius = radii.map(function (v) { return v + 'px'; }).join(' ');

    tipStrong.textContent = data.component || data.tag;
    tipSoft.textContent = data.component ? '.' + data.tag : data.hint || '';
    tooltip.style.display = 'flex';
    tooltip.style.left = '0px';
    tooltip.style.top = '0px';
    tooltip.style.width = 'auto';
    const guessed = Math.min(300, 20 + (tipStrong.textContent.length + tipSoft.textContent.length) * 7);
    const measured = tooltip.offsetWidth || guessed;
    const width = Math.min(300, Math.max(measured, guessed));
    const v = viewport();
    const anchor = data.keyboard || data.clientX === undefined ? r.left + r.width / 2 : Math.min(Math.max(data.clientX, r.left), r.left + r.width);
    const left = Math.min(Math.max(anchor - width / 2, 8), Math.max(v.width - width - 8, 8));
    const belowTop = r.top + r.height + 8;
    const below = belowTop + 28 <= v.height - 8 || r.top - 36 < 8;
    const top = below ? (belowTop + 28 <= v.height - 8 ? belowTop : Math.max(r.top, 0) + 8) : r.top - 36;
    const shift = Math.min(Math.max(anchor - (left + width / 2), -width / 2 + 12), width / 2 - 12);
    tooltip.style.left = left + so.x + 'px';
    tooltip.style.top = top + so.y + 'px';
    tooltip.style.width = width + 'px';
    caret.style.left = 'calc(50% + ' + shift + 'px - 4px)';
    caret.style.top = below ? '-4px' : 'auto';
    caret.style.bottom = below ? 'auto' : '-4px';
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
    if (!el || el === picker.cap || el === host || el === docHost || el === document.body || el === document.documentElement) {
      if (picker.current) {
        picker.current = null;
        hideHighlight();
      }
      return;
    }
    if (el !== picker.current) picker.trail = [];
    picker.current = el;
    drawHighlight(hoverPayload(el));
  }

  function lockOn(el: Element, x: number, y: number): void {
    picker.locked = true;
    picker.kb = null;
    document.documentElement.classList.remove(ACTIVE_CLASS);
    syncCapture();
    const data = clickPayload(el, x, y);
    if (picker.mode === 'design') openDesignComposer(data);
    else openComposer(data);
  }

  // ---- Host shortcuts --------------------------------------------------------
  // Keys typed in the page never reach the Naoki app around it. Embedded, the
  // preview toolbar lives in the app, so its Option shortcuts that the agent does
  // not own itself (reload, open, comments, devices) are forwarded to the host.
  // Alt+C / Alt+D stay here: the agent owns the pickers.
  const FORWARDED_KEYS = ['KeyR', 'KeyO', 'KeyH', 'Digit1', 'Digit2', 'Digit3', 'Digit4'];
  function onForwardKey(e: KeyboardEvent): void {
    if (!embedded || !e.altKey || e.metaKey || e.ctrlKey || isEditable(e.target)) return;
    if (FORWARDED_KEYS.indexOf(e.code) === -1) return;
    broadcast('shortcut.forwarded', { code: e.code, altKey: true, shiftKey: e.shiftKey });
    e.preventDefault();
    e.stopPropagation();
  }

  // ---- Keyboard walk -------------------------------------------------------
  // Up/down climb to the parent and back to the child, left/right step through
  // siblings; Enter picks, Escape asks the host to leave the mode. Wrappers that
  // draw exactly the same box are skipped, so every press visibly moves the
  // highlight.
  function onPencilKey(e: KeyboardEvent): void {
    if (!pencil.enabled || e.metaKey || e.ctrlKey || isEditable(e.target)) return;
    if (!picker.active || picker.locked) {
      // Outside a pencil mode the page owns its keys: only Alt+C and Alt+D
      // (Option on macOS) (by physical key, so the Option-composed glyph does not
      // matter) and Escape on an open panel are taken.
      if (e.altKey && e.code === 'KeyC') setPicker(true, 'comment');
      else if (e.altKey && e.code === 'KeyD' && hasCapability('design')) setPicker(true, 'design');
      else if (!e.altKey && e.key === 'Escape' && (pencil.composer || pencil.thread)) {
        closeAllPanels();
        setPicker(false, picker.mode);
      }
      else return;
      e.preventDefault();
      e.stopPropagation();
      return;
    }
    if (e.altKey) {
      // Pressing the active picker's own shortcut again leaves it, like its button.
      if ((e.code === 'KeyC' && picker.mode === 'comment') || (e.code === 'KeyD' && picker.mode === 'design')) {
        setPicker(false, picker.mode);
        e.preventDefault();
        e.stopPropagation();
      }
      return;
    }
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
        setPicker(false, picker.mode);
        break;
      default:
        return;
    }
    e.preventDefault();
    e.stopPropagation();
    e.stopImmediatePropagation();
  }

  function isEditable(target: EventTarget | null): boolean {
    const el = target as HTMLElement | null;
    if (!el || typeof el !== 'object') return false;
    const tag = typeof el.tagName === 'string' ? el.tagName.toLowerCase() : '';
    return tag === 'input' || tag === 'textarea' || tag === 'select' || el.isContentEditable === true;
  }

  function isRoot(el: Element | null): boolean {
    return !el || el === document.body || el === document.documentElement || el === picker.cap || el === host || el === docHost;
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

  function navigate(dir: 'parent' | 'child' | 'next' | 'prev'): void {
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
    if (dir === 'parent') {
      next = parentOf(from);
      if (next) picker.trail.push(from);
    } else if (dir === 'child') {
      next = childOf(from);
    } else if (dir === 'next' || dir === 'prev') {
      next = siblingOf(from, dir === 'next' ? 1 : -1);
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
    drawHighlight(hoverPayload(el, true));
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
    data.ancestors = ancestorsOf(el);
    return data;
  }

  function ancestorsOf(el: Element): ClickPayload['ancestors'] {
    const out: ClickPayload['ancestors'] = [];
    let parent = el.parentElement;
    while (parent && parent !== document.body && parent !== document.documentElement && out.length < 6) {
      const item: ClickPayload['ancestors'][number] = { tag: parent.tagName.toLowerCase() };
      if (parent.id) item.id = clip(parent.id, NAME_MAX);
      const firstClass = parent.classList && parent.classList.length ? parent.classList.item(0) : null;
      if (firstClass) item.cls = clip(firstClass, NAME_MAX);
      const component = componentName(parent);
      if (component) item.component = component;
      out.push(item);
      parent = parent.parentElement;
    }
    return out;
  }

  // ---- Pencil data and UI --------------------------------------------------
  const pencil: {
    enabled: boolean;
    me: PinAuthor | null;
    pins: Pin[];
    toolbar: HTMLDivElement | null;
    navigateButton: HTMLButtonElement | null;
    commentButton: HTMLButtonElement | null;
    designButton: HTMLButtonElement | null;
    pinsButton: HTMLButtonElement | null;
    composer: HTMLDivElement | null;
    thread: HTMLDivElement | null;
    selected: ClickPayload | null;
    showPins: boolean;
    collapsed: boolean;
    toolbarX: number;
    toolbarY: number;
    edge: 'top' | 'bottom' | 'left' | 'right';
    vertical: boolean;
  } = {
    enabled: false, me: null, pins: [], toolbar: null, navigateButton: null,
    commentButton: null, designButton: null, pinsButton: null, composer: null,
    thread: null, selected: null, showPins: true, collapsed: false,
    toolbarX: Math.max(8, window.innerWidth / 2 - 100),
    toolbarY: Math.max(8, window.innerHeight - 60),
    edge: 'bottom',
    vertical: false,
  };

  function setEmbedded(value: boolean): void {
    embedded = value;
    if (pencil.toolbar) pencil.toolbar.style.display = embedded ? 'none' : '';
  }

  function setPinsVisible(visible: boolean): void {
    if (pencil.showPins === visible) return;
    pencil.showPins = visible;
    pinsLayer.style.display = visible ? 'block' : 'none';
    fixedPinsLayer.style.display = pinsLayer.style.display;
    syncToolbar();
    broadcast('pins.visibility', { visible: visible });
  }

  function parseAuthor(v: unknown): PinAuthor | null {
    if (!v || typeof v !== 'object' || Array.isArray(v)) return null;
    const a = v as Record<string, unknown>;
    if (!validString(a.accountId, ACCOUNT_ID_MAX) || !validString(a.name, AUTHOR_MAX, true)) return null;
    const out: PinAuthor = { accountId: a.accountId, name: a.name };
    const avatarUrl = safeAvatarUrl(a.avatarUrl);
    if (avatarUrl) out.avatarUrl = avatarUrl;
    return out;
  }

  function parsePinMessage(v: unknown): PinMessage | null {
    if (!v || typeof v !== 'object' || Array.isArray(v)) return null;
    const m = v as Record<string, unknown>;
    const author = parseAuthor(m.author);
    if (!validString(m.id, ID_MAX) || !validString(m.text, 10000, true) || !validString(m.createdAt, ATTR_MAX) || !isFinite(Date.parse(m.createdAt)) || !author) return null;
    return { id: m.id, text: m.text, createdAt: m.createdAt, author: author };
  }

  function parsePin(v: unknown): Pin | null {
    if (!v || typeof v !== 'object' || Array.isArray(v)) return null;
    const p = v as Record<string, unknown>;
    if (
      !validString(p.id, ID_MAX) || !validString(p.route, ATTR_MAX) ||
      !(p.endpoint === null || validString(p.endpoint, ATTR_MAX)) ||
      !validString(p.selector, SELECTOR_MAX) || !validString(p.label, SNIPPET_MAX, true) ||
      !finiteNumber(p.anchorX) || !finiteNumber(p.anchorY) || !finiteNumber(p.pageX) || !finiteNumber(p.pageY) ||
      typeof p.resolved !== 'boolean' || !validString(p.createdAt, ATTR_MAX) || !isFinite(Date.parse(p.createdAt)) || !Array.isArray(p.messages)
    ) return null;
    const messages: PinMessage[] = [];
    for (let i = 0; i < p.messages.length && messages.length < PINS_MAX; i++) {
      const message = parsePinMessage(p.messages[i]);
      if (message) messages.push(message);
    }
    return {
      id: p.id, route: p.route, endpoint: p.endpoint as string | null, selector: p.selector, label: p.label,
      anchorX: p.anchorX, anchorY: p.anchorY, pageX: p.pageX, pageY: p.pageY,
      resolved: p.resolved, createdAt: p.createdAt, messages: messages,
    };
  }

  function pinViews(): PinView[] {
    const out: PinView[] = [];
    for (let i = 0; i < pencil.pins.length; i++) {
      const pin = pencil.pins[i];
      const first = pin.messages[0];
      const author = first ? first.author : pencil.me;
      if (!author) continue;
      out.push({
        id: pin.id, selector: pin.selector, offsetX: pin.anchorX, offsetY: pin.anchorY,
        pageX: pin.pageX, pageY: pin.pageY, author: author.name, accountId: author.accountId,
        avatarUrl: author.avatarUrl, preview: first ? clip(first.text, PREVIEW_MAX) : '',
        count: pin.messages.length, resolved: pin.resolved, createdAt: pin.createdAt,
      });
    }
    return out;
  }

  function agentFetch(path: string, init?: RequestInit): Promise<Response> {
    const options: RequestInit = init ? Object.assign({}, init) : {};
    options.credentials = 'same-origin';
    options.cache = 'no-store';
    const headers = new Headers(options.headers || {});
    headers.set('X-Naoki-Agent', '1');
    if (options.body !== undefined) headers.set('Content-Type', 'application/json');
    options.headers = headers;
    return fetch(path, options);
  }

  async function fetchPins(activate: boolean): Promise<boolean> {
    let response: Response;
    try {
      response = await agentFetch('/_naoki/pins?route=' + encodeURIComponent(currentRoute()));
    } catch (e) {
      return false;
    }
    if (!response.ok) return false;
    let raw: unknown;
    try {
      raw = await response.json();
    } catch (e) {
      return false;
    }
    if (!raw || typeof raw !== 'object' || Array.isArray(raw)) return false;
    const data = raw as Record<string, unknown>;
    const me = parseAuthor(data.me);
    if (!me || !validString(data.endpoint, ATTR_MAX) || !Array.isArray(data.pins)) return false;
    const pins: Pin[] = [];
    for (let i = 0; i < data.pins.length && pins.length < PINS_MAX; i++) {
      const pin = parsePin(data.pins[i]);
      if (pin) pins.push(pin);
    }
    pencil.me = me;
    pencil.pins = pins;
    if (activate) enablePencil();
    setRenderedPins(pinViews(), threadPinId());
    pinsLayer.style.display = pencil.showPins ? 'block' : 'none';
    return true;
  }

  async function probePencil(): Promise<void> {
    if (pencil.enabled || window.parent !== window || typeof fetch !== 'function') return;
    await fetchPins(true);
  }

  function enablePencil(): void {
    if (pencil.enabled) {
      syncToolbarCapabilities();
      return;
    }
    pencil.enabled = true;
    start();
    restoreToolbarPosition();
    createToolbar();
    setEmbedded(embedded);
    window.addEventListener('focus', function () { void fetchPins(false); });
    document.addEventListener('visibilitychange', function () {
      if (document.visibilityState === 'visible') void fetchPins(false);
    });
    window.setInterval(function () {
      if (document.visibilityState === 'visible') void fetchPins(false);
    }, 20000);
  }

  function restoreToolbarPosition(): void {
    try {
      const raw = sessionStorage.getItem(TOOLBAR_KEY);
      if (!raw) return;
      const value = JSON.parse(raw) as { x?: unknown; y?: unknown; edge?: unknown; collapsed?: unknown };
      if (value.edge === 'top' || value.edge === 'bottom' || value.edge === 'left' || value.edge === 'right') pencil.edge = value.edge;
      if (finiteNumber(value.x) && finiteNumber(value.y)) {
        pencil.toolbarX = value.x;
        pencil.toolbarY = value.y;
      }
      pencil.collapsed = value.collapsed === true;
    } catch (e) {
      // Storage may be disabled by the preview origin.
    }
  }

  function storeToolbarPosition(): void {
    try {
      sessionStorage.setItem(TOOLBAR_KEY, JSON.stringify({ x: pencil.toolbarX, y: pencil.toolbarY, edge: pencil.edge, collapsed: pencil.collapsed }));
    } catch (e) {
      // The toolbar still works when storage is unavailable.
    }
  }

  function icon(name: 'navigate' | 'comment' | 'design' | 'eye' | 'eye-off' | 'fold'): SVGSVGElement {
    const ns = 'http://www.w3.org/2000/svg';
    const svg = document.createElementNS(ns, 'svg');
    svg.setAttribute('viewBox', '0 0 24 24');
    svg.setAttribute('fill', 'none');
    svg.setAttribute('stroke', 'currentColor');
    svg.setAttribute('stroke-width', '1.75');
    svg.setAttribute('stroke-linecap', 'round');
    svg.setAttribute('stroke-linejoin', 'round');
    svg.setAttribute('aria-hidden', 'true');
    const path = function (d: string): SVGPathElement {
      const p = document.createElementNS(ns, 'path');
      p.setAttribute('d', d);
      svg.appendChild(p);
      return p;
    };
    if (name === 'navigate') {
      // The pointer cursor: browse the page as usual.
      path('M4.04 4.69a.5.5 0 0 1 .65-.65l16 6.5a.5.5 0 0 1-.06.95l-6.13 1.58a2 2 0 0 0-1.43 1.43l-1.58 6.13a.5.5 0 0 1-.95.06Z');
    } else if (name === 'comment') {
      path(BUBBLE_PATH);
    } else if (name === 'design') {
      // A box with a pointer: select an element to change it.
      path('M21 11V5a2 2 0 0 0-2-2H5a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h6');
      path('M12.03 12.68a.5.5 0 0 1 .65-.65l9 3.5a.5.5 0 0 1-.03.94l-3.45 1.07a1 1 0 0 0-.66.66l-1.07 3.44a.5.5 0 0 1-.94.03Z');
    } else if (name === 'eye' || name === 'eye-off') {
      // The comment bubble (same as Comentar), with an eye in its lower-left
      // corner, opposite the tail; the bubble's stroke stops short of the eye.
      path(BUBBLE_OPEN_PATH);
      path('M1.4 17.5s1.8-3.3 5.1-3.3 5.1 3.3 5.1 3.3-1.8 3.3-5.1 3.3-5.1-3.3-5.1-3.3Z');
      const c = document.createElementNS(ns, 'circle');
      c.setAttribute('cx', '6.5'); c.setAttribute('cy', '17.5'); c.setAttribute('r', '1.1');
      svg.appendChild(c);
      if (name === 'eye-off') path('M11 22 2 13');
    } else {
      path('m8 10 4 4 4-4');
    }
    return svg;
  }

  // Shortcut labels follow the platform: ⌥ on Apple keyboards, Alt elsewhere.
  function altShortcut(key: string): string {
    const nav = (typeof navigator !== 'undefined' ? navigator : {}) as Partial<Navigator> & { userAgentData?: { platform?: string } };
    const platform = (nav.userAgentData && nav.userAgentData.platform) || nav.platform || '';
    return /mac|iphone|ipad/i.test(platform) ? '\u2325' + key : 'Alt+' + key;
  }

  function toolbarButton(label: string, name: 'navigate' | 'comment' | 'design' | 'eye' | 'eye-off', className?: string, shortcut?: string): HTMLButtonElement {
    const button = node('button', 'icon-control' + (className ? ' ' + className : ''));
    button.type = 'button';
    const tip = shortcut ? label + ' (' + shortcut + ')' : label;
    button.setAttribute('aria-label', label);
    button.setAttribute('data-tooltip', tip);
    button.appendChild(icon(name));
    return button;
  }

  function createToolbar(): void {
    const toolbar = node('div', 'toolbar');
    const main = node('div', 'toolbar-main');
    const navigateButton = toolbarButton('Navigate', 'navigate', 'navigate');
    const comment = toolbarButton('Comment', 'comment', 'comment', altShortcut('C'));
    const design = toolbarButton('Design', 'design', 'design', altShortcut('D'));
    const pins = toolbarButton('Hide comments', 'eye', 'pins-toggle');
    const fold = node('button', 'fold');
    fold.type = 'button';
    fold.setAttribute('aria-label', 'Collapse tools');
    fold.setAttribute('data-tooltip', 'Collapse');
    fold.appendChild(icon('fold'));
    main.appendChild(navigateButton);
    main.appendChild(design);
    main.appendChild(comment);
    main.appendChild(node('span', 'divider'));
    main.appendChild(pins);
    toolbar.appendChild(main);
    toolbar.appendChild(fold);
    layer.appendChild(toolbar);
    pencil.toolbar = toolbar;
    pencil.navigateButton = navigateButton;
    pencil.commentButton = comment;
    pencil.designButton = design;
    pencil.pinsButton = pins;
    toolbar.classList.toggle('collapsed', pencil.collapsed);
    toolbar.classList.toggle('folded', pencil.collapsed);
    // Without a transition on first paint: it starts on its edge, no bounce.
    toolbar.classList.add('dragging');
    applyEdge(pencil.edge);
    requestAnimationFrame(function () { toolbar.classList.remove('dragging'); });

    navigateButton.addEventListener('click', function () {
      closeAllPanels();
      setPicker(false, picker.mode);
    });
    comment.addEventListener('click', function () {
      const active = !(picker.active && !picker.locked && picker.mode === 'comment');
      closePanel('composer');
      setPicker(active, 'comment');
      syncToolbar();
    });
    design.addEventListener('click', function () {
      if (!hasCapability('design')) return;
      const active = !(picker.active && !picker.locked && picker.mode === 'design');
      closePanel('composer');
      setPicker(active, 'design');
      syncToolbar();
    });
    pins.addEventListener('click', function () {
      setPinsVisible(!pencil.showPins);
    });
    fold.addEventListener('click', function () {
      foldToolbar(toolbar, main, fold, !pencil.collapsed);
    });
    // Press anywhere on the toolbar and move to drag it; a press that does
    // not move past DRAG_THRESHOLD stays a click on whatever was pressed.
    let suppressClick = false;
    toolbar.addEventListener('click', function (e: MouseEvent) {
      if (!suppressClick) return;
      suppressClick = false;
      e.preventDefault();
      e.stopPropagation();
    }, true);
    toolbar.addEventListener('pointerdown', function (e: PointerEvent) {
      if (e.button !== 0) return;
      const startX = e.clientX;
      const startY = e.clientY;
      const initialX = pencil.toolbarX;
      const initialY = pencil.toolbarY;
      const rootStyle = document.documentElement.style;
      let previousSelect = '';
      let dragging = false;
      let done = false;
      let sawButtons = false;
      const move = function (event: PointerEvent): void {
        // Released outside the window: the pointer comes back with no button
        // down. Only trusted once moves have reported a pressed button.
        if (event.buttons !== 0) sawButtons = true;
        else if (sawButtons && dragging) {
          up();
          return;
        }
        const dx = event.clientX - startX;
        const dy = event.clientY - startY;
        if (!dragging) {
          if (Math.abs(dx) + Math.abs(dy) < DRAG_THRESHOLD) return;
          dragging = true;
          // Pointer capture keeps the drag alive past the iframe edge.
          try {
            toolbar.setPointerCapture(e.pointerId);
          } catch (err) {
            // Older engines: the window listeners still follow in-page.
          }
          toolbar.classList.add('dragging');
          previousSelect = rootStyle.userSelect;
          rootStyle.userSelect = 'none';
        }
        pencil.toolbarX = initialX + dx;
        pencil.toolbarY = initialY + dy;
        positionToolbar();
      };
      const up = function (): void {
        if (done) return;
        done = true;
        toolbar.removeEventListener('pointermove', move);
        toolbar.removeEventListener('pointerup', up);
        toolbar.removeEventListener('pointercancel', up);
        window.removeEventListener('pointermove', move, true);
        window.removeEventListener('pointerup', up, true);
        document.documentElement.removeEventListener('pointerleave', up);
        window.removeEventListener('blur', up);
        if (!dragging) return;
        suppressClick = true;
        window.setTimeout(function () { suppressClick = false; }, 0);
        toolbar.classList.remove('dragging');
        rootStyle.userSelect = previousSelect;
        const selection = window.getSelection ? window.getSelection() : null;
        if (selection && !selection.isCollapsed) selection.removeAllRanges();
        snapToolbar();
      };
      toolbar.addEventListener('pointermove', move);
      toolbar.addEventListener('pointerup', up);
      toolbar.addEventListener('pointercancel', up);
      window.addEventListener('pointermove', move, true);
      window.addEventListener('pointerup', up, true);
      // Leaving the page while dragging (past the iframe edge) snaps to that edge.
      document.documentElement.addEventListener('pointerleave', up);
      window.addEventListener('blur', up);
    });
    syncToolbarCapabilities();
  }

  // Folds or unfolds the toolbar around its centre. Both end sizes are
  // measured up front, then the buttons strip's size and its margin tween
  // between exact values (clipped) while the chevron turns at the same time,
  // so the last frame equals the final layout: no jump, no overshoot.
  function foldToolbar(toolbar: HTMLElement, main: HTMLElement, fold: HTMLElement, collapse: boolean): void {
    const vertical = pencil.vertical;
    const sizeProp: 'width' | 'height' = vertical ? 'height' : 'width';
    const marginProp: 'marginRight' | 'marginBottom' = vertical ? 'marginBottom' : 'marginRight';
    const cx = pencil.toolbarX + toolbar.offsetWidth / 2;
    const cy = pencil.toolbarY + toolbar.offsetHeight / 2;
    // Natural strip size and margin, read with the strip laid out.
    toolbar.classList.remove('collapsed');
    main.style[sizeProp] = '';
    main.style[marginProp] = '';
    const stripSize = vertical ? main.offsetHeight : main.offsetWidth;
    const stripMargin = parseFloat(getComputedStyle(main)[marginProp]) || 0;
    const from = collapse ? 1 : 0;
    const to = collapse ? 0 : 1;
    main.classList.add('clip');
    toolbar.classList.add('tweening');
    toolbar.classList.toggle('folded', collapse);
    fold.setAttribute('aria-label', collapse ? 'Expand tools' : 'Collapse tools');
    fold.setAttribute('data-tooltip', collapse ? 'Expand' : 'Collapse');
    const apply = function (k: number): void {
      main.style[sizeProp] = stripSize * k + 'px';
      main.style[marginProp] = stripMargin * k + 'px';
      main.style.opacity = String(k);
      pencil.toolbarX = cx - toolbar.offsetWidth / 2;
      pencil.toolbarY = cy - toolbar.offsetHeight / 2;
      positionToolbar();
    };
    apply(from);
    const started = performance.now();
    const frame = function (now: number): void {
      const t = Math.min(1, (now - started) / FOLD_MS);
      // ease-in-out (cubic)
      const e = t < 0.5 ? 4 * t * t * t : 1 - Math.pow(-2 * t + 2, 3) / 2;
      apply(from + (to - from) * e);
      if (t < 1) {
        requestAnimationFrame(frame);
        return;
      }
      main.classList.remove('clip');
      main.style[sizeProp] = '';
      main.style[marginProp] = '';
      main.style.opacity = '';
      pencil.collapsed = collapse;
      toolbar.classList.toggle('collapsed', collapse);
      requestAnimationFrame(function () { toolbar.classList.remove('tweening'); });
      storeToolbarPosition();
    };
    requestAnimationFrame(frame);
  }

  function positionToolbar(): void {
    const toolbar = pencil.toolbar;
    if (!toolbar) return;
    const width = toolbar.offsetWidth || 250;
    const height = toolbar.offsetHeight || 42;
    pencil.toolbarX = Math.min(Math.max(8, pencil.toolbarX), Math.max(8, window.innerWidth - width - 8));
    pencil.toolbarY = Math.min(Math.max(8, pencil.toolbarY), Math.max(8, window.innerHeight - height - 8));
    toolbar.style.left = pencil.toolbarX + 'px';
    toolbar.style.top = pencil.toolbarY + 'px';
  }

  function snapToolbar(): void {
    const toolbar = pencil.toolbar;
    if (!toolbar) return;
    const width = toolbar.offsetWidth || 250;
    const height = toolbar.offsetHeight || 42;
    const centreX = pencil.toolbarX + width / 2;
    const centreY = pencil.toolbarY + height / 2;
    const distances = [centreX, window.innerWidth - centreX, centreY, window.innerHeight - centreY];
    const edges: ('left' | 'right' | 'top' | 'bottom')[] = ['left', 'right', 'top', 'bottom'];
    let nearest = 0;
    for (let i = 1; i < distances.length; i++) if (distances[i] < distances[nearest]) nearest = i;
    applyEdge(edges[nearest]);
    storeToolbarPosition();
  }

  // Lays the toolbar out for its edge (vertical on the sides) and pins it to
  // that edge, keeping its position along it. The CSS transition gives the
  // move back to the edge a small overshoot.
  function applyEdge(edge: 'top' | 'bottom' | 'left' | 'right'): void {
    const toolbar = pencil.toolbar;
    if (!toolbar) return;
    pencil.edge = edge;
    const side = edge === 'left' || edge === 'right';
    const turning = pencil.vertical !== side;
    pencil.vertical = side;
    // Switching between a row and a column fades instead of jumping.
    if (turning) toolbar.classList.add('reflow');
    toolbar.classList.toggle('vertical', side);
    toolbar.classList.toggle('right', edge === 'right');
    toolbar.classList.toggle('top', edge === 'top');
    if (turning) requestAnimationFrame(function () { toolbar.classList.remove('reflow'); });
    const width = toolbar.offsetWidth || (side ? 46 : 250);
    const height = toolbar.offsetHeight || (side ? 250 : 46);
    if (edge === 'left') pencil.toolbarX = 8;
    else if (edge === 'right') pencil.toolbarX = window.innerWidth - width - 8;
    else if (edge === 'top') pencil.toolbarY = 8;
    else pencil.toolbarY = window.innerHeight - height - 8;
    positionToolbar();
  }

  function syncToolbar(): void {
    if (pencil.navigateButton) pencil.navigateButton.classList.toggle('on', !picker.active);
    if (pencil.commentButton) pencil.commentButton.classList.toggle('on', picker.active && !picker.locked && picker.mode === 'comment');
    if (pencil.designButton) pencil.designButton.classList.toggle('on', picker.active && !picker.locked && picker.mode === 'design');
    if (pencil.pinsButton) {
      const label = pencil.showPins ? 'Hide comments' : 'Show comments';
      pencil.pinsButton.setAttribute('aria-label', label);
      pencil.pinsButton.setAttribute('data-tooltip', label);
      // Open eye while comments show, crossed eye while hidden.
      const glyph = icon(pencil.showPins ? 'eye' : 'eye-off');
      const current = pencil.pinsButton.querySelector('svg');
      if (current) pencil.pinsButton.replaceChild(glyph, current);
      else pencil.pinsButton.appendChild(glyph);
    }
  }

  function syncToolbarCapabilities(): void {
    if (pencil.designButton) pencil.designButton.style.display = hasCapability('design') ? 'grid' : 'none';
    if (!hasCapability('design') && picker.mode === 'design') setPicker(false, 'comment');
    syncToolbar();
  }

  function panelPosition(panel: HTMLElement, x: number, y: number): void {
    const width = panel.offsetWidth || 330;
    const height = panel.offsetHeight || 180;
    panel.style.left = Math.min(Math.max(8, x), Math.max(8, window.innerWidth - width - 8)) + 'px';
    panel.style.top = Math.min(Math.max(8, y), Math.max(8, window.innerHeight - height - 8)) + 'px';
  }

  function closePanel(kind: 'composer' | 'thread'): void {
    const panel = pencil[kind];
    if (panel) panel.remove();
    pencil[kind] = null;
    if (kind === 'thread') {
      setRenderedPins(pinViews(), null);
      pinsLayer.style.display = pencil.showPins ? 'block' : 'none';
      fixedPinsLayer.style.display = pinsLayer.style.display;
    }
  }

  function closeAllPanels(): void {
    closePanel('composer');
    closePanel('thread');
    pencil.selected = null;
  }

  function positionPencilPanels(): void {
    if (pencil.composer && pencil.selected) panelPosition(pencil.composer, pencil.selected.clickX + 12, pencil.selected.clickY + 12);
  }

  // Focus after the click that opened the panel has finished: focusing inside
  // the click handler loses to the click's own default focus handling.
  function focusSoon(el: HTMLElement): void {
    window.setTimeout(function () {
      if (el.isConnected) el.focus({ preventScroll: true });
    }, 0);
  }

  function openComposer(data: ClickPayload): void {
    closePanel('composer');
    closePanel('thread');
    pencil.selected = data;
    const panel = node('div', 'panel');
    const input = node('textarea');
    input.placeholder = 'Write a comment…';
    input.maxLength = 10000;
    const actions = node('div', 'actions');
    const cancel = node('button', 'control', 'Esc');
    const send = node('button', 'control primary', 'Send');
    cancel.type = send.type = 'button';
    actions.appendChild(cancel);
    actions.appendChild(send);
    panel.appendChild(input);
    panel.appendChild(actions);
    layer.appendChild(panel);
    pencil.composer = panel;
    panelPosition(panel, data.clickX + 12, data.clickY + 12);
    focusSoon(input);
    const close = function (): void {
      closePanel('composer');
      pencil.selected = null;
      setPicker(false, 'comment');
      syncToolbar();
    };
    cancel.addEventListener('click', close);
    input.addEventListener('keydown', function (e: KeyboardEvent) {
      if (e.key === 'Escape') {
        e.preventDefault();
        e.stopPropagation();
        close();
      } else if (e.key === 'Enter' && !e.shiftKey) {
        e.preventDefault();
        e.stopPropagation();
        void submit();
      }
    });
    const submit = async function (): Promise<void> {
      const textValue = input.value.trim();
      const selected = pencil.selected;
      if (!textValue || !selected) return;
      send.disabled = true;
      const label = selected.component ? selected.component + '.' + selected.tag : selected.tag + (selected.hint || '');
      const body = {
        route: currentRoute(), selector: selected.selector, label: label,
        anchorX: selected.clickX - selected.rect.left, anchorY: selected.clickY - selected.rect.top,
        pageX: selected.clickX + selected.scrollX, pageY: selected.clickY + selected.scrollY, message: textValue,
        context: {
          component: selected.component || undefined,
          ancestors: selected.ancestors.slice(0, 6),
          text: clip(selected.text, 200),
        },
      };
      try {
        const response = await agentFetch('/_naoki/pins', { method: 'POST', body: JSON.stringify(body) });
        if (!response.ok) throw new Error('request failed');
        broadcast('pins.changed', {});
        close();
        await fetchPins(false);
      } catch (e) {
        send.disabled = false;
        showPanelError(panel, 'Could not send.');
      }
    };
    send.addEventListener('click', function () { void submit(); });
  }

  function openDesignComposer(data: ClickPayload): void {
    closePanel('composer');
    closePanel('thread');
    pencil.selected = data;
    const panel = node('div', 'panel');
    const input = node('textarea');
    input.placeholder = 'Describe the design change…';
    input.maxLength = 10000;
    const actions = node('div', 'actions');
    const status = node('span', 'status');
    const cancel = node('button', 'control', 'Esc');
    const send = node('button', 'control primary design', 'Send');
    cancel.type = send.type = 'button';
    actions.appendChild(status);
    actions.appendChild(cancel);
    actions.appendChild(send);
    panel.appendChild(input);
    panel.appendChild(actions);
    layer.appendChild(panel);
    pencil.composer = panel;
    panelPosition(panel, data.clickX + 12, data.clickY + 12);
    focusSoon(input);
    const close = function (): void {
      closePanel('composer');
      pencil.selected = null;
      setPicker(false, 'design');
      syncToolbar();
    };
    const submit = async function (): Promise<void> {
      const textValue = input.value.trim();
      const selected = pencil.selected;
      if (!textValue || !selected || !hasCapability('design')) return;
      send.disabled = true;
      status.textContent = 'Sending…';
      try {
        const result = await requestHost('design.submit', { element: selected, text: textValue });
        status.textContent = typeof result === 'string' && result ? result : 'Added to the chat';
        input.disabled = true;
      } catch (e) {
        status.textContent = '';
        send.disabled = false;
        showPanelError(panel, e instanceof Error ? e.message : 'Could not send.');
      }
    };
    cancel.addEventListener('click', close);
    send.addEventListener('click', function () { void submit(); });
    input.addEventListener('keydown', function (e: KeyboardEvent) {
      if (e.key === 'Escape') {
        e.preventDefault(); e.stopPropagation(); close();
      } else if (e.key === 'Enter' && !e.shiftKey) {
        e.preventDefault(); e.stopPropagation(); void submit();
      }
    });
  }

  function threadPinId(): string | null {
    return pencil.thread ? pencil.thread.getAttribute('data-pin-id') : null;
  }

  function openThread(id: string, x: number, y: number): void {
    const pin = pencil.pins.find(function (item) { return item.id === id; });
    if (!pin) return;
    closePanel('composer');
    closePanel('thread');
    const panel = node('div', 'panel');
    panel.setAttribute('data-pin-id', id);
    const thread = node('div', 'thread');
    thread.appendChild(node('p', 'thread-title', pin.label || 'Comment'));
    for (let i = 0; i < pin.messages.length; i++) {
      const message = pin.messages[i];
      const row = node('div', 'message');
      row.appendChild(createAvatar(message.author.accountId, message.author.avatarUrl));
      const content = node('div');
      content.appendChild(node('div', 'author', message.author.name));
      content.appendChild(node('div', 'time', relativeTime(message.createdAt)));
      content.appendChild(node('div', 'message-text', message.text));
      row.appendChild(content);
      thread.appendChild(row);
    }
    const input = node('textarea');
    input.placeholder = 'Write a comment…';
    input.maxLength = 10000;
    const actions = node('div', 'actions');
    const status = node('span', 'status');
    const resolveAi = hasCapability('ai.resolve') ? node('button', 'control', 'Fix with AI') : null;
    const resolve = node('button', 'control', 'Resolve');
    const replyButton = node('button', 'control primary', 'Reply');
    resolve.type = replyButton.type = 'button';
    resolve.setAttribute('aria-label', 'Resolve');
    replyButton.setAttribute('aria-label', 'Reply');
    if (resolveAi) {
      resolveAi.type = 'button';
      resolveAi.setAttribute('aria-label', 'Fix with AI');
    }
    actions.appendChild(status);
    if (resolveAi) actions.appendChild(resolveAi);
    actions.appendChild(resolve);
    actions.appendChild(replyButton);
    panel.appendChild(thread);
    panel.appendChild(input);
    panel.appendChild(actions);
    layer.appendChild(panel);
    pencil.thread = panel;
    panelPosition(panel, x + 14, y + 14);
    setRenderedPins(pinViews(), id);
    pinsLayer.style.display = pencil.showPins ? 'block' : 'none';
    const sendReply = async function (): Promise<void> {
      const textValue = input.value.trim();
      if (!textValue) return;
      replyButton.disabled = true;
      try {
        const response = await agentFetch('/_naoki/pins/' + encodeURIComponent(id) + '/messages', { method: 'POST', body: JSON.stringify({ text: textValue }) });
        if (!response.ok) throw new Error('request failed');
        broadcast('pins.changed', {});
        closePanel('thread');
        await fetchPins(false);
      } catch (e) {
        replyButton.disabled = false;
        showPanelError(panel, 'Could not reply.');
      }
    };
    replyButton.addEventListener('click', function () { void sendReply(); });
    input.addEventListener('keydown', function (e: KeyboardEvent) {
      if (e.key === 'Escape') {
        e.preventDefault(); e.stopPropagation(); closePanel('thread');
      } else if (e.key === 'Enter' && !e.shiftKey) {
        e.preventDefault(); e.stopPropagation(); void sendReply();
      }
    });
    resolve.addEventListener('click', async function () {
      resolve.disabled = true;
      try {
        const response = await agentFetch('/_naoki/pins/' + encodeURIComponent(id), { method: 'PATCH', body: JSON.stringify({ resolved: true }) });
        if (!response.ok) throw new Error('request failed');
        broadcast('pins.changed', {});
        closePanel('thread');
        await fetchPins(false);
      } catch (e) {
        resolve.disabled = false;
        showPanelError(panel, 'Could not resolve.');
      }
    });
    if (resolveAi) resolveAi.addEventListener('click', async function () {
      resolveAi.disabled = true;
      status.textContent = '';
      status.appendChild(node('span', 'spinner'));
      status.appendChild(node('span', undefined, 'Sending…'));
      try {
        await requestHost('pin.resolveAi', { id: id });
        status.textContent = 'Sent to the session';
      } catch (e) {
        status.textContent = '';
        resolveAi.disabled = false;
        showPanelError(panel, e instanceof Error ? e.message : 'Could not send.');
      }
    });
  }

  async function focusPin(id: string): Promise<void> {
    let pin = pencil.pins.find(function (item) { return item.id === id; });
    if (!pin) {
      await fetchPins(false);
      pin = pencil.pins.find(function (item) { return item.id === id; });
    }
    if (!pin) return;
    let target: Element | null = null;
    try { target = document.querySelector(pin.selector); } catch (e) { target = null; }
    if (target) {
      try { target.scrollIntoView({ behavior: 'smooth', block: 'center', inline: 'center' }); }
      catch (e) { target.scrollIntoView(false); }
    }
    const point = pinPoint({
      id: pin.id, selector: pin.selector, offsetX: pin.anchorX, offsetY: pin.anchorY,
      pageX: pin.pageX, pageY: pin.pageY, author: '', accountId: '', preview: '',
      count: pin.messages.length, resolved: pin.resolved, createdAt: pin.createdAt,
    });
    openThread(id, point.x, point.y);
  }

  function showPanelError(panel: HTMLElement, message: string): void {
    const previous = panel.querySelector('.error');
    if (previous) previous.remove();
    panel.appendChild(node('div', 'error', message));
  }

  if (window.parent === window) {
    window.setTimeout(function () {
      if (postOrigin === null && !consoleOpen) void probePencil();
    }, 1500);
  }
}

if (!window.__naokiAgent) install();
