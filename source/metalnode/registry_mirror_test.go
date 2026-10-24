package main

import (
	"testing"

	"github.com/google/go-containerregistry/pkg/name"
)

func TestDockerHubMirrorRef(t *testing.T) {
	const mirror = "123456789012.dkr.ecr.us-east-1.amazonaws.com/ecr-public"
	digest := "sha256:" + "d9e853e87e55526f6b2917df91a2115c36dd7c696a35be12163d44e6e2a4b6bc"
	for _, tc := range []struct{ env, ref, want string }{
		{mirror, "alpine:3.20", mirror + "/docker/library/alpine:3.20"},
		{mirror + "/", "docker.io/library/node:22-alpine", mirror + "/docker/library/node:22-alpine"},
		{mirror, "alpine@" + digest, mirror + "/docker/library/alpine@" + digest},
		{mirror, "bitnami/redis:7", ""},
		{mirror, "ghcr.io/org/app:1", ""},
		{mirror, "123456789012.dkr.ecr.us-east-1.amazonaws.com/naoki-stage/environments:x", ""},
		{"", "alpine:3.20", ""},
	} {
		t.Setenv("NAOKI_OCI_DOCKERHUB_MIRROR", tc.env)
		ref, err := name.ParseReference(tc.ref)
		if err != nil {
			t.Fatal(err)
		}
		got, ok := dockerHubMirrorRef(ref)
		if tc.want == "" {
			if ok {
				t.Errorf("%s mirrored to %s, want upstream", tc.ref, got)
			}
			continue
		}
		if !ok || got.String() != tc.want {
			t.Errorf("%s -> %v %v, want %s", tc.ref, got, ok, tc.want)
		}
	}
}
