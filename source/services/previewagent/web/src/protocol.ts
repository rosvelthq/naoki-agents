/*
 * The postMessage contract between the Naoki app (host) and the preview agent.
 *
 * Envelope: { naoki: 1, type: string, id?: string, payload?: object }
 *   host -> agent: hello, tools.set, pins.set, pins.refresh, pin.focus,
 *                  routes.get, scroll.to, reply
 *   agent -> host: ready, tools.changed, shortcut.forwarded, pins.changed, pins.visibility, pin.resolveAi,
 *                  design.submit, navigated, reply
 */

// PROTOCOL_VERSION is the envelope's `naoki` field. internal/bundle reads this
// declaration to stamp the bundle header, so keep it a plain integer literal.
export const PROTOCOL_VERSION = 1;

// Field caps. The agent never sends full HTML.
export const TEXT_MAX = 80;
export const SNIPPET_MAX = 200;
export const SNIPPET_TEXT_MAX = 60;
export const ATTR_MAX = 2048;
export const ID_MAX = 128;
export const ROUTES_MAX = 100;
export const NAME_MAX = 64;
export const PINS_MAX = 500;
export const SELECTOR_MAX = 2000;
export const AUTHOR_MAX = 60;
export const ACCOUNT_ID_MAX = 128;
export const AVATAR_URL_MAX = 2048;
export const PREVIEW_MAX = 140;

// Electron transport: the app calls window.__naokiAgent.receive(msg) and reads
// console lines CONSOLE_PREFIX + JSON.
export const CONSOLE_PREFIX = '__NAOKI_AGENT__:';

export interface Envelope<T extends string = string, P = unknown> {
  naoki: typeof PROTOCOL_VERSION;
  type: T;
  id?: string;
  payload?: P;
}

export type Capability = 'ai.resolve' | 'design';
export type Tool = 'navigate' | 'design' | 'comment';

export interface HostPayloads {
  hello: { capabilities?: Capability[]; embedded?: boolean };
  'tools.set': { tool: Tool };
  'pins.set': { visible: boolean };
  'pins.refresh': Record<string, never>;
  'pin.focus': { id?: string };
  'routes.get': Record<string, never>;
  'scroll.to': { x?: number; y?: number };
  reply: { id?: string; ok?: boolean; result?: unknown; error?: string };
}

export type HostType = keyof HostPayloads;

export interface Viewport {
  width: number;
  height: number;
}

export interface ClientRect {
  top: number;
  left: number;
  width: number;
  height: number;
}

export interface ReadyPayload {
  version: string;
  route: string;
  features: ['pencil', 'tools.remote'];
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
  keyboard?: boolean;
  component?: string;
  hint?: string;
  radius?: [number, number, number, number];
}

export type ElementType = 'text' | 'image' | 'icon' | 'link' | 'interactive' | 'media' | 'heading';

export interface AncestorPayload {
  tag: string;
  id?: string;
  cls?: string;
  component?: string;
}

export interface ClickPayload extends HoverPayload {
  outerSnippet: string;
  elementType: ElementType;
  src?: string;
  href?: string;
  alt?: string;
  clickX: number;
  clickY: number;
  ancestors: AncestorPayload[];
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
  'tools.changed': { tool: Tool };
  // Embedded only: an Option shortcut typed in the page that the host's toolbar owns.
  'shortcut.forwarded': { code: string; altKey: boolean; shiftKey: boolean };
  // The pin set changed (created, resolved): refetch. Unchanged since v1.
  'pins.changed': Record<string, never>;
  // Pins shown or hidden (toolbar, shortcut, or the host's pins.set).
  'pins.visibility': { visible: boolean };
  'pin.resolveAi': { id: string };
  'design.submit': { element: ClickPayload; text: string };
  navigated: NavigatedPayload;
  reply: ReplyPayload;
}

export type AgentType = keyof AgentPayloads;
