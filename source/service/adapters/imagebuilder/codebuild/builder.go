package codebuild

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	awscodebuild "github.com/aws/aws-sdk-go-v2/service/codebuild"
	"github.com/aws/aws-sdk-go-v2/service/codebuild/types"
	"github.com/aws/aws-sdk-go-v2/service/ecr"
	ecrtypes "github.com/aws/aws-sdk-go-v2/service/ecr/types"

	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/ports/output"
)

type Config struct {
	Region         string
	ProjectName    string
	RepositoryURL  string
	PollInterval   time.Duration
	OperationLimit time.Duration
}

type Builder struct {
	cfg        Config
	codebuild  *awscodebuild.Client
	ecr        *ecr.Client
	repository string
	mu         sync.Mutex
	pending    map[string]pendingBuild
}

type pendingBuild struct {
	fingerprint string
	imageRef    string
	workdir     string
}

var _ output.ImageBuilder = (*Builder)(nil)

func New(ctx context.Context, cfg Config) (*Builder, error) {
	cfg.Region = strings.TrimSpace(cfg.Region)
	cfg.ProjectName = strings.TrimSpace(cfg.ProjectName)
	cfg.RepositoryURL = strings.TrimSpace(strings.TrimSuffix(cfg.RepositoryURL, "/"))
	if cfg.ProjectName == "" || cfg.RepositoryURL == "" {
		return nil, errors.New("codebuild: project name and repository URL are required")
	}
	if cfg.PollInterval <= 0 {
		cfg.PollInterval = 3 * time.Second
	}
	if cfg.OperationLimit <= 0 {
		cfg.OperationLimit = 20 * time.Minute
	}
	repository, err := repositoryName(cfg.RepositoryURL)
	if err != nil {
		return nil, err
	}
	awsCfg, err := awsconfig.LoadDefaultConfig(ctx, append(taskRole(), awsconfig.WithRegion(cfg.Region))...)
	if err != nil {
		return nil, fmt.Errorf("codebuild: load AWS config: %w", err)
	}
	return &Builder{
		cfg: cfg, codebuild: awscodebuild.NewFromConfig(awsCfg),
		ecr: ecr.NewFromConfig(awsCfg), repository: repository,
		pending: make(map[string]pendingBuild),
	}, nil
}

func repositoryName(repositoryURL string) (string, error) {
	value := strings.TrimSpace(strings.TrimSuffix(repositoryURL, "/"))
	value = strings.TrimPrefix(value, "https://")
	value = strings.TrimPrefix(value, "http://")
	separator := strings.IndexByte(value, '/')
	if separator <= 0 || separator == len(value)-1 {
		return "", fmt.Errorf("codebuild: invalid ECR repository URL %q", repositoryURL)
	}
	return value[separator+1:], nil
}

func fingerprintTag(fingerprint string) (string, error) {
	value := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(fingerprint)), "sha256:")
	if len(value) != 64 {
		return "", errors.New("codebuild: fingerprint must be sha256 with 64 hex characters")
	}
	for _, r := range value {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f')) {
			return "", errors.New("codebuild: fingerprint must be lowercase hex")
		}
	}
	return "naoki-" + value, nil
}

func (b *Builder) Exists(ctx context.Context, fingerprint string) (output.Digest, string, bool, error) {
	tag, err := fingerprintTag(fingerprint)
	if err != nil {
		return "", "", false, err
	}
	result, err := b.ecr.DescribeImages(ctx, &ecr.DescribeImagesInput{
		RepositoryName: aws.String(b.repository),
		ImageIds:       []ecrtypes.ImageIdentifier{{ImageTag: aws.String(tag)}},
	})
	var notFound *ecrtypes.ImageNotFoundException
	var apiError interface{ ErrorCode() string }
	if errors.As(err, &notFound) || (errors.As(err, &apiError) && apiError.ErrorCode() == "MANIFEST_UNKNOWN") {
		return "", "", false, nil
	}
	if err != nil {
		return "", "", false, fmt.Errorf("%w: codebuild ecr exists: %v", output.ErrInfrastructure, err)
	}
	if len(result.ImageDetails) == 0 || result.ImageDetails[0].ImageDigest == nil {
		return "", "", false, nil
	}
	digest := *result.ImageDetails[0].ImageDigest
	return output.Digest(digest), b.cfg.RepositoryURL + "@" + digest, true, nil
}

func (b *Builder) Build(ctx context.Context, img naokifile.Image, fingerprint string) (output.Digest, error) {
	tag, err := fingerprintTag(fingerprint)
	if err != nil {
		return "", err
	}
	dockerfile, err := renderDockerfile(img)
	if err != nil {
		return "", err
	}
	pendingTag := "pending-" + strings.TrimPrefix(tag, "naoki-")
	// Use %%%% so fmt.Sprintf emits bash ${VAR%%/*} (longest suffix strip).
	// A single %% becomes % and breaks ECR registry host to ".../naoki-stage".
	buildspec := fmt.Sprintf(`version: 0.2
phases:
  pre_build:
    commands:
      - aws ecr get-login-password --region "$AWS_DEFAULT_REGION" | docker login --username AWS --password-stdin "${REPOSITORY_URL%%%%/*}"
      - echo %s | base64 -d > Dockerfile
  build:
    commands:
      - docker build --platform linux/amd64 -t "$REPOSITORY_URL:$PENDING_TAG" .
  post_build:
    commands:
      - docker push "$REPOSITORY_URL:$PENDING_TAG"
`, base64.StdEncoding.EncodeToString([]byte(dockerfile)))
	if err := b.run(ctx, buildspec, map[string]string{
		"REPOSITORY_URL": b.cfg.RepositoryURL,
		"PENDING_TAG":    pendingTag,
	}); err != nil {
		return "", fmt.Errorf("codebuild build: %w", err)
	}
	digest, err := b.digestForTag(ctx, pendingTag)
	if err != nil {
		return "", err
	}
	b.mu.Lock()
	b.pending[string(digest)] = pendingBuild{
		fingerprint: fingerprint,
		imageRef:    b.cfg.RepositoryURL + "@" + string(digest),
		workdir:     img.Workdir,
	}
	b.mu.Unlock()
	return digest, nil
}

func (b *Builder) Verify(ctx context.Context, digest output.Digest, script naokifile.Script) error {
	b.mu.Lock()
	pending, ok := b.pending[string(digest)]
	b.mu.Unlock()
	if !ok {
		return errors.New("codebuild verify: no pending build for digest")
	}
	runs := naokifile.RunsSequential(script)
	if len(runs) == 0 {
		return nil
	}
	workdir := strings.TrimSpace(pending.workdir)
	workdirFlag := ""
	if workdir != "" {
		workdirFlag = " -w " + shellQuote(workdir)
	}
	var verifyScript strings.Builder
	verifyScript.WriteString("set -e\n")
	for _, command := range runs {
		fmt.Fprintf(&verifyScript, "docker run --rm%s --entrypoint /bin/sh %s -lc %s\n",
			workdirFlag, shellQuote(pending.imageRef), shellQuote(command))
	}
	buildspec := fmt.Sprintf(`version: 0.2
phases:
  pre_build:
    commands:
      - aws ecr get-login-password --region "$AWS_DEFAULT_REGION" | docker login --username AWS --password-stdin "${REPOSITORY_URL%%%%/*}"
      - docker pull "$IMAGE_REF"
      - echo %s | base64 -d > /tmp/verify.sh
  build:
    commands:
      - /bin/sh /tmp/verify.sh
`, base64.StdEncoding.EncodeToString([]byte(verifyScript.String())))
	if err := b.run(ctx, buildspec, map[string]string{
		"REPOSITORY_URL": b.cfg.RepositoryURL,
		"IMAGE_REF":      pending.imageRef,
	}); err != nil {
		return fmt.Errorf("codebuild verify: %w", err)
	}
	return nil
}

func (b *Builder) Publish(ctx context.Context, digest output.Digest, fingerprint, alias string) (string, error) {
	tag, err := fingerprintTag(fingerprint)
	if err != nil {
		return "", err
	}
	b.mu.Lock()
	pending, ok := b.pending[string(digest)]
	b.mu.Unlock()
	if !ok || pending.fingerprint != fingerprint {
		return "", errors.New("codebuild publish: no matching pending build")
	}
	get, err := b.ecr.BatchGetImage(ctx, &ecr.BatchGetImageInput{
		RepositoryName: aws.String(b.repository),
		ImageIds:       []ecrtypes.ImageIdentifier{{ImageDigest: aws.String(string(digest))}},
		AcceptedMediaTypes: []string{
			"application/vnd.docker.distribution.manifest.v2+json",
			"application/vnd.oci.image.manifest.v1+json",
		},
	})
	if err != nil || len(get.Images) == 0 || get.Images[0].ImageManifest == nil {
		return "", fmt.Errorf("%w: codebuild get manifest: %v", output.ErrInfrastructure, err)
	}
	tags := []string{tag}
	if clean := sanitizeTag(alias); clean != "" && clean != tag {
		tags = append(tags, clean)
	}
	for _, imageTag := range tags {
		_, err = b.ecr.PutImage(ctx, &ecr.PutImageInput{
			RepositoryName: aws.String(b.repository),
			ImageTag:       aws.String(imageTag),
			ImageManifest:  get.Images[0].ImageManifest,
		})
		if err != nil {
			return "", fmt.Errorf("%w: codebuild publish tag %s: %v", output.ErrInfrastructure, imageTag, err)
		}
	}
	b.mu.Lock()
	delete(b.pending, string(digest))
	b.mu.Unlock()
	return b.cfg.RepositoryURL + "@" + string(digest), nil
}

func (b *Builder) run(parent context.Context, buildspec string, environment map[string]string) error {
	ctx, cancel := context.WithTimeout(parent, b.cfg.OperationLimit)
	defer cancel()
	overrides := make([]types.EnvironmentVariable, 0, len(environment))
	for name, value := range environment {
		overrides = append(overrides, types.EnvironmentVariable{Name: aws.String(name), Value: aws.String(value), Type: types.EnvironmentVariableTypePlaintext})
	}
	sort.Slice(overrides, func(i, j int) bool { return *overrides[i].Name < *overrides[j].Name })
	start, err := b.codebuild.StartBuild(ctx, &awscodebuild.StartBuildInput{
		ProjectName:                  aws.String(b.cfg.ProjectName),
		BuildspecOverride:            aws.String(buildspec),
		EnvironmentVariablesOverride: overrides,
	})
	if err != nil {
		return fmt.Errorf("%w: start: %v", output.ErrInfrastructure, err)
	}
	if start.Build == nil || start.Build.Id == nil {
		return fmt.Errorf("%w: start returned no build id", output.ErrInfrastructure)
	}
	id := *start.Build.Id
	ticker := time.NewTicker(b.cfg.PollInterval)
	defer ticker.Stop()
	for {
		status, detail, err := b.buildStatus(ctx, id)
		if err != nil {
			return err
		}
		switch status {
		case types.StatusTypeSucceeded:
			return nil
		case types.StatusTypeFailed, types.StatusTypeFault, types.StatusTypeStopped, types.StatusTypeTimedOut:
			return fmt.Errorf("build %s: %s", status, detail)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

func (b *Builder) buildStatus(ctx context.Context, id string) (types.StatusType, string, error) {
	result, err := b.codebuild.BatchGetBuilds(ctx, &awscodebuild.BatchGetBuildsInput{Ids: []string{id}})
	if err != nil || len(result.Builds) == 0 {
		return "", "", fmt.Errorf("%w: poll build: %v", output.ErrInfrastructure, err)
	}
	build := result.Builds[0]
	detail := ""
	for _, phase := range build.Phases {
		if phase.PhaseStatus == types.StatusTypeFailed && len(phase.Contexts) > 0 && phase.Contexts[0].Message != nil {
			detail = *phase.Contexts[0].Message
		}
	}
	return build.BuildStatus, detail, nil
}

func (b *Builder) digestForTag(ctx context.Context, tag string) (output.Digest, error) {
	result, err := b.ecr.DescribeImages(ctx, &ecr.DescribeImagesInput{
		RepositoryName: aws.String(b.repository),
		ImageIds:       []ecrtypes.ImageIdentifier{{ImageTag: aws.String(tag)}},
	})
	if err != nil || len(result.ImageDetails) == 0 || result.ImageDetails[0].ImageDigest == nil {
		return "", fmt.Errorf("%w: codebuild describe pushed image: %v", output.ErrInfrastructure, err)
	}
	return output.Digest(*result.ImageDetails[0].ImageDigest), nil
}

func sanitizeTag(value string) string {
	value = strings.TrimSpace(value)
	var out strings.Builder
	for _, r := range value {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || strings.ContainsRune("_.-", r) {
			out.WriteRune(r)
		}
	}
	if out.Len() > 128 {
		return out.String()[:128]
	}
	return out.String()
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'"
}
