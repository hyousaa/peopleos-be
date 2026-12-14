package domain

import "errors"

var (
	ErrDefinitionNotFound = errors.New("workflow definition not found")
	ErrVersionNotFound    = errors.New("workflow version not found")
	ErrNoSteps            = errors.New("workflow version needs at least one step")
	ErrRuleInvalid        = errors.New("approver rule is malformed")
	ErrRuleUnresolvable   = errors.New("approver rule does not resolve in this tenant")
	ErrInvalidName        = errors.New("invalid workflow name")
)
