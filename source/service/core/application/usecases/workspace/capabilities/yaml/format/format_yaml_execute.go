package format

import (
	"context"
	"fmt"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if len(cmd.Records) == 0 {
		return Response{}, fmt.Errorf("format yaml: at least one record is required")
	}

	formatted := make([]string, len(cmd.Records))
	for i, text := range cmd.Records {
		out, err := u.format(ctx, text)
		if err != nil {
			return Response{}, fmt.Errorf("record[%d]: %w", i, err)
		}
		formatted[i] = out
	}
	return Response{Formatted: formatted}, nil
}

// format tries NAOKIFILE first. The two grammars are disjoint at the top level
// (a NAOKIFILE is a mapping with known keys, an NSCRIPT is a sequence of
// actions), and the NAOKIFILE parser rejects unknown top-level keys rather than
// dropping them. So a success here is a real NAOKIFILE, and the fallback only
// ever sees documents that could not be one.
func (u *UseCase) format(ctx context.Context, text string) (string, error) {
	if out, err := u.formatNaokifile(ctx, text); err == nil {
		return out, nil
	}
	out, err := u.formatScript(text)
	if err != nil {
		return "", fmt.Errorf("parses as neither NAOKIFILE nor NSCRIPT: %w", err)
	}
	return out, nil
}

// formatNaokifile round-trips through Marshal, not ParseResult.NormalizedBytes.
//
// The two are different products: NormalizedBytes is the ingestion form the blob
// pipeline hashes, and it is free to drop fields it has already resolved.
// Marshal is the canonicalization form — every declared field, uniform quoting.
// Formatting a file the user is going to keep must never lose a line, so it is
// Marshal that belongs here.
func (u *UseCase) formatNaokifile(ctx context.Context, text string) (string, error) {
	res, err := u.parser.Parse(ctx, []byte(text))
	if err != nil {
		return "", err
	}
	out, err := u.parser.Marshal(res.Naokifile)
	if err != nil {
		return "", err
	}
	return string(out), nil
}

func (u *UseCase) formatScript(text string) (string, error) {
	script, err := u.codec.ParseScript([]byte(text), "script")
	if err != nil {
		return "", err
	}
	out, err := u.codec.MarshalScript(script)
	if err != nil {
		return "", err
	}
	return string(out), nil
}
