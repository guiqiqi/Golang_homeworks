package service

import (
	"context"

	"github.com/intamyuto/http-service/internal/domain"
)

type UserService interface {
	Get(context.Context) ([]domain.User, error)
	GetById(context.Context, string) (domain.User, error)
	Create(context.Context, string, domain.CreateUser) (domain.User, error)
	Update(context.Context, string, domain.User) error
	Delete(context.Context, string) error
}
