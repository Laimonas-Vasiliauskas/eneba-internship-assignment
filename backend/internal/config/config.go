package config

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
)

const (
	defaultPort            = 8080
	defaultDatabaseHost    = "localhost"
	defaultDatabasePort    = 5433
	defaultDatabaseSSLMode = "disable"
	defaultCORSOrigin      = "http://localhost:5173"
)

type Config struct {
	Port                     int
	DatabaseConnectionString string
	DatabaseHost             string
	DatabasePort             int
	DatabaseSSLMode          string
	DatabaseName             string
	DatabaseUser             string
	DatabasePassword         string
	JWTSecret                string
	CORSAllowedOrigin        string
}

func Load() (Config, error) {
	port, err := loadPort("PORT", defaultPort)
	if err != nil {
		return Config{}, err
	}

	jwtSecret, err := requiredEnv("JWT_SECRET")
	if err != nil {
		return Config{}, err
	}
	if len([]byte(jwtSecret)) < 32 {
		return Config{}, fmt.Errorf("JWT_SECRET must be at least 32 bytes")
	}
	corsAllowedOrigin := os.Getenv("CORS_ALLOWED_ORIGIN")
	if corsAllowedOrigin == "" {
		corsAllowedOrigin = defaultCORSOrigin
	}
	if err := validateCORSOrigin(corsAllowedOrigin); err != nil {
		return Config{}, err
	}

	if databaseConnectionString := os.Getenv("DATABASE_URL"); databaseConnectionString != "" {
		return Config{
			Port:                     port,
			DatabaseConnectionString: databaseConnectionString,
			JWTSecret:                jwtSecret,
			CORSAllowedOrigin:        corsAllowedOrigin,
		}, nil
	}

	databasePort, err := loadPort("POSTGRES_PORT", defaultDatabasePort)
	if err != nil {
		return Config{}, err
	}
	databaseSSLMode := os.Getenv("POSTGRES_SSLMODE")
	if databaseSSLMode == "" {
		databaseSSLMode = defaultDatabaseSSLMode
	}
	switch databaseSSLMode {
	case "disable", "allow", "prefer", "require", "verify-ca", "verify-full":
	default:
		return Config{}, fmt.Errorf("invalid POSTGRES_SSLMODE %q: must be disable, allow, prefer, require, verify-ca, or verify-full", databaseSSLMode)
	}

	databaseName, err := requiredEnv("POSTGRES_DB")
	if err != nil {
		return Config{}, err
	}
	databaseUser, err := requiredEnv("POSTGRES_USER")
	if err != nil {
		return Config{}, err
	}
	databasePassword, err := requiredEnv("POSTGRES_PASSWORD")
	if err != nil {
		return Config{}, err
	}
	databaseHost := os.Getenv("POSTGRES_HOST")
	if databaseHost == "" {
		databaseHost = defaultDatabaseHost
	}
	return Config{
		Port:              port,
		DatabaseHost:      databaseHost,
		DatabasePort:      databasePort,
		DatabaseSSLMode:   databaseSSLMode,
		DatabaseName:      databaseName,
		DatabaseUser:      databaseUser,
		DatabasePassword:  databasePassword,
		JWTSecret:         jwtSecret,
		CORSAllowedOrigin: corsAllowedOrigin,
	}, nil
}

func loadPort(name string, defaultValue int) (int, error) {
	port := os.Getenv(name)
	if port == "" {
		return defaultValue, nil
	}

	for _, digit := range port {
		if digit < '0' || digit > '9' {
			return 0, fmt.Errorf("invalid %s %q: must be a decimal port between 1 and 65535", name, port)
		}
	}

	value, err := strconv.Atoi(port)
	if err != nil || value < 1 || value > 65535 {
		return 0, fmt.Errorf("invalid %s %q: must be a decimal port between 1 and 65535", name, port)
	}

	return value, nil
}

func requiredEnv(name string) (string, error) {
	value := os.Getenv(name)
	if value == "" {
		return "", fmt.Errorf("%s is required", name)
	}
	return value, nil
}

func validateCORSOrigin(origin string) error {
	parsed, err := url.Parse(origin)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.User != nil || parsed.Path != "" || parsed.RawQuery != "" || parsed.Fragment != "" {
		return fmt.Errorf("invalid CORS_ALLOWED_ORIGIN: must be an http or https origin without a path")
	}
	return nil
}

func (c Config) DatabaseURL() string {
	if c.DatabaseConnectionString != "" {
		return c.DatabaseConnectionString
	}

	connectionURL := url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(c.DatabaseUser, c.DatabasePassword),
		Host:   net.JoinHostPort(c.DatabaseHost, strconv.Itoa(c.DatabasePort)),
		Path:   "/" + c.DatabaseName,
	}
	query := connectionURL.Query()
	query.Set("sslmode", c.DatabaseSSLMode)
	connectionURL.RawQuery = query.Encode()
	return connectionURL.String()
}
