package httpadapter

import (
	"github.com/google/uuid"

	"github.com/hyousaa/peopleos-be/internal/modules/workflow/domain"
)

type StepRequest struct {
	ApproverRule string `json:"approver_rule" binding:"required"`
}

type ConfigureRequest struct {
	Name  string        `json:"name" binding:"required"`
	Steps []StepRequest `json:"steps" binding:"required"`
}

type StepDTO struct {
	StepOrder    int    `json:"step_order"`
	ApproverRule string `json:"approver_rule"`
}

type VersionDTO struct {
	ID       uuid.UUID `json:"id"`
	Version  int       `json:"version"`
	IsActive bool      `json:"is_active"`
	Steps    []StepDTO `json:"steps"`
}

type DefinitionDTO struct {
	ID       uuid.UUID    `json:"id"`
	Name     string       `json:"name"`
	Versions []VersionDTO `json:"versions"`
}

type DefinitionListResponse struct {
	Data []DefinitionDTO `json:"data"`
}

func versionDTO(version domain.Version) VersionDTO {
	steps := make([]StepDTO, 0, len(version.Steps))
	for _, step := range version.Steps {
		steps = append(steps, StepDTO{StepOrder: step.Order, ApproverRule: step.Rule})
	}
	return VersionDTO{ID: version.ID, Version: version.Number, IsActive: version.IsActive, Steps: steps}
}

func definitionDTO(definition domain.Definition) DefinitionDTO {
	versions := make([]VersionDTO, 0, len(definition.Versions))
	for _, version := range definition.Versions {
		versions = append(versions, versionDTO(version))
	}
	return DefinitionDTO{ID: definition.ID, Name: definition.Name, Versions: versions}
}
