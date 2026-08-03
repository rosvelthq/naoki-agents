package naokifile

import "testing"

func TestParsePortSpec(t *testing.T) {
	tests := []struct {
		in   string
		want PortSpec
	}{
		{"8080", PortSpec{ContainerPort: 8080, Protocol: "tcp"}},
		{"8080:8080", PortSpec{ContainerPort: 8080, HostPort: 8080, Protocol: "tcp"}},
		{"3001/tcp", PortSpec{ContainerPort: 3001, Protocol: "tcp"}},
		// Generative host token: left side kept verbatim, container port parsed.
		{"${nki.service.web.port}:3000", PortSpec{ContainerPort: 3000, Protocol: "tcp", HostExpr: "${nki.service.web.port}"}},
		{"${nki.service.web.port:-8080}:3000", PortSpec{ContainerPort: 3000, Protocol: "tcp", HostExpr: "${nki.service.web.port:-8080}"}},
	}
	for _, tc := range tests {
		got, err := ParsePortSpec(tc.in)
		if err != nil {
			t.Fatalf("ParsePortSpec(%q): %v", tc.in, err)
		}
		if got != tc.want {
			t.Fatalf("ParsePortSpec(%q) = %+v, want %+v", tc.in, got, tc.want)
		}
	}
}

func TestParsePortSpec_generativeErrors(t *testing.T) {
	for _, in := range []string{
		"${nki.service.web.port}",      // token without :container mapping
		"${nki.service.web.port}:${x}", // generative container port unsupported
		"${nki.service.web.port",       // unterminated
	} {
		if _, err := ParsePortSpec(in); err == nil {
			t.Fatalf("ParsePortSpec(%q) expected error", in)
		}
	}
}

func TestParsePortSpecs_duplicateFails(t *testing.T) {
	_, err := ParsePortSpecs([]string{"8080", "8080:8080"})
	if err == nil {
		t.Fatal("expected duplicate port error")
	}
}

func TestParsePortSpecs_generativeMixedWithLiteralFails(t *testing.T) {
	_, err := ParsePortSpecs([]string{
		"${nki.service.sub1-app.port}:8080",
		"8080",
	})
	if err == nil {
		t.Fatal("expected duplicate port error when mixing generative and literal")
	}
}

func TestParsePortSpecs_multiSlugSameContainerOK(t *testing.T) {
	got, err := ParsePortSpecs([]string{
		"${nki.service.sub1-app.port}:8080",
		"${nki.service.sub2-app.port}:8080",
		"${nki.service.sub3-app.port}:8080",
	})
	if err != nil {
		t.Fatalf("ParsePortSpecs: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("len = %d, want 3", len(got))
	}
	for i, slug := range []string{"sub1-app", "sub2-app", "sub3-app"} {
		want := "${nki.service." + slug + ".port}"
		if got[i].ContainerPort != 8080 || got[i].HostExpr != want {
			t.Fatalf("[%d] = %+v, want ContainerPort=8080 HostExpr=%q", i, got[i], want)
		}
	}
}

func TestUniquePublishPorts_dedupesSameListen(t *testing.T) {
	in := []PortSpec{
		{ContainerPort: 8080, Protocol: "tcp", HostExpr: "${nki.service.a.port}"},
		{ContainerPort: 8080, Protocol: "tcp", HostExpr: "${nki.service.b.port}"},
		{ContainerPort: 9090, Protocol: "tcp", HostExpr: "${nki.service.c.port}"},
	}
	got := UniquePublishPorts(in)
	if len(got) != 2 {
		t.Fatalf("len = %d, want 2: %+v", len(got), got)
	}
	if got[0].ContainerPort != 8080 || got[1].ContainerPort != 9090 {
		t.Fatalf("got %+v", got)
	}
}

func TestImageResolvedPorts_default(t *testing.T) {
	ports, err := (Image{}).ResolvedPorts()
	if err != nil {
		t.Fatal(err)
	}
	if len(ports) != 1 || ports[0].ContainerPort != 8080 {
		t.Fatalf("default ports = %+v", ports)
	}
}

func TestPublishedHostPortForPrimary(t *testing.T) {
	img := Image{Ports: []string{"10001:3000"}}
	got, err := img.PublishedHostPortForPrimary()
	if err != nil {
		t.Fatal(err)
	}
	if got != 10001 {
		t.Fatalf("PublishedHostPortForPrimary() = %d, want 10001", got)
	}
}
