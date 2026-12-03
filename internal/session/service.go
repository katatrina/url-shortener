package session

import (
	"context"
	"fmt"
	"time"
)

type Service struct {
	sessionRepo *Repository
	ttl         time.Duration
}

func NewService(sessionRepo *Repository, ttl time.Duration) *Service {
	return &Service{
		sessionRepo: sessionRepo,
		ttl:         ttl,
	}
}

// Create starts a session for userID and returns the raw token for the cookie.
func (s *Service) Create(ctx context.Context, userID string) (token string, sess *Session, err error) {
	token = newToken()

	sess, err = s.sessionRepo.Insert(ctx, InsertSessionCommand{
		TokenHash: hashToken(token),
		UserID:    userID,
		ExpiresAt: time.Now().Add(s.ttl),
	})
	if err != nil {
		return "", nil, fmt.Errorf("insert session: %w", err)
	}

	return token, sess, nil
}

// Verify returns the owner's user ID, or ErrSessionNotFound.
func (s *Service) Verify(ctx context.Context, token string) (userID string, err error) {
	sess, err := s.sessionRepo.FindByTokenHash(ctx, hashToken(token))
	if err != nil {
		return "", fmt.Errorf("find session: %w", err)
	}

	if !sess.ExpiresAt.After(time.Now()) {
		return "", ErrSessionNotFound
	}

	return sess.UserID, nil
}

func (s *Service) Delete(ctx context.Context, token string) error {
	if err := s.sessionRepo.DeleteByTokenHash(ctx, hashToken(token)); err != nil {
		return fmt.Errorf("delete session: %w", err)
	}

	return nil
}
