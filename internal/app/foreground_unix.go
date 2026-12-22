//go:build !windows

package app

import "os/exec"

// raiseGameWindow is a no-op on macOS and Linux: their window managers accept
// the emulator's own raise/focus at startup (macOS's SDL quirk is already
// worked around inside DOSBox Staging itself).
func raiseGameWindow(*exec.Cmd) {}
