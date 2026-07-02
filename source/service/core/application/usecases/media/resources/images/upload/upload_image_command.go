package upload

import (
	"io"

	"naokiagents/service/core/application/interfaces"
)

type Command struct {
	interfaces.UseCaseBaseCommand
	OwnerKind   string
	OwnerID     string
	ContentType string
	Size        int64
	Data        io.Reader
	Checksum    string
	UploadedBy  string
}
