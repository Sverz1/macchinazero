package main

import (
	"encoding/binary"
	"fmt"
	"syscall"
)

// Darwin's struct loadavg has three 32-bit samples and an aligned long
// scale. Sysctl strips a trailing NUL even for binary values.
func systemLoad() string {
	raw, err := syscall.Sysctl("vm.loadavg")
	if err != nil || len(raw) < 23 {
		return ""
	}
	data := append([]byte(raw), 0)
	scale := float64(binary.NativeEndian.Uint64(data[16:]))
	if scale == 0 {
		return ""
	}
	load := func(i int) float64 {
		return float64(binary.NativeEndian.Uint32(data[4*i:])) / scale
	}
	return fmt.Sprintf("%.2f  %.2f  %.2f", load(0), load(1), load(2))
}
