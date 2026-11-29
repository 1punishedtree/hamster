package store

import (
	"bytes"
	"errors"
	"os/exec"
	"strings"
)

// ErrSecretNotFound is returned by secGet when no matching keychain item
// exists. It plays the role keyring.ErrNotFound used to play.
var ErrSecretNotFound = errors.New("secret not found in keychain")

// errSecItemNotFound is the exit status the security(1) CLI uses for
// errSecItemNotFound (-25300).
const errSecItemNotFound = 44

// secGet reads a generic password item by service/account from the login
// keychain. It returns ("", ErrSecretNotFound) when no such item exists.
func secGet(service, account string) (string, error) {
	cmd := exec.Command("/usr/bin/security", "find-generic-password", "-a", account, "-s", service, "-w")
	var out, errOut bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errOut
	if err := cmd.Run(); err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok && exitErr.ExitCode() == errSecItemNotFound {
			return "", ErrSecretNotFound
		}
		return "", errors.New("keychain read failed: " + strings.TrimSpace(errOut.String()))
	}
	return strings.TrimRight(out.String(), "\n"), nil
}

// secSet writes (or updates) a generic password item and marks it so that
// any local application may read it without a Keychain prompt (-A).
//
// This intentionally does not scope the item to Hamster's own code-signing
// identity: the app is ad-hoc signed today, and an ad-hoc signature's hash
// changes on every `go build`, which previously made macOS treat each fresh
// build as a brand-new, unauthorized app and silently fail the keychain
// read. Using -A keeps the saved session/credentials readable across
// rebuilds while still never leaving the local machine.
func secSet(service, account, value string) error {
	cmd := exec.Command("/usr/bin/security", "add-generic-password",
		"-a", account, "-s", service, "-w", value, "-U", "-A")
	var errOut bytes.Buffer
	cmd.Stderr = &errOut
	if err := cmd.Run(); err != nil {
		return errors.New("keychain write failed: " + strings.TrimSpace(errOut.String()))
	}
	return nil
}

// secDelete removes a generic password item. Deleting a missing item is not
// an error.
func secDelete(service, account string) error {
	cmd := exec.Command("/usr/bin/security", "delete-generic-password", "-a", account, "-s", service)
	var errOut bytes.Buffer
	cmd.Stderr = &errOut
	if err := cmd.Run(); err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok && exitErr.ExitCode() == errSecItemNotFound {
			return nil
		}
		return errors.New("keychain delete failed: " + strings.TrimSpace(errOut.String()))
	}
	return nil
}
