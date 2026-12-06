package user

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
)

type Service struct {
	userRepo *Repository
}

func NewService(userRepo *Repository) *Service {
	return &Service{userRepo: userRepo}
}

type CreateUserParams struct {
	Email        string
	PasswordHash string
}

func (s *Service) CreateUser(ctx context.Context, arg CreateUserParams) (*User, error) {
	id, _ := uuid.NewV7()

	user, err := s.userRepo.Insert(ctx, InsertUserCommand{
		ID:           id.String(),
		Email:        arg.Email,
		PasswordHash: arg.PasswordHash,
	})
	if err != nil {
		return nil, fmt.Errorf("insert user: %w", err)
	}

	return user, nil
}

func (s *Service) GetUserByEmail(ctx context.Context, email string) (*User, error) {
	user, err := s.userRepo.FindByEmail(ctx, strings.ToLower(email))
	if err != nil {
		return nil, fmt.Errorf("find user by email: %w", err)
	}

	return user, nil
}

func (s *Service) GetUserByID(ctx context.Context, id string) (*User, error) {
	user, err := s.userRepo.FindByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("find user by id: %w", err)
	}

	return user, nil
}
