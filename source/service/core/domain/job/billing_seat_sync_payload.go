package job

import "encoding/json"

type BillingSeatSyncPayload struct {
	OrganizationID string `json:"organization_id"`
}

func UnmarshalBillingSeatSyncPayload(raw []byte) (BillingSeatSyncPayload, error) {
	var p BillingSeatSyncPayload
	err := json.Unmarshal(raw, &p)
	return p, err
}
