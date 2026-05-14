package job

import "encoding/json"

// EmailPayload is the opaque JSON for KindSendEmail jobs.
// It mirrors output.EmailMessage so the handler needs no domain knowledge.
type EmailPayload struct {
	To      string `json:"to"`
	From    string `json:"from"`
	Subject string `json:"subject"`
	HTML    string `json:"html,omitempty"`
	Text    string `json:"text,omitempty"`
}

func MarshalEmailPayload(p EmailPayload) []byte {
	b, _ := json.Marshal(p)
	return b
}

func UnmarshalEmailPayload(raw []byte) (EmailPayload, error) {
	var p EmailPayload
	err := json.Unmarshal(raw, &p)
	return p, err
}
