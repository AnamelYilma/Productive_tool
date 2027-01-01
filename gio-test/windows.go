package main

import (
	"encoding/base64"
	"encoding/xml"
	"fmt"
	"image/color"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"

	"git.sr.ht/~jackmordaunt/go-toast/v2/wintoast"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// showError reports a failed start: the app has no console, so a log line alone would be invisible.
func showError(err error) {
	text, _ := windows.UTF16PtrFromString(err.Error())
	title, _ := windows.UTF16PtrFromString("ProA could not start")
	_, _ = windows.MessageBox(0, text, title, windows.MB_ICONERROR)
}

// sharpPixels tells Windows that the whole app works in real pixels. Gio says so for its window only, and then
// Windows divides mouse positions by the display scale while a button is held: drags end up in the wrong place.
func sharpPixels() {
	const perMonitorV2 = ^uintptr(3) // DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2, -4
	_, _, _ = windows.NewLazySystemDLL("user32.dll").NewProc("SetProcessDpiAwarenessContext").Call(perMonitorV2)
}

// colorTitleBar gives the title bar the colors of the app and hides the name and icon in it: the app shows its own
// right below. Windows keeps the buttons, so moving, snapping and resizing work as usual.
func colorTitleBar(hwnd uintptr, bg, ink, edge color.NRGBA, dark bool) {
	set := windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute")
	attr := func(id uintptr, v uint32) { _, _, _ = set.Call(hwnd, id, uintptr(unsafe.Pointer(&v)), 4) }
	bgr := func(c color.NRGBA) uint32 { return uint32(c.R) | uint32(c.G)<<8 | uint32(c.B)<<16 }
	mode := uint32(0)
	if dark {
		mode = 1
	}
	attr(20, mode) // light or dark buttons
	attr(34, bgr(edge))
	attr(35, bgr(bg))
	attr(36, bgr(ink))
	const nonClient, noCaption, noIcon = 1, 1, 2 | 4
	opts := [2]uint32{noCaption | noIcon, noCaption | noIcon} // which to set, and which of them are meant
	_, _, _ = windows.NewLazySystemDLL("uxtheme.dll").NewProc("SetWindowThemeAttribute").Call(hwnd, nonClient, uintptr(unsafe.Pointer(&opts)), unsafe.Sizeof(opts))
}

// protect encrypts a secret so that only this Windows user on this PC can read it.
func protect(secret string) (string, error) {
	in := []byte(secret)
	var out windows.DataBlob
	if err := windows.CryptProtectData(&windows.DataBlob{Size: uint32(len(in)), Data: &in[0]}, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out); err != nil {
		return "", err
	}
	defer func() { _, _ = windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data))) }()
	return base64.StdEncoding.EncodeToString(unsafe.Slice(out.Data, out.Size)), nil
}

func unprotect(stored string) (string, error) {
	in, err := base64.StdEncoding.DecodeString(stored)
	if err != nil || len(in) == 0 {
		return "", fmt.Errorf("unreadable secret")
	}
	var out windows.DataBlob
	if err := windows.CryptUnprotectData(&windows.DataBlob{Size: uint32(len(in)), Data: &in[0]}, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out); err != nil {
		return "", err
	}
	defer func() { _, _ = windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data))) }()
	return string(unsafe.Slice(out.Data, out.Size)), nil
}

// systemDark reports whether Windows shows apps in dark mode.
func systemDark() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue("AppsUseLightTheme")
	return err == nil && v == 0
}

// animationsOn follows the Windows "Animation effects" setting.
func animationsOn() bool {
	const getClientAreaAnimation = 0x1042
	on := int32(1)
	_, _, _ = windows.NewLazySystemDLL("user32.dll").NewProc("SystemParametersInfoW").Call(getClientAreaAnimation, 0, uintptr(unsafe.Pointer(&on)), 0)
	return on != 0
}

const toastID = "ProA"

// setupNotifications registers the app with Windows. onClick runs when a notification is pressed.
func setupNotifications(onClick func()) {
	exe, _ := os.Executable()
	// The name shown on notifications. SetAppData would use the ID, but keeps a name that is already there.
	if k, _, err := registry.CreateKey(registry.CURRENT_USER, `SOFTWARE\Classes\AppUserModelId\`+toastID, registry.SET_VALUE); err == nil {
		_ = k.SetStringValue("DisplayName", "ProA")
		k.Close()
	}
	if err := wintoast.SetAppData(wintoast.AppData{
		AppID: toastID, GUID: "{6C1B2B0E-5B0D-4B53-9C41-6E1E1F0B7A52}", ActivationExe: exe,
	}); err != nil {
		log.Printf("windows notifications unavailable, reminders stay in the app: %v", err)
	}
	wintoast.SetActivationCallback(func(string, string, []wintoast.UserData) { onClick() })
}

func notify(title, body string) error {
	esc := func(s string) string {
		var b strings.Builder
		_ = xml.EscapeText(&b, []byte(s))
		return b.String()
	}
	return wintoast.Push(toastID, `<toast activationType="foreground" launch="open"><visual><binding template="ToastGeneric"><text>`+
		esc(title)+`</text><text>`+esc(body)+`</text></binding></visual></toast>`)
}

type openFileName struct {
	size                       uint32
	owner, instance            uintptr
	filter, customFilter       *uint16
	maxCustomFilter, filterIdx uint32
	file                       *uint16
	maxFile                    uint32
	fileTitle                  *uint16
	maxFileTitle               uint32
	initialDir, title          *uint16
	flags                      uint32
	fileOffset, fileExtension  uint16
	defExt                     *uint16
	custData, hook             uintptr
	templateName               *uint16
	reserved                   uintptr
	reserved2, flagsEx         uint32
}

// jsonFileDialog asks for a JSON file. It returns "" when cancelled, and blocks, so call it off the window goroutine.
func jsonFileDialog(owner uintptr, save bool, title, name string) (string, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	const overwritePrompt, noChangeDir, pathMustExist, fileMustExist = 0x2, 0x8, 0x800, 0x1000

	buf := make([]uint16, 4096)
	copy(buf, syscall.StringToUTF16(name))
	filter := []uint16{}
	for _, s := range []string{"JSON Files (*.json)", "*.json", ""} {
		filter = append(filter, syscall.StringToUTF16(s)...)
	}
	titlePtr, _ := windows.UTF16PtrFromString(title)
	ext, _ := windows.UTF16PtrFromString("json")
	o := openFileName{owner: owner, filter: &filter[0], file: &buf[0], maxFile: uint32(len(buf)), title: titlePtr, defExt: ext, flags: noChangeDir | pathMustExist}
	o.size = uint32(unsafe.Sizeof(o))
	dll, proc := windows.NewLazySystemDLL("comdlg32.dll"), "GetOpenFileNameW"
	if save {
		proc = "GetSaveFileNameW"
		o.flags |= overwritePrompt
	} else {
		o.flags |= fileMustExist
	}
	if ok, _, _ := dll.NewProc(proc).Call(uintptr(unsafe.Pointer(&o))); ok == 0 {
		if code, _, _ := dll.NewProc("CommDlgExtendedError").Call(); code != 0 {
			return "", fmt.Errorf("file dialog failed (code %#x)", code)
		}
		return "", nil
	}
	return filepath.Clean(windows.UTF16ToString(buf)), nil
}
