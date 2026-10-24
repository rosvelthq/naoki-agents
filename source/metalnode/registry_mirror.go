package main

import (
	"log"
	"os"
	"strings"

	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/remote"
)

// NAOKI_OCI_DOCKERHUB_MIRROR is an ECR pull-through cache prefix for ECR Public,
// for example <account>.dkr.ecr.us-east-1.amazonaws.com/ecr-public. Docker
// official images (library/*) are mirrored there with identical digests, so
// templates keyed by digest stay valid; the node pulls them with its ECR login
// instead of anonymously from Docker Hub. The cache refreshes tags at most once
// a day, so a moved base tag can lag upstream by up to 24 h.
func dockerHubMirrorRef(ref name.Reference) (name.Reference, bool) {
	mirror := strings.TrimSuffix(strings.TrimSpace(os.Getenv("NAOKI_OCI_DOCKERHUB_MIRROR")), "/")
	repo := ref.Context()
	if mirror == "" || repo.RegistryStr() != name.DefaultRegistry || !strings.HasPrefix(repo.RepositoryStr(), "library/") {
		return nil, false
	}
	target := mirror + "/docker/" + repo.RepositoryStr()
	switch r := ref.(type) {
	case name.Digest:
		target += "@" + r.DigestStr()
	case name.Tag:
		target += ":" + r.TagStr()
	default:
		return nil, false
	}
	mirrored, err := name.ParseReference(target)
	if err != nil {
		return nil, false
	}
	return mirrored, true
}

// remoteImage pulls through the Docker Hub mirror when one applies and falls
// back to the original reference if the mirror fails.
func remoteImage(ref name.Reference, options ...remote.Option) (v1.Image, error) {
	if mirrored, ok := dockerHubMirrorRef(ref); ok {
		image, err := remote.Image(mirrored, options...)
		if err == nil {
			return image, nil
		}
		log.Printf("docker hub mirror %s failed, pulling %s upstream: %v", mirrored, ref, err)
	}
	return remote.Image(ref, options...)
}
