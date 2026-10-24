package ecs

import "context"

// Resolve returns the current manifest reference for the fingerprint tag.
func (b *Builder) Resolve(ctx context.Context, fingerprint string) (string, bool, error) {
	digest, ref, found, err := b.Exists(ctx, fingerprint)
	if found && ref == "" {
		ref = string(digest)
	}
	return ref, found, err
}
