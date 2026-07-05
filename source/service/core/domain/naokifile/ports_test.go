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

func TestParsePortSpecs_duplicateFails(t *testing.T) {
	_, err := ParsePortSpecs([]string{"8080", "8080:8080"})
	if err == nil {
		t.Fatal("expected duplicate port error")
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
