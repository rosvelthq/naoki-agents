package commentpin

import "errors"

var (
	ErrTicketIDRequired = errors.New("comment pin: ticket id is required")
	ErrPinIDRequired    = errors.New("comment pin: pin id is required")
	ErrRouteRequired    = errors.New("comment pin: route is required")
	ErrSelectorRequired = errors.New("comment pin: selector is required")
	ErrTextRequired     = errors.New("comment pin: message text is required")
	ErrPinNotFound      = errors.New("comment pin: not found")
)
