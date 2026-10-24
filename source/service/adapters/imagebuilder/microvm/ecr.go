package microvm

import (
	"context"
	"errors"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/ecr"
	ecrtypes "github.com/aws/aws-sdk-go-v2/service/ecr/types"

	"naokiagents/service/core/ports/output"
)

type ecrAPI interface {
	DescribeImages(ctx context.Context, params *ecr.DescribeImagesInput, optFns ...func(*ecr.Options)) (*ecr.DescribeImagesOutput, error)
}

func newECRClient(ctx context.Context) (ecrAPI, error) {
	cfg, err := config.LoadDefaultConfig(ctx, taskRole()...)
	if err != nil {
		return nil, err
	}
	return ecr.NewFromConfig(cfg), nil
}

func (b *Builder) existsECR(ctx context.Context, fingerprint string) (output.Digest, string, bool, error) {
	tag, err := fingerprintTag(fingerprint)
	if err != nil {
		return "", "", false, err
	}
	b.mu.Lock()
	if b.ecr == nil {
		client, err := newECRClient(ctx)
		if err != nil {
			b.mu.Unlock()
			return "", "", false, fmt.Errorf("%w: microvm ecr client: %v", output.ErrInfrastructure, err)
		}
		b.ecr = client
	}
	client := b.ecr
	b.mu.Unlock()
	result, err := client.DescribeImages(ctx, &ecr.DescribeImagesInput{
		RepositoryName: aws.String(b.repoPath()),
		ImageIds:       []ecrtypes.ImageIdentifier{{ImageTag: aws.String(tag)}},
	})
	var notFound *ecrtypes.ImageNotFoundException
	var apiError interface{ ErrorCode() string }
	if errors.As(err, &notFound) || (errors.As(err, &apiError) && apiError.ErrorCode() == "MANIFEST_UNKNOWN") {
		return "", "", false, nil
	}
	if err != nil {
		return "", "", false, fmt.Errorf("%w: microvm ecr exists: %v", output.ErrInfrastructure, err)
	}
	if len(result.ImageDetails) == 0 || result.ImageDetails[0].ImageDigest == nil {
		return "", "", false, nil
	}
	digest := *result.ImageDetails[0].ImageDigest
	imgRef := fmt.Sprintf("%s/%s@%s", b.advertisedHost(), b.repoPath(), digest)
	return output.Digest(digest), imgRef, true, nil
}
