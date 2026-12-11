package usecase_account

import (
	"app/entity"
	"context"
	"time"
)

//go:generate go tool mockgen -destination=../../mocks/mock_usecase_repository_account.go -package=mocks app/usecase/account IRepositoryAccount
type IRepositoryAccount interface {
	GetByID(id int) (*entity.EntityUser, error)
	UpdateUser(user *entity.EntityUser) error
	CreateUserActionToken(token *entity.EntityUserActionToken) error
	GetUserActionTokenByHash(hash string) (*entity.EntityUserActionToken, error)
	LastUserActionTokenAt(userID int, purpose string) (time.Time, error)
	InvalidateUserActionTokens(userID int, purpose string) error
	InvalidateUserActionToken(tokenID int) error
	CompleteUserActionToken(tokenID int, user *entity.EntityUser, at time.Time) (bool, error)
}

//go:generate go tool mockgen -destination=../../mocks/mock_usecase_account_notifier.go -package=mocks app/usecase/account EmailNotifier
type EmailNotifier interface {
	SendActivation(ctx context.Context, user entity.EntityUser, actionURL string, expiresAt time.Time) error
	SendPasswordReset(ctx context.Context, user entity.EntityUser, actionURL string, expiresAt time.Time) error
}

//go:generate go tool mockgen -destination=../../mocks/mock_usecase_account.go -package=mocks app/usecase/account IUsecaseAccount
type IUsecaseAccount interface {
	StartActivation(ctx context.Context, user *entity.EntityUser) error
	ResendActivation(ctx context.Context, userID int) error
	SendPasswordReset(ctx context.Context, userID int) error
	ValidateToken(ctx context.Context, rawToken string, purpose entity.ActionTokenPurpose) (*entity.EntityUser, time.Time, error)
	Activate(ctx context.Context, rawToken, password, confirm string) (*entity.EntityUser, error)
	ResetPassword(ctx context.Context, rawToken, password, confirm string) error
	ChangeRequiredPassword(ctx context.Context, userID int, password, confirm string) (*entity.EntityUser, error)
	ChangeOwnPassword(ctx context.Context, userID int, current, password, confirm string) (*entity.EntityUser, error)
	InvalidateUserTokens(userID int) error
	InvalidatePasswordResetTokens(userID int) error
}
