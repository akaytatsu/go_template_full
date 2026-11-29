package entity

import (
	"app/config"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

var (
	// ErrInvalidToken indica um token cuja assinatura ou estrutura não confere.
	ErrInvalidToken = errors.New("invalid token")
	// ErrInvalidClaims indica um token válido cujas claims não são SignedDetails.
	ErrInvalidClaims = errors.New("invalid token claims")
	// ErrInvalidCredentials cobre e-mail inexistente e senha errada. Devolver o
	// mesmo erro para os dois casos evita enumerar contas no login.
	ErrInvalidCredentials = errors.New("invalid credentials")
	// ErrInactiveUser indica uma conta desativada; tokens dela param de valer.
	ErrInactiveUser = errors.New("user is inactive")
)

const (
	// signingMethod é o único algoritmo aceito na validação de tokens.
	// Restringir a lista evita ataques de algorithm confusion.
	signingMethod = "HS256"

	// tokenIssuer identifica os tokens emitidos por esta aplicação.
	tokenIssuer = "app"
	// tokenTypeAccess marca tokens de sessão. Um refresh token, se um dia
	// existir, usaria outro valor e não passaria na validação de sessão.
	tokenTypeAccess = "access"

	// sessionDuration é a duração do cookie e do JWT de sessão.
	sessionDuration = 24 * time.Hour

	// bcryptCost sobe o custo de 10 (padrão) para 12. Hashes antigos, gravados
	// com custo 10, continuam verificando normalmente.
	bcryptCost = 12

	// maxPasswordBytes é o teto do bcrypt: acima de 72 bytes a senha é
	// truncada silenciosamente, então rejeitamos em vez de aceitar um recorte.
	maxPasswordBytes = 72
)

var signingMethodJWT = jwt.SigningMethodHS256

type SignedDetails struct {
	ID int `json:"id"`

	// TokenType é a claim `typ`. Sem ela, um token de outro propósito (ex.:
	// refresh) seria aceito como sessão.
	TokenType string `json:"typ"`

	jwt.RegisteredClaims
}

type EntityUserFilters struct {
	IDs    []uint `json:"ids"`
	Search string `json:"search"`
	Active string `json:"active"`

	// Page é 0-indexado. PageSize <= 0 desliga a paginação.
	Page     int `json:"page"`
	PageSize int `json:"page_size"`
}

type EntityUser struct {
	ID int

	Name     string `json:"name"     validate:"required,min=3,max=120"`
	Email    string `json:"email"    gorm:"uniqueIndex" validate:"required,email"`
	Password string `json:"password" validate:"required,min=8,max=120"`
	IsAdmin  bool   `json:"is_admin" gorm:"default:false"`
	Active   bool   `json:"active"   gorm:"default:true"`

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// MarshalJSON serializa o usuário omitindo Password: o hash bcrypt não deve
// sair em nenhuma resposta. Mantido como defesa em profundidade mesmo sem API
// JSON. O unmarshal segue usando as tags normais, então os payloads de criação
// e atualização continuam aceitando `password`.
func (u EntityUser) MarshalJSON() ([]byte, error) {
	type publicUser struct {
		ID        int       `json:"ID"`
		Name      string    `json:"name"`
		Email     string    `json:"email"`
		IsAdmin   bool      `json:"is_admin"`
		Active    bool      `json:"active"`
		CreatedAt time.Time `json:"created_at"`
		UpdatedAt time.Time `json:"updated_at"`
	}

	return json.Marshal(publicUser{
		ID:        u.ID,
		Name:      u.Name,
		Email:     u.Email,
		IsAdmin:   u.IsAdmin,
		Active:    u.Active,
		CreatedAt: u.CreatedAt,
		UpdatedAt: u.UpdatedAt,
	})
}

// NewUser valida a senha em texto puro e devolve um usuário com o hash já
// aplicado. O EntityUser retornado NÃO deve passar por GetValidated, que
// hashearia a senha uma segunda vez.
func NewUser(userParam EntityUser) (*EntityUser, error) {
	now := time.Now()

	if err := ValidateRawPassword(userParam.Password); err != nil {
		return nil, err
	}

	password, err := GeneratePassword(userParam.Password)
	if err != nil {
		return nil, err
	}

	u := &EntityUser{
		Name:      userParam.Name,
		Email:     userParam.Email,
		Password:  password,
		IsAdmin:   userParam.IsAdmin,
		Active:    userParam.Active,
		CreatedAt: now,
		UpdatedAt: now,
	}

	return u, nil
}

func (u *EntityUser) ValidatePassword(p string) error {
	return bcrypt.CompareHashAndPassword([]byte(u.Password), []byte(p))
}

func (u *EntityUser) Validate() error {
	return validate.Struct(u)
}

// UpdatePassword valida a senha em texto puro e substitui u.Password pelo hash.
// Como a senha já sai hasheada, NÃO chame GetValidated depois desta função — o
// hash seria hasheado de novo e a senha nova nunca autenticaria.
func (u *EntityUser) UpdatePassword(newPassword string) error {
	if err := ValidateRawPassword(newPassword); err != nil {
		return err
	}

	hash, err := GeneratePassword(newPassword)
	if err != nil {
		return err
	}

	u.Password = hash

	return nil
}

// GetValidated valida o usuário e hasheia u.Password em texto puro.
//
// ATENÇÃO: não é idempotente. Chamar duas vezes gera bcrypt(bcrypt(senha)) e
// quebra a autenticação. Use apenas no caminho de criação, sobre um EntityUser
// que ainda tem a senha em texto puro.
func (u *EntityUser) GetValidated() error {
	if err := u.Validate(); err != nil {
		return err
	}

	pwd, err := GeneratePassword(u.Password)
	if err != nil {
		return err
	}
	u.Password = pwd

	return nil
}

// JWTTokenGenerator emite um único token de sessão de 24 horas. Não há refresh
// token: o usuário refaz login quando o cookie expira.
func (u *EntityUser) JWTTokenGenerator() (string, error) {
	jti, err := randomTokenID()
	if err != nil {
		return "", err
	}

	now := time.Now()

	claims := SignedDetails{
		ID:        u.ID,
		TokenType: tokenTypeAccess,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    tokenIssuer,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(sessionDuration)),
			ID:        jti,
		},
	}

	return jwt.NewWithClaims(signingMethodJWT, claims).SignedString([]byte(config.EnvironmentVariables.JWT_SECRET_KEY))
}

// ValidateToken devolve as claims de um token assinado. A expiração é validada
// pelo próprio jwt/v5, que retorna jwt.ErrTokenExpired. Exigimos expiração,
// emissor e o tipo `access` para reduzir a superfície de tokens aceitos.
func (u *EntityUser) ValidateToken(signedToken string) (*SignedDetails, error) {
	token, err := jwt.ParseWithClaims(
		signedToken,
		&SignedDetails{},
		func(token *jwt.Token) (any, error) {
			return []byte(config.EnvironmentVariables.JWT_SECRET_KEY), nil
		},
		jwt.WithValidMethods([]string{signingMethod}),
		jwt.WithExpirationRequired(),
		jwt.WithIssuer(tokenIssuer),
	)
	if err != nil {
		return nil, err
	}

	if !token.Valid {
		return nil, ErrInvalidToken
	}

	claims, ok := token.Claims.(*SignedDetails)
	if !ok {
		return nil, ErrInvalidClaims
	}

	if claims.TokenType != tokenTypeAccess {
		return nil, ErrInvalidToken
	}

	return claims, nil
}

// randomTokenID gera o jti do token com crypto/rand. O valor aleatório garante
// que dois logins do mesmo usuário produzam tokens distintos (rotação de
// sessão) mesmo dentro do mesmo segundo.
func randomTokenID() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}

	return hex.EncodeToString(buf), nil
}

func GeneratePassword(raw string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(raw), bcryptCost)
	if err != nil {
		return "", err
	}

	return string(hash), nil
}
