package store

import (
	"os"
	"path/filepath"
	"runtime"
)

const (
	ProductionKeychainService = "app.yomitomo.desktop"
	DevKeychainService        = "app.yomitomo.desktop.dev"
	DBFileName                = "yomitomo.sqlite"
)

type Profile struct {
	Environment     string
	KeychainService string
	UserDataDir     string
}

// ResolveProfile mirrors apps/desktop/src/main/app/app-environment.ts so the
// MyGo build can read the exact Electron userData directory and keychain service.
func ResolveProfile(packaged bool) Profile {
	env := "development"
	service := DevKeychainService
	relDir := filepath.Join("@yomitomo", "desktop-dev")
	if packaged {
		env = "production"
		service = ProductionKeychainService
		relDir = filepath.Join("@yomitomo", "desktop")
	}

	if override := os.Getenv("YOMITOMO_USER_DATA_DIR"); override != "" {
		return Profile{
			Environment:     env,
			KeychainService: service + ".isolated",
			UserDataDir:     override,
		}
	}

	appDataDir := defaultAppDataDir()
	return Profile{
		Environment:     env,
		KeychainService: service,
		UserDataDir:     filepath.Join(appDataDir, relDir),
	}
}

func defaultAppDataDir() string {
	if runtime.GOOS == "darwin" {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, "Library", "Application Support")
		}
	}
	if dir, err := os.UserConfigDir(); err == nil {
		return dir
	}
	return "."
}
