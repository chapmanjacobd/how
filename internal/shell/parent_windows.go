//go:build windows

package shell

import "golang.org/x/sys/windows"

// parentShellName returns the executable path of the process that started how.
// PowerShell and cmd both inherit PSModulePath on Windows, so the parent is a
// more reliable signal than the environment.
func parentShellName() string {
	parent := windows.Getppid()
	if parent <= 0 {
		return ""
	}
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(parent))
	if err != nil {
		return ""
	}
	defer func() { _ = windows.CloseHandle(handle) }()

	buf := make([]uint16, windows.MAX_PATH)
	size := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(handle, 0, &buf[0], &size); err != nil {
		return ""
	}
	return windows.UTF16ToString(buf[:size])
}
