package config

import (
	"fmt"
	"os"
	"gopkg.in/yaml.v3"
)

// Config represents the main configuration structure
type Config struct {
	Database DatabaseConfig `yaml:"database"`
	RabbitMQ RabbitMQConfig `yaml:"rabbitmq"`
	Server   ServerConfig   `yaml:"server,omitempty"`
	Logging  LoggingConfig  `yaml:"logging,omitempty"`
}

// DatabaseConfig contains PostgreSQL database configuration
type DatabaseConfig struct {
	Host     string `yaml:"host"`
	Port     int    `yaml:"port"`
	User     string `yaml:"user"`
	Password string `yaml:"password"`
	Database string `yaml:"database"`
	SSLMode  string `yaml:"ssl_mode,omitempty"`
	MaxConns int    `yaml:"max_conns,omitempty"`
	MinConns int    `yaml:"min_conns,omitempty"`
}

// RabbitMQConfig contains RabbitMQ configuration
type RabbitMQConfig struct {
	Host            string `yaml:"host"`
	Port            int    `yaml:"port"`
	User            string `yaml:"user"`
	Password        string `yaml:"password"`
	VirtualHost     string `yaml:"virtual_host,omitempty"`
	ConnectionName  string `yaml:"connection_name,omitempty"`
	ReconnectDelay  int    `yaml:"reconnect_delay,omitempty"`
	MaxReconnects   int    `yaml:"max_reconnects,omitempty"`
}

// ServerConfig contains HTTP server configuration
type ServerConfig struct {
	Host           string `yaml:"host,omitempty"`
	Port           int    `yaml:"port,omitempty"`
	ReadTimeout    int    `yaml:"read_timeout,omitempty"`
	WriteTimeout   int    `yaml:"write_timeout,omitempty"`
	MaxHeaderBytes int    `yaml:"max_header_bytes,omitempty"`
}

// LoggingConfig contains logging configuration
type LoggingConfig struct {
	Level  string `yaml:"level,omitempty"`
	Format string `yaml:"format,omitempty"`
}

// WorkerConfig contains kitchen worker specific configuration
type WorkerConfig struct {
	Name              string   `yaml:"name"`
	OrderTypes        []string `yaml:"order_types,omitempty"`
	HeartbeatInterval int      `yaml:"heartbeat_interval,omitempty"`
	PrefetchCount     int      `yaml:"prefetch_count,omitempty"`
	MaxConcurrent     int      `yaml:"max_concurrent,omitempty"`
}

// Load loads configuration from a YAML file
func Load(filename string) (*Config, error) {
	data, err := os.ReadFile(filename)
	if err != nil {
		return nil, fmt.Errorf("failed to read config file %s: %w", filename, err)
	}

	var config Config
	if err := yaml.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("failed to parse config file %s: %w", filename, err)
	}

	// Set defaults
	setDefaults(&config)

	// Validate configuration
	if err := validate(&config); err != nil {
		return nil, fmt.Errorf("invalid configuration: %w", err)
	}

	return &config, nil
}

// setDefaults sets default values for configuration
func setDefaults(config *Config) {
	// Database defaults
	if config.Database.Host == "" {
		config.Database.Host = "localhost"
	}
	if config.Database.Port == 0 {
		config.Database.Port = 5432
	}
	if config.Database.SSLMode == "" {
		config.Database.SSLMode = "disable"
	}
	if config.Database.MaxConns == 0 {
		config.Database.MaxConns = 25
	}
	if config.Database.MinConns == 0 {
		config.Database.MinConns = 5
	}

	// RabbitMQ defaults
	if config.RabbitMQ.Host == "" {
		config.RabbitMQ.Host = "localhost"
	}
	if config.RabbitMQ.Port == 0 {
		config.RabbitMQ.Port = 5672
	}
	if config.RabbitMQ.User == "" {
		config.RabbitMQ.User = "guest"
	}
	if config.RabbitMQ.Password == "" {
		config.RabbitMQ.Password = "guest"
	}
	if config.RabbitMQ.VirtualHost == "" {
		config.RabbitMQ.VirtualHost = "/"
	}
	if config.RabbitMQ.ReconnectDelay == 0 {
		config.RabbitMQ.ReconnectDelay = 5
	}
	if config.RabbitMQ.MaxReconnects == 0 {
		config.RabbitMQ.MaxReconnects = 10
	}

	// Server defaults
	if config.Server.Host == "" {
		config.Server.Host = "0.0.0.0"
	}
	if config.Server.ReadTimeout == 0 {
		config.Server.ReadTimeout = 15
	}
	if config.Server.WriteTimeout == 0 {
		config.Server.WriteTimeout = 15
	}
	if config.Server.MaxHeaderBytes == 0 {
		config.Server.MaxHeaderBytes = 1 << 20 // 1MB
	}

	// Logging defaults
	if config.Logging.Level == "" {
		config.Logging.Level = "INFO"
	}
	if config.Logging.Format == "" {
		config.Logging.Format = "json"
	}
}

// validate validates the configuration
func validate(config *Config) error {
	// Validate database config
	if config.Database.User == "" {
		return fmt.Errorf("database user is required")
	}
	if config.Database.Database == "" {
		return fmt.Errorf("database name is required")
	}
	if config.Database.Port < 1 || config.Database.Port > 65535 {
		return fmt.Errorf("database port must be between 1 and 65535")
	}

	// Validate RabbitMQ config
	if config.RabbitMQ.Port < 1 || config.RabbitMQ.Port > 65535 {
		return fmt.Errorf("rabbitmq port must be between 1 and 65535")
	}

	// Validate logging level
	validLevels := []string{"DEBUG", "INFO", "ERROR"}
	levelValid := false
	for _, level := range validLevels {
		if config.Logging.Level == level {
			levelValid = true
			break
		}
	}
	if !levelValid {
		return fmt.Errorf("logging level must be one of: %v", validLevels)
	}

	return nil
}

// GetDatabaseConnectionString returns a PostgreSQL connection string
func (dc *DatabaseConfig) GetConnectionString() string {
	return fmt.Sprintf("host=%s port=%d user=%s password=%s dbname=%s sslmode=%s",
		dc.Host, dc.Port, dc.User, dc.Password, dc.Database, dc.SSLMode)
}

// GetRabbitMQConnectionString returns a RabbitMQ connection string
func (rc *RabbitMQConfig) GetConnectionString() string {
	return fmt.Sprintf("amqp://%s:%s@%s:%d%s",
		rc.User, rc.Password, rc.Host, rc.Port, rc.VirtualHost)
}

// GetServerAddress returns the server address
func (sc *ServerConfig) GetServerAddress() string {
	return fmt.Sprintf("%s:%d", sc.Host, sc.Port)
}
