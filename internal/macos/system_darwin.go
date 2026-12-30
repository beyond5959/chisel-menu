package macos

import "golang.org/x/sys/unix"

// SystemVersion returns the macOS product version, not the Darwin kernel release.
func SystemVersion() (string, error) {
	return unix.Sysctl("kern.osproductversion")
}

// Exchange swaps both directory entries atomically so launchd's path stays valid.
func Exchange(a, b string) error {
	return unix.RenamexNp(a, b, unix.RENAME_SWAP)
}
