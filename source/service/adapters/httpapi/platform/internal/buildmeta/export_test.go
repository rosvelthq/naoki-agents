package buildmeta

// Test-only mutators (visible to buildmeta tests in this package only).

func setForTest(sealed string, status int) {
	metaSignature = sealed
	metaSignatureStatus = status
}

func resetForTest() {
	metaSignature = ""
	metaSignatureStatus = 404
}
