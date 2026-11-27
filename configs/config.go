package configs

import (
	"fmt"
	"log"
	"math"
	"os"
	"strings"
	"time"

	"github.com/spf13/viper"
)

type Main struct {
	App          *APIConfig          `json:"app"`
	Auth         *AuthConfig         `json:"auth"`
	DB           *DBConfig           `json:"db"`
	ImageStorage *ImageStorageConfig `json:"imageStorage"`
}

type ImageStorageConfig struct {
	Endpoint       string `json:"endpoint"`
	Region         string `json:"region"`
	Bucket         string `json:"bucket"`
	AccessKey      string `json:"accessKey"`
	SecretKey      string `json:"secretKey"`
	PublicBaseURL  string `json:"publicBaseUrl"`
	ForcePathStyle bool   `json:"forcePathStyle"`
}

type APIConfig struct {
	Port                    string   `json:"port"`
	Environment             string   `json:"environment"`
	AllowedOrigins          []string `json:"allowedOrigins"`
	AllowCredentials        bool     `json:"allowCredentials"`
	ReadTimeout             int      `json:"readTimeout"`
	WriteTimeout            int      `json:"writeTimeout"`
	ImageUploadTimeout      int      `json:"imageUploadTimeout"`
	MigrateOnStart          bool     `json:"migrateOnStart"`
	SuccessLogRetentionDays int      `json:"successLogRetentionDays"`
	ErrorLogRetentionDays   int      `json:"errorLogRetentionDays"`
}

const (
	EnvironmentDevelopment = "development"
	EnvironmentProduction  = "production"
)

func NormalizeEnvironment(value string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", EnvironmentDevelopment:
		return EnvironmentDevelopment, nil
	case EnvironmentProduction:
		return EnvironmentProduction, nil
	default:
		return "", fmt.Errorf("unsupported app.environment %q: expected development or production", value)
	}
}

type AuthConfig struct {
	AccessTokenLifetimeMinutes int64  `json:"accessTokenLifetimeMinutes"`
	SessionLifetimeDays        int64  `json:"sessionLifetimeDays"`
	BotToken                   string `json:"botToken"`
}

func (c *AuthConfig) TokenLifetimes() (time.Duration, time.Duration, error) {
	accessMinutes, sessionDays := int64(15), int64(30)
	if c != nil {
		if c.AccessTokenLifetimeMinutes != 0 {
			accessMinutes = c.AccessTokenLifetimeMinutes
		}
		if c.SessionLifetimeDays != 0 {
			sessionDays = c.SessionLifetimeDays
		}
	}
	if accessMinutes < 1 || accessMinutes > math.MaxInt64/int64(time.Minute) {
		return 0, 0, fmt.Errorf("auth.accessTokenLifetimeMinutes is invalid")
	}
	if sessionDays < 1 || sessionDays > math.MaxInt64/int64(24*time.Hour) {
		return 0, 0, fmt.Errorf("auth.sessionLifetimeDays is invalid")
	}
	return time.Duration(accessMinutes) * time.Minute, time.Duration(sessionDays) * 24 * time.Hour, nil
}

type DBConfig struct {
	Host         string `json:"host"`
	Port         string `json:"port"`
	User         string `json:"user"`
	Password     string `json:"password"`
	Name         string `json:"name"`
	DialTimeout  int    `json:"dialTimeout"`
	ReadTimeout  int    `json:"readTimeout"`
	WriteTimeout int    `json:"writeTimeout"`
}

func InitConfig() *Main {

	config := new(Main)

	envConfigPath := os.Getenv("CONFIG_PATH")
	if envConfigPath == "" {
		envConfigPath = "./configs"
	}

	envConfigName := os.Getenv("CONFIG_NAME")
	if envConfigName == "" {
		envConfigName = "config"
	}

	viper.SetConfigName(envConfigName)
	viper.SetConfigType("json")
	viper.AddConfigPath(envConfigPath)

	if err := viper.ReadInConfig(); err != nil {
		log.Fatalf("Error reading config file: %s", err)
	}

	if err := viper.Unmarshal(config); err != nil {
		log.Fatalf("Unable to decode into struct: %v", err)
	}
	if config.App == nil {
		log.Fatal("app configuration is required")
	}
	environment, err := NormalizeEnvironment(config.App.Environment)
	if err != nil {
		log.Fatal(err)
	}
	config.App.Environment = environment
	if _, _, err := config.Auth.TokenLifetimes(); err != nil {
		log.Fatal(err)
	}

	return config

}
