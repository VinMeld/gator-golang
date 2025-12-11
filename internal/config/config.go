package config
import (
	"os"
	"fmt"
	"encoding/json"
	"path/filepath"
)

const configFileName = ".gatorconfig.json"


type Config struct {
	DB_URL string `json:"db_url"`
	Current_User_Name string `json:"current_user_name"`
}

func Read () (*Config, error) {
	var cfg Config
	var configPath string
	var err error
	var data []byte
	if configPath, err = getConfigFilePath(); err != nil {
		return &cfg, fmt.Errorf("read config file: %s %w", configPath, err)
	}
	if data, err = os.ReadFile(configPath); err != nil {
		return &cfg, err
	}

	if err = json.Unmarshal(data, &cfg); err != nil {
		return &cfg, fmt.Errorf("Error unmarshaling data %w", err)
	}
	return &cfg, nil
}

func (cfg *Config) SetUser (name string) error {
	cfg.Current_User_Name = name
	return write(*cfg);
}

func getConfigFilePath() (string, error) {
	var dir string
	var err error
	if dir, err = os.UserHomeDir(); err != nil {
		fmt.Println("Issue getting to user home directory!")
		return "", fmt.Errorf("Issue getting to user home directory %w", err)
	}
	return filepath.Join(dir, configFileName), nil
}
func write(cfg Config) error {
	var configPath string
	var err error
	var data []byte
	if configPath, err = getConfigFilePath(); err != nil {
		return err
	}
	if data, err = json.Marshal(cfg); err != nil {
		return fmt.Errorf("Error marshaling data %w", err)
	}
	if err = os.WriteFile(configPath, data, 0600); err != nil {
		return fmt.Errorf("Error writing to the config file %w", err)
	}
	return nil
}


