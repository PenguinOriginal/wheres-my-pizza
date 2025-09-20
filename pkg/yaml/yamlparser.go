package yaml

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"

	"wheres-my-pizza/config"
)

// ParseFile читает YAML-файл и возвращает вложенную карту
func ParseFile(path string) (map[string]map[string]string, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("не удалось открыть файл: %w", err)
	}
	defer file.Close()

	result := make(map[string]map[string]string)
	var section string

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		if strings.HasSuffix(line, ":") {
			section = strings.TrimSuffix(line, ":")
			result[section] = make(map[string]string)
			continue
		}

		parts := strings.SplitN(line, ":", 2)
		if len(parts) != 2 {
			continue
		}

		key := strings.TrimSpace(parts[0])
		value := strings.TrimSpace(parts[1])

		if section == "" {
			return nil, fmt.Errorf("ключ вне секции: %s", key)
		}

		result[section][key] = value
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("ошибка чтения файла: %w", err)
	}

	return result, nil
}

func Atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

// LoadConfig парсит YAML конфиг используя только встроенные библиотеки
func LoadConfig(path string) (*config.Config, error) {
	data, err := ParseFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to parse config file: %w", err)
	}

	cfg := &config.Config{}

	// Парсинг секции database
	if dbSection, exists := data["database"]; exists {
		cfg.Database.Host = dbSection["host"]
		cfg.Database.User = dbSection["user"]
		cfg.Database.Password = dbSection["password"]
		cfg.Database.Database = dbSection["database"]

		if port := dbSection["port"]; port != "" {
			cfg.Database.Port = Atoi(port)
		}
	}

	// Парсинг секции rabbitmq
	if rmqSection, exists := data["rabbitmq"]; exists {
		cfg.RabbitMQ.Host = rmqSection["host"]
		cfg.RabbitMQ.User = rmqSection["user"]
		cfg.RabbitMQ.Password = rmqSection["password"]

		if port := rmqSection["port"]; port != "" {
			cfg.RabbitMQ.Port = Atoi(port)
		}
	}

	return cfg, nil
}
