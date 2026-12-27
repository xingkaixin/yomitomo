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

// ResolveProfile resolves the desktop userData directory and keychain service
// using the same @yomitomo/desktop(-dev) paths as legacy Electron builds.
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
