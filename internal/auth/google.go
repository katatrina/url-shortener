package auth

import (
	"context"
	"errors"

	"github.com/katatrina/url-shortener/internal/googleauth"
	"github.com/katatrina/url-shortener/internal/user"
)

type GoogleClient interface {
	AuthURL(state, nonce, pkceVerifier string) string
	Exchange(ctx context.Context, code, nonce, pkceVerifier string) (googleauth.Identity, error)
}

// LoginWithGoogle starts a session for the account behind a Google identity,
// linking or creating that account on the first login.
func (s *Service) LoginWithGoogle(ctx context.Context, googleIdentity googleauth.Identity) (*AuthResult, error) {
	u, err := s.findOrCreateGoogleUser(ctx, googleIdentity)
	if err != nil {
		return nil, err
	}

	token, sess, err := s.sessionSvc.Create(ctx, u.ID)
	if err != nil {
		return nil, err
	}

	return newAuthResult(u, token, sess), nil
}

func (s *Service) findOrCreateGoogleUser(ctx context.Context, googleIdentity googleauth.Identity) (*user.User, error) {
	identity := user.Identity{Provider: user.IdentityProviderGoogle, Subject: googleIdentity.Subject}

	u, err := s.userSvc.GetUserByIdentity(ctx, identity)
	if err == nil {
		return u, nil
	}
	if !errors.Is(err, user.ErrUserNotFound) {
		return nil, err
	}

	if !googleIdentity.EmailVerified {
		return nil, ErrGoogleEmailUnverified
	}

	u, err = s.userSvc.GetUserByEmail(ctx, googleIdentity.Email)
	if errors.Is(err, user.ErrUserNotFound) {
		return s.userSvc.CreateUserWithIdentity(ctx, user.CreateUserWithIdentityParams{
			Email:    googleIdentity.Email,
			FullName: googleIdentity.Name,
			Identity: identity,
		})
	}
	if err != nil {
		return nil, err
	}

	// Every account's email was verified at signup, so a matching email that
	// Google manages belongs to the same person.
	if !googleIdentity.OwnsEmail() {
		return nil, ErrGoogleEmailTaken
	}
	err = s.userSvc.LinkIdentity(ctx, u.ID, identity)
	if errors.Is(err, user.ErrProviderAlreadyLinked) {
		// The address was given to someone else, who has another Google account.
		return nil, ErrGoogleEmailTaken
	}
	if err != nil {
		return nil, err
	}

	return u, nil
}
