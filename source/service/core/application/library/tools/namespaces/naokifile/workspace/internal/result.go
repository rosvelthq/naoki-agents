package internal

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"

	"naokiagents/service/core/domain/naokifile"
)

const (
	CodeSuccess  = "SUCCESS"
	CodeInvalid  = "INVALID"
	CodeBlocked  = "OPERATION_UNAVAILABLE"
)

type Result struct {
	Code             string `json:"code"`
	Phase            string `json:"phase"`
	Message          string `json:"message"`
	DocumentHash     string `json:"document_hash,omitempty"`
	ImageFingerprint string `json:"image_fingerprint,omitempty"`
	Retryable        bool   `json:"retryable"`
}

func DocumentHash(normalized []byte) string {
	if len(normalized) == 0 {
		return ""
	}
	sum := sha256.Sum256(normalized)
	return hex.EncodeToString(sum[:])
}

func EncodeResult(r Result) string {
	b, _ := json.Marshal(r)
	return string(b)
}

func SuccessHash(normalized []byte, nf naokifile.Naokifile) Result {
	return Result{
		Code:             CodeSuccess,
		Phase:            "VALIDATE",
		Message:          "NAOKIFILE is valid",
		DocumentHash:     DocumentHash(normalized),
		ImageFingerprint: naokifile.Fingerprint(nf),
	}
}

func Invalid(message string) Result {
	return Result{Code: CodeInvalid, Phase: "VALIDATE", Message: message}
}

func Blocked(message string) Result {
	return Result{Code: CodeBlocked, Phase: "VALIDATE", Message: message, Retryable: false}
}
