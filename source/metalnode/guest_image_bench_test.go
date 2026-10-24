package main

import (
	stdgzip "compress/gzip"
	"crypto/sha256"
	"io"
	"math/rand/v2"
	"testing"

	fastgzip "github.com/klauspost/compress/gzip"
)

type tarLikeStream struct {
	block     []byte
	offset    int
	remaining int64
}

func (s *tarLikeStream) Read(p []byte) (int, error) {
	if s.remaining == 0 {
		return 0, io.EOF
	}
	n := min(len(p), len(s.block)-s.offset, int(s.remaining))
	copy(p, s.block[s.offset:s.offset+n])
	s.offset = (s.offset + n) % len(s.block)
	s.remaining -= int64(n)
	return n, nil
}

// Compare the old and new streaming pipelines, including both SHA256 hashes.
// One 1 MiB block repeats 200 times: tar-like headers/padding/text and 25%
// deterministic binary payload. No 200 MiB allocation or disk cache effects.
func BenchmarkGuestExportCompression200MB(b *testing.B) {
	block := make([]byte, 1<<20)
	rng := rand.New(rand.NewPCG(1, 2))
	text := []byte("usr/lib/example/file 0000755 0000000 0000000 ustar\x00 source text data\n")
	for i := range block {
		switch {
		case i%4096 < 512:
			block[i] = text[i%len(text)]
		case i%4096 < 1536:
			block[i] = byte(rng.Uint32())
		case i%4096 < 3584:
			block[i] = text[i%len(text)]
		}
	}
	const size = 200 << 20
	for _, name := range []string{"stdlib-before", "klauspost-buffered-after", "pgzip-buffered-after"} {
		b.Run(name, func(b *testing.B) {
			b.SetBytes(size)
			b.ReportAllocs()
			for b.Loop() {
				raw, compressed := sha256.New(), sha256.New()
				out := io.MultiWriter(io.Discard, compressed)
				var zw io.WriteCloser
				var err error
				switch name {
				case "pgzip-buffered-after":
					zw, err = newGuestExportGzip(out)
				case "klauspost-buffered-after":
					zw, err = fastgzip.NewWriterLevel(out, fastgzip.BestSpeed)
				default:
					zw, err = stdgzip.NewWriterLevel(out, stdgzip.BestSpeed)
				}
				if err != nil {
					b.Fatal(err)
				}
				stream := &tarLikeStream{block: block, remaining: size}
				var n int64
				if name != "stdlib-before" {
					n, err = copyGuestExport(io.MultiWriter(zw, raw), io.LimitReader(stream, size+1))
				} else {
					n, err = io.Copy(io.MultiWriter(zw, raw), io.LimitReader(stream, size+1))
				}
				if err != nil || n != size {
					b.Fatal(n, err)
				}
				if err := zw.Close(); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
