package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/qu0ta/BookChain/internal/users"
)

type UserRepository interface {
	UpsertTelegramUser(ctx context.Context, telegramID int64, username *string, firstName string, lastName *string) (*users.User, error)
}
type LoginResult struct {
	User        *users.User
	AccessToken string
	ExpiresIn   int64
}

const tokenExpiration = 86400

type Service struct {
	validator InitDataValidator
	users     UserRepository
	sessions  SessionIssuer
}

type InitDataValidator interface {
	Validate(initData string) (*TelegramUser, error)
}

func NewService(validator InitDataValidator, users UserRepository, sessions SessionIssuer) *Service {
	return &Service{
		validator: validator,
		users:     users,
		sessions:  sessions,
	}
}

func nullableString(s string) *string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	return &s
}

func (s *Service) Authenticate(ctx context.Context, initData string) (*users.User, error) {
	telegramUser, err := s.validator.Validate(initData)
	if err != nil {
		return nil, fmt.Errorf("validate telegram initData: %w", err)
	}

	username := nullableString(telegramUser.Username)
	lastName := nullableString(telegramUser.LastName)

	user, err := s.users.UpsertTelegramUser(ctx, telegramUser.ID, username, telegramUser.FirstName, lastName)
	if err != nil {
		return nil, fmt.Errorf("upsert telegram user: %w", err)
	}

	return user, nil
}

func (s *Service) Login(ctx context.Context, initData string) (*LoginResult, error) {
	if s.sessions == nil {
		return nil, errors.New("session store is not configured")
	}

	user, err := s.Authenticate(ctx, initData)
	if err != nil {
		return nil, fmt.Errorf("authenticate user: %w", err)
	}
	if user == nil || user.ID == uuid.Nil {
		return nil, errors.New("invalid user")
	}

	token, err := s.sessions.Create(ctx, user.ID)
	if err != nil {
		return nil, fmt.Errorf("create session: %w", err)
	}
	return &LoginResult{
		User:        user,
		AccessToken: token,
		ExpiresIn:   tokenExpiration,
	}, nil
}
