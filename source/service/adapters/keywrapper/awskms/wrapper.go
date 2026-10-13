// Package awskms issues and unwraps data keys with AWS KMS. The master key
// never leaves KMS; the API holds only wrapped keys at rest and unwrapped
// ones in memory.
package awskms

import (
	"context"
	"errors"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/kms"
	"github.com/aws/aws-sdk-go-v2/service/kms/types"

	"naokiagents/service/core/ports/output"
)

var _ output.KeyWrapper = (*Wrapper)(nil)

// API is the slice of the KMS client the wrapper uses.
type API interface {
	GenerateDataKey(ctx context.Context, in *kms.GenerateDataKeyInput, opts ...func(*kms.Options)) (*kms.GenerateDataKeyOutput, error)
	Decrypt(ctx context.Context, in *kms.DecryptInput, opts ...func(*kms.Options)) (*kms.DecryptOutput, error)
}

type Wrapper struct {
	api   API
	keyID string
}

// New builds a wrapper over the key keyID (alias, id or ARN) with the default
// AWS credential chain (the ECS task role in the cloud).
func New(ctx context.Context, keyID, region string) (*Wrapper, error) {
	if keyID == "" {
		return nil, errors.New("aws kms key wrapper: key id is required")
	}
	cfg, err := awsconfig.LoadDefaultConfig(ctx, append(taskRole(), awsconfig.WithRegion(region))...)
	if err != nil {
		return nil, fmt.Errorf("aws kms key wrapper: load aws config: %w", err)
	}
	return NewWithAPI(kms.NewFromConfig(cfg), keyID), nil
}

func NewWithAPI(api API, keyID string) *Wrapper {
	return &Wrapper{api: api, keyID: keyID}
}

func (w *Wrapper) Name() string { return "aws-kms" }

func (w *Wrapper) NewDataKey(ctx context.Context) ([]byte, []byte, string, error) {
	out, err := w.api.GenerateDataKey(ctx, &kms.GenerateDataKeyInput{
		KeyId:   aws.String(w.keyID),
		KeySpec: types.DataKeySpecAes256,
	})
	if err != nil {
		return nil, nil, "", fmt.Errorf("kms generate data key: %w", err)
	}
	// KeyId in the response is the key's ARN; storing it lets Decrypt find
	// the key even after the alias moves.
	return out.Plaintext, out.CiphertextBlob, aws.ToString(out.KeyId), nil
}

func (w *Wrapper) Unwrap(ctx context.Context, wrapped []byte, keyRef string) ([]byte, error) {
	in := &kms.DecryptInput{CiphertextBlob: wrapped}
	if keyRef != "" {
		in.KeyId = aws.String(keyRef)
	}
	out, err := w.api.Decrypt(ctx, in)
	if err != nil {
		return nil, fmt.Errorf("kms decrypt data key: %w", err)
	}
	return out.Plaintext, nil
}
