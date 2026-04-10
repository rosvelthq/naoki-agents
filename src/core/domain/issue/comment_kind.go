package issue

import "fmt"

// CommentKind categorises a comment so Naoki can query semantically.
type CommentKind string

const (
	KindComment       CommentKind = "comment"
	KindQuestion      CommentKind = "question"
	KindAnswer        CommentKind = "answer"
	KindDecision      CommentKind = "decision"
	KindBlocker       CommentKind = "blocker"
	KindDecomposition CommentKind = "decomposition"
)

func (k CommentKind) String() string { return string(k) }

// ParseCommentKind converts a string to a CommentKind, returning an error for
// unknown values.
func ParseCommentKind(s string) (CommentKind, error) {
	switch CommentKind(s) {
	case KindComment, KindQuestion, KindAnswer, KindDecision, KindBlocker, KindDecomposition:
		return CommentKind(s), nil
	default:
		return "", fmt.Errorf("unknown comment kind: %q", s)
	}
}
