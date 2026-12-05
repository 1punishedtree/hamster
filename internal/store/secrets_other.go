//go:build !darwin

package store

// Windows and other non-macOS builds have no login keychain. Secrets stay in
// a private file so login can succeed. macOS keeps using security(1).

func secGet(service, account string) (string, error) {
	return fileSecretGet(service, account)
}

func secSet(service, account, value string) error {
	return fileSecretSet(service, account, value)
}

func secDelete(service, account string) error {
	return fileSecretDelete(service, account)
}
