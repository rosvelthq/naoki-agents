package output

import "context"

// The *Pointer ports are narrow read/write access to the single object-pointer
// column each subject carries (idn_accounts.avatar_object_id,
// org_organizations.logo_object_id, org_agents.avatar_object_id). They are kept
// separate from the aggregate repositories so adding storage does not widen
// those interfaces. An empty string means "no object"; a nil *string on Set
// clears the pointer.

// AccountAvatarPointer accesses idn_accounts.avatar_object_id.
type AccountAvatarPointer interface {
	GetAccountAvatarObjectID(ctx context.Context, accountID string) (string, error)
	// GetAccountAvatarObjectIDs resolves avatar pointers for many accounts in one
	// query, avoiding an N+1 when listing members. The returned map is keyed by
	// account ID and only contains accounts that carry a non-empty pointer.
	GetAccountAvatarObjectIDs(ctx context.Context, accountIDs []string) (map[string]string, error)
	SetAccountAvatarObjectID(ctx context.Context, accountID string, objectID *string) error
}

// OrganizationLogoPointer accesses org_organizations.logo_object_id.
type OrganizationLogoPointer interface {
	GetLogoObjectID(ctx context.Context, organizationID string) (string, error)
	SetLogoObjectID(ctx context.Context, organizationID string, objectID *string) error
}

// AgentAvatarPointer accesses org_agents.avatar_object_id (org-scoped).
type AgentAvatarPointer interface {
	GetAgentAvatarObjectID(ctx context.Context, organizationID, agentID string) (string, error)
	// GetAgentAvatarObjectIDs resolves avatar pointers for many agents in one
	// query, avoiding an N+1 when listing agents. The returned map is keyed by
	// agent ID and only contains agents that carry a non-empty pointer.
	GetAgentAvatarObjectIDs(ctx context.Context, organizationID string, agentIDs []string) (map[string]string, error)
	SetAgentAvatarObjectID(ctx context.Context, organizationID, agentID string, objectID *string) error
}
