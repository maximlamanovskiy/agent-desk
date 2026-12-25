package codex

import (
	"os"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

func processInfo(pid int) (time.Time, bool) {
	raw, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return time.Time{}, false
	}
	index := strings.LastIndexByte(string(raw), ')')
	fields := strings.Fields(string(raw[index+1:]))
	if index < 0 || len(fields) < 20 {
		return time.Time{}, false
	}
	if fields[0] == "Z" || fields[0] == "X" {
		return time.Time{}, true
	}
	ticks, err := strconv.ParseInt(fields[19], 10, 64)
	var uptime unix.Timespec
	now := time.Now()
	if err != nil || unix.ClockGettime(unix.CLOCK_BOOTTIME, &uptime) != nil {
		return time.Time{}, false
	}
	const userHz = 100
	return now.Add(time.Duration(ticks)*(time.Second/userHz) - time.Duration(uptime.Nano())), false
}
