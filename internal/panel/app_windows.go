package panel

import (
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

var findApp = func() int {
	list, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return 0
	}
	defer windows.CloseHandle(list)
	all := map[int]process{}
	entry := windows.ProcessEntry32{}
	entry.Size = uint32(unsafe.Sizeof(entry))
	for err = windows.Process32First(list, &entry); err == nil; err = windows.Process32Next(list, &entry) {
		all[int(entry.ProcessID)] = process{int(entry.ParentProcessID), windows.UTF16ToString(entry.ExeFile[:])}
	}
	return climb(os.Getppid(), func(pid int) (process, bool) { p, ok := all[pid]; return p, ok })
}
