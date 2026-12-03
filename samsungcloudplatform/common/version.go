package common

import "strings"

// providerVersion stores the provider version injected at build time.
// The default is "dev" and it is used to compose the User-Agent header.
var providerVersion = "7.0.0"

// SetProviderVersion stores the provider version passed from the main package,
// which is injected at build time via ldflags (e.g. -X main.version=v6.1.2).
// The "v" prefix is removed (v6.1.2 -> 6.1.2) and empty values are ignored
// to keep the default "dev".
func SetProviderVersion(version string) {
	if version == "" || version == "dev" {
		return
	}
	providerVersion = strings.TrimPrefix(version, "v")
}

// GetProviderVersion returns the provider version used to compose the User-Agent header.
func GetProviderVersion() string {
	return providerVersion
}
