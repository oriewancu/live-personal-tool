package config

import (
	"os"
	"path/filepath"
)

type Config struct {
	Addr             string
	Database         string
	Bootstrap        string
	MediaDir         string
	BackupDir        string
	ClientDir        string
	InstanceID       string
	DriveID          string
	DriveSecret      string
	DriveRedirectURL string
	ExtJSSDKPath     string
}

func Load() Config {
	return Config{
		Addr:             env("WEB_API_ADDR", "127.0.0.1:8080"),
		Database:         env("WEB_DATABASE_PATH", "../database/live_personal_tool.sqlite"),
		Bootstrap:        env("WEB_DATABASE_BOOTSTRAP", "../database"),
		MediaDir:         env("WEB_MEDIA_DIR", "../database/uploads"),
		BackupDir:        env("WEB_BACKUP_DIR", "../database/backups"),
		ClientDir:        env("WEB_CLIENT_DIR", "../client"),
		InstanceID:       os.Getenv("WEB_INSTANCE_ID"),
		DriveID:          os.Getenv("GOOGLE_CLIENT_ID"),
		DriveSecret:      os.Getenv("GOOGLE_CLIENT_SECRET"),
		DriveRedirectURL: os.Getenv("GOOGLE_REDIRECT_URL"),
		ExtJSSDKPath:     env("EXTJS_SDK_PATH", "/home/me/LexarStorage/Projects/Extjs/sdk/ext-7.0.0"),
	}
}

func (c Config) EnsureDirs() error {
	for _, path := range []string{filepath.Dir(c.Database), c.MediaDir, c.BackupDir} {
		if err := os.MkdirAll(path, 0o750); err != nil {
			return err
		}
	}
	return nil
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
