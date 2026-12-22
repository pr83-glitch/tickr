package install

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
)

var releaseRe = regexp.MustCompile(`^tickr-(\d+\.\d+\.\d+)-linux-([a-z0-9]+)$`)

// archMatches reports whether a release name's CPU part is this computer's.
// Releases since 0.4.2 say "x64"; older ones used Go's name "amd64".
func archMatches(name string) bool {
	return name == runtime.GOARCH || name == "x64" && runtime.GOARCH == "amd64"
}

// Newest finds the newest unpacked release folder for this computer's CPU
// type, "tickr-x.y.z-linux-<arch>/tickr", inside dir.
func Newest(dir string) (exe, version string, err error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", "", fmt.Errorf("cannot read the release folder %s: %w", tilde(dir), err)
	}
	for _, e := range entries {
		m := releaseRe.FindStringSubmatch(e.Name())
		if m == nil || !e.IsDir() || !archMatches(m[2]) {
			continue
		}
		p := filepath.Join(dir, e.Name(), Name)
		st, err := os.Stat(p)
		if err != nil || !st.Mode().IsRegular() || st.Mode()&0o111 == 0 {
			continue
		}
		if version == "" || CompareVersions(m[1], version) > 0 {
			exe, version = p, m[1]
		}
	}
	if exe == "" {
		return "", "", errors.New("no tickr release was found in " + tilde(dir))
	}
	return exe, version, nil
}

// CompareVersions compares "x.y.z" strings: -1, 0 or 1. Missing or bad parts
// count as 0.
func CompareVersions(a, b string) int {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := range max(len(pa), len(pb)) {
		var x, y int
		if i < len(pa) {
			x, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			y, _ = strconv.Atoi(pb[i])
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}
