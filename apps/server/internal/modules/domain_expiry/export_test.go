package domain_expiry

import (
	"time"

	"peekaping/internal/modules/events"
)

// SetClock and SetEventBus replace what the service is built with
func (s *ServiceImpl) SetClock(now func() time.Time)   { s.now = now }
func (s *ServiceImpl) SetEventBus(bus events.EventBus) { s.eventBus = bus }

// ErrorOf is the error of a lookup that ends with the reason
func ErrorOf(reason Reason) error {
	return map[Reason]error{ReasonUnsupported: errUnsupported, ReasonNotFound: errNotFound, ReasonNoDate: errNoDate}[reason]
}
