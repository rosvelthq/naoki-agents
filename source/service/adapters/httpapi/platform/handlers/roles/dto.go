package roles

import (
	listorganizationroles "naokiagents/service/core/application/usecases/organizations/resources/roles/list"
	listprojectroles "naokiagents/service/core/application/usecases/projects/resources/roles/list"
	"naokiagents/service/core/domain/organization"
	"naokiagents/service/core/domain/project"
)

type PermissionDTO struct {
	ID          string `json:"id"`
	Resource    string `json:"resource"`
	Action      string `json:"action"`
	Description string `json:"description"`
}

type OrgRoleDTO struct {
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Permissions []PermissionDTO `json:"permissions"`
}

type ProjectRoleDTO struct {
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Permissions []PermissionDTO `json:"permissions"`
}

type ListOrgRolesResponse struct {
	Roles []OrgRoleDTO `json:"roles"`
}

type ListProjectRolesResponse struct {
	Roles []ProjectRoleDTO `json:"roles"`
}

func toPermissionDTOs(perms []organization.Permission) []PermissionDTO {
	out := make([]PermissionDTO, 0, len(perms))
	for _, p := range perms {
		out = append(out, PermissionDTO{
			ID:          p.ID,
			Resource:    p.Resource,
			Action:      p.Action,
			Description: p.Description,
		})
	}
	return out
}

func toProjectPermissionDTOs(perms []project.Permission) []PermissionDTO {
	out := make([]PermissionDTO, 0, len(perms))
	for _, p := range perms {
		out = append(out, PermissionDTO{
			ID:          p.ID,
			Resource:    p.Resource,
			Action:      p.Action,
			Description: p.Description,
		})
	}
	return out
}

func toOrgRoleDTOs(items []listorganizationroles.RoleWithPermissions) []OrgRoleDTO {
	out := make([]OrgRoleDTO, 0, len(items))
	for _, rwp := range items {
		out = append(out, OrgRoleDTO{
			ID:          rwp.Role.ID,
			Name:        rwp.Role.Name,
			Description: rwp.Role.Description,
			Permissions: toPermissionDTOs(rwp.Permissions),
		})
	}
	return out
}

func toProjectRoleDTOs(items []listprojectroles.RoleWithPermissions) []ProjectRoleDTO {
	out := make([]ProjectRoleDTO, 0, len(items))
	for _, rwp := range items {
		out = append(out, ProjectRoleDTO{
			ID:          rwp.Role.ID,
			Name:        rwp.Role.Name,
			Description: rwp.Role.Description,
			Permissions: toProjectPermissionDTOs(rwp.Permissions),
		})
	}
	return out
}
