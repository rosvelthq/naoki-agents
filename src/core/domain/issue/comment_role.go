package issue

import "fmt"

// CommentRole identifies who authored a comment.
type CommentRole string

const (
	RoleAgent  CommentRole = "agent"
	RoleHuman  CommentRole = "human"
	RoleSystem CommentRole = "system"
)

func (r CommentRole) String() string { return string(r) }

// ParseCommentRole converts a string to a CommentRole, returning an error for
// unknown values.
func ParseCommentRole(s string) (CommentRole, error) {
	switch CommentRole(s) {
	case RoleAgent, RoleHuman, RoleSystem:
		return CommentRole(s), nil
	default:
		return "", fmt.Errorf("unknown comment role: %q", s)
	}
}
