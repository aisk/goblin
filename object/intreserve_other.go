//go:build !unix && !windows

package object

import "unsafe"

// Without a way to reserve address space every Int is a heap cell.
func reserveAddressSpace(uintptr) (unsafe.Pointer, bool) { return nil, false }
