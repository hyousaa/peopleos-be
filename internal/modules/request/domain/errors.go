package domain

import "errors"

var (
	ErrInstanceNotFound   = errors.New("request not found")
	ErrTaskNotFound       = errors.New("approval task not found")
	ErrNotApprover        = errors.New("not the active approver")
	ErrTaskDecided        = errors.New("approval task already decided")
	ErrTerminal           = errors.New("request already in a terminal state")
	ErrRequesterInactive  = errors.New("requester is not an active employee")
	ErrRequesterMissing   = errors.New("requester has no employee record")
	ErrPayloadInvalid     = errors.New("request payload is invalid")
	ErrApproverUnresolved = errors.New("approver rule does not resolve")
	ErrSelfApproval       = errors.New("self-approval is not allowed")
	ErrDefinitionUnusable = errors.New("workflow definition has no active version")
	ErrReasonRequired     = errors.New("rejection reason is required")
	ErrForbidden          = errors.New("request is outside your scope")
)
