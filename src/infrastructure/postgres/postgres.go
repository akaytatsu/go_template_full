package postgres

import (
	"app/config"
	"app/entity"
	"fmt"

	custom_logger "app/pkg/logger"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

var gormDB *gorm.DB

func Connect() *gorm.DB {
	if gormDB == nil {
		return conn()
	}

	return gormDB
}

func Migrations() error {
	db := Connect()

	return db.AutoMigrate(
		&entity.EntityUser{},
		&entity.EntityUserTOTP{},
		&entity.EntityWebAuthnCredential{},
		&entity.EntityUserActionToken{},
	)
}

// buildDSN monta a string de conexão. O sslmode vem da configuração: sem TLS
// configurável, credenciais e dados trafegariam em claro fora do host local.
func buildDSN() string {
	dsn := fmt.Sprintf("host=%s user=%s password=%s dbname=%s port=%d sslmode=%s",
		config.EnvironmentVariables.POSTGRES_HOST,
		config.EnvironmentVariables.POSTGRES_USER,
		config.EnvironmentVariables.POSTGRES_PASSWORD,
		config.EnvironmentVariables.POSTGRES_DB,
		config.EnvironmentVariables.POSTGRES_PORT,
		config.EnvironmentVariables.POSTGRES_SSLMODE,
	)

	if rootCert := config.EnvironmentVariables.POSTGRES_SSLROOTCERT; rootCert != "" {
		dsn += fmt.Sprintf(" sslrootcert=%s", rootCert)
	}

	return dsn
}

func conn() *gorm.DB {
	// Configurar logger do GORM baseado na variável de ambiente
	gormLogger := custom_logger.NewGormLogger(config.EnvironmentVariables.GormLogLevel)
	conn, err := gorm.Open(postgres.Open(buildDSN()), &gorm.Config{
		Logger: gormLogger,
	})
	if err != nil {
		panic(err)
	}

	gormDB = conn

	return gormDB
}
