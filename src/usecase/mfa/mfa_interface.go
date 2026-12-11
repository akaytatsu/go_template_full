package mfa

import (
	"app/entity"
	"image"
	"net/http"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/pquerna/otp"
)

//go:generate go tool mockgen -destination=../../mocks/mock_usecase_repository_mfa.go -package=mocks app/usecase/mfa IRepositoryMFA
type IRepositoryMFA interface {
	GetTOTP(userID int) (*entity.EntityUserTOTP, error)
	UpsertPendingTOTP(userID int, cipher []byte) error
	ConfirmTOTP(userID int, counter int64) (updated bool, err error)
	DeleteTOTP(userID int) error

	ListCredentials(userID int) ([]entity.EntityWebAuthnCredential, error)
	GetCredentialByCredentialID(credID []byte) (*entity.EntityWebAuthnCredential, error)
	CreateCredential(row *entity.EntityWebAuthnCredential) error
	UpdateCredentialAfterAssertion(credID []byte, expectedSignCount uint32, jsonBlob []byte, newSignCount uint32) (updated bool, err error)

	GetStatus(userID int) (entity.MFAStatus, error)
	MFAConfirmed(userID int) (bool, error)
	MFAStatuses(userIDs []int) (map[int]entity.MFAStatus, error)
	ResetUserMFA(userID int) error
}

// UserProvider resolve usuários para as cerimônias WebAuthn.
type UserProvider interface {
	GetUser(id int) (*entity.EntityUser, error)
}

//go:generate go tool mockgen -destination=../../mocks/mock_usecase_mfa.go -package=mocks app/usecase/mfa IUsecaseMFA
type IUsecaseMFA interface {
	GenerateTOTPSecret(userID int, account string) (*otp.Key, error)
	GetTOTPQR(userID int) (image.Image, error)
	ConfirmTOTP(userID int, code string) error
	VerifyTOTP(userID int, code string) error

	BeginRegistration(user *entity.EntityUser) (*protocol.CredentialCreation, *webauthn.SessionData, error)
	FinishRegistration(user *entity.EntityUser, session webauthn.SessionData, r *http.Request) (*webauthn.Credential, error)
	BeginLogin(user *entity.EntityUser) (*protocol.CredentialAssertion, *webauthn.SessionData, error)
	FinishLogin(user *entity.EntityUser, session webauthn.SessionData, r *http.Request) (*webauthn.Credential, error)
	BeginDiscoverableLogin() (*protocol.CredentialAssertion, *webauthn.SessionData, error)
	FinishDiscoverableLogin(session webauthn.SessionData, r *http.Request) (*entity.EntityUser, *webauthn.Credential, error)
	ListWebAuthnCredentials(userID int) ([]entity.WebAuthnCredentialInfo, error)

	MFAStatus(userID int) (entity.MFAStatus, error)
	MFAConfirmed(userID int) (bool, error)
	MFAStatuses(userIDs []int) (map[int]entity.MFAStatus, error)
	ResetUserMFA(userID int) error
}
