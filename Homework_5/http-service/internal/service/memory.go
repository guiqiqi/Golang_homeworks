package service

import (
	"context"
	"errors"
	"sort"
	"sync"

	"github.com/intamyuto/http-service/internal/domain"
	"github.com/intamyuto/http-service/internal/uuid"
)

var ErrUserNotFound = errors.New("user not found")

type MemoryUserService struct {
	mu    sync.RWMutex
	users map[string]domain.User
}

func NewMemoryUserService() *MemoryUserService {
	return &MemoryUserService{
		users: make(map[string]domain.User),
	}
}

func (s *MemoryUserService) Get(ctx context.Context) ([]domain.User, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	users := make([]domain.User, 0, len(s.users))
	for _, user := range s.users {
		users = append(users, user)
	}
	sort.Slice(users, func(i, j int) bool {
		return users[i].ID < users[j].ID
	})

	return users, nil
}

func (s *MemoryUserService) GetById(ctx context.Context, id string) (domain.User, error) {
	if err := ctx.Err(); err != nil {
		return domain.User{}, err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	user, ok := s.users[id]
	if !ok {
		return domain.User{}, ErrUserNotFound
	}

	return user, nil
}

func (s *MemoryUserService) Create(ctx context.Context, id string, input domain.CreateUser) (domain.User, error) {
	if err := ctx.Err(); err != nil {
		return domain.User{}, err
	}
	if err := input.Validate(); err != nil {
		return domain.User{}, err
	}
	if id == "" {
		id = uuid.NewV7().String()
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.users[id]; exists {
		return domain.User{}, errors.New("user already exists")
	}

	user := domain.User{
		ID:   id,
		Name: input.Name,
		Age:  input.Age,
	}
	s.users[id] = user

	return user, nil
}

func (s *MemoryUserService) Update(ctx context.Context, id string, input domain.User) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := (domain.CreateUser{Name: input.Name, Age: input.Age}).Validate(); err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.users[id]; !exists {
		return ErrUserNotFound
	}

	s.users[id] = domain.User{
		ID:   id,
		Name: input.Name,
		Age:  input.Age,
	}

	return nil
}

func (s *MemoryUserService) Delete(ctx context.Context, id string) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.users[id]; !exists {
		return ErrUserNotFound
	}
	delete(s.users, id)

	return nil
}
