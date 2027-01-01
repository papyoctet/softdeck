package main

import (
	"os"
	"runtime"
	"unsafe"
)

func ioctlSetup(f *os.File, req uintptr) error {
	s := struct {
		bus, vendor, product, version uint16
		name                          [80]byte
		ff                            uint32
	}{bus: 3, vendor: 0x1209, product: 0x5d5d, version: 1}
	copy(s.name[:], "SoftDeck")
	err := ioctl(f, req, uintptr(unsafe.Pointer(&s)))
	runtime.KeepAlive(&s)
	return err
}
