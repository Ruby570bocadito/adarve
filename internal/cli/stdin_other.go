//go:build !windows && !linux

package cli

import "os"

func discardPendingInput() {}

func isTerminal(f *os.File) bool {
	st, err := f.Stat()
	return err == nil && st.Mode()&os.ModeCharDevice != 0
}
