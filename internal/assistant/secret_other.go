//go:build !windows

package assistant

import "errors"

var errNoStore = errors.New("keys can only be stored on Windows; set the provider's environment variable instead")

func protect([]byte) ([]byte, error)   { return nil, errNoStore }
func unprotect([]byte) ([]byte, error) { return nil, errNoStore }
