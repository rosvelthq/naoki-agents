package environment

import "time"

// Status is the lifecycle state of an environment.
type Status string

const (
	StatusPending   Status = "PENDING"
	StatusBooting   Status = "BOOTING"
	StatusRunning   Status = "RUNNING"
	StatusRebooting Status = "REBOOTING"
	// StatusStopping covers the teardown window, which runs for over a minute.
	// It is non-terminal, so it still holds the one-active-per-ticket slot.
	StatusStopping Status = "STOPPING"
	StatusStopped  Status = "STOPPED"
	StatusError    Status = "ERROR"
)

// AppStatus is the lifecycle of the user's application inside usable infrastructure.
type AppStatus string

const (
	AppStatusStarting AppStatus = "starting"
	AppStatusReady    AppStatus = "ready"
	AppStatusError    AppStatus = "error"
)

const DefaultPort = 8080

// Phase is the in-flight infrastructure or application boot/retry step exposed to clients.
type Phase string

const (
	PhasePreparing    Phase = "preparing"
	PhaseProvisioning Phase = "provisioning"
	PhaseCloning      Phase = "cloning"
	PhaseInstalling   Phase = "installing"
	PhaseBuilding     Phase = "building"
	PhaseStarting     Phase = "starting"
	PhaseWaiting      Phase = "waiting"
)

// Environment is a ticket-scoped long-lived web environment.
type Environment struct {
	ID             string
	OrganizationID string
	ProjectID      string
	TicketID       string
	RepositoryID   string
	Branch         string
	ImageDigest    string
	Status         Status
	AppStatus      AppStatus
	AppError       string
	// Phase is non-empty while the initial app boot or an in-place retry is in flight.
	Phase     Phase
	LastError string
	CPUMillis *int
	MemoryMiB *int
	ExpiresAt *time.Time
	CreatedBy string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Endpoint is a routable container/port tuple behind the environment proxy.
// ContainerName is the public hostname slug ({containerName}--{environmentId}.naoki.<domain>).
// HostPort is the optional compose host publish (docker); not used for public routing.
// ContainerPort is dialed on the environment job network.
type Endpoint struct {
	ID            string
	EnvironmentID string
	ContainerName string
	HostPort      int
	ContainerPort int
	ContainerRef  string
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

func (s Status) IsActive() bool {
	return s != StatusStopped && s != StatusError
}
