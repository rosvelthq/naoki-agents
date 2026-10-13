package codebuild

import (
	"os"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials/endpointcreds"
)

// taskRole keeps the client on the ECS task role, refreshed by the SDK.
// Without it the default chain prefers AWS_* from the environment, which the
// Gemini adapter fills with the task role's short-lived keys for Google
// federation; a client built after that pins those keys and starts failing
// with ExpiredTokenException hours later. Outside ECS it changes nothing.
func taskRole() []func(*awsconfig.LoadOptions) error {
	rel := strings.TrimSpace(os.Getenv("AWS_CONTAINER_CREDENTIALS_RELATIVE_URI"))
	if rel == "" {
		return nil
	}
	if !strings.HasPrefix(rel, "/") {
		rel = "/" + rel
	}
	provider := endpointcreds.New("http://169.254.170.2" + rel)
	return []func(*awsconfig.LoadOptions) error{awsconfig.WithCredentialsProvider(aws.NewCredentialsCache(provider))}
}
