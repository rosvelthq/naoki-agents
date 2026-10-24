package codebuild

import "context"

// Resolve returns the current manifest reference for the fingerprint tag.
func (b *Builder) Resolve(ctx context.Context, fingerprint string) (string, bool, error) {
	_, ref, found, err := b.Exists(ctx, fingerprint)
	return ref, found, err
}
