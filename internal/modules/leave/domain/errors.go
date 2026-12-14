package domain

import "errors"

var (
	ErrTypeNotFound          = errors.New("leave type not found")
	ErrInvalidDates          = errors.New("start date must not be after end date")
	ErrNonWorkingRange       = errors.New("range contains no working days")
	ErrInsufficientBalance   = errors.New("insufficient leave balance")
	ErrOverlap               = errors.New("dates overlap an approved leave")
	ErrWorkflowNotConfigured = errors.New("no active Leave workflow")
	ErrRequesterInactive     = errors.New("requester is not an active employee")
	ErrRequesterMissing      = errors.New("requester has no employee record")
	ErrNotRequester          = errors.New("only the requester may cancel")
	ErrTerminal              = errors.New("leave request is already terminal")
	ErrBalanceMissing        = errors.New("leave balance is missing")
	ErrInstanceNotFound      = errors.New("leave request not found")
	ErrTypeExists            = errors.New("leave type exists")
	ErrTypeInUse             = errors.New("leave type is referenced by a balance")
	ErrInvalidType           = errors.New("leave type fields are invalid")
)
