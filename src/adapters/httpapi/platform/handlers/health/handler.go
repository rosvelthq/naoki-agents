package health

import "net/http"

// Handler responds to health-check requests.
func Handler(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
}
