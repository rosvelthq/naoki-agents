package register

type Response struct {
	AccessToken  string
	RefreshToken string
	ExpiresIn    int
	AccountID    string
}
