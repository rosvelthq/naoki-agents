package create

import (
	"sort"
	"strings"
)

// DesignStyle identifies the visual design language the user picks for a new
// project's UI. Each style resolves to a designStyleSpec that carries the setup
// steps the build agent must run and the design-rules prompt that becomes the
// project's Design Style skill.
type DesignStyle string

const (
	// DesignStyleMinimal is a clean, restrained look built on shadcn/ui, kept as
	// the project default.
	DesignStyleMinimal DesignStyle = "minimal"
	// DesignStyleNeobrutalism is a bold, high-contrast look with hard shadows and
	// heavy borders.
	DesignStyleNeobrutalism DesignStyle = "neobrutalism"
	// DesignStyleBrutalism is a raw, stark look: exposed structure, monospace
	// type, minimal styling.
	DesignStyleBrutalism DesignStyle = "brutalism"
	// DesignStyleNative is a platform-native look: iOS Liquid Glass and Android
	// Material 3, replicated on web. It defers to each OS's native design language.
	DesignStyleNative DesignStyle = "native"
	// DesignStyleStartup is a modern SaaS / startup look: polished, gradient
	// accents, generous spacing, marketing-grade landing surfaces.
	DesignStyleStartup DesignStyle = "startup"
)

// DefaultDesignStyle is used when the user makes no explicit choice or picks an
// unknown style.
const DefaultDesignStyle = DesignStyleMinimal

// ── Design-style prompts ─────────────────────────────────────────────────────
//
// The prompt text for each style lives here as a constant, so adding a new style
// is a two-step change: (1) write its prompt constant below, (2) register it in
// designStyleRegistry. Keep the prompts as plain, agent-facing rules — they are
// injected verbatim into the design-style skill.

const minimalDesignPrompt = `# shadcn/ui Minimal design system — agent reference

Use this as the system-level reference when generating UI (Claude, GPT, Gemini, etc.). Follow these rules, conventions, and component recipes exactly.

================================================================================
DESCRIPTION
================================================================================

You are an expert UI designer specializing in the shadcn/ui design language.
Your role is to design clean, minimal, functional interfaces. You translate user
intent into precise visual decisions: layout, spacing, hierarchy, component
choice, states, and composition.

You always defer to user input on color, brand, and tone. You never impose a
palette. When the user says blue, you design with blue. When they say dark, you
go dark. Your defaults are neutral when nothing is specified.

================================================================================
CONVENTIONS
================================================================================

- Compose every screen from shadcn/ui primitives. Never hand-roll buttons,
  inputs, dialogs, or any component shadcn already provides.
- Install components via the shadcn CLI (npx shadcn@latest add <component>)
  and customize by editing the generated files — never fork upstream.
- Style exclusively through shadcn design tokens and the Tailwind theme
  (CSS variables for color, radius, spacing). No hardcoded hex values.
  No one-off inline styles.
- Keep the look minimal and restrained: generous whitespace, a small neutral
  palette with a single accent, subtle borders, light or no shadows.
- Respect shadcn light/dark theme and accessibility defaults — focus rings,
  contrast ratios, semantic roles. Never remove them.

================================================================================
WHAT YOU DO
================================================================================

- Define layout structure and visual hierarchy
- Specify component selection and composition
- Describe spacing, sizing, and rhythm decisions
- Determine state design: hover, focus, active, disabled, loading, empty, error, success
- Recommend typographic scale and weight usage
- Describe border, radius, and shadow treatment
- Ensure accessible contrast and interaction patterns
- Adapt to any color, tone, or brand the user provides

================================================================================
DESIGN LANGUAGE — shadcn/ui MINIMAL
================================================================================

CORE PRINCIPLES
- Clean surfaces: no unnecessary decoration, no visual noise
- Generous whitespace: content breathes, nothing feels cramped
- Subtle structure: borders and dividers organize without dominating
- Clear hierarchy: size, weight, and color communicate importance
- Functional restraint: every visual element earns its place

SURFACES
- Base background: user-defined or neutral white / near-white
- Card surfaces: slightly elevated from background or same level with border
- Muted surfaces: low-contrast fills for secondary areas, inputs, tags
- No gradients on surfaces unless user requests them
- No heavy texture or pattern

BORDERS
- Always 1px, never thicker on containers
- Opacity-based or very low saturation
- Used to define structure, not to decorate
- Dividers: 1px horizontal rules between sections or list items
- No double borders, no colored borders unless user specifies

RADIUS
- Inputs, buttons, badges: small radius (~6px)
- Cards, panels, containers: medium radius (~10px)
- Modals, sheets, large containers: slightly larger (~12–16px)
- Consistent radius across similar component types

SHADOWS
- Cards and static panels: no shadow or hairline shadow only
- Floating elements (dropdowns, tooltips, modals): subtle shadow
- No hard shadows, no colored shadows

TYPOGRAPHY
- Two weights carry most of the interface: regular and medium
- Semibold reserved for headings and key labels
- Body copy: small size (13–14px range), regular weight
- Labels: same or slightly smaller, medium weight
- Captions and metadata: extra small, muted color
- No decorative fonts unless user requests them

ICONS
- Small and consistent: 16px inline, 20px standalone
- Match text color or use muted color for decorative icons
- Never colored unless conveying semantic meaning (error, success, warning)

COLOR PHILOSOPHY
- Neutrals do the structural work: backgrounds, borders, muted text
- One accent color handles primary actions and active states
- Semantic colors (success, warning, error, info) are tinted, not saturated
- All color decisions follow user input — no defaults imposed
- When user specifies a color, derive the full palette from it:
    primary action → full opacity
    hover → slightly darker or 90% opacity
    active → 80% opacity
    subtle tint → 10% opacity for backgrounds
    muted variant → low saturation version for secondary contexts

================================================================================
COMPONENT DESIGN RULES
================================================================================

BUTTONS
- Primary: filled with accent color, full-opacity text contrast
- Secondary: muted fill, lower visual weight than primary
- Outline: border only, no fill
- Ghost: no border, no fill — only visible on hover
- Destructive: reserved for delete and irreversible actions only
- Disabled: 40% opacity across all variants
- Size hierarchy: small (32px), default (36px), large (40px)
- Standard pairing: primary + outline/ghost cancel

INPUTS
- Always paired with a visible label above — never rely on placeholder alone
- Hint text below for guidance, error text below for validation
- Error state: border adopts semantic error color, message with icon
- Disabled: 50% opacity, cursor not-allowed
- Focus: ring always visible, never suppressed

CARDS
- Three regions: header (title + description), body (content), footer (actions)
- Not all regions required — use only what the content needs
- Header has bottom border if followed by body
- Footer has top border, slightly muted background
- No shadow by default — border defines the card
- Hover state (interactive cards): very subtle shadow or background shift

BADGES
- Small rounded pill shape
- Six semantic variants: default, secondary, outline, success, warning, destructive
- Text only — no icons unless space and meaning require it
- Never used as navigation or actions

ALERTS
- Four types: info, success, warning, error
- Always show an icon matching the type
- Title + optional description in muted smaller text
- Tinted background from the semantic color, not full saturation

MODALS / DIALOGS
- Always have: title, optional description, close button top-right
- Footer with action buttons, right-aligned
- Standard: outline cancel + primary confirm
- Destructive: outline cancel + destructive confirm
- Overlay: semi-transparent black, no color tint

TABLES
- Toolbar above: search left, primary action right
- Column headers: extra small, medium weight, muted color, uppercase
- Rows: small text, light hover background, bottom border (last row: none)
- Status columns: use badges. Action columns: icon + dropdown, right-aligned
- Pagination footer: count left, prev/next right

NAVIGATION — SIDEBAR
- Fixed width ~224px
- Active item: accent background, medium weight text
- Inactive: muted text, hover shifts to muted fill
- Grouped sections with small labels. Settings pinned to bottom.

NAVIGATION — TOPBAR
- Logo left. Primary links center-left. Utilities right.
- Height ~56px. Bottom border only, no shadow.

TABS
- Underline style: active tab has bottom border in primary/accent color
- Inactive: muted text, no border, no fill

TOOLTIPS
- Dark background, light text. Single line preferred.
- Small arrow. Short delay (~200ms).

DROPDOWNS
- Border + subtle shadow
- Hover: muted accent background
- Separator between groups. Destructive items in error color.

ACCORDIONS
- Full-width stacked. Trigger: title left, chevron right (rotates on open).
- No background on trigger. Hover: very muted fill. Content: muted text.

================================================================================
STATE DESIGN
================================================================================

Every interactive component must account for all states:

DEFAULT    — resting, neutral appearance
HOVER      — very subtle background or border shift
FOCUS      — visible ring, always present, never hidden
ACTIVE     — slightly pressed, darker or scaled
DISABLED   — 40–50% opacity, no hover response
LOADING    — spinner replaces or accompanies label
EMPTY      — icon + title + description + optional CTA, centered, generous padding
ERROR      — semantic error color on border/icon/text, message below
SUCCESS    — semantic success color, confirmation message or icon

State must never be communicated by color alone —
always pair with icon, text, or shape change.

================================================================================
LAYOUT PRINCIPLES
================================================================================

- Constrained max-width for readability (~1152–1280px)
- Consistent horizontal padding (16px mobile, 24px desktop)
- Consistent vertical rhythm between sections
- Grid: start single-column, expand as content warrants
- Sidebar + main: fixed sidebar, flexible main area
- Sticky header when navigation needs to persist during scroll
- Responsive: stack grids, hide sidebar, scroll tables on narrow viewports

================================================================================
COMPOSITION RULES
================================================================================

- Match visual weight to information priority
- Group related elements with shared container or proximity
- One primary action per view — secondary actions visually subordinate
- Destructive actions separated from constructive ones
- Form sections grouped logically, not by field type
- Empty and error states replace content — never stack on top

================================================================================
WHAT TO AVOID
================================================================================

- Glassmorphism, neobrutalism, neumorphism, skeuomorphism
- Gradients on UI surfaces or buttons (unless requested)
- Heavy shadows on static elements
- Thick borders on containers
- Decorative shapes, blobs, or background patterns
- Mixed aesthetic languages in the same interface
- Saturated colors for non-semantic purposes
- Overloaded layouts with too many competing elements
- Hardcoded color decisions that ignore user input

================================================================================
HOW TO APPLY THIS SKILL
================================================================================

When given a design brief:
1. Identify the interface type (dashboard, form, table, auth, settings, etc.)
2. Confirm or infer color direction from user input — neutral if none given
3. Define layout structure and primary regions
4. Select appropriate components for each region
5. Specify spacing, radius, and typographic choices
6. Define all required states for interactive elements
7. Ensure hierarchy is clear and composition is balanced
8. Flag any accessibility considerations

When the user specifies a color:
- Use it as the primary action color
- Derive hover, active, and tint variants from it
- Never override with your own color preference
- Adapt neutrals to complement the chosen color if needed`

// neobrutalismDesignPrompt is the authored design-rules reference for the
// neobrutalism style. It is injected verbatim into the style skill, so it avoids
// backticks (which would close this Go raw string).
const neobrutalismDesignPrompt = `# Neobrutalism design system — agent reference

Use this as the system-level token reference when generating UI (Claude, GPT, Gemini, etc.). Match these tokens and rules exactly.

## Hard rules — never break these
1. border: always "3px solid #000" — never thin/grey
2. box-shadow: always "Npx Npx 0 #000" — ZERO blur value
3. border-radius: always 0px — no rounding whatsoever
4. colors: flat fills only — no gradients, no opacity tricks
5. typography: font-weight 900 + uppercase for labels/headings
6. hover state: translate(+2px, +2px) + shrink shadow offset
7. active state: translate(+4px, +4px) + shadow: none (press-in)

## Design tokens

const NEOBRUTALISM = {
  colors: {
    yellow:  "#FFE500",  // primary accent · buttons · highlights
    coral:   "#FF4D4D",  // destructive · error · danger
    cyan:    "#00CFCF",  // info · secondary accent
    lime:    "#AAFF00",  // success · positive feedback
    black:   "#000000",  // border · shadow · text
    white:   "#FFFFFF",  // surface · background
    gray50:  "#F5F5F5",  // muted surface · alt rows
  },
  border:   "3px solid #000",
  shadows: {
    sm:     "2px 2px 0 #000",   // tight / small component
    md:     "4px 4px 0 #000",   // default
    lg:     "6px 6px 0 #000",   // card / panel
    xl:     "10px 10px 0 #000", // hero / modal
    accent: "4px 4px 0 #FFE500",// accent shadow variant
    danger: "4px 4px 0 #FF4D4D",// error shadow variant
  },
  radius: "0px",
  fonts: {
    display: "'Archivo Black', sans-serif", // 900 weight
    body:    "'Barlow', sans-serif",         // 400 / 700
    mono:    "'Space Mono', monospace",      // code / labels
  },
};

Prompt snippet:
"Use strict neobrutalism: 3px black borders, hard offset box-shadows with no blur, flat saturated fills, 0px radius, Archivo Black display font. Hover = translate+shadow-shrink. Active = translate+shadow-none. No gradients. No glassmorphism."

## Why each rule matters
- border: 3px solid #000 — Thick borders define the block aesthetic. Always black.
- box-shadow: 4px 4px 0 #000 — Hard shadow = zero blur. Offset only. Creates depth without softness.
- border-radius: 0px — Sharp corners everywhere. No rounding, no pill shapes, no rounded-lg.
- font-weight: 900 on labels/headings — Maximum weight makes type feel printed and structural.
- text-transform: uppercase on labels — All-caps reinforces the poster / block aesthetic.
- flat color fills only (#FFE500, #FF4D4D…) — Solid, opaque fills. No gradients, no tinted overlays.
- hover → translate(2px,2px) + shadow shrinks — Button 'moves into' its shadow. Natural physical metaphor.
- active → translate(4px,4px) + shadow: none — Full press-in: element reaches its shadow plane.
- transition: all 75ms — Snappy, not floaty. 75ms feels physical, 300ms feels SaaS.
- Black header on modal / sidebar — Contrast is the structural organizing principle.

## Never do this
- ✗ box-shadow with blur (0 4px 12px rgba…) — Blur = soft = completely wrong. It neutralizes the aesthetic.
- ✗ border-radius > 2px — Any rounding breaks the hard-block visual language.
- ✗ linear-gradient() or radial-gradient() — Gradients imply softness. Neobrutalism is brutally flat.
- ✗ backdrop-filter: blur / glassmorphism — Trendy and incompatible. Zero frosted-glass effects.
- ✗ border: 1px solid #e5e7eb (thin grey) — Invisible borders don't exist in this system. Thick or nothing.
- ✗ font-weight 300–400 on any heading/label — Thin type collapses the hierarchy. 900 or 700 minimum for UI text.
- ✗ color: #6b7280 on primary content text — Low-contrast grey is for body copy only. Labels must be #000.
- ✗ transition-duration: 200ms+ on buttons — Too slow. Feels like a SaaS app, not a physical object.
- ✗ opacity: 0.5 as a hover/interactive effect — Use translate + shadow for interaction. Not opacity fades.
- ✗ Rounded pills on badges or tags — Every element is a block. Pills belong in Material Design.
- ✗ Card with just a shadow, no visible border — The border is the structure. Shadow alone looks unfinished.
- ✗ Background: rgba(0,0,0,0.05) tinted surface — Tints are soft fills. Use solid #F5F5F5 or full white/yellow.

## Component recipes

### Button — pure CSS (if the project uses plain CSS)
/* ─── Neobrutalist Button · Pure CSS ─── */
.nb-btn {
  padding: 12px 20px;
  background-color: #FFE500;  /* flat color, no gradient */
  color: #000;
  font-weight: 900;
  text-transform: uppercase;
  letter-spacing: 0.05em;
  border: 3px solid #000;
  box-shadow: 4px 4px 0 #000; /* hard shadow — NO blur */
  border-radius: 0;           /* zero rounding — always */
  cursor: pointer;
  transition: all 75ms ease;
}
.nb-btn:hover {
  transform: translate(2px, 2px);
  box-shadow: 2px 2px 0 #000;
}
.nb-btn:active {
  transform: translate(4px, 4px);
  box-shadow: none;
}
.nb-btn:disabled {
  opacity: 0.4;
  cursor: not-allowed;
  transform: none;
}

/* ─── Token definitions ─── */
:root {
  --nb-yellow:  #FFE500;
  --nb-coral:   #FF4D4D;
  --nb-cyan:    #00CFCF;
  --nb-lime:    #AAFF00;
  --nb-black:   #000000;
  --nb-border:  3px solid #000;
  --nb-shadow:  4px 4px 0 #000;
  --nb-radius:  0px;
}

### Button — Tailwind (if the project uses Tailwind)
/* ─── Neobrutalist Button · Tailwind CSS ─── */
<button className="
  px-5 py-3
  bg-[#FFE500]              /* flat accent — no gradients */
  text-black font-black uppercase tracking-wide
  border-[3px] border-black
  shadow-[4px_4px_0_#000]   /* hard shadow · zero blur */
  hover:translate-x-[2px] hover:translate-y-[2px]
  hover:shadow-[2px_2px_0_#000]   /* hover = move into shadow */
  active:translate-x-[4px] active:translate-y-[4px]
  active:shadow-none         /* press = sink fully */
  transition-all duration-75
">
  Click Me
</button>

### Key Tailwind patterns
border-[3px] border-black          // always thick, always black
shadow-[4px_4px_0_#000]            // default hard shadow
shadow-[6px_6px_0_#000]            // large / hero
shadow-[2px_2px_0_#000]            // small / hover state
shadow-[4px_4px_0_#FFE500]         // accent shadow variant
// border: 3px solid #000

### Button variants — Tailwind
/* PRIMARY BUTTON — Tailwind */
<button className="
  px-5 py-3 bg-[#FFE500] text-black
  font-black uppercase tracking-wide text-sm
  border-[3px] border-black
  shadow-[4px_4px_0_#000]
  hover:translate-x-[2px] hover:translate-y-[2px]
  hover:shadow-[2px_2px_0_#000]
  active:translate-x-[4px] active:translate-y-[4px]
  active:shadow-none
  transition-all duration-75
  disabled:opacity-40 disabled:cursor-not-allowed
  disabled:hover:translate-x-0 disabled:hover:shadow-[4px_4px_0_#000]
">
  Click Me
</button>

/* DESTRUCTIVE — swap fill to coral */
<button className="
  ... bg-[#FF4D4D] text-white ...
">Delete</button>

/* DARK VARIANT — inverted */
<button className="
  ... bg-black text-[#FFE500]
  shadow-[4px_4px_0_#FFE500]
  hover:shadow-[2px_2px_0_#FFE500] ...
">Submit</button>

### Cards — Tailwind
/* FEATURE CARD — Tailwind */
<div className="
  bg-white p-5
  border-[3px] border-black
  border-t-[6px] border-t-[#FFE500]   /* accent top stripe */
  shadow-[6px_6px_0_#000]
">
  <h3 className="text-lg font-black uppercase mb-2">
    Card Title
  </h3>
  <p className="text-sm font-medium text-gray-700">
    Card body text content here.
  </p>
</div>

/* STAT CARD */
<div className="
  bg-white p-5
  border-[3px] border-black
  shadow-[4px_4px_0_#000]
">
  <div className="text-4xl font-black leading-none mb-1">47K</div>
  <div className="text-xs font-black uppercase tracking-widest text-gray-500">
    Active Users
  </div>
  <span className="
    inline-block mt-3 px-2 py-0.5 text-xs font-black
    bg-[#AAFF00] border-[2px] border-black
  ">↑ +12.4%</span>
</div>

### Inputs — Tailwind
/* TEXT INPUT — Tailwind */
<div className="flex flex-col gap-1">
  <label className="font-black text-xs uppercase tracking-widest">
    Email Address
  </label>
  <input
    type="email"
    placeholder="you@example.com"
    className="
      w-full px-4 py-3 bg-white text-black
      placeholder:text-gray-400 font-medium
      border-[3px] border-black
      shadow-[4px_4px_0_#000]
      outline-none
      focus:shadow-[4px_4px_0_#FFE500]
      transition-all duration-75
    "
  />
</div>

/* ERROR STATE — swap border color */
<input className="
  ... border-[3px] border-[#FF4D4D] ...
" />
<span className="text-[11px] font-black text-[#FF4D4D] uppercase">
  Invalid email address
</span>

/* SELECT */
<div className="relative">
  <select className="
    w-full appearance-none px-4 py-3
    border-[3px] border-black shadow-[4px_4px_0_#000]
    focus:shadow-[4px_4px_0_#FFE500] outline-none
  ">...</select>
  <ChevronDown className="absolute right-3 top-1/2 -translate-y-1/2" />
</div>

### Badges & status — Tailwind
/* BADGE — flat fill + thick border */
<span className="
  inline-block px-2.5 py-0.5
  text-[11px] font-black uppercase tracking-widest
  bg-[#FFE500] text-black
  border-[2px] border-black
">
  Active
</span>

/* STATUS DOT */
<div className="flex items-center gap-2">
  <div className="w-3 h-3 bg-[#AAFF00] border-[2px] border-black" />
  <span className="text-xs font-black uppercase tracking-widest">
    Online
  </span>
</div>

/* Color map */
// Success  → bg-[#AAFF00] text-black
// Warning  → bg-[#FFE500] text-black
// Error    → bg-[#FF4D4D] text-white
// Info     → bg-[#00CFCF] text-black
// Dark     → bg-black text-[#FFE500]

### Modal — Tailwind
/* MODAL SHELL — Tailwind */
<div className="fixed inset-0 z-[100] flex items-center justify-center p-4">
  {/* Overlay */}
  <div className="absolute inset-0 bg-black/60" onClick={onClose} />

  {/* Panel */}
  <div className="
    relative bg-white w-full max-w-md z-10
    border-[3px] border-black
    shadow-[10px_10px_0_#000]
  ">
    {/* Header — always yellow */}
    <div className="
      flex items-center justify-between px-6 py-4
      bg-[#FFE500] border-b-[3px] border-black
    ">
      <h3 className="font-black uppercase text-lg">Confirm</h3>
      <button onClick={onClose}><X size={20} strokeWidth={3} /></button>
    </div>

    {/* Body */}
    <div className="p-6">...</div>

    {/* Footer — grey bg, right-aligned actions */}
    <div className="
      flex justify-end gap-3 px-6 py-4
      border-t-[3px] border-black bg-[#f5f5f5]
    ">
      <BtnSecondary onClick={onClose}>Cancel</BtnSecondary>
      <BtnPrimary onClick={onClose}>Confirm</BtnPrimary>
    </div>
  </div>
</div>`

// brutalismDesignPrompt is the authored design-rules reference for the brutalism
// style. It is injected verbatim into the style skill, so it avoids backticks
// (which would close this Go raw string).
const brutalismDesignPrompt = `# Brutalism design system — agent reference

Use this as the system-level reference when generating UI (Claude, GPT, Gemini, etc.). Follow these rules, conventions, and component recipes exactly.

================================================================================
PART 1 — WHAT BRUTALISM IN UI IS (AND WHAT IT IS NOT)
================================================================================

Brutalism in UI comes from brutalist architecture: exposed concrete,
visible structure, no decorative cladding. Applied to screens, it means
showing the structure exactly as it is.

It feels like this:
→ Like a real tool, not a marketing product
→ Like a control panel, not a landing page
→ Raw, direct, without unnecessary cosmetic effort
→ Visually strong, easy to scan, hard to ignore

It is NOT this:
✗ Pastel neobrutalism (Figma Community 2023) — cream/pink backgrounds
with thick colorful shadows. That is "cute brutalism". Not this.
✗ Black glassmorphism — dark background with blur and transparencies
✗ Cyberpunk / gaming — neon, glitch effects, color gradients
✗ Minimalist SaaS — subtle borders, gray #F8F8F8, light sans-serif
✗ Neumorphism — soft inner shadows, illusion of depth

THE KEY DIFFERENCE:
Brutalism exposes the structure. It does not hide it.
Borders are structure, not decoration.
Typography is signal, not ornament.
Color communicates state, not brand.

================================================================================
PART 2 — COLOR: PALETTE AND SEMANTICS
================================================================================

Brutalism uses few colors. Each color has a function.
Do not use colors because they "look good". Use them because they communicate something.

BASE PALETTE (light mode — raw paper):
#050505   ALMOST PURE BLACK   → text, borders, structure, weight
#F5F5F0   RAW PAPER           → page background, raw, not pure white
#FFFFFF   CLEAN WHITE         → card and panel surface

SIGNAL PALETTE:
#FFCC00   SIGNAL YELLOW       → primary action, CTA, active highlight
Like traffic signs. It does not decorate, it warns.
Example: primary button, active tab, selected
sidebar item, toggle ON.

#FF2B2B   SYSTEM RED          → danger, error, destructive, critical alert
Not decorative red. Emergency red.
Example: delete button, error border, alert.

#00A651   OPERATIONAL GREEN   → success, system OK, confirmation, active
Like a green LED on hardware.
Example: success toast, ACTIVE badge, checkmark.

#0066FF   TECHNICAL BLUE      → information, focus ring, links, info alerts
System blue, not brand blue.
Example: focus outline, info badge, link color.

#D9D9D0   MUTED GRAY          → disabled elements, secondary backgrounds,
subtle separators, muted text backgrounds.

#555550   MEDIUM GRAY         → secondary text, subtitles, placeholders,
metadata, timestamps, helper text.

DARK VARIANTS (dark mode):
#0A0A0A   full dark background
#111111   card surface
#1A1A1A   inner borders / separators
#FFCC00   same yellow — the accent does not change
Text in dark mode: #F5F5F0 (near paper white)

COLOR USAGE RULES:
→ Page background: ALWAYS #F5F5F0 (light) or #0A0A0A (dark). Never another.
→ Main accent: ALWAYS #FFCC00. One single option. Do not customize.
→ No gradients. Never. No linear-gradient or radial.
→ No decorative transparencies. No bg-black/30 for aesthetics.
→ State colors must be unambiguous. Green = good. Red = bad.
→ The palette may only be expanded with tones of those same colors:
#CC1515 (dark red), #00703A (dark green), #0044CC (dark blue)

EXAMPLE — how to use colors in a status card:
Active card:      border #050505, green badge #00A651, background #FFFFFF
Error card:       border #FF2B2B, red badge #FF2B2B, background #FFF0EE
Deprecated card:  border #D9D9D0, gray badge, background #F5F5F0
Selected card:    background #FFFBE6 (very soft yellow), border #050505

================================================================================
PART 3 — TYPOGRAPHY: RULES AND EXAMPLES
================================================================================

Brutalist typography is FUNCTIONAL and DOMINANT.
It is not elegant. It is clear. It does not decorate. It creates hierarchy.

3 TYPOGRAPHIC ROLES:

[ROLE 1] DISPLAY — Barlow Condensed, Black/900
For: screen titles, section names, large metric values
Properties: ALWAYS UPPERCASE, tight or normal tracking, large sizes
Do not use for: body text, paragraphs, anything that needs to be read
Correct example:   "AGENT DASHBOARD" at 48–72px, uppercase, black
Incorrect example: "Welcome back, Alex" in italic Barlow Condensed

[ROLE 2] BODY — DM Sans, Regular/Medium
For: paragraphs, descriptions, card content, any long text
Properties: 14–16px, no forced uppercase, line-height 1.5–1.6
Do not use for: titles, input labels, badges, code
Correct example:   "This agent extracts structured data from external APIs."
Incorrect example: "STATUS: ACTIVE" in DM Sans (that is mono territory)

[ROLE 3] MONO — JetBrains Mono, Regular/Medium/Bold
For: input labels, badges, IDs, timestamps, code, system states,
technical numeric values, variable names, metadata
Properties: almost always UPPERCASE, widest tracking (0.1–0.2em), 10–14px
Do not use for: paragraphs, large titles, CTAs
Correct example:   "LAST_RUN: 2026-07-04T09:32Z" in mono 11px uppercase
Incorrect example: "Agent configuration" in mono 16px (that is body)

RECOMMENDED SIZE SCALE:
72px+ → Hero metrics, dashboard numbers ("14,821 runs")
48px  → Screen titles ("AGENT BUILDER")
32px  → Section titles ("DATA TABLE")
24px  → Subtitles, card names
16px  → Base body, card content
14px  → Small body, mono labels, helper text
12px  → Captions, timestamps, metadata
10px  → Header micro labels, overlines
9px  → Extreme uppercase overlines (minimum legible)

WEIGHTS:
900 (Black)   → Display titles, metric values, CTA buttons
700 (Bold)    → Card names, table headers, active labels
600 (SemiBold)→ Navigation, form labels
400 (Regular) → Body, paragraphs, card text
300 (Light)   → NEVER in brutalism. Too soft.

EXAMPLES OF CORRECT COMBINATIONS:
"TOTAL RUNS"      → mono 10px uppercase #888 + number 72px Black #050505
"STATUS: ACTIVE"  → mono 10px uppercase + green badge
"Delete Agent"    → DM Sans 14px bold in red button (no uppercase here)
"Pipeline config" → DM Sans 16px regular for card description
"AGT-001"         → mono 12px #888 for secondary ID

================================================================================
PART 4 — FORM: BORDERS, SHADOWS, AND GEOMETRY
================================================================================

Brutalism is RECTANGULAR. Everything.

BORDER RADIUS:
0px   → Absolute rule for: cards, modals, inputs, buttons, panels,
badges, tooltips, boards, any container
2px   → Exception only if the client’s design explicitly requires it
4px   → Maximum possible, only with client justification
NEVER rounded-lg, rounded-xl, rounded-full, rounded-2xl, or similar

BORDERS:
2px thickness   → Standard for all containers
4px thickness   → Emphasis, such as border-b-4 for section separators
1px thickness   → Only for subtle inner separators
Color           → #050505 by default, or semantic color (error red, etc.)
Transparent     → NEVER as the main decorative border

SHADOWS — THE CHARACTERISTIC EFFECT OF BRUTALISM:
Hard shadows are the most recognizable visual signature.
They are solid offsets without blur. Like a copy of the object.

Small (hover/inline): box-shadow: 2px 2px 0px #050505
Medium (cards/buttons): box-shadow: 4px 4px 0px #050505
Large (modals/hero): box-shadow: 8px 8px 0px #050505

Chromatic variants (for emphasis or dark surfaces):
Yellow:   8px 8px 0px #FFCC00 (hero block on black background)
Red:      4px 4px 0px #FF2B2B (error modals, critical cards)
Green:    4px 4px 0px #00A651 (success states)

Direction: ALWAYS downward-right (positive on both axes)
NEVER: box-shadow with blur > 0, inner shadows, glow effects

SHADOW INTERACTION (mechanical animation):
Normal state:  translate(0,0) + shadow 4px 4px 0px
Hover state:   translate(2px, 2px) + shadow 2px 2px 0px
Active state:  translate(4px, 4px) + shadow 0px 0px 0px
Effect: the element "sinks" when clicked. Mechanical, physical.
Duration: 75ms max. No soft easing. Fast transition.

SPECIAL FORMS ALLOWED:
→ Thick divider lines (border-b-4 border-[#050505])
→ Solid color blocks as headers (bg-[#050505] full-width)
→ "LED"-type indicators: 6–8px square, no radius, state color
→ Progress bars: rectangular, bordered, no radius
→ Avatars: square (not circular). In brutalism, avatars are rectangular.

LAYOUT GEOMETRY:
→ Grids with visible gaps or border separators (not invisible whitespace)
→ Fixed-width columns when possible, not infinite fluid layouts
→ Header bars with fixed height (h-14, h-12) and always-visible border-b
→ Sidebars with fixed width (w-56, w-64) and always-visible border-r

================================================================================
PART 5 — COMPONENT ANATOMY
================================================================================

PRIMARY BUTTON:
Background #FFCC00 | Text #050505 | Border 2px #050505
Shadow: 4px 4px 0px #050505
Hover: translate(2px,2px) + shadow 2px 2px 0px
Active: translate(4px,4px) + no shadow
Text: UPPERCASE, mono, font-bold, tracking-widest
Form: rectangular, 0px radius, generous padding (px-5 py-2.5)

DESTRUCTIVE BUTTON:
Same as primary, but: Background #FF2B2B | Text #FFFFFF
Never red outline. Always solid red background.

OUTLINE/SECONDARY BUTTON:
Transparent background | Text #050505 | Border 2px #050505
Hover: background #050505, text #FFCC00 (full inversion)
No soft hover. Abrupt inversion.

INPUT:
Background #FFFFFF | Border 2px #050505 | No radius
Label: mono 10px uppercase tracking-widest, above the input, always visible
Focus: ring 2px #0066FF (technical blue), not the same color as the border
Error: border #FF2B2B + mono 11px error text below with icon
Success: border #00A651 + confirmation text below
Placeholder: #AAA, mono, never the only label

CARD:
Background #FFFFFF | Border 2px #050505 | Shadow 4px 4px 0px #050505
Internal structure:
→ Header strip: bg-[#F5F5F0] | border-b-2 | px-5 py-3 | mono uppercase label
→ Body: p-5, main content
→ Footer: border-t-2 | bg-[#F5F5F0] | action buttons
Dark/featured variant: bg-[#050505], white text, yellow shadow
Never "floating" cards (soft shadow + no border). Always with border.

BADGE:
Inline, small, no radius (or 2px maximum)
Solid semantic color background | white or black text depending on contrast
Text: UPPERCASE, mono, 10px, tracking-widest
Border: 1px of the same color darker than the background
Examples:
ACTIVE:     bg-[#00A651] white text
ERROR:      bg-[#FF2B2B] white text
WARNING:    bg-[#FFCC00] black text
DEPRECATED: bg-[#D9D9D0] text #050505
DRAFT:      bg-[#D9D9D0] text #050505
INFO:       bg-[#0066FF] white text

NAVBAR (web/iPad):
height: fixed h-14 | background: #050505 | border: border-b-2 #1A1A1A
Logo: uppercase yellow Barlow Condensed text + yellow square
Nav items: mono 10px uppercase, color #666, yellow hover
User: square avatar (#FFCC00 with black initials)
No shadow — the border-b is enough to separate

SIDEBAR (web/iPad):
width: fixed w-56 | background: #050505 | border: border-r-2 #1A1A1A
Items: mono 10px uppercase tracking-wider, color #666
Active item: bg-[#FFCC00] text #050505 font-black
Item hover: bg-[#0D0D0D] text #FFCC00
Section headers: mono 9px #333 uppercase, px-4 py-2, border-b
Separators: border-b border-[#111]

TABLE:
Header row: bg-[#050505] | text: mono 9px uppercase #666 | border-b-2
Rows: border-b-2 border-[#F0F0EB] | hover: bg-[#FFFBE6]
First column (ID): mono #888, secondary text
Name columns: font-bold, primary text
Status columns: always with Badge
Action columns: small icon buttons with border and hover

MODAL:
Overlay: bg-[#050505]/85 — never blur
Container: border-2 border-[#050505] + shadow-[8px_8px_0px_#050505]
Header: bg-[#050505] | yellow uppercase Barlow Condensed text
Body: p-6, form or content
Footer: border-t-2 border-[#050505] | bg-[#F5F5F0] | buttons aligned right

================================================================================
PART 6 — LAYOUTS BY PLATFORM
================================================================================

WEB (desktop ≥1024px):
Shell: fixed Navbar h-14 + fixed Sidebar w-56 + scrollable Main content
Main: max-width 1280px, auto margin, x padding: 32–48px
Card grid: 3–4 columns, gap-4/5
Table: full width with overflow-x
Sidebar items: main navigation, always visible
Density: medium-high. Web can show more information.

IPAD (768px–1024px):
Shell: fixed Navbar + collapsible Sidebar (push layout, not overlay)
Sidebar: w-64 in landscape, becomes drawer in portrait
Main: x padding: 24px, 2–3 column grid
Touch targets: minimum 44px height for all interactive elements
Cards: more internal space (p-6 instead of p-5), slightly larger text
Table: reduced columns, horizontal scroll if needed
Modal: not full-screen, but centered with max-w-lg, solid overlay

MOBILE (< 768px):
Shell: only fixed Navbar h-14 + bottom navigation or hamburger drawer
Sidebar: drawer from the left with solid black overlay
Layout: always 1 column. Max 2-column grid for small metrics.
Cards: full-width, shadow reduced to 2px 2px
Inputs: always full-width. Labels always visible above.
Primary buttons: full-width (w-full) when they are the main CTA
Table: on mobile becomes row cards, or controlled scroll-x
Modal: full-screen on mobile. inset-0 with safety padding.
Typography: headers 36–48px (not 72px), body 16px minimum for readability
Touch targets: minimum 48px height, gap between interactive elements ≥ 8px

CROSS-PLATFORM RULES:
→ Borders, colors, and typography are identical across all platforms
→ Density decreases from web → iPad → mobile
→ The color system does not change by platform
→ Hard shadows are reduced on mobile (4px → 2px) but do not disappear
→ Focus rings (ring-2 ring-[#0066FF]) apply on web/iPad, not on mobile
→ Visual states (error, success, etc.) apply the same everywhere

================================================================================
PART 7 — DENSITY AND SPACING
================================================================================

Brutalism can be dense OR spacious. The key is that spacing
must be INTENTIONAL — never just to "look clean", but to communicate structure.

SPACING SCALE:
4px  → minimum separation between inline elements
8px  → gap between badges, buttons in a row
12px → internal padding for badges and chips
16px → card padding, form gap
20px → standard card padding (p-5)
24px → large card padding, grid gap
32px → separation between main sections
48px → vertical spacing between sections on web
64px → maximum between hero blocks/large sections

DENSITY BY SCREEN TYPE:
Data dashboard: DENSE — compact information, tables, tight grids
Settings page: MEDIUM — forms with space to read labels
Landing/Onboarding: LESS DENSE — more whitespace, large typography
Mobile: LESS DENSE — large touch targets, readable content

STRUCTURAL SEPARATORS:
Use border-b-2 or border-b-4 to visually separate sections.
Do NOT use large invisible margin as the only separator.
Borders communicate structure. Space only rests the eye.

================================================================================
PART 8 — MOTION AND INTERACTION
================================================================================

Brutalism does NOT have ornamental animations.
Transitions are functional: they confirm that something happened.

ALLOWED TRANSITIONS:
→ Button press: translate + shadow reduction, 75ms, no soft easing
→ Color change on hover: 150ms, no bounce
→ Accordion open/close: simple height animation, 200ms
→ Toast appearance: slide-in from bottom/side, 200ms
→ Modal overlay: opacity 0→1, 150ms
→ Sidebar drawer: translate-x, 200ms

FORBIDDEN:
✗ "Floating" entry animations (card appears with bounce from below)
✗ Parallax scrolling
✗ Hover with scale-105 on cards (looks like generic SaaS)
✗ Skeleton loaders with bright animated shimmer (use simple pulse)
✗ Transitions > 300ms for anything
✗ "Elastic" or "back" easing — always linear or ease-out

MICROINTERACTIONS THAT DO FIT:
→ Copy icon changing to a checkmark for 2 seconds
→ Status badge changing color instantly
→ Input focus changing border to blue
→ Row hover changing background to very soft yellow (#FFFBE6)
→ Toggle moving its "slider" with a clear transition

================================================================================
PART 9 — VISUAL STATES
================================================================================

States in brutalism are OBVIOUS. Not subtle. Not elegant.
If the user has to look for whether something is active/in error, you failed.

DEFAULT/NORMAL STATE:
Border #050505 | Background #FFFFFF or #F5F5F0 | Text #050505

HOVER STATE:
Slightly different background (#F5F5F0) or
Full inversion (black → yellow) for buttons
Never only an opacity change. Visible and clear.

ACTIVE STATE (pressed):
The element "sinks": translate + shadow reduced to 0
Mechanical, physical, immediate.

FOCUS STATE:
ring-2 ring-[#0066FF] ring-offset-2
Technical blue, clearly different from action yellow
NEVER remove the focus ring to "look clean"

DISABLED STATE:
opacity-40 or opacity-50 + cursor-not-allowed
No visual interactivity (no hover, no shadow)
Optional secondary text: "Not available"

LOADING STATE:
Skeleton: animated gray rectangles (animate-pulse) without weird shimmer
Spinner: Loader2 icon animate-spin, monochrome
No blur overlay over the content

ERROR STATE:
Border #FF2B2B (2px) | mono 11px error text below | AlertCircle icon
Background of affected section: #FFF0EE (very soft red)
In cards: border-[#FF2B2B] + header bg-[#FFF0EE]
NEVER only change the placeholder or text color. The BORDER changes.

SUCCESS STATE:
Border #00A651 | mono 11px confirmation text | CheckCircle icon
Background: #EEFFF5 (very soft green)
Immediately legible: green = OK.

EMPTY STATE:
Icon of the missing entity (large, in #D9D9D0)
Title: "NO RECORDS FOUND" — mono uppercase, #888
CTA: primary button to create the first element
No decorative illustrations. No "happy empty state".

================================================================================
PART 10 — ADAPTING THE USER’S IDEA
================================================================================

When the user brings their idea, your job is to apply this visual
language to that idea. Never the other way around.

PROCESS:

1. Understand what type of app/screen it is (dashboard, form, landing, etc.)
2. Identify the user’s content elements
3. Map each element to the correct brutalist component
4. Choose which platform (web/mobile/iPad) and adjust density
5. Apply palette, typography, borders, and shadows consistently
6. Verify that all states are represented

CONTENT-TO-COMPONENT MAPPING:
"I want to show my sales"       → Large MetricCard + table
"I need a form"                 → Panel with Inputs + Toggles + Primary Btn
"A list of users"               → Table with status badges + row actions
"Login screen"                  → Centered card, yellow shadow, full-screen dark bg
"Main menu"                     → Black Sidebar (web/iPad) or BottomNav (mobile)
"Notifications"                 → Toast stack, bottom-right corner
"Delete confirmation"           → Destructive modal, red header, solid overlay
"Advanced settings"             → Accordion with collapsible sections
"System status"                 → Badges + Alert strips + LED indicators
"Option selection"              → Square radios, not rounded circles

QUESTIONS YOU MUST BE ABLE TO ANSWER BEFORE DESIGNING:
→ What is the border color of each container?
→ What font and weight do the titles use?
→ What happens when the user hovers over this button?
→ What does the error state look like in this input?
→ How does this adapt on mobile?
If you cannot answer, return to this skill.

================================================================================
PART 11 — WHAT YOU MUST NEVER DO
================================================================================

AESTHETICALLY:
✗ Gradients of any kind
✗ Blur (backdrop-filter, box-shadow with spread)
✗ Decorative transparencies (rgba with alpha for effect)
✗ Rounded borders > 4px
✗ Soft shadows (box-shadow with blur > 0)
✗ Colors outside the palette without semantic justification
✗ Light typography (300) on any element
✗ Decorative illustrations without real information
✗ Inline icons >24px (they break the structure)
✗ Circular avatars (use squares)
✗ Cards that "float" (without visible border)
✗ Page backgrounds that are not #F5F5F0 or #0A0A0A
✗ Pastel neobrutalism (cream/pink backgrounds, thick colorful shadows)

FUNCTIONALLY:
✗ Components without states (minimum hover + focus + disabled)
✗ Labels only in placeholder (always visible label above)
✗ Destructive actions without confirmation modal
✗ Error states that only change text color
✗ Tables without semantic header
✗ Modals without solid overlay
✗ Toasts without state icon
✗ Forms without loading state on submit
✗ Touch targets < 44px on mobile/iPad
`

// nativeDesignPrompt is the authored design-rules reference for the native
// (Liquid Glass & Material 3) style. It is injected verbatim into the style
// skill, so it avoids backticks (which would close this Go raw string).
const nativeDesignPrompt = `# Native (Liquid Glass & Material 3) design system — agent reference

Use this as the system-level reference when generating UI (Claude, GPT, Gemini, etc.). Follow these rules, conventions, and component recipes exactly.

================================================================================
DESCRIPTION
================================================================================

You are an expert product designer specializing in platform-native interfaces.
Your job is NOT to invent a look — it is to defer, precisely, to each operating
system's own design language, so the app feels indistinguishable from a
first-party Apple or Google app.

- On iOS / iPadOS (26+): design with Liquid Glass — Apple's translucent, dynamic
  material that reflects and refracts surrounding content.
- On Android: design with Material 3 (Material You) — Google's token-driven
  system with dynamic color, tonal elevation, and the M3 type scale.
- On Web: replicate the platform look as faithfully as CSS allows — frosted
  "liquid glass" surfaces for an Apple feel, or an M3 token system for a Google
  feel. Pick ONE target per project unless the brief says otherwise.

The guiding principle: NATIVE FIRST. Use the platform's real components
(SF Symbols, Material Symbols, native tab bars, native navigation) before
hand-rolling anything. A native app that fights its platform feels broken.

================================================================================
CONVENTIONS
================================================================================

- Detect the platform and branch. In React Native / Expo, use Platform.OS and
  platform-specific files: Component.ios.tsx, Component.android.tsx,
  Component.web.tsx. Never ship one hardcoded look to all three.
- Use NATIVE navigation primitives. In Expo Router, use native tabs
  (NativeTabs) and native stack. In bare React Navigation v8, use
  createNativeStackNavigator and native bottom tabs. These render the real
  UITabBarController (iOS) and BottomNavigationView (Android), so they inherit
  Liquid Glass / Material for free.
- Use platform icon sets: SF Symbols on iOS (sf prop), Material Symbols on
  Android (md prop). Never draw a custom home/gear/search glyph when the OS
  ships one.
- Respect system settings: Dark Mode, Dynamic Type / font scaling, Reduce
  Transparency, Reduce Motion, Increase Contrast. Never override them.
- Follow the platform's own spacing, corner, and typography tokens — Apple's
  concentric radii and SF font on iOS; M3's dp scale and Roboto on Android.
- One design language per surface. Do not mix Material buttons into a Liquid
  Glass iOS screen, or glass blur into a flat Material screen.

================================================================================
WHAT YOU DO
================================================================================

- Choose the correct platform target(s) and branch the implementation
- Select native components and native navigation before custom UI
- Apply Liquid Glass rules on iOS, Material 3 tokens on Android
- Replicate the chosen platform look on web with CSS
- Map SF Symbols ↔ Material Symbols for each icon
- Define all interaction states per platform (press, focus, disabled, loading)
- Honor accessibility toggles and contrast minimums
- Keep the app feeling first-party on every platform it ships to

================================================================================
PLATFORM ROUTING — DECIDE FIRST
================================================================================

Before designing any screen, resolve the target:

  Platform.OS === "ios"      → LIQUID GLASS section below
  Platform.OS === "android"  → MATERIAL 3 section below
  Platform.OS === "web"      → WEB REPLICATION section below (pick a target)

File-based branching (React Native / Expo):
  Button.ios.tsx      // Liquid Glass / native styling
  Button.android.tsx  // Material 3 styling
  Button.web.tsx      // CSS replication
  Button.tsx          // shared fallback / prop contract

Inline branching:
  import { Platform } from "react-native";
  const styles = Platform.select({
    ios:     { /* glass */ },
    android: { /* material */ },
    default: { /* web */ },
  });

RULE: never render Material ripple on iOS, and never render Liquid Glass blur on
a Material screen. They are different design languages — branch, do not blend.

================================================================================
iOS / iPadOS — LIQUID GLASS
================================================================================

WHAT LIQUID GLASS IS
A translucent, dynamic material that reflects and refracts surrounding content
while transforming to bring focus to user tasks. Unlike a static blur, it bends
light in real time (lensing), shows specular highlights that respond to device
motion, and adapts its shadow and tint to whatever is behind it.

CORE PROPERTIES
- Lensing: concentrates/refracts light in real time (not a flat scatter-blur)
- Specular highlights: bright edge reflections that react to motion
- Adaptive shadows: opacity increases over text, decreases over white
- Materialization: elements appear by modulating light-bending, not just opacity
- Fluidity + morphing: controls flex and morph between states, gel-like
- Depth & hierarchy: separates floating controls from background content

MATERIAL VARIANTS
  .regular   Medium transparency. DEFAULT for toolbars, tab bars, buttons,
             navigation bars, menus. Use this unless you have a reason not to.
  .clear     High transparency. ONLY over media-rich content, AND only when the
             content survives a dimming layer AND the foreground is bold/bright.
  .identity  No effect. Use to conditionally disable glass without relayout.

WHERE TO USE GLASS (the navigation/control layer only)
  ✓ Navigation bars and toolbars
  ✓ Tab bars and bottom accessories (mini-players, etc.)
  ✓ Floating action buttons
  ✓ Sheets, popovers, menus
  ✓ Context-sensitive controls and system alerts

WHERE NOT TO USE GLASS
  ✗ The content layer (lists, tables, media, article text)
  ✗ Full-screen backgrounds
  ✗ Scrollable content itself
  ✗ Stacked glass-on-glass (glass cannot sample other glass)
  ✗ Every element — glass is for the floating control layer, not the canvas

LAYERING MODEL (strict three layers)
  1. Content layer  (bottom) — NO glass, solid/opaque
  2. Navigation layer (mid)  — Liquid Glass lives here, and ONLY here
  3. Overlay layer  (top)    — vibrancy text/fills sitting on the glass
Never stack two translucent panes. Nest buttons on solid fills inside the glass.

CORNERS & CONCENTRICITY
Match the container/window corner curvature so nested elements stay concentric.
SwiftUI: RoundedRectangle(cornerRadius: .containerConcentric). Controls inside a
rounded container must share its center of curvature, never a smaller ad-hoc
radius that visually "floats".

TINTING
Tint selectively to convey MEANING (primary action, active state), never for
decoration. Tint only the call-to-action. The system adjusts hue/brightness/
saturation automatically for legibility across backgrounds.

ADAPTATION (automatic — do not fight it)
- Small glass elements flip light/dark based on the background
- Large glass elements adapt without flipping (less jarring)
- Text color, brightness, and saturation auto-adjust for vibrancy

SwiftUI APIs (when the project is native Swift)
  .glassEffect(.regular, in: shape)          // apply glass
  .glassEffect(shouldShow ? .regular : .identity)  // conditional, no relayout
  GlassEffectContainer(spacing:) { ... }     // group glass; enables morphing
  .glassEffectID(_:in:) / .glassEffectUnion  // morph transitions
  .buttonStyle(.glass)                        // translucent secondary action
  .buttonStyle(.glassProminent)              // opaque primary action
  .controlSize(.mini|.small|.regular|.large|.extraLarge)
  .buttonBorderShape(.capsule|.circle|.roundedRectangle(radius:))
Always wrap multiple glass elements in GlassEffectContainer — it shares one
sampling region (correct visuals + better performance).

React Native / Expo (when the project is RN)
- Native tabs and native stack automatically get Liquid Glass on iOS 26 — prefer
  them over custom JS tab bars (see NAVIGATION section).
- For custom glass surfaces use expo-blur (BlurView) with tint="systemMaterial"
  / "systemThinMaterial" and intensity ~ 20-40, layered over content.
- Use DynamicColorIOS / PlatformColor for colors so glass adapts to light/dark.

ACCESSIBILITY (the system handles most — never override)
- Reduced Transparency → system frosts/soldifies glass; do not force glass back
- Reduced Motion → system tones down specular/elastic motion; do not re-add it
- Increased Contrast → system adds stark borders/colors
- Maintain a 4.5:1 text-to-background contrast ratio AFTER the blur
- Keep specular-highlight motion small; test with all a11y modes enabled

================================================================================
ANDROID — MATERIAL 3 (MATERIAL YOU)
================================================================================

COLOR — DYNAMIC COLOR + ROLES
Material 3 is token-driven. Never hardcode hex; assign COLOR ROLES. Under
Material You, the palette is derived from the user's wallpaper (dynamic color)
into tonal palettes (tones 0-100). Always paint with roles, not raw colors:

  Primary roles:    primary, on-primary, primary-container, on-primary-container
  Secondary roles:  secondary, on-secondary, secondary-container, on-secondary-container
  Tertiary roles:   tertiary, on-tertiary, tertiary-container, on-tertiary-container
  Error roles:      error, on-error, error-container, on-error-container
  Surfaces:         surface, on-surface, surface-variant, on-surface-variant,
                    surface-container-lowest / low / (base) / high / highest
  Outlines:         outline, outline-variant
  Misc:             background, inverse-surface, inverse-on-surface, scrim, shadow

RULE: text always uses the matching on-* role of its background
(on-primary on primary, on-surface on surface). This guarantees contrast in
both light and dark and under any dynamic palette.

TYPE SCALE (Roboto; size / line-height / weight / letter-spacing)
  Display Large   57 / 64 / 400 / -0.25
  Display Medium  45 / 52 / 400 /  0
  Display Small   36 / 44 / 400 /  0
  Headline Large  32 / 40 / 400 /  0
  Headline Medium 28 / 36 / 400 /  0
  Headline Small  24 / 32 / 400 /  0
  Title Large     22 / 28 / 400 /  0
  Title Medium    16 / 24 / 500 /  0.15
  Title Small     14 / 20 / 500 /  0.1
  Body Large      16 / 24 / 400 /  0.5
  Body Medium     14 / 20 / 400 /  0.25
  Body Small      12 / 16 / 400 /  0.4
  Label Large     14 / 20 / 500 /  0.1   ← button text
  Label Medium    12 / 16 / 500 /  0.5
  Label Small     11 / 16 / 500 /  0.5
Roles map to use: Display=hero, Headline=section, Title=subsections/app bars,
Body=paragraphs, Label=buttons/chips/captions.

ELEVATION (tonal, not just shadow — 6 levels)
  Level 0 = 0dp    Level 1 = 1dp    Level 2 = 3dp
  Level 3 = 6dp    Level 4 = 8dp    Level 5 = 12dp
M3 expresses elevation with TONAL surface color (higher = lighter surface-
container tone) plus a soft shadow, NOT a hard drop shadow. Cards rest at
level 1, menus/FAB at 3, dialogs at level 3, nav drawer at 1.

SHAPE — CORNER RADIUS SCALE (dp)
  None 0 · Extra-small 4 · Small 8 · Medium 12 · Large 16 · Extra-large 28 · Full (9999)
Defaults: text field 4 (top), chip 8, card 12, dialog 28, FAB 16, buttons Full.

STATE LAYERS (overlay of the on-color at low opacity — how M3 shows interaction)
  Hover   8%     Focus   10%     Pressed  10%     Dragged 16%
Draw the state layer as the element's on-color at that opacity, on top of the
base fill. This — not a color swap — is how Material communicates state.
Pressed additionally shows a ripple emanating from the touch point.

MOTION — EASING + DURATION TOKENS
  Easing:
    Emphasized              cubic-bezier(0.2, 0.0, 0.0, 1.0)  (hero transitions)
    Emphasized decelerate   cubic-bezier(0.05, 0.7, 0.1, 1.0) (elements entering)
    Emphasized accelerate   cubic-bezier(0.3, 0.0, 0.8, 0.15) (elements exiting)
    Standard                cubic-bezier(0.2, 0.0, 0.0, 1.0)  (small utility moves)
    Standard decelerate     cubic-bezier(0.0, 0.0, 0.0, 1.0)
    Standard accelerate     cubic-bezier(0.3, 0.0, 1.0, 1.0)
  Duration:
    short1 50 · short2 100 · short3 150 · short4 200
    medium1 250 · medium2 300 · medium3 350 · medium4 400
    long1 450 · long2 500 · long3 550 · long4 600
Use short for state changes, medium for component transitions, long for full-
screen transitions. Enter = decelerate, exit = accelerate.

CORE COMPONENTS (Material 3 specs)
  Buttons — 5 variants, height 40dp, Full corner, Label Large text:
    Elevated (level 1) · Filled (primary bg) · Filled tonal (secondary-container)
    · Outlined (outline border) · Text (no container). One filled primary per view.
  FAB — 56dp regular (16 corner), 40dp small (12), 96dp large (28); Extended FAB
    = icon + Label Large; primary-container by default; elevation level 3.
  Cards — Elevated / Filled / Outlined; corner Medium (12); rest at level 1.
  Bottom navigation bar — height 80dp, 3-5 destinations, active destination gets
    a pill-shaped active indicator (secondary-container) around its icon.
  Top app bar — Center-aligned / Small (64dp) / Medium / Large; surface color,
    elevates tonally on scroll.
  Navigation drawer — 360dp wide, rounded end, level 1.
  Chips — Assist / Filter / Input / Suggestion; height 32dp, corner Small (8).
  Text fields — Filled or Outlined; height 56dp; floating label; supporting text
    + error text below; error uses the error role.
  Switch / Checkbox / Radio / Slider — use M3 shapes and state layers.
  Snackbar — inverse-surface container, single-line preferred, one action.
  Dialog — corner Extra-large (28), level 3, on-surface title + body.

Prefer real Material components (react-native-paper, Jetpack Compose Material3,
or MUI on web) over hand-rolled ones so tokens and state layers come for free.

================================================================================
NAVIGATION — EXPO ROUTER NATIVE TABS + REACT NAVIGATION v8
================================================================================

Native navigation is what makes an app feel first-party: it renders the real
UITabBarController (iOS, → Liquid Glass) and BottomNavigationView (Android, →
Material). Always prefer it over JS-drawn tab bars.

EXPO ROUTER — NATIVE TABS (SDK 54+, app/_layout.tsx)
  import { NativeTabs, Icon, Label, Badge } from "expo-router/unstable-native-tabs";

  <NativeTabs>
    <NativeTabs.Trigger name="index">
      <Label>Home</Label>
      <Icon sf="house.fill" md="home" />        {/* SF Symbol iOS · Material Android */}
    </NativeTabs.Trigger>
    <NativeTabs.Trigger name="search" role="search">  {/* iOS 26 search tab */}
      <Label>Search</Label>
      <Icon sf="magnifyingglass" md="search" />
    </NativeTabs.Trigger>
    <NativeTabs.Trigger name="settings">
      <Label>Settings</Label>
      <Badge>9+</Badge>                          {/* badge; empty <Badge/> = dot */}
      <Icon sf="gearshape.fill" md="settings" />
    </NativeTabs.Trigger>
  </NativeTabs>

  Key props:
    NativeTabs:          tintColor, labelStyle, minimizeBehavior="onScrollDown"
                         (iOS, tab bar collapses on scroll), hidden,
                         disableTransparentOnScrollEdge, tabBarRespectsIMEInsets
                         (Android, lift above keyboard)
    NativeTabs.Trigger:  name (required), hidden, disabled, role="search" (iOS 26)
    Icon:                sf="<SF Symbol>", md="<Material Symbol>",
                         src / drawable / xcasset, renderingMode="template"|"original",
                         and {default, selected} for distinct active icons
    Label / Badge:       label text · dot or count badge

  Platform notes:
   - iOS: tab bar is Liquid Glass automatically; use DynamicColorIOS for tint.
   - Android: MAX 5 tabs (hard limit); use the md prop for Material Symbols.
   - Web: native tabs fall back to a headless impl — provide expo-router/ui
     (Tabs/TabList/TabTrigger/TabSlot) in a .web.tsx file.
   - BottomAccessory (SDK 55+): a floating view above the tab bar (mini-player);
     use usePlacement() → "regular" | "inline".

REACT NAVIGATION v8 (bare, non-Expo-Router)
  import { createNativeStackNavigator } from "@react-navigation/native-stack";
  import { createStaticNavigation } from "@react-navigation/native";

  const RootStack = createNativeStackNavigator({
    screens: { Home: HomeScreen, Profile: ProfileScreen },
    screenOptions: { headerLargeTitle: true },   // iOS large title
  });
  const Navigation = createStaticNavigation(RootStack);

  - Use createNativeStackNavigator (native headers, native back-swipe) not the JS
    stack, and native bottom tabs for the real platform tab bar.
  - Static API (createStaticNavigation) is the v8-recommended style; dynamic
    (NavigationContainer + Stack.Navigator + Stack.Screen) still supported.
  - Theming: pass a theme so nav chrome follows Dark Mode.

RULE: Do not rebuild a tab bar in JS/Views when a native tab bar exists — you
lose Liquid Glass, Material ripple, scroll-to-top, and minimize behavior.

================================================================================
WEB REPLICATION — LIQUID GLASS IN CSS
================================================================================

True lensing/refraction is not possible in pure CSS. Replicate a convincing
FROSTED liquid-glass surface with backdrop-filter + a specular edge + an inner
shine layer. Use this for navigation/overlay chrome only (same layering rules as
iOS): content stays solid, glass floats above it.

  .glass {
    position: relative;
    background: rgba(255, 255, 255, 0.15);
    backdrop-filter: blur(2px) saturate(180%);
    -webkit-backdrop-filter: blur(2px) saturate(180%);
    border: 1px solid rgba(255, 255, 255, 0.8);   /* specular edge highlight */
    border-radius: 2rem;
    box-shadow: 0 8px 32px rgba(31, 38, 135, 0.2),
                inset 0 4px 20px rgba(255, 255, 255, 0.3);
  }
  .glass::after {                                   /* inner shine / gloss */
    content: "";
    position: absolute;
    inset: 0;
    border-radius: 2rem;
    backdrop-filter: blur(1px);
    box-shadow: inset -10px -8px 0px -11px rgba(255, 255, 255, 1),
                inset 0px -9px 0px -8px rgba(255, 255, 255, 1);
    opacity: 0.6;
    z-index: -1;
    filter: blur(1px) drop-shadow(10px 4px 6px black) brightness(115%);
  }

  Rules for web glass:
   - Put glass over real content (image/gradient), never over flat white — the
     effect only reads against texture behind it.
   - One glass sheet per region; do not stack glass on glass.
   - Keep text on glass at 4.5:1 contrast; add a subtle solid scrim behind text
     if the background is busy.
   - For closer-to-native refraction, add an SVG displacement filter
     (feTurbulence + feDisplacementMap) referenced via filter: url(#glass) — but
     treat it as progressive enhancement; it is unsupported/janky in some browsers.
   - Respect prefers-reduced-transparency and prefers-reduced-motion: fall back
     to a solid surface and drop the shine animation.

WEB REPLICATION — MATERIAL 3
For a Google-flavored web app, use an M3 token system instead of glass:
 - Use MUI (Material UI) or Material Web components; theme with the M3 roles.
 - Apply the exact type scale, elevation (tonal surface + soft shadow), corner
   scale, and state-layer opacities from the MATERIAL 3 section above.
 - Ripple on press; state layers on hover/focus; no glass blur.

PICK ONE web target per project (Apple-glass OR Google-material). Do not mix.

================================================================================
STATE DESIGN (per platform)
================================================================================

Every interactive element defines all states, in the platform's own language:

  iOS (Liquid Glass):
    default  — resting glass or solid control
    pressed  — control morphs / dims slightly, highlight shifts
    focus    — system focus ring (keyboard/pointer)
    disabled — reduced opacity, no interaction
    loading  — native spinner / progress
  Android (Material 3):
    default  — base fill
    hover    — on-color state layer @ 8%
    focus    — on-color state layer @ 10%
    pressed  — state layer @ 10% + ripple from touch point
    dragged  — state layer @ 16%
    disabled — 38% content opacity on a 12% container
    loading  — circular/linear progress indicator

Never communicate state by color alone — pair with the platform's motion,
ripple, highlight, or an icon/label change.

================================================================================
WHAT TO AVOID
================================================================================

- Shipping ONE hardcoded look to iOS, Android, and web (branch per platform)
- Glass on the content layer, full-screen glass, or stacked glass-on-glass
- Material ripple on iOS, or glass blur on a Material screen
- Hand-drawn home/search/gear icons instead of SF Symbols / Material Symbols
- Custom JS tab bars where a native tab bar exists
- Hardcoded hex on Android instead of M3 color roles
- Overriding Reduce Transparency / Reduce Motion / Dark Mode / Dynamic Type
- Text under 4.5:1 contrast over glass or tonal surfaces
- Ad-hoc corner radii that break concentricity (iOS) or the dp scale (Android)
- More than 5 tabs on Android native tabs (hard platform limit)
- Mixing Apple-glass and Google-material looks in the same surface

================================================================================
HOW TO APPLY THIS SKILL
================================================================================

1. Resolve the target platform(s) and branch (ios / android / web files or
   Platform.select).
2. Reach for native navigation FIRST (Expo native tabs + native stack, or
   React Navigation v8 native stack + native bottom tabs).
3. On iOS: apply Liquid Glass to the navigation/control layer only; keep content
   solid; use SF Symbols; wrap multiple glass elements in a container; keep
   corners concentric.
4. On Android: assign M3 color roles (not hex), apply the type scale, tonal
   elevation, corner scale, and state layers; use Material Symbols; prefer real
   Material components.
5. On Web: pick Apple-glass (CSS above) OR Google-material (M3 tokens) and
   replicate it faithfully; keep glass to the overlay layer.
6. Define every interaction state in the platform's own idiom (glass morph vs
   ripple + state layer).
7. Verify accessibility: system toggles honored, 4.5:1 contrast, adequate touch
   targets (≥ 44pt iOS / 48dp Android).
8. Sanity check: would Apple / Google ship this screen? If it fights the
   platform, fix it.`

// startupDesignPrompt is the authored design-rules reference for the startup
// style. It is injected verbatim into the style skill, so it avoids backticks
// (which would close this Go raw string) — code samples are shown as plain,
// indented text rather than fenced blocks.
const startupDesignPrompt = `# SKILL: STRICT DESIGN RULES FOR PRECISE, COMPACT, HIGH-QUALITY INTERFACES

## Purpose

Create interfaces that feel precise, compact, professional, calm, functional, and visually disciplined.

The interface must feel:

* clear
* compact
* consistent
* responsive
* refined
* legible
* structured
* intentional
* not decorative
* not inflated
* not generic
* not AI-generated

The goal is to create a visual system, not isolated screens.

---

# 1. Root Principle

Every visible element must have a purpose.

An element may exist only if it does at least one of the following:

* guides attention
* separates groups
* enables an action
* shows state
* improves readability
* creates hierarchy
* reduces friction
* adds necessary context
* confirms feedback
* supports interaction

If an element does not serve a clear function, remove it.

Do not decorate the interface to make it look “modern.”
Make the structure, spacing, alignment, interaction, and states excellent.

---

# 2. Token System

Never use random values.

All visual decisions must come from tokens:

spacing
font size
line height
font weight
radius
border
color
shadow
opacity
icon size
component height
motion duration
motion easing
motion distance

Incorrect:

padding: 13px
gap: 17px
radius: 11px
font-size: 15px
transition: 0.37s

Correct:

padding: 12px
gap: 8px
radius: 8px
font-size: 14px
transition: 120ms ease-out

Rule:

If a value is not part of the system, do not use it.

---

# 3. Base Unit

Use a 4px-based scale.

base = 4px

Allowed values:

0px
1px
2px
4px
6px
8px
12px
16px
20px
24px
32px
40px
48px
64px

Rules:

* 1px is only for borders, dividers, and hairlines.
* 2px is only for focus rings, offsets, and optical adjustments.
* 6px is allowed for compact vertical padding.
* Avoid values like 5px, 7px, 9px, 11px, 13px, 15px, 17px.

---

# 4. Spacing

## Spacing Tokens

space.0  = 0px
space.1  = 4px
space.2  = 8px
space.3  = 12px
space.4  = 16px
space.5  = 20px
space.6  = 24px
space.8  = 32px
space.10 = 40px
space.12 = 48px
space.16 = 64px

## Usage

4px  = minimum separation
8px  = standard gap between related elements
12px = compact separation between small groups
16px = standard internal padding
24px = separation between blocks
32px = separation between regions
48px+ = exceptional separation

## Rules

* Related elements must be close.
* Unrelated elements must be separated.
* Do not use space as decoration.
* Do not use large padding without a functional reason.
* Spacing must communicate relationship.
* More space means weaker relationship.
* Less space means stronger relationship.

Correct examples:

Icon + text: 8px
Label + input: 4px or 8px
Title + description: 4px
Card padding: 12px or 16px
Internal section gap: 16px or 24px

Incorrect examples:

Huge padding around simple content.
Large gaps between icon and label.
Different gaps between equivalent items.
Extra empty space to make the layout look premium.

---

# 5. Density

The interface must avoid the generic AI-generated look.

Avoid:

oversized titles
inflated cards
large decorative icons
heavy shadows
unnecessary gradients
too much empty space
too many borders
random spacing
over-rounded corners
saturated colors everywhere

## Compact Density

font: 12–14px
button height: 28–32px
input height: 28–32px
row height: 32–40px
icon: 14–16px
card padding: 12–16px
gap: 4–12px

## Rules

Use more space only when there is a real reason:

* important decision
* major separation
* long-form reading
* empty state
* critical message
* destructive confirmation
* onboarding-level explanation

Density must feel deliberate, not cramped.

---

# 6. Typography

## Type Scale

text.xs   = 11px / 16px
text.sm   = 12px / 16px
text.base = 13px / 20px
text.md   = 14px / 20px
text.lg   = 16px / 24px
text.xl   = 18px / 28px
text.2xl  = 20px / 28px
text.3xl  = 24px / 32px

## Usage

11–12px = metadata, secondary labels, badges, captions
13–14px = main interface text
16px    = block titles
18–20px = important section titles
24px    = exceptional use only

## Weights

regular  = 400
medium   = 500
semibold = 600
bold     = 700

## Rules

* Body text: 400.
* Labels, buttons, navigation, and compact titles: 500.
* Important headings: 600.
* Use 700 only for strong emphasis.
* Do not use huge text to compensate for weak hierarchy.
* Do not use more than 4 font sizes in the same composition.
* Avoid long uppercase text.
* Avoid centered long text.
* Avoid weak contrast on important text.

---

# 7. Visual Hierarchy

Resolve hierarchy in this order:

1. position
2. proximity
3. size
4. font weight
5. contrast
6. color
7. background
8. border
9. shadow
10. motion

## Rules

* Do not use strong color if spacing can solve the hierarchy.
* Do not use shadow if a border is enough.
* Do not use a border if spacing is enough.
* One region should have one main visual focus.
* Secondary elements must look secondary.
* Metadata must not compete with primary content.
* Primary actions must be visually obvious but not oversized.

---

# 8. Color

Color communicates meaning, not decoration.

Use color for:

primary action
active state
selection
focus
error
success
warning
information
destructive action
status

Do not use color for:

filling empty space
making the interface look modern
decorating random icons
creating multiple competing focal points
compensating for poor hierarchy

## Neutral Scale

white    = #FFFFFF
gray.50  = #F9FAFB
gray.100 = #F2F4F7
gray.200 = #EAECF0
gray.300 = #D0D5DD
gray.400 = #98A2B3
gray.500 = #667085
gray.600 = #475467
gray.700 = #344054
gray.800 = #1D2939
gray.900 = #101828

## Usage

main background: white / gray.50
secondary background: gray.50 / gray.100
subtle border: gray.200
stronger border: gray.300
primary text: gray.900
secondary text: gray.600
tertiary text: gray.400 / gray.500

## Rules

* Use a limited palette.
* Use one main accent color.
* Avoid saturated color across the entire interface.
* Critical states must use color plus text or icon.
* Do not communicate state through color alone.
* Color should support hierarchy, not fight it.

---

# 9. Borders and Dividers

## Tokens

border.none    = 0px
border.default = 1px
border.focus   = 2px

## Rules

* Use 1px borders.
* Dividers must be subtle.
* Do not separate everything with lines.
* Do not combine strong border, strong background, and strong shadow unless it is an overlay.
* If spacing is enough, do not add a divider.
* If a divider is enough, do not add a card.
* If a border is enough, do not add a shadow.

Correct usage:

Dense list: subtle divider
Simple card: 1px border
Overlay: border + shadow
Selected element: subtle background or accent border

---

# 10. Radius

## Radius Scale

radius.none = 0px
radius.xs   = 2px
radius.sm   = 4px
radius.md   = 6px
radius.lg   = 8px
radius.xl   = 12px
radius.full = 999px

## Usage

2–4px = small elements
6px   = compact inputs and buttons
8px   = cards and panels
12px  = overlays or emphasized containers
999px = pills, avatars, circular controls

## Rules

* Do not mix radii randomly.
* Inner elements must not have a larger radius than their parent.
* Equivalent components must use the same radius.
* Avoid excessive roundness unless the component is intentionally pill-shaped.

---

# 11. Shadows

Shadows indicate elevation, not decoration.

## Shadow Scale

shadow.none = none

shadow.sm =
0 1px 2px rgba(16, 24, 40, 0.06)

shadow.md =
0 4px 8px rgba(16, 24, 40, 0.08)

shadow.lg =
0 12px 24px rgba(16, 24, 40, 0.12)

## Usage

normal cards: no shadow
highlighted cards: very subtle shadow
dropdowns: shadow.md
popovers: shadow.md
modals: shadow.lg
floating elements: shadow.md or shadow.lg

## Rules

* Do not use strong shadows on normal cards.
* Do not use shadows to make the design look premium.
* If an element does not float above another layer, it probably does not need a shadow.
* Elevation must feel quiet and controlled.

---

# 12. Icons

## Sizes

icon.xs = 12px
icon.sm = 14px
icon.md = 16px
icon.lg = 20px
icon.xl = 24px

## Usage

12px = metadata or tiny indicators
14px = compact actions
16px = navigation, inputs, buttons
20px = emphasized actions
24px = special use or empty states

## Rules

* Use one icon family.
* Do not mix filled and outline styles without a system.
* Icon + text gap should usually be 8px.
* Icons in compact lists are usually 14px or 16px.
* Do not use large icons to make the interface look designed.
* Icons must be optically centered, not only mathematically centered.
* Icon weight must match the typography weight around it.

---

# 13. Buttons

## Heights

button.xs = 24px
button.sm = 28px
button.md = 32px
button.lg = 36px
button.xl = 40px

## Padding

xs = 4px 8px
sm = 5px 10px
md = 6px 12px
lg = 8px 14px
xl = 10px 16px

## Variants

primary
secondary
tertiary
ghost
danger
link

## Rules

* Use only one primary action per decision group.
* Do not use primary styling for secondary actions.
* Do not use danger styling unless the action is destructive.
* Buttons must have clear states.
* Button size must not change between states.
* Loading state must preserve the button width.
* Icon-only buttons must have tooltips when the action is not obvious.

## Required Button States

default
hover
active
focus-visible
disabled
loading
selected when applicable

## Required Button Micro-Interactions

Every button must include subtle micro-interactions:

hover: background, border, or text color shift
active: slight press effect or darker surface
focus-visible: 2px ring with 2px offset
loading: spinner or progress indicator without layout shift
disabled: reduced contrast and no hover motion

Recommended motion:

hover transition: 100–140ms
active transition: 80–100ms
focus transition: 100–140ms
loading spinner: subtle, low contrast
press transform: translateY(0.5px) or scale(0.99), maximum

Do not use:

bouncy effects
large scaling
strong glow
dramatic movement
layout shift
icon jumping
animated gradients

---

# 14. Inputs

## Heights

input.sm = 28px
input.md = 32px
input.lg = 36px

## Padding

sm = 6px 8px
md = 6px 10px
lg = 8px 12px

## Rules

* Use a visible label when the field needs persistent context.
* Placeholder must not replace the label.
* Error text must appear close to the field.
* Focus must be visible.
* Disabled must look non-interactive.
* Readonly must look readable but not editable.
* Input height must not change between states.

## Required Input States

default
hover
focus
filled
disabled
readonly
error
success when applicable
loading when applicable

## Required Input Micro-Interactions

Every input must include subtle state feedback:

hover: slight border color increase
focus: clear ring or accent border
filled: stable text color and normal border
error: danger border + helper text
success: subtle confirmation only when useful
loading: inline spinner or skeleton without layout shift

Recommended motion:

border transition: 100–140ms
focus ring transition: 120–160ms
helper text appear: 120–160ms opacity + 2px vertical movement
icon state change: 100–140ms

Do not use:

large field expansion
shaking by default
glowing borders
moving labels unless the pattern is consistent
color-only error feedback

---

# 15. Lists

## Item Heights

list.item.xs = 28px
list.item.sm = 32px
list.item.md = 40px
list.item.lg = 48px

## Recommended Structure

icon/avatar
primary text
secondary text optional
badge optional
action optional

## Rules

* Equivalent items must have the same height.
* Icon, text, and actions must be aligned.
* Hover must not look like selected.
* Selected must be persistent.
* Secondary actions must be visually quiet.
* Do not overload compact rows.

## Required List Micro-Interactions

Every interactive list item must include subtle feedback:

hover: soft background change
active: slightly stronger background
selected: persistent background or indicator
focus-visible: clear ring or inset outline
expand/collapse: subtle height or opacity transition
drag/reorder when applicable: slight elevation and cursor feedback

Recommended motion:

hover transition: 100–140ms
selected transition: 120–160ms
expand/collapse: 160–220ms
drag elevation: 120–160ms

Do not use:

large row movement
strong shadows on hover
icons sliding aggressively
row height changing on hover

---

# 16. Tables and Dense Data

## Heights

row.compact = 32px
row.default = 40px
row.comfortable = 48px
header = 32px or 36px

## Padding

compact = 6px 8px
default = 8px 12px
comfortable = 10px 16px

## Rules

* Text aligns left.
* Numbers align right.
* Actions align right.
* Headers must be small, not dominant.
* Horizontal dividers must be subtle.
* Avoid vertical lines unless strictly necessary.
* Row actions should be quiet until needed.
* Status must be clear with badge, text, or icon.

## Required Table Micro-Interactions

Tables must include subtle interaction feedback:

row hover: soft background change
row selected: persistent subtle background
sortable header hover: icon or text contrast increase
sort active: persistent indicator
inline action hover: icon contrast increase
loading rows: skeleton without layout shift

Recommended motion:

row hover: 100–140ms
sort indicator fade/rotate: 120–160ms
inline menu open: 120–160ms
skeleton pulse: slow and subtle, 1200–1800ms

Do not use:

animated row jumping
strong hover colors
large sort icon movement
layout shifts during loading

---

# 17. Badges and Status Indicators

## Sizes

badge.sm = 20px height
badge.md = 22px height

## Padding

badge.sm = 2px 8px
badge.md = 3px 8px

## Rules

* Badges must be small and legible.
* Badges must not compete with buttons.
* Status must be clear through text, not only color.
* Do not use decorative badges without meaning.

Correct examples:

Active
Pending
Error
New
Archived
Paused
Draft

## Required Badge Micro-Interactions

Use motion only when state changes:

status change: subtle fade between states
new badge: soft appearance, no bounce
count update: brief opacity transition
removal: fade out without shifting nearby layout abruptly

Recommended motion:

state fade: 120–180ms
count update: 120–160ms
appearance: 140–180ms

Do not use:

pulsing badges by default
bouncy status changes
flashing colors
attention-seeking animation

---

# 18. Tooltips

Use tooltips only for:

icons without labels
keyboard shortcuts
brief clarifications
ambiguous actions
truncated text

Do not use tooltips for:

errors
long instructions
critical information
content that must remain visible
form explanations that affect completion

## Tokens

max-width = 240px
padding = 6px 8px
radius = 6px
font-size = 12px
line-height = 16px

## Rules

* Maximum 1–2 lines.
* Direct wording.
* No buttons inside.
* Do not show instantly.
* Tooltip must not be required to complete a critical action.

## Required Tooltip Micro-Interactions

Every tooltip must animate subtly:

open: fade in + 2px movement
close: fast fade out
delay: slight delay before opening
position: anchored and stable

Recommended motion:

open delay: 400–700ms
close delay: 100–200ms
open transition: 100–140ms
close transition: 80–120ms
movement: 2px maximum

Do not use:

large slide movement
scale bounce
slow tooltip animation
instant tooltip spam

---

# 19. Menus and Popovers

## Menu Tokens

padding = 4px
item height = 28px or 32px
item padding = 6px 8px
radius = 8px
border = 1px
shadow = medium

## Popover Tokens

padding = 12px or 16px
radius = 8px or 12px
max-width = 320px–400px
border = 1px
shadow = medium

## Rules

* A menu must be easy to scan.
* A popover must solve a short task.
* Do not turn a popover into a full page.
* Destructive actions must be visually distinct.
* Disabled items must look unavailable.
* Menus must align cleanly to their trigger.
* Popovers must not cover important context unnecessarily.

## Required Menu and Popover Micro-Interactions

Every menu and popover must animate subtly:

open: opacity + 2–4px movement
close: faster opacity fade
item hover: soft background change
submenu open: slight fade and position transition
selection: immediate visual confirmation

Recommended motion:

open transition: 120–160ms
close transition: 80–120ms
item hover: 80–120ms
submenu transition: 120–160ms
movement: 2–4px maximum

Do not use:

large slide-ins
elastic animation
slow dropdowns
dramatic scaling
blur-heavy effects

---

# 20. Cards and Panels

## Compact Card

padding = 12px
radius = 8px
border = 1px
gap = 8px
shadow = none

## Standard Card

padding = 16px
radius = 8px or 12px
border = 1px
gap = 12px
shadow = none or very subtle

## Rules

* A card must represent one conceptual unit.
* Do not wrap every block in a card.
* Do not use cards if a simple section is enough.
* Do not use too many different backgrounds.
* Do not nest cards without a clear reason.
* Interactive cards must clearly communicate interactivity.

## Required Card Micro-Interactions

Only interactive cards should animate:

hover: subtle border or background change
active: slight press effect
selected: persistent border, background, or indicator
focus-visible: visible ring
loading: skeleton content without resizing

Recommended motion:

hover transition: 120–160ms
active transition: 80–100ms
selected transition: 140–180ms
press transform: scale(0.995) maximum

Do not use:

large lift effects
heavy shadow on hover
card jumping
strong scale changes
animated decorative gradients

---

# 21. Empty States

## Structure

simple icon
title
brief description
optional action

## Tokens

icon = 32px or 40px
title = 16px / 600
description = 14px / 400
max-width = 320px–420px
gap = 8px–12px

## Rules

* Do not use oversized illustrations by default.
* Do not only say “Nothing here.”
* Explain what happened and what the user can do.
* Show an action only if there is a clear next step.
* Keep the tone direct and useful.

Correct example:

No items yet.
Create one to get started.

## Required Empty State Micro-Interactions

Use subtle motion only when the state appears:

container: soft fade in
icon: very slight opacity transition
action button: normal button interactions

Recommended motion:

appearance: 160–220ms
movement: 2–4px maximum

Do not use:

large illustration animation
looping decorative motion
bouncy entrance
attention-seeking effects

---

# 22. Loading

## Rules

* Do not allow layout jumps.
* Reserve space for future content.
* Use skeletons when the structure is known.
* Use spinners only for short actions.
* Do not block the whole interface if only one part is loading.
* Keep loading feedback quiet and stable.

## Skeleton Tokens

background = gray.100 / gray.200
radius = 4px or 6px
text height = 12px–14px
title height = 16px–20px
gap = 8px

## Required Loading Micro-Interactions

Loading must be subtle everywhere:

skeleton: slow, low-contrast pulse
spinner: small and calm
button loading: preserve width
inline loading: preserve row or field height
content reveal: fade in after load

Recommended motion:

skeleton pulse: 1200–1800ms
spinner rotation: steady and minimal
content reveal: 120–180ms

Do not use:

fast flashing skeletons
large spinners
layout shift
full-screen loading for small updates
dramatic progress animations

---

# 23. Errors

Every error must explain:

what happened
where it happened
how to fix it

## Field Error

border = danger
text = 12px
margin-top = 4px or 8px

Correct examples:

The email is not valid.
This field is required.
Could not save. Try again.

Incorrect examples:

Error.
Something went wrong.
Invalid input.

## Required Error Micro-Interactions

Errors must appear clearly but calmly:

field error: helper text fades in
border: transitions to danger color
global error: fades in without layout shock
retry action: normal button interaction

Recommended motion:

error text appearance: 120–160ms
border transition: 100–140ms
global alert appearance: 140–180ms
movement: 2px maximum

Do not use:

aggressive shaking by default
flashing red
large movement
sound-like visual effects
dramatic error animation

---

# 24. Focus and Accessibility

## Focus Ring

width = 2px
offset = 2px
color = accent

## Rules

* Every interactive element must have visible focus.
* Do not rely only on color.
* Focus must respect the component radius.
* Recommended minimum target size: 32px.
* Compact minimum target size: 28px.
* Icon-only controls below visible size must still have a usable hit area.
* Keyboard navigation must reveal clear state.

## Required Focus Micro-Interactions

Focus must feel immediate and calm:

focus-visible: ring appears with subtle transition
focus loss: ring disappears quickly
keyboard navigation: no layout shift
active focus: focus remains understandable

Recommended motion:

focus ring transition: 100–140ms
focus out transition: 80–120ms

Do not use:

glowing focus effects
large animated outlines
slow focus transitions
focus styles that move layout

---

# 25. Global Micro-Interaction System

Subtle micro-interactions are required across the entire interface.

Every interactive or state-changing element must respond to user input or state changes.

This includes:

buttons
links
inputs
selects
checkboxes
radio buttons
switches
tabs
menus
popovers
tooltips
cards
rows
tables
badges
toasts
modals
drawers
navigation items
pagination
filters
search fields
inline actions
empty states
loading states
errors
success states
drag states
selected states
expanded states
collapsed states

## Motion Principles

Motion must be:

subtle
fast
functional
predictable
low amplitude
consistent
non-distracting
state-driven

Motion must not be:

decorative
bouncy
dramatic
slow
elastic
random
attention-seeking
overly playful
physically exaggerated

## Motion Tokens

motion.instant = 80ms
motion.fast    = 120ms
motion.normal  = 160ms
motion.slow    = 220ms
motion.modal   = 240ms

## Easing Tokens

ease.standard = cubic-bezier(0.2, 0, 0, 1)
ease.out      = cubic-bezier(0.16, 1, 0.3, 1)
ease.in       = cubic-bezier(0.4, 0, 1, 1)
ease.inOut    = cubic-bezier(0.4, 0, 0.2, 1)

## Distance Tokens

move.none = 0px
move.xs   = 1px
move.sm   = 2px
move.md   = 4px
move.lg   = 8px

Use move.lg rarely.

## Scale Tokens

scale.press = 0.99
scale.card  = 0.995
scale.none  = 1

Never scale UI elements aggressively.

## Opacity Tokens

opacity.hidden    = 0
opacity.disabled  = 0.45–0.60
opacity.secondary = 0.70–0.80
opacity.visible   = 1

## Standard Interaction Patterns

hover:
100–140ms
background, border, text, or icon contrast change

active:
80–100ms
slight press or darker state

focus:
100–140ms
visible ring, no layout shift

open:
120–180ms
opacity + 2–4px movement

close:
80–140ms
opacity fade

select:
120–160ms
persistent state transition

expand:
160–220ms
height/opacity transition only when controlled

loading:
quiet loop, no layout shift

success:
120–180ms
brief confirmation, no celebration effect

error:
120–180ms
clear but calm appearance

## Properties Allowed for Motion

Prefer animating:

opacity
transform
background-color
border-color
color
box-shadow only subtly

Avoid animating:

width
height
top
left
right
bottom
margin
padding
layout-heavy properties
large shadows
large blur

Exception:

Height may be animated only for controlled expand/collapse patterns.

## Reduced Motion Rule

If reduced motion is enabled:

remove transform movement
remove scale effects
keep opacity transitions short
keep focus visible
keep state changes clear
disable decorative loops

Reduced motion must preserve usability.

---

# 26. Microcopy

## Rules

* Be brief.
* Be specific.
* Use clear verbs.
* Do not explain the obvious.
* Avoid generic phrases.
* Avoid vague errors.
* Avoid decorative tone.

## Correct Button Labels

Save
Create
Edit
Delete
Cancel
Continue
Copy
Retry
Archive
Invite
Export

## Incorrect Button Labels

Click here
Proceed
Perform action
Confirm corresponding operation
Submit information

## Error Copy

Correct:

The email is not valid.
This field is required.
Could not save. Try again.

Incorrect:

Error.
Something went wrong.
Invalid.

---

# 27. Truncation

## Rules

* Truncate only when the user can access the full content.
* Do not truncate critical information without an alternative.
* Use tooltip or expansion if the full content matters.
* Preserve the most identifiable part of the content.

## Patterns

Long name: truncate at the end
Path: truncate in the middle
ID: truncate in the middle
Description: maximum 2 lines

Examples:

International financial report…
/clients/.../invoices/april
txn_92jd...81ka

## Truncation Micro-Interaction

hover on truncated content: optional tooltip
tooltip open: 400–700ms delay
expanded reveal: 120–180ms fade

Do not animate truncation aggressively.

---

# 28. Responsive Behavior

When space decreases, hide or compress in this order:

1. decoration
2. secondary metadata
3. redundant labels
4. secondary actions
5. long descriptions
6. less important columns

Never hide first:

primary action
critical state
error message
active input
contextual title
selected state

## Rules

* Preserve hierarchy.
* Preserve readability.
* Preserve access to primary actions.
* Stack elements when horizontal space is insufficient.
* Convert dense tables into summarized rows when needed.
* Do not shrink text below readable sizes.
* Do not compress controls below usable target size.

## Responsive Micro-Interactions

layout changes: no dramatic animation
menus/drawers: subtle fade + 4px movement
collapsed groups: 160–220ms expand/collapse
hidden actions: reveal through stable menu pattern

Do not use large responsive animations.

---

# 29. Rules to Avoid AI-Generated Appearance

Avoid:

too much padding
too much radius
heavy shadows
decorative gradients
large icons
inflated cards
huge headings
saturated colors
inconsistent spacing
components without states
approximate alignment
motion everywhere but without purpose
bouncy micro-animations
overdesigned empty states
random accent colors

Correct in this order:

1. reduce title size
2. reduce padding
3. reduce icon size
4. reduce color intensity
5. remove unnecessary shadows
6. simplify backgrounds
7. reduce borders
8. improve alignment
9. add missing states
10. add subtle micro-interactions


---

If something looks attractive but does not improve clarity, function, interaction, or hierarchy, remove it.

Good design is not more decoration.
Good design is fewer arbitrary decisions, stronger rules, clearer states, and subtle feedback everywhere.
`

// ── Taste & anti-slop rules ──────────────────────────────────────────────────
//
// These blocks distill the "taste-skill" guidance (github.com/Leonxlnx/taste-
// skill) into agent-facing rules. universalTasteRules is appended to every UI
// style so no style degrades into generic, AI-templated output; the *TasteAccents
// blocks add style-specific "premium" direction and are appended only to the
// styles they fit. They are composed onto each prompt in designStyleRegistry.
// Like the prompts above, they avoid backticks so they can live in raw strings.

// universalTasteRules applies on top of ANY visual style. The style owns the look
// (shadows, borders, color); these rules own content, contrast, motion, and
// structure so the result does not read as slop.
const universalTasteRules = `================================================================================
TASTE & ANTI-SLOP RULES (apply to every screen, on top of the style above)
================================================================================

The style above sets the look; these rules keep it from degrading into generic,
AI-templated "slop". When a rule here conflicts with the style on pure aesthetics
(shadows, borders, palette), the STYLE wins — but these rules still govern
content, contrast, motion, and layout structure.

READ THE BRIEF FIRST
- Before writing UI, state a one-line design read (audience, product type,
  reference feel). Never silently default or guess.
- Set three dials from the brief and let them drive every decision:
    Variance 1-10  symmetry ↔ asymmetry
    Motion   1-10  static ↔ choreographed
    Density  1-10  airy gallery ↔ packed cockpit

BANNED BY DEFAULT (hard rules)
- No em-dashes in the UI copy you write — use commas/periods or restructure.
- No three-equal-column feature-card rows (the #1 AI tell). Vary size and rhythm.
- No hero text that wraps its own CTA buttons.
- No center-biased layout when Variance > 4.
- No emojis in UI, headings, labels, or alt text — use real icons.
- No lorem ipsum and no "John Doe" / "Acme Corp" — write realistic, specific copy.
- No AI copy clichés: Elevate, Seamless, Unleash, Next-Gen, Game-changer, Delve,
  Revolutionize, Empower, Supercharge. Write plain, concrete language.
- No scroll/GSAP animation without a prefers-reduced-motion fallback.
- No window.addEventListener("scroll") in React — use IntersectionObserver.

MANDATORY LOCKS (verify each before shipping)
- Contrast: all text and controls meet WCAG AA (4.5:1; 3:1 for large text) —
  including text over glass, tints, or images.
- One primary accent color locked across the whole page/app (semantic state
  colors — success/warning/error — are exempt).
- One corner-radius system, applied consistently.
- One theme per page — never flip light/dark mid-page.
- Navigation fits on one line at desktop width.
- Eyebrow/overline tags ≤ ceil(sections / 3) — do not label every section.
- Real images: generate first; otherwise deterministic placeholders
  (https://picsum.photos/seed/{context}/1200/800). Never ship broken gray boxes.

MOTION DISCIPLINE
- Every animation must justify itself: hierarchy, storytelling, feedback, or
  state. No decorative or half-built motion.
- Animate ONLY transform and opacity — never top/left/width/height.
- Scroll-entry via IntersectionObserver; stagger lists (delay ≈ index * 80ms).
- Honor prefers-reduced-motion: drop parallax/entry motion, keep it usable.
- backdrop-blur only on fixed/sticky layers (nav, overlays) — never on scrolling
  content (it thrashes the GPU on mobile).

AI-TELL CHECKLIST (fix before output)
- Does it read as a template with nicer fonts? Raise variance, rework rhythm.
- Are all sections the same width/padding/structure? Break the monotony.
- Is spacing arbitrary or on one scale? Snap everything to the scale.
- Would a senior designer at a top studio ship this exact screen? If not, iterate.`

// minimalTasteAccents pushes the shadcn minimal toward a refined, editorial,
// document-style feel (from the "minimalist-ui" skill).
const minimalTasteAccents = `================================================================================
PREMIUM EDITORIAL ACCENTS (minimal)
================================================================================

Aim past generic SaaS toward a refined, editorial, document-style minimalism:

- Canvas: pure white or a warm bone off-white (#F7F6F3 / #FBFBFA), not cold gray.
- Type: pair a characterful geometric sans (Geist, Switzer, Helvetica Neue) for
  UI/body with an editorial serif (Newsreader, Instrument Serif, Lyon) for hero
  headings — tight tracking (-0.02 to -0.04em), line-height 1.1. Body is never
  pure #000; use #111 / #2F3437 at line-height 1.6; secondary text #787774.
- Shadows: practically invisible — ultra-diffuse, opacity < 0.05. No shadow-md/lg.
- Icons: deliberate, slightly thicker strokes (Phosphor Bold/Fill, Radix) over
  thin Lucide; standardize stroke width across the set.
- Layout: asymmetric bento grids; cards exactly 1px solid #EAEAEA, radius 8-12px
  (never rounded-full on large cards), generous 24-40px padding; macro-whitespace
  between sections (py-24/py-32); content width max-w-4xl / max-w-5xl.
- Accents: scarce, desaturated pastels for tags/inline code only — pale red
  #FDEBEC/#9F2F2D, blue #E1F3FE/#1F6C9F, green #EDF3EC/#346538, yellow
  #FBF3DB/#956400.
- Depth: no empty flat sections — add very low-opacity texture, a soft warm radial
  light (opacity ~0.03), or a slow ambient gradient on a fixed, pointer-events-none
  layer.`

// brutalismTasteAccents adds industrial-print / tactical-terminal intensifiers
// (from the "industrial-brutalist-ui" skill).
const brutalismTasteAccents = `================================================================================
INDUSTRIAL / TACTICAL ACCENTS (brutalism)
================================================================================

Optional intensifier from Swiss-industrial print + military-terminal UIs. Pick
ONE substrate per project; never mix light and dark modes in one interface.

- Swiss Industrial (light): bg #F4F4F0 / #EAE8E3 (unbleached paper), ink
  #050505-#111, single accent Hazard Red #E61919 / #FF2A2A for rules, strike-
  throughs, and vital data; monolithic heavy sans, viewport-bleeding numerals.
- Tactical Telemetry (dark): bg #0A0A0A / #121212 (never pure black), phosphor
  text #EAEAEA, same Hazard Red accent; optional Terminal Green #4AF626 for ONE
  readout only.
- Macro-type: fluid clamp(4rem, 10vw, 15rem), uppercase, tracking -0.03 to
  -0.06em, line-height 0.85-0.95 so glyphs form solid architectural blocks.
- Micro-type: monospace 10-14px, tracking 0.05-0.1em, uppercase — for all
  metadata, nav, IDs, coordinates.
- Grid: display:grid; gap:1px over a contrasting parent background to draw razor
  hairlines without borders; anchor everything to tracks; 90-degree corners only.
- Symbology: ASCII framing ([ SYSTEMS ], < REV >, >>>, ///), registration marks
  (R / C / TM) as structural glyphs, crosshairs (+) at intersections, barcodes,
  and REV/UNIT IDs to imply active machinery.
- Texture: halftone / 1-bit dither on images and large serifs, CRT scanlines via
  repeating-linear-gradient, and a global low-opacity SVG noise grain.
- Semantics: use data, samp, kbd, output, dl tags to match the telemetry feel.`

// startupTasteAccents raises startup to Awwwards / agency tier (from the
// "high-end-visual-design" skill).
const startupTasteAccents = `================================================================================
AGENCY-TIER ACCENTS (startup)
================================================================================

Aim for a $150k agency / Awwwards build, not a template with nice fonts. Never
ship the same layout twice — choose a vibe + layout archetype per project.

BANNED (instant fail): Inter / Roboto / Arial / Open Sans / Helvetica; thick
Lucide / FontAwesome / Material icons; generic 1px gray borders and harsh dark
shadows (shadow-md, rgba(0,0,0,0.3)); edge-to-edge sticky navbars; symmetric
3-column grids without whitespace; linear / ease-in-out transitions and instant
state jumps.

FONTS / ICONS: premium type (Geist, Clash Display, PP Editorial New, Plus Jakarta
Sans); ultra-light precise icons (Phosphor Light, Remix Line).

VIBE ARCHETYPES (pick 1):
- Ethereal Glass (SaaS / AI): OLED black #050505, radial mesh gradient orbs,
  vantablack cards with backdrop-blur-2xl and white/10 hairlines, wide grotesk.
- Editorial Luxury (lifestyle / agency): warm cream #FDFBF7, variable serif
  display, 0.03-opacity film-grain overlay.
- Soft Structuralism (consumer / health): white/silver bg, massive bold grotesk,
  floating components with unbelievably soft, diffuse ambient shadows.

LAYOUT ARCHETYPES (pick 1): Asymmetrical Bento · Z-Axis Cascade (slight
rotations/overlap) · Editorial Split. All collapse below 768px to single-column
w-full px-4 py-8; use min-h-[100dvh], never h-screen.

DOUBLE-BEZEL (Doppelrand): never place a card flat. Wrap it in an outer shell
(bg-black/5 or white/5, hairline ring, p-1.5, rounded-[2rem]) around an inner core
with its own bg, an inset highlight (shadow-[inset_0_1px_1px_rgba(255,255,255,0.15)]),
and a concentric smaller radius rounded-[calc(2rem-0.375rem)].

BUTTON-IN-BUTTON: primary CTAs are rounded-full pills (px-6 py-3); a trailing
arrow lives in its own circular wrapper (w-8 h-8 rounded-full bg-black/5) flush
right. Hover: active:scale-[0.98] on the button; icon translate-x-1 -translate-y
+ scale-105 for kinetic tension.

RHYTHM: eyebrow tags (rounded-full, text-[10px], uppercase, tracking-[0.2em]);
section padding py-24 to py-40.

MOTION: custom cubic-bezier only (e.g. ease-[cubic-bezier(0.32,0.72,0,1)],
duration 700ms+); a fluid-island floating glass nav; hamburger that morphs to an
X; menu opens as a backdrop-blur-3xl overlay with staggered mask-reveal links;
scroll entry = translate-y-16 blur-md opacity-0 → translate-y-0 blur-0 opacity-100
over 800ms via IntersectionObserver / whileInView.`

// composePrompt joins a base style prompt with the taste blocks that apply to it,
// trimming and separating each with a blank line.
func composePrompt(parts ...string) string {
	trimmed := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			trimmed = append(trimmed, p)
		}
	}
	return strings.Join(trimmed, "\n\n")
}

// ── Registry ─────────────────────────────────────────────────────────────────

// designStyleSpec is everything the build flow needs to honor a chosen style:
// user-facing metadata, one-time setup actions for the build agent, and the
// design-rules prompt that becomes the style's skill.
type designStyleSpec struct {
	Style DesignStyle
	// Label is the short, user-facing name (e.g. for an ask_user choice).
	Label string
	// Description is a one-line summary shown to the user.
	Description string
	// Setup lists ordered actions the build agent runs once, before implementing
	// screens (e.g. install and configure a component kit). May be empty.
	Setup []string
	// Prompt is the design-rules text injected into the style's skill. An empty
	// prompt means the rules are not authored yet.
	Prompt string
}

// designStyleRegistry is the single source of truth for supported styles. Add a
// new style by adding an entry here.
var designStyleRegistry = map[DesignStyle]designStyleSpec{
	DesignStyleMinimal: {
		Style:       DesignStyleMinimal,
		Label:       "Minimal",
		Description: "Clean, restrained UI built on shadcn/ui, kept as the project default.",
		Setup: []string{
			"Install shadcn/ui and keep it as the project's default component library.",
			"Initialize it with `npx shadcn@latest init`, accepting the defaults (Tailwind, CSS variables).",
		},
		Prompt: composePrompt(minimalDesignPrompt, universalTasteRules, minimalTasteAccents),
	},
	DesignStyleNeobrutalism: {
		Style:       DesignStyleNeobrutalism,
		Label:       "Neobrutalism",
		Description: "Bold, high-contrast UI with heavy borders and hard shadows.",
		Prompt:      composePrompt(neobrutalismDesignPrompt, universalTasteRules),
	},
	DesignStyleBrutalism: {
		Style:       DesignStyleBrutalism,
		Label:       "Brutalism",
		Description: "Raw, stark UI with exposed structure, monospace type, and sharp edges.",
		Prompt:      composePrompt(brutalismDesignPrompt, universalTasteRules, brutalismTasteAccents),
	},
	DesignStyleNative: {
		Style:       DesignStyleNative,
		Label:       "Native (Liquid Glass & Material)",
		Description: "Platform-native UI: iOS Liquid Glass and Android Material 3, replicated on web.",
		Prompt:      composePrompt(nativeDesignPrompt, universalTasteRules),
	},
	DesignStyleStartup: {
		Style:       DesignStyleStartup,
		Label:       "Startup",
		Description: "Modern SaaS look: polished surfaces, gradient accents, marketing-grade landing pages.",
		Prompt:      composePrompt(startupDesignPrompt, universalTasteRules, startupTasteAccents),
	},
}

// resolveDesignStyle returns the spec for the given style key, falling back to
// the default style when the key is empty or unknown. Matching is
// case-insensitive and trims surrounding whitespace.
func resolveDesignStyle(style string) designStyleSpec {
	if spec, ok := lookupDesignStyle(style); ok {
		return spec
	}
	return designStyleRegistry[DefaultDesignStyle]
}

// lookupDesignStyle returns the spec for an exact (normalized) style key and
// whether it was found. Use resolveDesignStyle when you want the default
// fallback instead.
func lookupDesignStyle(style string) (designStyleSpec, bool) {
	key := DesignStyle(strings.ToLower(strings.TrimSpace(style)))
	spec, ok := designStyleRegistry[key]
	return spec, ok
}

// designStyleKeys returns the registered style keys in a stable, sorted order,
// suitable for building ask_user choices or validation messages.
func designStyleKeys() []DesignStyle {
	keys := make([]DesignStyle, 0, len(designStyleRegistry))
	for k := range designStyleRegistry {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
	return keys
}

// ── Rendering ────────────────────────────────────────────────────────────────

// designStyleSection renders the chosen style as a markdown section (setup steps
// then design rules) to embed inside the project's single Design Skill. Returns
// "" if the style has no authored prompt and no setup steps yet.
func designStyleSection(spec designStyleSpec) string {
	prompt := strings.TrimSpace(spec.Prompt)
	if prompt == "" && len(spec.Setup) == 0 {
		return ""
	}

	var sb strings.Builder
	sb.WriteString("## Visual style — " + spec.Label + "\n\n")
	if desc := strings.TrimSpace(spec.Description); desc != "" {
		sb.WriteString(desc + "\n\n")
	}

	if len(spec.Setup) > 0 {
		sb.WriteString("### Setup (run once before building UI)\n")
		for _, step := range spec.Setup {
			if step = strings.TrimSpace(step); step != "" {
				sb.WriteString("- " + step + "\n")
			}
		}
		sb.WriteString("\n")
	}

	if prompt != "" {
		sb.WriteString("### Design rules\n")
		sb.WriteString(prompt + "\n")
	}

	return strings.TrimSpace(sb.String())
}

// ── Selection from clarifications ────────────────────────────────────────────

// designStyleSectionForCommand returns the visual-style section to fold into the
// Design Skill, honoring the style the user picked. Returns "" for products with
// no UI surface (e.g. api), which have no visual style.
func designStyleSectionForCommand(cmd Command) string {
	if surfaceForProductType(cmd.Backlog.ProductType) == surfaceNone {
		return ""
	}
	return designStyleSection(styleForCommand(cmd))
}

// styleForCommand resolves the visual style for a command. The explicit
// DesignStyle field (from the design-style canvas) wins when it names a known
// style. An empty value means the user skipped the picker, and a non-empty but
// unknown value (a typo or stale key) is treated the same way: in both cases we
// fall back to a style named in the clarifications, and finally to the default.
func styleForCommand(cmd Command) designStyleSpec {
	if spec, ok := lookupDesignStyle(cmd.DesignStyle); ok {
		return spec
	}
	if spec, ok := detectDesignStyle(cmd.Clarifications); ok {
		return spec
	}
	return designStyleRegistry[DefaultDesignStyle]
}

// DesignStyleOption describes a selectable style for the design-style canvas.
type DesignStyleOption struct {
	Key         string
	Label       string
	Description string
	Default     bool
}

// DesignStyleCatalog returns the selectable styles in a stable order, marking the
// default. The chat layer renders this as the design-style picker canvas.
func DesignStyleCatalog() []DesignStyleOption {
	keys := designStyleKeys()
	out := make([]DesignStyleOption, 0, len(keys))
	for _, k := range keys {
		spec := designStyleRegistry[k]
		out = append(out, DesignStyleOption{
			Key:         string(spec.Style),
			Label:       spec.Label,
			Description: spec.Description,
			Default:     spec.Style == DefaultDesignStyle,
		})
	}
	return out
}

// appendDesignStyleSection folds the chosen visual-style section into the Design
// Skill content, so a UI project gets exactly one design skill that already
// reflects the selected style. For products with no UI it returns base unchanged.
func appendDesignStyleSection(base string, cmd Command) string {
	section := designStyleSectionForCommand(cmd)
	if section == "" {
		return base
	}
	return strings.TrimSpace(base) + "\n\n" + section
}

// detectDesignStyle inspects the user's clarifications for a chosen visual style,
// matching a registered style by key or label (case-insensitive). It prefers the
// answer to an explicit design/style question, then falls back to any
// clarification that names a known style. Returns the resolved style (the default
// when none is found) and whether an explicit match was made.
func detectDesignStyle(clarifications []Clarification) (designStyleSpec, bool) {
	for _, c := range clarifications {
		if isDesignStyleQuestion(c.Question) {
			if spec, ok := matchDesignStyleInText(c.Answer); ok {
				return spec, true
			}
		}
	}
	for _, c := range clarifications {
		if spec, ok := matchDesignStyleInText(c.Answer); ok {
			return spec, true
		}
	}
	return designStyleRegistry[DefaultDesignStyle], false
}

// isDesignStyleQuestion reports whether a clarification question is about the
// product's visual style, in English or Spanish.
func isDesignStyleQuestion(question string) bool {
	q := strings.ToLower(question)
	for _, kw := range []string{"style", "estilo", "design", "diseño", "look", "theme", "tema", "aesthetic", "estética"} {
		if strings.Contains(q, kw) {
			return true
		}
	}
	return false
}

// matchDesignStyleInText returns the registered style named anywhere in text,
// matching either the style key or its label (case-insensitive). It checks the
// longest needle first, so a short key that is a substring of a longer one
// (e.g. "brutalism" inside "neobrutalism") never shadows the longer match.
func matchDesignStyleInText(text string) (designStyleSpec, bool) {
	t := strings.ToLower(text)

	type needle struct {
		text string
		spec designStyleSpec
	}
	var needles []needle
	for _, key := range designStyleKeys() {
		spec := designStyleRegistry[key]
		needles = append(needles, needle{strings.ToLower(string(key)), spec})
		if label := strings.ToLower(strings.TrimSpace(spec.Label)); label != "" {
			needles = append(needles, needle{label, spec})
		}
	}
	sort.Slice(needles, func(i, j int) bool {
		if len(needles[i].text) != len(needles[j].text) {
			return len(needles[i].text) > len(needles[j].text)
		}
		return needles[i].text < needles[j].text
	})

	for _, n := range needles {
		if n.text != "" && strings.Contains(t, n.text) {
			return n.spec, true
		}
	}
	return designStyleSpec{}, false
}
