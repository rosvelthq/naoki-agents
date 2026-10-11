package validate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"naokiagents/service/core/domain/naokifile"
)

func (u *UseCase) Execute(ctx context.Context, c Command) (Response, error) {
	p, err := u.parser.Parse(ctx, c.Content)
	if err != nil {
		return Response{Valid: false}, nil
	}
	if err := naokifile.Validate(p.Naokifile); err != nil {
		return Response{Valid: false}, nil
	}
	n := p.NormalizedBytes
	if len(n) == 0 {
		n = c.Content
	}
	h := sha256.Sum256(n)
	return Response{Valid: true, NormalizedContent: n, DocumentHash: hex.EncodeToString(h[:]), ImageFingerprint: naokifile.Fingerprint(p.Naokifile)}, nil
}
