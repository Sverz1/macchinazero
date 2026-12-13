//go:build !darwin

package main

import (
	"os"
	"strings"
)

// Linux publishes the 1, 5 and 15 minute averages first. Leave the field
// unavailable on systems without procfs.
func systemLoad() string {
	data, err := os.ReadFile("/proc/loadavg")
	fields := strings.Fields(string(data))
	if err != nil || len(fields) < 3 {
		return ""
	}
	return strings.Join(fields[:3], "  ")
}
