//go:build windows

package disk

import "golang.org/x/sys/windows"

func usage(path string) (free, total uint64, ok bool) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, 0, false
	}
	var avail, all, totalFree uint64
	if windows.GetDiskFreeSpaceEx(p, &avail, &all, &totalFree) != nil {
		return 0, 0, false
	}
	return avail, all, true
}
