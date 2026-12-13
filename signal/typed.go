package signal

import (
	"errors"
	"fmt"
)

// Typed payload accessors never panic and are safe on a nil receiver, which
// Group.First returns for an empty group.

// As returns the payload as T, or an error when it is missing or of another
// type, since a component cannot know that upstream changed its payload type.
func (s *Signal) As[T any]() (T, error) {
	var zero T
	if s == nil {
		return zero, errors.New("signal is nil")
	}

	payload := s.Payload()
	typed, ok := payload.(T)
	if !ok {
		return zero, fmt.Errorf("signal payload is %T, not %T", payload, zero)
	}
	return typed, nil
}

// PayloadOrDefault returns the payload as T, or the default if it is missing or
// of another type. It substitutes silently, so prefer As unless the default is
// the right answer for a wrong type. T is inferred from defaultValue: an untyped
// 0 means int, so use Float64OrDefault for a float64 payload.
func (s *Signal) PayloadOrDefault[T any](defaultValue T) T {
	if s == nil {
		return defaultValue
	}

	value, ok := s.Payload().(T)
	if !ok {
		return defaultValue
	}
	return value
}

// Float64OrDefault returns the payload as a float64, or the default. The one
// per-type shorthand: s.PayloadOrDefault(0) infers int and would miss a float64.
func (s *Signal) Float64OrDefault(defaultValue float64) float64 {
	return s.PayloadOrDefault(defaultValue)
}

// AsGroup returns the payload as a group, for a signal carrying other signals.
func (s *Signal) AsGroup() (*Group, error) { return s.As[*Group]() }

// AsNumber reports the payload as a float64 when it carries float64, float32,
// int, int64 or uint64, or a bool as 1 and 0. Narrower integers are not
// covered: widen them at the source.
func (s *Signal) AsNumber() (float64, bool) {
	if s == nil {
		return 0, false
	}

	switch v := s.Payload().(type) {
	case float64:
		return v, true
	case float32:
		return float64(v), true
	case int:
		return float64(v), true
	case int64:
		return float64(v), true
	case uint64:
		return float64(v), true
	case bool:
		if v {
			return 1, true
		}
		return 0, true
	default:
		return 0, false
	}
}
