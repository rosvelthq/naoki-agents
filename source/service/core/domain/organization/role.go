package organization

type Role struct {
	ID          string
	Name        string
	Description string
}

type Permission struct {
	ID          string
	Resource    string
	Action      string
	Description string
}
