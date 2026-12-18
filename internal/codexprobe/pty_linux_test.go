package codexprobe

import (
	"strconv"
	"testing"

	"golang.org/x/sys/unix"
)

func slavePath(t *testing.T, fd int) string {
	check(t, unix.IoctlSetPointerInt(fd, unix.TIOCSPTLCK, 0))
	n, err := unix.IoctlGetInt(fd, unix.TIOCGPTN)
	check(t, err)
	return "/dev/pts/" + strconv.Itoa(n)
}
