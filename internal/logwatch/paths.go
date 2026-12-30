package logwatch

import (
	"os"
	"path/filepath"
	"runtime"
)

// DefaultLogPaths returns common PoE 2 Client.txt locations for the current OS.
func DefaultLogPaths() []string {
	home, _ := os.UserHomeDir()
	switch runtime.GOOS {
	case "windows":
		return []string{
			`C:\Program Files (x86)\Steam\steamapps\common\Path of Exile 2\logs\Client.txt`,
			`C:\Program Files (x86)\Grinding Gear Games\Path of Exile 2\logs\Client.txt`,
			`C:\Program Files\Grinding Gear Games\Path of Exile 2\logs\Client.txt`,
		}
	case "linux":
		return []string{
			filepath.Join(home, ".local/share/Steam/steamapps/common/Path of Exile 2/logs/Client.txt"),
			filepath.Join(home, ".steam/steam/steamapps/common/Path of Exile 2/logs/Client.txt"),
			filepath.Join(home, ".var/app/com.valvesoftware.Steam/.local/share/Steam/steamapps/common/Path of Exile 2/logs/Client.txt"),
		}
	case "darwin":
		return []string{
			filepath.Join(home, "Library/Application Support/Steam/steamapps/common/Path of Exile 2/logs/Client.txt"),
			filepath.Join(home, "Library/Application Support/CrossOver/Bottles/Steam/drive_c/Program Files (x86)/Steam/steamapps/common/Path of Exile 2/logs/Client.txt"),
		}
	default:
		return nil
	}
}

// DetectLogPath returns the first existing default Client.txt path, or "" if none is found.
func DetectLogPath() string {
	for _, p := range DefaultLogPaths() {
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p
		}
	}
	return ""
}
