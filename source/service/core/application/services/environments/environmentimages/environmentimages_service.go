// Package environmentimages resolves preview images and requests expired-image rebuilds.
package environmentimages

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type service struct {
	builder  output.ImageBuilder
	builds   output.RepoImageBuildRepository
	queue    output.JobQueue
	dispatch interfaces.JobDispatchService
}

var _ interfaces.EnvironmentImagesService = (*service)(nil)

func NewService(builder output.ImageBuilder, builds output.RepoImageBuildRepository, queue output.JobQueue, dispatch interfaces.JobDispatchService) interfaces.EnvironmentImagesService {
	if builder == nil || builds == nil || queue == nil || dispatch == nil {
		panic("environmentimages: builder, builds, queue and dispatch are required")
	}
	return &service{builder: builder, builds: builds, queue: queue, dispatch: dispatch}
}
