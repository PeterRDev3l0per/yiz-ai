//go:build !windows

package guard

const python = "python3"

func shell() string { return "sh" }
