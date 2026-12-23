package config

import (
	"errors"
	"os"
)

var ErrMissingToken = errors.New("config: DISCORD_TOKEN is not set")

type Config struct {
	Token        string
	GuildID      string
	DatabasePath string
}

func Load() (Config, error) {
	cfg := Config{
		Token:        os.Getenv("DISCORD_TOKEN"),
		GuildID:      os.Getenv("DISCORD_GUILD_ID"),
		DatabasePath: os.Getenv("DATABASE_PATH"),
	}

	if cfg.DatabasePath == "" {
		cfg.DatabasePath = "bangboo.db"
	}

	if cfg.Token == "" {
		return Config{}, ErrMissingToken
	}

	return cfg, nil
}
