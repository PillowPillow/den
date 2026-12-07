package sbx

import "golang.org/x/sys/unix"

// flushInput is tcflush(fd, TCIFLUSH): libc passes FREAD to TIOCFLUSH by pointer.
func flushInput(fd int) error {
	return unix.IoctlSetPointerInt(fd, unix.TIOCFLUSH, 1)
}
