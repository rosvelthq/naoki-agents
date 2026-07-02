package setentityimage

import (
	"io"

	"naokiagents/service/core/application/interfaces"
)

type Command struct {
	interfaces.UseCaseBaseCommand
	Kind        string
	OwnerID     string
	ContentType string
	Size        int64
	Data        io.Reader
	UploadedBy  string
}
