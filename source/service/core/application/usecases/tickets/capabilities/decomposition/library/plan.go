package library

const (
	MinChildren       = 0 // parser accept-floor: empty "children" is valid
	MaxChildren       = 5
	MaxTitleLength    = 200
	MaxLabelsPerChild = 8
)

// ChildTicket is one entry in the decomposition plan.
type ChildTicket struct {
	Title  string
	Body   string
	Labels []string
}

// Parsed is validated LLM output before mapping to process Response.
type Parsed struct {
	Children  []ChildTicket
	Summary   string
	Reasoning string
}
