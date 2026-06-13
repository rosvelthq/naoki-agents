package projectmembers

import (
	addprojectmember "naokiagents/service/core/application/usecases/projects/resources/members/add"
	listprojectmembers "naokiagents/service/core/application/usecases/projects/resources/members/list"
	removeprojectmember "naokiagents/service/core/application/usecases/projects/resources/members/remove"
	updateprojectmember "naokiagents/service/core/application/usecases/projects/resources/members/update"
)

type Handler struct {
	listPM   *listprojectmembers.UseCase
	addPM    *addprojectmember.UseCase
	updatePM *updateprojectmember.UseCase
	removePM *removeprojectmember.UseCase
}

func NewHandler(
	listPM *listprojectmembers.UseCase,
	addPM *addprojectmember.UseCase,
	updatePM *updateprojectmember.UseCase,
	removePM *removeprojectmember.UseCase,
) *Handler {
	return &Handler{
		listPM:   listPM,
		addPM:    addPM,
		updatePM: updatePM,
		removePM: removePM,
	}
}
