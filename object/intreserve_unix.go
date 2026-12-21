//go:build unix

package object

import (
	"syscall"
	"unsafe"
)

// reserveAddressSpace reserves size bytes of address space that is never
// accessible and never committed: PROT_NONE with MAP_NORESERVE costs only a
// kernel mapping entry, no memory and no page tables.
func reserveAddressSpace(size uintptr) (unsafe.Pointer, bool) {
	b, err := syscall.Mmap(-1, 0, int(size), syscall.PROT_NONE, syscall.MAP_PRIVATE|syscall.MAP_ANON|mapNoReserve)
	if err != nil || len(b) == 0 {
		return nil, false
	}
	return unsafe.Pointer(unsafe.SliceData(b)), true
}
