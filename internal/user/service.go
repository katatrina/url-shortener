package user

import (
	"context"
	"fmt"

	"github.com/google/uuid"
)

type Service struct {
	userRepo *Repository
}

func NewService(userRepo *Repository) *Service {
	return &Service{userRepo}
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

type CreateUserWithIdentityParams struct {
	Email    string
	FullName string
	Identity Identity
}

func (s *Service) CreateUserWithIdentity(ctx context.Context, arg CreateUserWithIdentityParams) (*User, error) {
	id, _ := uuid.NewV7()

	user, err := s.userRepo.InsertWithIdentity(ctx, InsertUserWithIdentityCommand{
		ID:       id.String(),
		Email:    arg.Email,
		FullName: arg.FullName,
		Identity: arg.Identity,
	})
	if err != nil {
		return nil, fmt.Errorf("insert user with identity: %w", err)
	}

	return user, nil
}

func (s *Service) LinkIdentity(ctx context.Context, userID string, identity Identity) error {
	if err := s.userRepo.InsertIdentity(ctx, userID, identity); err != nil {
		return fmt.Errorf("insert identity: %w", err)
	}

	return nil
}

func (s *Service) GetUserByIdentity(ctx context.Context, identity Identity) (*User, error) {
	user, err := s.userRepo.FindByIdentity(ctx, identity)
	if err != nil {
		return nil, fmt.Errorf("find user by identity: %w", err)
	}

	return user, nil
}

func (s *Service) GetUserByEmail(ctx context.Context, email string) (*User, error) {
	user, err := s.userRepo.FindByEmail(ctx, email)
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
