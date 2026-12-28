package config

import (
	"os"
	"regexp"

	"github.com/spf13/viper"
)

var httpsLine = regexp.MustCompile(`(?mi)^proto[ \t]*:[ \t]*["']?https\b`)

// protoWithoutFile returns the protocol for a device whose configuration file is
// missing or cannot be used. A device in use keeps the one it had: scripts,
// proxies and bookmarks may depend on the address.
func protoWithoutFile() string {
	path := viper.ConfigFileUsed()
	if path == "" {
		path = ConfigurationFile
	}
	return fallbackProto(path)
}

func fallbackProto(path string) string {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		// Only a new installation has no file. An update from a release without
		// one gets it from migrate-access.sh, before the server starts.
		return "https"
	}
	// The file does not parse, or a power cut left it empty.
	if err == nil && httpsLine.Match(data) {
		return "https"
	}
	return "http"
}
