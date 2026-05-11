package auth

type Account struct {
	ID    string
	RID   string
	Name  string
	Email string
}

type Credentials struct {
	Email    string
	Password string
}

type Session struct {
	AccessToken  string
	RefreshToken string
	ExpiresIn    int
	User         Account
}
