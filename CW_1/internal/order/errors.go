package order

import (
	"errors"
	"fmt"
)

var (
	ErrOrderNotFound           = errors.New("order not found")
	ErrInvalidOrder            = errors.New("invalid order")
	ErrInvalidStatus           = errors.New("invalid status")
	ErrInvalidStatusTransition = errors.New("invalid status transition")
)

type ValidationError struct {
	Field   string
	Message string
}

func (validationError *ValidationError) Error() string {
	if validationError.Field == "" {
		return validationError.Message
	}

	return fmt.Sprintf("%s %s", validationError.Field, validationError.Message)
}

func (validationError *ValidationError) Unwrap() error {
	return ErrInvalidOrder
}
