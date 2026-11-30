package domain

import (
	"errors"
	"strings"
)

var (
	ErrNameRequired = errors.New("name is required")
	ErrInvalidAge   = errors.New("age must be greater than zero")
)

type User struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Age  int    `json:"age"`
}

type CreateUser struct {
	Name string `json:"name"`
	Age  int    `json:"age"`
}

func (u CreateUser) Validate() error {
	if strings.TrimSpace(u.Name) == "" {
		return ErrNameRequired
	}
	if u.Age <= 0 {
		return ErrInvalidAge
	}

	return nil
}
