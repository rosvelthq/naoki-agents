package naokifilepipeline

import (
	"context"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/naokifile"
)

func (s *service) Build(ctx context.Context, request interfaces.NaokifileOperationRequest) (interfaces.NaokifileOperationOutcome, error) {
	if err := validateOperation(request); err != nil || len(request.Content) == 0 {
		return interfaces.NaokifileOperationOutcome{Operation: naokifile.OperationBuild, Code: interfaces.NaokifileOperationInvalidInput}, ErrInvalidOperation
	}
	parsed, err := s.parser.Parse(ctx, request.Content)
	if err != nil {
		return interfaces.NaokifileOperationOutcome{Operation: naokifile.OperationBuild, Code: interfaces.NaokifileOperationInvalidInput}, fmt.Errorf("parse naokifile: %w", err)
	}
	if err := naokifile.Validate(parsed.Naokifile); err != nil {
		return interfaces.NaokifileOperationOutcome{Operation: naokifile.OperationBuild, Code: interfaces.NaokifileOperationInvalidInput}, fmt.Errorf("validate naokifile: %w", err)
	}
	fingerprint := naokifile.Fingerprint(parsed.Naokifile)
	if _, imageRef, found, err := s.builder.Exists(ctx, fingerprint); err != nil {
		return interfaces.NaokifileOperationOutcome{Operation: naokifile.OperationBuild, Code: interfaces.NaokifileOperationNotConfigured}, fmt.Errorf("check image cache: %w", err)
	} else if found {
		return interfaces.NaokifileOperationOutcome{Operation: naokifile.OperationBuild, Code: interfaces.NaokifileOperationSucceeded, Fingerprint: fingerprint, ImageRef: imageRef}, nil
	}
	image := parsed.Naokifile.Image
	image.Environment = parsed.Naokifile.MergedImageEnvironment()
	digest, err := s.builder.Build(ctx, image, fingerprint)
	if err != nil {
		return interfaces.NaokifileOperationOutcome{Operation: naokifile.OperationBuild, Code: interfaces.NaokifileOperationNotConfigured, Fingerprint: fingerprint}, fmt.Errorf("build image: %w", err)
	}
	if err := s.builder.Verify(ctx, digest, parsed.Naokifile.Image.Verify); err != nil {
		return interfaces.NaokifileOperationOutcome{Operation: naokifile.OperationBuild, Code: interfaces.NaokifileOperationNotConfigured, Fingerprint: fingerprint}, fmt.Errorf("verify image: %w", err)
	}
	imageRef, err := s.builder.Publish(ctx, digest, fingerprint, parsed.Naokifile.Tag)
	if err != nil {
		return interfaces.NaokifileOperationOutcome{Operation: naokifile.OperationBuild, Code: interfaces.NaokifileOperationNotConfigured, Fingerprint: fingerprint}, fmt.Errorf("publish image: %w", err)
	}
	return interfaces.NaokifileOperationOutcome{Operation: naokifile.OperationBuild, Code: interfaces.NaokifileOperationSucceeded, Fingerprint: fingerprint, ImageRef: imageRef}, nil
}
