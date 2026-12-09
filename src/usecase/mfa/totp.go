package mfa

import (
	"app/entity"
	"crypto/subtle"
	"fmt"
	"image"
	"strings"
	"time"

	"github.com/pquerna/otp"
	"github.com/pquerna/otp/hotp"
	"github.com/pquerna/otp/totp"
)

// GenerateTOTPSecret cria (ou regenera) o segredo pendente do usuário. Um TOTP
// já confirmado nunca é sobrescrito: a recuperação é o reset do administrador.
func (u *UseCaseMFA) GenerateTOTPSecret(userID int, account string) (*otp.Key, error) {
	existing, err := u.repo.GetTOTP(userID)
	if err != nil {
		return nil, err
	}

	if existing != nil && existing.Confirmed {
		return nil, entity.ErrTOTPAlreadyConfirmed
	}

	key, err := totp.Generate(totp.GenerateOpts{
		Issuer:      u.issuer,
		AccountName: account,
		Period:      totpPeriod,
		Digits:      otp.DigitsSix,
		Algorithm:   otp.AlgorithmSHA1,
		SecretSize:  20,
	})
	if err != nil {
		return nil, err
	}

	ciphertext, err := u.box.Encrypt([]byte(key.URL()), userID)
	if err != nil {
		return nil, err
	}

	if err := u.repo.UpsertPendingTOTP(userID, ciphertext); err != nil {
		return nil, err
	}

	return key, nil
}

// GetTOTPQR devolve a imagem do QR code do segredo pendente.
func (u *UseCaseMFA) GetTOTPQR(userID int) (image.Image, error) {
	key, err := u.loadTOTPKey(userID)
	if err != nil {
		return nil, err
	}

	img, err := key.Image(256, 256)
	if err != nil {
		return nil, ErrMFAUnavailable
	}

	return img, nil
}

// ConfirmTOTP valida o primeiro código e ativa o TOTP do usuário.
func (u *UseCaseMFA) ConfirmTOTP(userID int, code string) error {
	code = strings.TrimSpace(code)
	if !validTOTPFormat(code) {
		return entity.ErrInvalidTOTP
	}

	row, err := u.repo.GetTOTP(userID)
	if err != nil {
		return err
	}

	if row == nil {
		return entity.ErrTOTPNotConfigured
	}

	secret, err := u.totpSecret(userID, row)
	if err != nil {
		return err
	}

	counter, ok, err := u.resolveCounter(secret, code, time.Now())
	if err != nil {
		return err
	}

	if !ok {
		return entity.ErrInvalidTOTP
	}

	updated, err := u.repo.ConfirmTOTP(userID, counter)
	if err != nil {
		return err
	}

	if !updated {
		return entity.ErrInvalidTOTP
	}

	return nil
}

// VerifyTOTP valida um código de um TOTP já confirmado. O contador precisa
// avançar, o que rejeita replay e corrida.
func (u *UseCaseMFA) VerifyTOTP(userID int, code string) error {
	code = strings.TrimSpace(code)
	if !validTOTPFormat(code) {
		return entity.ErrInvalidTOTP
	}

	row, err := u.repo.GetTOTP(userID)
	if err != nil {
		return err
	}

	if row == nil || !row.Confirmed {
		return entity.ErrTOTPNotConfigured
	}

	secret, err := u.totpSecret(userID, row)
	if err != nil {
		return err
	}

	counter, ok, err := u.resolveCounter(secret, code, time.Now())
	if err != nil {
		return err
	}

	if !ok || counter <= row.LastUsedCounter {
		return entity.ErrInvalidTOTP
	}

	updated, err := u.repo.ConfirmTOTP(userID, counter)
	if err != nil {
		return err
	}

	if !updated {
		return entity.ErrInvalidTOTP
	}

	return nil
}

// resolveCounter replica a janela do ValidateCustom, devolvendo o contador que
// casou. A ordem é base, base+1, base-1, base+2, base-2, ... até o skew.
func (u *UseCaseMFA) resolveCounter(secret, code string, now time.Time) (int64, bool, error) {
	base := now.UTC().Unix() / totpPeriod

	for offset := int64(0); offset <= totpSkew; offset++ {
		candidates := []int64{base}
		if offset > 0 {
			candidates = []int64{base + offset, base - offset}
		}

		for _, counter := range candidates {
			if counter < 0 {
				continue
			}

			want, err := hotp.GenerateCodeCustom(secret, uint64(counter), hotp.ValidateOpts{
				Digits:    otp.DigitsSix,
				Algorithm: otp.AlgorithmSHA1,
			})
			if err != nil {
				return 0, false, err
			}

			if subtle.ConstantTimeCompare([]byte(want), []byte(code)) == 1 {
				return counter, true, nil
			}
		}
	}

	return 0, false, nil
}

// loadTOTPKey decifra a URL otpauth:// e a reconstrói como *otp.Key.
func (u *UseCaseMFA) loadTOTPKey(userID int) (*otp.Key, error) {
	row, err := u.repo.GetTOTP(userID)
	if err != nil {
		return nil, err
	}

	if row == nil {
		return nil, entity.ErrTOTPNotConfigured
	}

	return u.keyFromRow(userID, row)
}

func (u *UseCaseMFA) keyFromRow(userID int, row *entity.EntityUserTOTP) (*otp.Key, error) {
	plain, err := u.box.Decrypt(row.SecretCipher, userID)
	if err != nil {
		return nil, err
	}

	key, err := otp.NewKeyFromURL(string(plain))
	if err != nil {
		return nil, ErrMFAUnavailable
	}

	return key, nil
}

// totpSecret devolve o segredo base32 usado no cálculo dos códigos.
func (u *UseCaseMFA) totpSecret(userID int, row *entity.EntityUserTOTP) (string, error) {
	key, err := u.keyFromRow(userID, row)
	if err != nil {
		return "", err
	}

	return key.Secret(), nil
}

// validTOTPFormat exige exatamente 6 dígitos após o trim.
func validTOTPFormat(code string) bool {
	if len(code) != 6 {
		return false
	}

	for _, r := range code {
		if r < '0' || r > '9' {
			return false
		}
	}

	return true
}

// MFAStatus devolve o resumo de fatores do usuário.
func (u *UseCaseMFA) MFAStatus(userID int) (entity.MFAStatus, error) {
	return u.repo.GetStatus(userID)
}

// MFAConfirmed informa se o usuário tem ao menos um fator confirmado.
func (u *UseCaseMFA) MFAConfirmed(userID int) (bool, error) {
	return u.repo.MFAConfirmed(userID)
}

// MFAStatuses devolve o resumo de vários usuários de uma vez.
func (u *UseCaseMFA) MFAStatuses(userIDs []int) (map[int]entity.MFAStatus, error) {
	return u.repo.MFAStatuses(userIDs)
}

// ResetUserMFA apaga os fatores e incrementa o epoch do usuário.
func (u *UseCaseMFA) ResetUserMFA(userID int) error {
	if userID <= 0 {
		return fmt.Errorf("user id inválido")
	}

	return u.repo.ResetUserMFA(userID)
}
