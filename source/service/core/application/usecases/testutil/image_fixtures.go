package testutil

// Minimal byte fixtures whose leading bytes carry a valid JPEG/PNG/WebP
// signature, enough to satisfy storageobject.ValidateImageBytes on upload
// paths. They are not full images — only the magic prefix is meaningful.
var (
	// JPEGBytes begins with the SOI + APP0 marker (FF D8 FF E0).
	JPEGBytes = []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10, 'J', 'F', 'I', 'F'}
	// PNGBytes begins with the 8-byte PNG signature.
	PNGBytes = []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A, 0x00, 0x00, 0x00, 0x0D}
	// WebPBytes is a RIFF container tagged WEBP: "RIFF" <size> "WEBP".
	WebPBytes = []byte{'R', 'I', 'F', 'F', 0x1A, 0x00, 0x00, 0x00, 'W', 'E', 'B', 'P'}
)
