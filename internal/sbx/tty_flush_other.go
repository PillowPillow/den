//go:build !darwin && !linux

package sbx

// flushInput does nothing here: den ships for darwin and linux only, and this file only keeps
// the windows typecheck building.
func flushInput(int) error { return nil }
