//go:build !windows

package hardware

// System details are only collected on Windows so far; empty fields mean unknown.
func systemInfo() System { return System{} }
