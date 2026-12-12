//go:build windows

package installer

import (
	"errors"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const wmSettingChange = 0x001A
const smtoAbortIfHung = 0x0002

var (
	user32               = windows.NewLazySystemDLL("user32.dll")
	procSendMsgTimeoutW  = user32.NewProc("SendMessageTimeoutW")
)

func broadcastEnvChange() {
	envPtr, err := windows.UTF16PtrFromString("Environment")
	if err != nil {
		return
	}
	var result uintptr
	_, _, _ = procSendMsgTimeoutW.Call(
		uintptr(0xFFFF), // HWND_BROADCAST
		uintptr(wmSettingChange),
		0,
		uintptr(unsafe.Pointer(envPtr)),
		uintptr(smtoAbortIfHung),
		uintptr(2000),
		uintptr(unsafe.Pointer(&result)),
	)
}

// SetUserPath prepends dirs into HKCU\Environment Path (preserving REG_EXPAND_SZ),
// broadcasts WM_SETTINGCHANGE, and updates the current process PATH.
func SetUserPath(dirs []string) error {
	key, _, err := registry.CreateKey(registry.CURRENT_USER, `Environment`, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()

	val, valType, err := key.GetStringValue("Path")
	if err != nil {
		if !errors.Is(err, registry.ErrNotExist) {
			return err
		}
		val = ""
		valType = registry.EXPAND_SZ
	}

	curUser := val
	changedAny := false
	for i := len(dirs) - 1; i >= 0; i-- {
		if next, ok := UpdatePathString(curUser, dirs[i], true, ";"); ok {
			curUser = next
			changedAny = true
		}
	}

	if changedAny {
		if valType == registry.SZ {
			err = key.SetStringValue("Path", curUser)
		} else {
			err = key.SetExpandStringValue("Path", curUser)
		}
		if err != nil {
			return err
		}
		broadcastEnvChange()
	}

	curProc := os.Getenv("PATH")
	for i := len(dirs) - 1; i >= 0; i-- {
		if next, ok := UpdatePathString(curProc, dirs[i], true, ";"); ok {
			curProc = next
		}
	}
	return os.Setenv("PATH", curProc)
}
