package image

// OwnerKind identifies what a stored image belongs to. It is the
// Open/Closed seam: a new owner (project attachment, org logo, …) is a
// new constant plus one entry in [kindConstraints] — no schema or port
// change. The value is persisted verbatim in med_images.owner_kind and
// becomes the middle segment of the object path, so constants are
// stable, uppercase, and never reused.
type OwnerKind string

const (
	OwnerUserAvatar        OwnerKind = "USER_AVATAR"
	OwnerOrgLogo           OwnerKind = "ORG_LOGO"
	OwnerAgentImage        OwnerKind = "AGENT_IMAGE"
	OwnerProjectAttachment OwnerKind = "PROJECT_ATTACHMENT"
	OwnerTicketAttachment  OwnerKind = "TICKET_ATTACHMENT"
)

// SingleImageKinds are the owners that hold exactly one current image
// (a profile-picture relationship), backed by a pointer column on the
// entity — as opposed to the many-per-owner attachment kinds. Setting an
// image for one of these replaces the previous one.
var SingleImageKinds = map[OwnerKind]bool{
	OwnerUserAvatar: true,
	OwnerOrgLogo:    true,
	OwnerAgentImage: true,
}

// OwnerRef pins an image to a single domain entity. Kind is the class;
// ID is that entity's identifier (account id, org id, project id, …).
// The repository indexes on (organization_id, owner_kind, owner_id).
type OwnerRef struct {
	Kind OwnerKind
	ID   string
}
