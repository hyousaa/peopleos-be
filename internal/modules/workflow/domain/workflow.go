package domain

import "github.com/google/uuid"

type Definition struct {
	ID       uuid.UUID
	TenantID uuid.UUID
	Name     string
	Versions []Version
}

type Version struct {
	ID           uuid.UUID
	TenantID     uuid.UUID
	DefinitionID uuid.UUID
	Number       int
	IsActive     bool
	Steps        []Step
}

type Step struct {
	ID       uuid.UUID
	Order    int
	Rule     string
	RuleKind string
}
