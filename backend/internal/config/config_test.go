package config

import (
	"net/url"
	"os"
	"testing"
)

func TestLoadPort(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		unset   bool
		want    int
		wantErr bool
	}{
		{name: "unset defaults", unset: true, want: 8080},
		{name: "empty defaults", value: "", want: 8080},
		{name: "platform provided port", value: "10000", want: 10000},
		{name: "minimum port", value: "1", want: 1},
		{name: "maximum port", value: "65535", want: 65535},
		{name: "nonnumeric", value: "abc", wantErr: true},
		{name: "signed", value: "+8080", wantErr: true},
		{name: "whitespace", value: " 8080", wantErr: true},
		{name: "zero", value: "0", wantErr: true},
		{name: "above maximum", value: "65536", wantErr: true},
		{name: "integer overflow", value: "999999999999999999999999", wantErr: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			setDefaultDatabaseEnv(t)
			if test.unset {
				previous, wasSet := os.LookupEnv("PORT")
				if err := os.Unsetenv("PORT"); err != nil {
					t.Fatalf("unset PORT: %v", err)
				}
				t.Cleanup(func() {
					if wasSet {
						_ = os.Setenv("PORT", previous)
					} else {
						_ = os.Unsetenv("PORT")
					}
				})
			} else {
				t.Setenv("PORT", test.value)
			}

			config, err := Load()
			if test.wantErr {
				if err == nil {
					t.Fatal("expected an error for invalid PORT")
				}
				return
			}
			if err != nil {
				t.Fatalf("Load() returned an unexpected error: %v", err)
			}
			if config.Port != test.want {
				t.Fatalf("expected port %d, got %d", test.want, config.Port)
			}
		})
	}
}

func TestLoadDatabaseConfig(t *testing.T) {
	tests := []struct {
		name    string
		env     map[string]string
		want    Config
		wantErr bool
	}{
		{
			name: "defaults host, port, and SSL mode",
			want: Config{Port: 8080, DatabaseHost: "localhost", DatabasePort: 5433, DatabaseSSLMode: "disable", DatabaseName: "app", DatabaseUser: "app", DatabasePassword: "secret", JWTSecret: "01234567890123456789012345678901", CORSAllowedOrigin: "http://localhost:5173"},
		},
		{
			name: "overrides settings",
			env: map[string]string{
				"POSTGRES_HOST":       "db",
				"POSTGRES_PORT":       "5544",
				"POSTGRES_SSLMODE":    "verify-full",
				"POSTGRES_DB":         "service",
				"POSTGRES_USER":       "service-user",
				"POSTGRES_PASSWORD":   "service-password",
				"JWT_SECRET":          "abcdefghijklmnopqrstuvwxyz123456",
				"CORS_ALLOWED_ORIGIN": "https://shop.example.com",
			},
			want: Config{Port: 8080, DatabaseHost: "db", DatabasePort: 5544, DatabaseSSLMode: "verify-full", DatabaseName: "service", DatabaseUser: "service-user", DatabasePassword: "service-password", JWTSecret: "abcdefghijklmnopqrstuvwxyz123456", CORSAllowedOrigin: "https://shop.example.com"},
		},
		{
			name: "DATABASE_URL overrides local database settings",
			env: map[string]string{
				"DATABASE_URL":        "postgresql://render-user:example-password@dpg-example.internal:5432/marketplace?sslmode=require",
				"POSTGRES_DB":         "",
				"POSTGRES_USER":       "",
				"POSTGRES_PASSWORD":   "",
				"POSTGRES_PORT":       "not-used",
				"POSTGRES_SSLMODE":    "not-used",
				"CORS_ALLOWED_ORIGIN": "https://shop.example.com",
			},
			want: Config{Port: 8080, DatabaseConnectionString: "postgresql://render-user:example-password@dpg-example.internal:5432/marketplace?sslmode=require", JWTSecret: "01234567890123456789012345678901", CORSAllowedOrigin: "https://shop.example.com"},
		},
		{name: "missing database name", env: map[string]string{"POSTGRES_DB": ""}, wantErr: true},
		{name: "missing user", env: map[string]string{"POSTGRES_USER": ""}, wantErr: true},
		{name: "missing password", env: map[string]string{"POSTGRES_PASSWORD": ""}, wantErr: true},
		{name: "invalid database port", env: map[string]string{"POSTGRES_PORT": "not-a-port"}, wantErr: true},
		{name: "database port out of range", env: map[string]string{"POSTGRES_PORT": "65536"}, wantErr: true},
		{name: "invalid database SSL mode", env: map[string]string{"POSTGRES_SSLMODE": "verify"}, wantErr: true},
		{name: "invalid CORS wildcard", env: map[string]string{"CORS_ALLOWED_ORIGIN": "*"}, wantErr: true},
		{name: "CORS origin must not include a path", env: map[string]string{"CORS_ALLOWED_ORIGIN": "https://shop.example.com/path"}, wantErr: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			setDefaultDatabaseEnv(t)
			t.Setenv("PORT", "")
			for key, value := range test.env {
				t.Setenv(key, value)
			}

			config, err := Load()
			if test.wantErr {
				if err == nil {
					t.Fatal("expected an error for invalid database configuration")
				}
				return
			}
			if err != nil {
				t.Fatalf("Load() returned an unexpected error: %v", err)
			}
			if config != test.want {
				t.Fatalf("expected config %+v, got %+v", test.want, config)
			}
		})
	}
}

func TestDatabaseURLUsesConfiguredSSLMode(t *testing.T) {
	for _, sslMode := range []string{"disable", "verify-full"} {
		t.Run(sslMode, func(t *testing.T) {
			config := Config{
				DatabaseHost:     "localhost",
				DatabasePort:     5433,
				DatabaseName:     "app",
				DatabaseUser:     "app",
				DatabasePassword: "secret",
				DatabaseSSLMode:  sslMode,
			}

			connectionURL, err := url.Parse(config.DatabaseURL())
			if err != nil {
				t.Fatalf("parse database URL: %v", err)
			}
			if got := connectionURL.Query().Get("sslmode"); got != sslMode {
				t.Fatalf("expected sslmode %q, got %q", sslMode, got)
			}
		})
	}
}

func TestDatabaseURLUsesConfiguredConnectionString(t *testing.T) {
	connectionString := "postgresql://render-user:example-password@dpg-example.internal:5432/marketplace?sslmode=require"
	config := Config{DatabaseConnectionString: connectionString}

	if got := config.DatabaseURL(); got != connectionString {
		t.Fatalf("expected configured connection string to be preserved, got %q", got)
	}
}

func TestLoadCORSAllowedOriginDefaultsWhenEmpty(t *testing.T) {
	setDefaultDatabaseEnv(t)
	t.Setenv("PORT", "")

	config, err := Load()
	if err != nil {
		t.Fatalf("Load() returned an unexpected error: %v", err)
	}
	if config.CORSAllowedOrigin != "http://localhost:5173" {
		t.Fatalf("expected default CORS origin %q, got %q", "http://localhost:5173", config.CORSAllowedOrigin)
	}
}

func TestLoadRequiresJWTSecretOfAtLeast32Bytes(t *testing.T) {
	for _, secret := range []string{"", "short secret", "1234567890123456789012345678901"} {
		t.Run(secret, func(t *testing.T) {
			setDefaultDatabaseEnv(t)
			t.Setenv("PORT", "")
			t.Setenv("JWT_SECRET", secret)

			if _, err := Load(); err == nil {
				t.Fatal("expected an error for a missing or too-short JWT_SECRET")
			}
		})
	}
}

func setDefaultDatabaseEnv(t *testing.T) {
	t.Helper()
	t.Setenv("DATABASE_URL", "")
	t.Setenv("CORS_ALLOWED_ORIGIN", "")
	t.Setenv("POSTGRES_HOST", "")
	t.Setenv("POSTGRES_PORT", "")
	t.Setenv("POSTGRES_SSLMODE", "")
	t.Setenv("POSTGRES_DB", "app")
	t.Setenv("POSTGRES_USER", "app")
	t.Setenv("POSTGRES_PASSWORD", "secret")
	t.Setenv("JWT_SECRET", "01234567890123456789012345678901")
}
