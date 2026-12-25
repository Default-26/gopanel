package main

import (
	"syscall"
	"unsafe"
)

var k32 = syscall.NewLazyDLL("kernel32.dll")
var lastIdle, lastAll uint64

// metrics returns CPU %, total RAM MB and used RAM MB.
func metrics() (cpu, total, used uint64) {
	var m struct {
		Len, Load                   uint32
		Total, Avail, a, b, c, d, e uint64
	}
	m.Len = uint32(unsafe.Sizeof(m))
	k32.NewProc("GlobalMemoryStatusEx").Call(uintptr(unsafe.Pointer(&m)))
	var idle, kern, user uint64
	k32.NewProc("GetSystemTimes").Call(uintptr(unsafe.Pointer(&idle)), uintptr(unsafe.Pointer(&kern)), uintptr(unsafe.Pointer(&user)))
	mu.Lock()
	if d := kern + user - lastAll; d > 0 {
		cpu = 100 - (idle-lastIdle)*100/d
	}
	lastIdle, lastAll = idle, kern+user
	mu.Unlock()
	return cpu, m.Total >> 20, (m.Total - m.Avail) >> 20
}

// procMB returns the working set of one process in MB.
func procMB(pid int) uint64 {
	h, err := syscall.OpenProcess(0x1000, false, uint32(pid))
	if err != nil {
		return 0
	}
	defer syscall.CloseHandle(h)
	var m struct {
		Cb, Faults       uint32
		Peak, WorkingSet uintptr
		a, b, c, d, e, f uintptr
	}
	m.Cb = uint32(unsafe.Sizeof(m))
	k32.NewProc("K32GetProcessMemoryInfo").Call(uintptr(h), uintptr(unsafe.Pointer(&m)), uintptr(m.Cb))
	return uint64(m.WorkingSet) >> 20
}
