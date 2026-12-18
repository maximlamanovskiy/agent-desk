package codexprobe

import (
	"syscall"
	"testing"
	"unsafe"

	"golang.org/x/sys/unix"
)

func slavePath(t *testing.T, fd int) string {
	check(t, unix.IoctlSetInt(fd, unix.TIOCPTYGRANT, 0))
	check(t, unix.IoctlSetInt(fd, unix.TIOCPTYUNLK, 0))
	var name [128]byte
	_, _, errno := unix.Syscall(syscall.SYS_IOCTL, uintptr(fd), unix.TIOCPTYGNAME, uintptr(unsafe.Pointer(&name[0])))
	if errno != 0 {
		t.Fatal(errno)
	}
	return unix.ByteSliceToString(name[:])
}
