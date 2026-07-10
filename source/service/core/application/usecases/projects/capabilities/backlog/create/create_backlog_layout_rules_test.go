package create

import (
	"strings"
	"testing"

	"naokiagents/service/core/domain/backlog"
)

func TestBuildLayoutRules_WebUsesGridAndFlexConventions(t *testing.T) {
	got := buildLayoutRules(backlog.ProductTypeWeb)

	for _, want := range []string{
		"## Layout & UI conventions (always apply)",
		"**Web**",
		"Flexbox",
		"CSS Grid",
		"Responsive, mobile-first",
		"Accessible structure",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("expected web layout rules to contain %q\n--- got ---\n%s", want, got)
		}
	}
	if strings.Contains(got, "safe area") {
		t.Errorf("web rules should not mention mobile safe area\n--- got ---\n%s", got)
	}
}

func TestBuildLayoutRules_FullstackUsesWebRules(t *testing.T) {
	got := buildLayoutRules(backlog.ProductTypeFullstack)
	if !strings.Contains(got, "**Web**") {
		t.Errorf("fullstack should use web layout rules\n--- got ---\n%s", got)
	}
}

func TestBuildLayoutRules_MobileCoversSafeAreaAndBothPlatforms(t *testing.T) {
	got := buildLayoutRules(backlog.ProductTypeMobile)

	for _, want := range []string{
		"**Mobile**",
		"safe area",
		"KeyboardAvoidingView",
		"Liquid Glass", // iOS design system
		"Apple HIG",    // iOS guidelines
		"edge-to-edge", // Android
		"Material",     // Android design system
		"Touch targets",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("expected mobile layout rules to contain %q\n--- got ---\n%s", want, got)
		}
	}
}

func TestBuildLayoutRules_IOSGetsLiquidGlassNotAndroid(t *testing.T) {
	got := buildLayoutRules(backlog.ProductTypeIOS)
	if !strings.Contains(got, "Liquid Glass") {
		t.Errorf("iOS should mention Liquid Glass\n--- got ---\n%s", got)
	}
	if strings.Contains(got, "Material ·") {
		t.Errorf("iOS-only product should not include the Android Material section\n--- got ---\n%s", got)
	}
}

func TestBuildLayoutRules_AndroidGetsMaterialNotLiquidGlass(t *testing.T) {
	got := buildLayoutRules(backlog.ProductTypeAndroid)
	if !strings.Contains(got, "Material") {
		t.Errorf("Android should mention Material Design\n--- got ---\n%s", got)
	}
	if strings.Contains(got, "Liquid Glass") {
		t.Errorf("Android-only product should not include the iOS Liquid Glass section\n--- got ---\n%s", got)
	}
}

func TestBuildLayoutRules_DesktopReflows(t *testing.T) {
	got := buildLayoutRules(backlog.ProductTypeDesktop)
	for _, want := range []string{"**Desktop**", "Resizable by default", "reflow"} {
		if !strings.Contains(got, want) {
			t.Errorf("expected desktop layout rules to contain %q\n--- got ---\n%s", want, got)
		}
	}
}

func TestBuildLayoutRules_APIHasNoLayoutRules(t *testing.T) {
	if got := buildLayoutRules(backlog.ProductTypeAPI); got != "" {
		t.Errorf("api product has no UI and should get no layout rules, got:\n%s", got)
	}
}

func TestBuildSkillContent_EmbedsLayoutRules(t *testing.T) {
	got := buildSkillContent("Trail", "A hiking app", backlog.Backlog{
		ProductType: backlog.ProductTypeMobile,
	}, nil, nil)

	if !strings.Contains(got, "## Layout & UI conventions (always apply)") {
		t.Errorf("build playbook should embed layout conventions\n--- got ---\n%s", got)
	}
	if !strings.Contains(got, "safe area") {
		t.Errorf("mobile build playbook should include safe-area rule\n--- got ---\n%s", got)
	}
}
