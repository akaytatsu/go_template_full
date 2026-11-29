package entity

import (
	"errors"
	"fmt"

	"github.com/go-playground/validator/v10"
)

type IError struct {
	Field string
	Tag   string
	Value string
}

var validate *validator.Validate = validator.New()

// ValidateRawPassword valida uma senha em texto puro contra as mesmas regras
// declaradas na tag `validate` de EntityUser.Password.
//
// A validação é feita antes do bcrypt: checar o hash (sempre 60 caracteres)
// não diria nada sobre a senha que o usuário escolheu. O teto de 72 bytes é o
// limite do bcrypt — acima dele a senha seria truncada silenciosamente.
func ValidateRawPassword(raw string) error {
	if len(raw) > maxPasswordBytes {
		return fmt.Errorf("password must be at most %d bytes", maxPasswordBytes)
	}

	return validate.Var(raw, "required,min=8,max=120")
}

// GetStructError traduz um erro de validação numa lista de campos com problema.
// Retorna nil para erros que não vêm do validator.
func GetStructError(err error) []IError {
	var validationErrors validator.ValidationErrors
	if !errors.As(err, &validationErrors) {
		return nil
	}

	fieldErrors := make([]IError, 0, len(validationErrors))
	for _, fieldErr := range validationErrors {
		fieldErrors = append(fieldErrors, IError{
			Field: fieldErr.Field(),
			Tag:   fieldErr.Tag(),
			// %v e não uma type assertion: o campo pode não ser string
			// (IsAdmin é bool, IDs é []uint).
			Value: fmt.Sprintf("%v", fieldErr.Value()),
		})
	}

	return fieldErrors
}
