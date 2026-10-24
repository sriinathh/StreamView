package config

import (
	"bufio"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Config holds the application configuration settings.
type Config struct {
	Environment string
	LogLevel    string
	Server      ServerConfig
	Database    DatabaseConfig
	Redis       RedisConfig
	Broker      BrokerConfig
}

// ServerConfig holds HTTP and gRPC server configuration options.
type ServerConfig struct {
	Host              string
	Port              int
	GRPCPort          int
	ReadHeaderTimeout time.Duration
	ReadTimeout       time.Duration
	WriteTimeout      time.Duration
	IdleTimeout       time.Duration
}

// DatabaseConfig holds PostgreSQL persistence settings and connection pool parameters.
type DatabaseConfig struct {
	Host            string
	Port            int
	User            string
	Password        string
	Database        string
	SSLMode         string
	MaxOpenConns    int
	MaxIdleConns    int
	ConnMaxLifetime time.Duration
	ConnMaxIdleTime time.Duration
	ConnectTimeout  time.Duration
}

// DSN constructs the PostgreSQL connection string.
func (c *DatabaseConfig) DSN() string {
	if customDSN := os.Getenv("DATABASE_URL"); customDSN != "" {
		return customDSN
	}
	escapedUser := url.QueryEscape(c.User)
	escapedPass := url.QueryEscape(c.Password)
	return fmt.Sprintf("postgres://%s:%s@%s:%d/%s?sslmode=%s&connect_timeout=%d",
		escapedUser, escapedPass, c.Host, c.Port, c.Database, c.SSLMode, int(c.ConnectTimeout.Seconds()))
}

// RedisConfig holds Redis caching and messaging settings.
type RedisConfig struct {
	URL          string
	Host         string
	Port         int
	Password     string
	DB           int
	DialTimeout  time.Duration
	ReadTimeout  time.Duration
	WriteTimeout time.Duration
	Enabled      bool
}

// BrokerConfig holds Redpanda/Kafka distributed event log settings.
type BrokerConfig struct {
	Brokers      []string
	Topic        string
	GroupID      string
	Enabled      bool
	WriteTimeout time.Duration
	ReadTimeout  time.Duration
}

// Load loads the configuration from environment variables with fallback defaults.
func Load() *Config {
	loadDotEnvFiles()

	port := getEnvAsInt("PORT", getEnvAsInt("SERVER_PORT", 8080))
	grpcPort := getEnvAsInt("GRPC_PORT", 50051)
	dbPort := getEnvAsInt("POSTGRES_PORT", getEnvAsInt("DB_PORT", 5432))
	redisPort := getEnvAsInt("REDIS_PORT", 6380)

	redisURL := getEnv("REDIS_URL", "")
	if redisURL == "" {
		redisURL = fmt.Sprintf("redis://localhost:%d/0", redisPort)
	}

	brokerBrokers := getEnv("KAFKA_BROKERS", "localhost:9092")
	brokersList := strings.Split(brokerBrokers, ",")
	for i := range brokersList {
		brokersList[i] = strings.TrimSpace(brokersList[i])
	}

	return &Config{
		Environment: getEnv("APP_ENV", "development"),
		LogLevel:    getEnv("LOG_LEVEL", "info"),
		Server: ServerConfig{
			Host:              getEnv("SERVER_HOST", "0.0.0.0"),
			Port:              port,
			GRPCPort:          grpcPort,
			ReadHeaderTimeout: getEnvAsDuration("SERVER_READ_HEADER_TIMEOUT", 5*time.Second),
			ReadTimeout:       getEnvAsDuration("SERVER_READ_TIMEOUT", 10*time.Second),
			WriteTimeout:      getEnvAsDuration("SERVER_WRITE_TIMEOUT", 15*time.Second),
			IdleTimeout:       getEnvAsDuration("SERVER_IDLE_TIMEOUT", 60*time.Second),
		},
		Database: DatabaseConfig{
			Host:            getEnv("POSTGRES_HOST", getEnv("DB_HOST", "localhost")),
			Port:            dbPort,
			User:            getEnv("POSTGRES_USER", getEnv("DB_USER", "streamview_user")),
			Password:        getEnv("POSTGRES_PASSWORD", getEnv("DB_PASSWORD", "StreamView@2026")),
			Database:        getEnv("POSTGRES_DB", getEnv("DB_NAME", "streamview_dev")),
			SSLMode:         getEnv("POSTGRES_SSLMODE", getEnv("DB_SSLMODE", "disable")),
			MaxOpenConns:    getEnvAsInt("DB_MAX_OPEN_CONNS", 25),
			MaxIdleConns:    getEnvAsInt("DB_MAX_IDLE_CONNS", 10),
			ConnMaxLifetime: getEnvAsDuration("DB_CONN_MAX_LIFETIME", 5*time.Minute),
			ConnMaxIdleTime: getEnvAsDuration("DB_CONN_MAX_IDLE_TIME", 2*time.Minute),
			ConnectTimeout:  getEnvAsDuration("DB_CONNECT_TIMEOUT", 3*time.Second),
		},
		Redis: RedisConfig{
			URL:          redisURL,
			Host:         getEnv("REDIS_HOST", "localhost"),
			Port:         redisPort,
			Password:     getEnv("REDIS_PASSWORD", ""),
			DB:           getEnvAsInt("REDIS_DB", 0),
			DialTimeout:  getEnvAsDuration("REDIS_DIAL_TIMEOUT", 2*time.Second),
			ReadTimeout:  getEnvAsDuration("REDIS_READ_TIMEOUT", 2*time.Second),
			WriteTimeout: getEnvAsDuration("REDIS_WRITE_TIMEOUT", 2*time.Second),
			Enabled:      getEnvAsBool("REDIS_ENABLED", true),
		},
		Broker: BrokerConfig{
			Brokers:      brokersList,
			Topic:        getEnv("KAFKA_TOPIC", "streamview.events"),
			GroupID:      getEnv("KAFKA_GROUP_ID", "streamview-engine-group"),
			Enabled:      getEnvAsBool("BROKER_ENABLED", true),
			WriteTimeout: getEnvAsDuration("KAFKA_WRITE_TIMEOUT", 10*time.Second),
			ReadTimeout:  getEnvAsDuration("KAFKA_READ_TIMEOUT", 10*time.Second),
		},
	}
}

// loadDotEnvFiles scans likely locations for .env files without requiring third-party libraries.
func loadDotEnvFiles() {
	candidates := []string{
		".env",
		filepath.Join("..", "deployments", ".env"),
		filepath.Join("deployments", ".env"),
	}

	for _, path := range candidates {
		f, err := os.Open(path)
		if err != nil {
			continue
		}
		defer f.Close()

		scanner := bufio.NewScanner(f)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			parts := strings.SplitN(line, "=", 2)
			if len(parts) == 2 {
				k := strings.TrimSpace(parts[0])
				v := strings.TrimSpace(parts[1])
				// Strip quotes if any
				v = strings.Trim(v, `"'`)
				if _, exists := os.LookupEnv(k); !exists {
					_ = os.Setenv(k, v)
				}
			}
		}
		break
	}
}

func getEnv(key, defaultVal string) string {
	if val, exists := os.LookupEnv(key); exists && val != "" {
		return val
	}
	return defaultVal
}

func getEnvAsInt(key string, defaultVal int) int {
	valStr := getEnv(key, "")
	if val, err := strconv.Atoi(valStr); err == nil {
		return val
	}
	return defaultVal
}

func getEnvAsDuration(key string, defaultVal time.Duration) time.Duration {
	valStr := getEnv(key, "")
	if val, err := time.ParseDuration(valStr); err == nil {
		return val
	}
	return defaultVal
}

func getEnvAsBool(key string, defaultVal bool) bool {
	valStr := getEnv(key, "")
	if valStr == "" {
		return defaultVal
	}
	parsed, err := strconv.ParseBool(valStr)
	if err != nil {
		return defaultVal
	}
	return parsed
}
