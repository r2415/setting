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

	expandWin := func(s string) string {
		exp, err := registry.ExpandString(s)
		if err != nil {
			return s
		}
		return exp
	}

	curUser := val
	changedAny := false
	for i := len(dirs) - 1; i >= 0; i-- {
		if next, ok := updatePathStringWithExpand(curUser, dirs[i], true, ";", expandWin); ok {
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

// RemoveUserPath strips entries under root and any explicit extra paths from HKCU\Environment Path
// and the current process PATH.
func RemoveUserPath(root string, extra []string) error {
	key, _, err := registry.CreateKey(registry.CURRENT_USER, `Environment`, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()

	val, valType, err := key.GetStringValue("Path")
	if err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}

	clean := func(p string) string {
		out := RemovePathUnder(p, root, ";")
		for _, ex := range extra {
			if ex != "" {
				out = RemovePathUnder(out, ex, ";")
			}
		}
		return out
	}

	if err == nil {
		next := clean(val)
		if next != val {
			if valType == registry.SZ {
				if err := key.SetStringValue("Path", next); err != nil {
					return err
				}
			} else {
				if err := key.SetExpandStringValue("Path", next); err != nil {
					return err
				}
			}
			broadcastEnvChange()
		}
	}

	return os.Setenv("PATH", clean(os.Getenv("PATH")))
}
