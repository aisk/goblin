//go:build windows

package object

import (
	"syscall"
	"unsafe"
)

var procVirtualAlloc = syscall.NewLazyDLL("kernel32.dll").NewProc("VirtualAlloc")

// reserveAddressSpace reserves size bytes of address space without
// committing any memory to it (MEM_RESERVE, PAGE_NOACCESS).
func reserveAddressSpace(size uintptr) (unsafe.Pointer, bool) {
	const memReserve, pageNoAccess = 0x2000, 0x01
	if procVirtualAlloc.Find() != nil {
		return nil, false
	}
	addr, _, _ := procVirtualAlloc.Call(0, size, memReserve, pageNoAccess)
	// Reinterpreted rather than converted: the address comes from the OS,
	// not from Go pointer arithmetic.
	return *(*unsafe.Pointer)(unsafe.Pointer(&addr)), addr != 0
}
