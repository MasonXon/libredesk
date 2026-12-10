package stringutil

import (
	"io/fs"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// zoneinfoRoots are the directories Go searches when resolving a name; the
// order matches time's own lookup.
var zoneinfoRoots = []string{"/usr/share/zoneinfo", "/usr/lib/zoneinfo", "/usr/share/lib/zoneinfo"}

// zoneinfoNames returns every zone path on disk, exactly as spelled, or nil when
// the host ships no zoneinfo directory and Go falls back to its embedded copy.
var zoneinfoNames = sync.OnceValue(func() map[string]struct{} {
	for _, root := range zoneinfoRoots {
		resolved, err := filepath.EvalSymlinks(root)
		if err != nil {
			continue
		}
		names := map[string]struct{}{}
		err = filepath.WalkDir(resolved, func(path string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() {
				return nil
			}
			name, err := filepath.Rel(resolved, path)
			if err != nil {
				return nil
			}
			names[filepath.ToSlash(name)] = struct{}{}
			return nil
		})
		if err == nil && len(names) > 0 {
			return names
		}
	}
	return nil
})

// IsValidTimezone reports whether tz is an IANA timezone name. "Local" is rejected because Go
// resolves it to the host zone but Postgres' AT TIME ZONE does not accept it.
func IsValidTimezone(tz string) bool {
	tz = strings.TrimSpace(tz)
	if tz == "" || tz == "Local" {
		return false
	}
	if _, err := time.LoadLocation(tz); err != nil {
		return false
	}
	names := zoneinfoNames()
	if names == nil {
		return true
	}
	// LoadLocation walks the filesystem, which matches directory entries
	// case-insensitively on macOS, so "asia/kolkata" resolves there but not on
	// Linux. Requiring the on-disk spelling keeps validation identical.
	_, ok := names[tz]
	return ok
}

// NormalizeTimezone returns tz if valid, otherwise UTC.
func NormalizeTimezone(tz string) string {
	tz = strings.TrimSpace(tz)
	if IsValidTimezone(tz) {
		return tz
	}
	return "UTC"
}
