package create

import (
	"strings"

	"naokiagents/service/core/domain/backlog"
)

// layoutSurface is the high-level UI surface a product targets, which decides
// the set of layout rules the build playbook must always enforce.
type layoutSurface int

const (
	surfaceNone layoutSurface = iota // no UI (e.g. api) — no layout rules
	surfaceWeb
	surfaceMobile
	surfaceDesktop
)

// surfaceForProductType maps a backlog product type to the UI surface whose
// layout rules apply. Backends (api) have no UI, so they get no layout rules.
func surfaceForProductType(pt backlog.ProductType) layoutSurface {
	switch pt {
	case backlog.ProductTypeWeb, backlog.ProductTypeFullstack:
		return surfaceWeb
	case backlog.ProductTypeMobile, backlog.ProductTypeIOS, backlog.ProductTypeAndroid:
		return surfaceMobile
	case backlog.ProductTypeDesktop:
		return surfaceDesktop
	default:
		return surfaceNone
	}
}

// buildLayoutRules renders the non-negotiable layout/UI conventions for the
// product's surface, as a section embedded in the build playbook. Returns "" for
// surfaces with no UI (e.g. api), so the caller can skip the section.
func buildLayoutRules(pt backlog.ProductType) string {
	surface := surfaceForProductType(pt)
	if surface == surfaceNone {
		return ""
	}

	var sb strings.Builder
	sb.WriteString("## Layout & UI conventions (always apply)\n\n")
	sb.WriteString("Every screen MUST follow these layout rules. They are non-negotiable: content must never overflow, ")
	sb.WriteString("get clipped, or sit under system chrome, and the UI must adapt to every supported size. Verify your ")
	sb.WriteString("layout against the official platform docs instead of guessing.\n")

	switch surface {
	case surfaceWeb:
		writeWebLayoutRules(&sb)
	case surfaceMobile:
		writeMobileLayoutRules(&sb, pt)
	case surfaceDesktop:
		writeDesktopLayoutRules(&sb)
	}

	sb.WriteString("\n**Always verify:** test the smallest and largest supported sizes (and both orientations on mobile); ")
	sb.WriteString("nothing may be clipped, overlapped by system chrome, or require unintended horizontal scrolling.\n")

	return strings.TrimSpace(sb.String())
}

func writeWebLayoutRules(sb *strings.Builder) {
	sb.WriteString("\n**Web**\n")
	sb.WriteString("- **Responsive, mobile-first.** Design from ~320px up through tablet and desktop breakpoints. Use fluid units (`rem`, `%`, `fr`, `minmax`, `clamp()`) and media/container queries — never fixed pixel page widths.\n")
	sb.WriteString("- **Pick the right primitive.** Use **Flexbox** for one-dimensional layouts (nav bars, toolbars, a row or column of items) and **CSS Grid** for two-dimensional layouts (page scaffolding, dashboards, card galleries). Don't fake a grid with deeply nested flex.\n")
	sb.WriteString("- **Spacing scale.** Use a consistent spacing scale and `gap` between flex/grid children instead of ad-hoc margins; avoid magic pixel values.\n")
	sb.WriteString("- **Constrain line length.** Center long-form content in a max-width container (~60–75ch) and avoid full-bleed text.\n")
	sb.WriteString("- **Let content flow.** Avoid fixed heights that clip content; prefer `min-height` and intrinsic sizing.\n")
	sb.WriteString("- **Sticky/fixed chrome.** Sticky headers/footers must not cover content — offset scroll and use `scroll-margin`/`scroll-padding` for anchors.\n")
	sb.WriteString("- **Accessible structure.** Use semantic landmarks (`header`/`nav`/`main`/`footer`), a logical heading order, visible keyboard focus, sufficient contrast, and honor `prefers-reduced-motion`.\n")
}

func writeMobileLayoutRules(sb *strings.Builder, pt backlog.ProductType) {
	sb.WriteString("\n**Mobile**\n")
	sb.WriteString("- **Always respect the safe area.** Wrap screens with the safe-area view / inset hooks so content never sits under the notch, status bar, home indicator, or rounded corners. Never hardcode status-bar or inset heights.\n")
	sb.WriteString("- **Edge-to-edge, inset where needed.** Draw backgrounds edge-to-edge but pad interactive/text content to the safe-area insets.\n")
	sb.WriteString("- **Keyboard handling.** Keep focused inputs visible above the keyboard (KeyboardAvoidingView / `adjustResize`); never let the keyboard cover the field being edited.\n")
	sb.WriteString("- **Flex, not fixed pixels.** Layouts use flexbox (column by default in React Native) with percentages and `useWindowDimensions`/`Dimensions` for sizing — so screens adapt across device sizes and orientation.\n")
	sb.WriteString("- **Scrollable content.** Variable-length content goes in a `ScrollView`/`FlatList` so it is never clipped on small screens.\n")
	sb.WriteString("- **Touch targets.** Minimum ~44×44pt (iOS) / 48×48dp (Android), with adequate spacing.\n")
	sb.WriteString("- **Dynamic type & theming.** Support OS font scaling and light/dark mode; don't lock font sizes.\n")

	// iOS surfaces (ios + the cross-platform mobile type) follow Apple HIG and the
	// current Liquid Glass material system.
	if pt == backlog.ProductTypeIOS || pt == backlog.ProductTypeMobile {
		sb.WriteString("- **iOS (Apple HIG · Liquid Glass).** On iOS 26+, adopt Liquid Glass: use the system glass/material effects for navigation bars, tab bars, toolbars, sheets, and controls instead of opaque custom backgrounds — let the OS render translucency and let content scroll beneath the chrome. Use native navigation patterns (large titles, tab bars, sheets), the safe-area layout guide, the system tint, and Dynamic Type.\n")
	}

	// Android surfaces (android + the cross-platform mobile type) follow Material
	// Design with edge-to-edge window insets.
	if pt == backlog.ProductTypeAndroid || pt == backlog.ProductTypeMobile {
		sb.WriteString("- **Android (Material · edge-to-edge).** Go edge-to-edge and apply `WindowInsets` so content clears the status bar, navigation bar, and gesture-navigation areas. Use Material Design layout and components, support light/dark themes, and respect the system back-gesture insets.\n")
	}
}

func writeDesktopLayoutRules(sb *strings.Builder) {
	sb.WriteString("\n**Desktop**\n")
	sb.WriteString("- **Resizable by default.** Define sensible min/max window sizes; layouts must reflow when the window is resized, maximized, or split.\n")
	sb.WriteString("- **Responsive panes.** Use flexible panels/splitters; don't assume a fixed window width or height.\n")
	sb.WriteString("- **Native conventions.** Use native menus, keyboard shortcuts, and platform-appropriate chrome (macOS vs Windows vs Linux differ).\n")
	sb.WriteString("- **High-DPI & multi-monitor.** Use density-independent units and test across DPI scaling and multiple displays.\n")
	sb.WriteString("- **Light/dark mode.** Follow the OS appearance setting.\n")
}
