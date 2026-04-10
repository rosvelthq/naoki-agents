package issue

type ClarificationState string

const (
	ClarificationNone     ClarificationState = "none"
	ClarificationPending  ClarificationState = "pending"
	ClarificationReceived ClarificationState = "received"
)

func (c ClarificationState) BlocksProcessing() bool {
	return c == ClarificationPending
}
