/*
 * The postMessage contract between the Naoki app (host) and the preview agent
 * (agent.ts, running inside the previewed page). This file is the single
 * source of the message types, the field caps and the protocol version; the
 * bundle header and the app's bridge both follow it.
 *
 * Envelope: { naoki: 1, type: string, id?: string, payload?: object }
 *   host -> agent: hello, picker.set, picker.unlock, picker.nav,
 *                  picker.confirm, pins.set, rect.get, scroll.to, routes.get
 *   agent -> host: ready, pick.hover, pick.click, pick.leave, pick.cancel,
 *                  scroll, navigated, reply
 */

// PROTOCOL_VERSION is the envelope's `naoki` field. internal/bundle reads this
// declaration to stamp the bundle header, so keep it a plain integer literal.
export const PROTOCOL_VERSION = 1;

// Field caps. The agent never sends full HTML.
export const TEXT_MAX = 80; // pick.hover/pick.click text
export const SNIPPET_MAX = 200; // pick.click outerSnippet, alt
export const SNIPPET_TEXT_MAX = 60; // text sampled into the snippet
export const ATTR_MAX = 2048; // pick.click src, href
export const ID_MAX = 128; // envelope id
export const ROUTES_MAX = 100; // routes.get result length
export const ANCHORS_MAX = 500; // pins.set anchors kept
export const NAME_MAX = 64; // pick.hover component, hint

// Electron transport: the app calls window.__naokiAgent.receive(msg) and reads
// console lines CONSOLE_PREFIX + JSON.
export const CONSOLE_PREFIX = '__NAOKI_AGENT__:';

export interface Envelope<T extends string = string, P = unknown> {
  naoki: typeof PROTOCOL_VERSION;
  type: T;
  id?: string;
  payload?: P;
}

// ---- Host -> agent ----------------------------------------------------------

export interface Anchor {
  id: string;
  selector: string;
  pageX?: number;
  pageY?: number;
}

// Keyboard walk from the highlighted element: parent / child / next and
// previous sibling. The agent handles the same keys itself while the page has
// focus; the host forwards them while the focus is in the app.
export type NavDirection = 'parent' | 'child' | 'next' | 'prev';

export interface HostPayloads {
  hello: Record<string, never>;
  'picker.set': { active?: boolean };
  'picker.unlock': Record<string, never>;
  'picker.nav': { dir?: NavDirection };
  // Picks the highlighted element, as a click on it would.
  'picker.confirm': Record<string, never>;
  'pins.set': { anchors?: Anchor[] };
  'rect.get': { selector?: string };
  'scroll.to': { x?: number; y?: number };
  'routes.get': Record<string, never>;
}

export type HostType = keyof HostPayloads;

// ---- Agent -> host ----------------------------------------------------------

export interface Viewport {
  width: number;
  height: number;
}

// Document coordinates: scroll-independent.
export interface DocRect {
  x: number;
  y: number;
  width: number;
  height: number;
}

// Viewport coordinates, as getBoundingClientRect reports them.
export interface ClientRect {
  top: number;
  left: number;
  width: number;
  height: number;
}

export interface ReadyPayload {
  version: string;
  route: string;
}

export interface HoverPayload {
  selector: string;
  tag: string;
  text: string;
  rect: ClientRect;
  viewport: Viewport;
  scrollX: number;
  scrollY: number;
  clientX?: number;
  clientY?: number;
  // Set when the highlight came from the keyboard, not from the pointer.
  keyboard?: boolean;
  // What the highlight tooltip names: the component that rendered the
  // element when the page exposes it (React or Vue in development), else an
  // #id or the first class.
  component?: string;
  hint?: string;
  // Corner radii in CSS px, [top-left, top-right, bottom-right, bottom-left],
  // so the highlight follows rounded elements. Omitted when all are zero.
  radius?: [number, number, number, number];
}

export type ElementType = 'text' | 'image' | 'icon' | 'link' | 'interactive' | 'media' | 'heading';

export interface ClickPayload extends HoverPayload {
  outerSnippet: string;
  elementType: ElementType;
  src?: string;
  href?: string;
  alt?: string;
  clickX: number;
  clickY: number;
}

export interface ScrollPayload {
  scrollX: number;
  scrollY: number;
  viewport: Viewport;
  pins: Record<string, DocRect>;
}

export interface NavigatedPayload {
  route: string;
}

export interface ReplyPayload {
  id: string;
  ok: boolean;
  result?: unknown;
  error?: string;
}

export interface AgentPayloads {
  ready: ReadyPayload;
  'pick.hover': HoverPayload;
  'pick.click': ClickPayload;
  'pick.leave': Record<string, never>;
  // Escape pressed inside the page while picking: the host leaves the mode.
  'pick.cancel': Record<string, never>;
  scroll: ScrollPayload;
  navigated: NavigatedPayload;
  reply: ReplyPayload;
}

export type AgentType = keyof AgentPayloads;
