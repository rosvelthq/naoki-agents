package phases

import (
	"testing"

	"naokiagents/service/core/domain/naokifile"
	"naokiagents/services/ecosystem"
)

// TestPublishedPortsFrom replaces a function that called Operator.ReachableAddr
// once per ephemeral port and parsed the host:port string it answered. The contract
// resolves the address when it provisions, so these are the cases that used to be
// a round trip each.
func TestPublishedPortsFrom(t *testing.T) {
	addr := ecosystem.Address{
		Host: "10.88.0.4",
		Ports: []ecosystem.PortBinding{
			{UnitPort: 8080, PublishedPort: 34011},
			{UnitPort: 9090, PublishedPort: 34012},
		},
	}

	t.Run("an ephemeral port is read back from what the driver reported", func(t *testing.T) {
		got, err := PublishedPortsFrom(addr, []naokifile.PortSpec{{ContainerPort: 8080}})
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 || got[0].HostPort != 34011 || got[0].ContainerPort != 8080 {
			t.Fatalf("got %+v, want 8080 published as 34011", got)
		}
	})

	t.Run("a fixed host port is reported as asked, not as resolved", func(t *testing.T) {
		got, err := PublishedPortsFrom(addr, []naokifile.PortSpec{{ContainerPort: 8080, HostPort: 18000}})
		if err != nil {
			t.Fatal(err)
		}
		if got[0].HostPort != 18000 {
			t.Fatalf("host port = %d, want the 18000 the caller fixed", got[0].HostPort)
		}
	})

	t.Run("a port with no binding is an error, not a zero", func(t *testing.T) {
		// This is the case that matters. A zero host port looks like a valid struct
		// and gets persisted as an endpoint nobody can reach, which is the empty
		// success this whole contract refuses.
		if _, err := PublishedPortsFrom(addr, []naokifile.PortSpec{{ContainerPort: 7777}}); err == nil {
			t.Fatal("a container port the driver reported no binding for was accepted")
		}
	})

	t.Run("a zero container port is skipped", func(t *testing.T) {
		got, err := PublishedPortsFrom(addr, []naokifile.PortSpec{{ContainerPort: 0}})
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 0 {
			t.Fatalf("got %+v, want nothing", got)
		}
	})

	t.Run("every declared port comes back, in order", func(t *testing.T) {
		got, err := PublishedPortsFrom(addr, []naokifile.PortSpec{{ContainerPort: 8080}, {ContainerPort: 9090}})
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 2 || got[0].ContainerPort != 8080 || got[1].ContainerPort != 9090 {
			t.Fatalf("got %+v", got)
		}
	})
}
