package platform

import (
	"bytes"
	"os"
	"strconv"
	"unsafe"

	"golang.org/x/sys/unix"
)

// processes reads the process table from /proc.
func processes() ([]process, error) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil, err
	}
	var table []process
	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil {
			continue
		}
		stat, err := os.ReadFile("/proc/" + entry.Name() + "/stat")
		if err != nil {
			continue // the process exited meanwhile
		}
		// The command name sits between parentheses and may hold any
		// character, so the fields start after the last parenthesis.
		// Field 4 (index 1) is ppid; field 22 (index 19) is starttime.
		end := bytes.LastIndexByte(stat, ')')
		if end < 0 {
			continue
		}
		fields := bytes.Fields(stat[end+1:])
		if len(fields) < 20 {
			continue
		}
		ppid, _ := strconv.Atoi(string(fields[1]))
		start, err := strconv.ParseInt(string(fields[19]), 10, 64)
		if err != nil {
			continue
		}
		table = append(table, process{pid: pid, ppid: ppid, start: processStart{sub: start}, zombie: string(fields[0]) == "Z"})
	}
	return table, nil
}

// BecomeSubreaper makes this process adopt every orphan among its
// descendants, so that cleanup still finds a descendant whose parent exited.
func BecomeSubreaper() error {
	return unix.Prctl(unix.PR_SET_CHILD_SUBREAPER, 1, 0, 0, 0)
}

// PreserveSubreaper records the process's current subreaper flag and returns a
// function that restores it. In-process tests that invoke runner.Run call it so
// the test binary does not remain a subreaper for later tests.
func PreserveSubreaper() func() {
	var prev int32
	if _, _, errno := unix.Syscall6(unix.SYS_PRCTL, unix.PR_GET_CHILD_SUBREAPER, uintptr(unsafe.Pointer(&prev)), 0, 0, 0, 0); errno != 0 {
		return func() {}
	}
	return func() {
		if prev == 0 {
			_ = unix.Prctl(unix.PR_SET_CHILD_SUBREAPER, 0, 0, 0, 0)
		}
	}
}
