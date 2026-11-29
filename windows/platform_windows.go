package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
	"unsafe"
)

var (
	crypt32       = syscall.NewLazyDLL("crypt32.dll")
	kernel32      = syscall.NewLazyDLL("kernel32.dll")
	user32        = syscall.NewLazyDLL("user32.dll")
	procProtect   = crypt32.NewProc("CryptProtectData")
	procUnprotect = crypt32.NewProc("CryptUnprotectData")
	procLocalFree = kernel32.NewProc("LocalFree")
	procMsgBox    = user32.NewProc("MessageBoxW")

	procEnumWindows   = user32.NewProc("EnumWindows")
	procGetWindowText = user32.NewProc("GetWindowTextW")
	procGetClassName  = user32.NewProc("GetClassNameW")
	procIsVisible     = user32.NewProc("IsWindowVisible")
	procIsZoomed      = user32.NewProc("IsZoomed")
	procShowWindow    = user32.NewProc("ShowWindow")
	procSetForeground = user32.NewProc("SetForegroundWindow")
)

type dataBlob struct {
	size uint32
	data *byte
}

// dpapi ver- bzw. entschlüsselt mit dem Schlüssel des Windows-Benutzerkontos.
func dpapi(proc *syscall.LazyProc, in []byte) ([]byte, error) {
	if len(in) == 0 {
		return nil, errors.New("leere Daten")
	}
	src := dataBlob{uint32(len(in)), &in[0]}
	var dst dataBlob
	const uiForbidden = 1
	r, _, err := proc.Call(uintptr(unsafe.Pointer(&src)), 0, 0, 0, 0, uiForbidden, uintptr(unsafe.Pointer(&dst)))
	if r == 0 {
		return nil, err
	}
	defer procLocalFree.Call(uintptr(unsafe.Pointer(dst.data)))
	return append([]byte(nil), unsafe.Slice(dst.data, dst.size)...), nil
}

func protect(b []byte) ([]byte, error)   { return dpapi(procProtect, b) }
func unprotect(b []byte) ([]byte, error) { return dpapi(procUnprotect, b) }

func endpoints() (string, string) {
	return "https://xmldata.qrz.com/xml/current/", "https://tile.openstreetmap.org"
}

func updateAPIBase() string { return "https://api.github.com" }

func bnetzaURL() string { return "https://ans.bundesnetzagentur.de/Amateurfunk/Rufzeichen.aspx" }

func showError(msg string) {
	t, _ := syscall.UTF16PtrFromString("QRZ Viewer")
	m, _ := syscall.UTF16PtrFromString(msg)
	procMsgBox.Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), 0x10)
}

// found sammelt die Treffer von enumCallback. Zugriff nur aus appWindows.
var found []uintptr

// Callbacks sind in Go begrenzt, deshalb wird nur einer angelegt.
var enumCallback = syscall.NewCallback(func(hwnd, _ uintptr) uintptr {
	if v, _, _ := procIsVisible.Call(hwnd); v == 0 {
		return 1
	}
	var title, class [128]uint16
	procGetWindowText.Call(hwnd, uintptr(unsafe.Pointer(&title[0])), uintptr(len(title)))
	procGetClassName.Call(hwnd, uintptr(unsafe.Pointer(&class[0])), uintptr(len(class)))
	// Nur das eigene Fenster: exakter Titel in Edge oder Chrome.
	if syscall.UTF16ToString(title[:]) == "QRZ Viewer" && syscall.UTF16ToString(class[:]) == "Chrome_WidgetWin_1" {
		found = append(found, hwnd)
	}
	return 1
})

func appWindows() []uintptr {
	found = nil
	procEnumWindows.Call(enumCallback, 0)
	return found
}

// maximize wartet auf das neue Programmfenster und vergrößert es. Die
// Startoptionen des Browsers wirken nicht, wenn er bereits läuft.
func maximize(before []uintptr) {
	old := map[uintptr]bool{}
	for _, h := range before {
		old[h] = true
	}
	const swMaximize = 3
	for i := 0; i < 150; i++ { // höchstens 15 Sekunden
		time.Sleep(100 * time.Millisecond)
		for _, h := range appWindows() {
			if old[h] {
				continue
			}
			// Der Browser stellt kurz nach dem Öffnen ggf. die alte Größe her.
			for j := 0; j < 4; j++ {
				if z, _, _ := procIsZoomed.Call(h); z == 0 {
					procShowWindow.Call(h, swMaximize)
					procSetForeground.Call(h)
				}
				time.Sleep(300 * time.Millisecond)
			}
			return
		}
	}
}

// openWindow öffnet die Oberfläche als eigenes Fenster in Edge oder Chrome,
// ersatzweise im Standardbrowser.
func openWindow(url string) {
	roots := []string{os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramFiles"), os.Getenv("LocalAppData")}
	for _, rel := range []string{`Microsoft\Edge\Application\msedge.exe`, `Google\Chrome\Application\chrome.exe`} {
		for _, root := range roots {
			if root == "" {
				continue
			}
			exe := filepath.Join(root, rel)
			if _, err := os.Stat(exe); err == nil {
				before := appWindows()
				if exec.Command(exe, "--app="+url, "--start-maximized").Start() == nil {
					maximize(before)
					return
				}
			}
		}
	}
	rundll := filepath.Join(os.Getenv("SystemRoot"), "System32", "rundll32.exe")
	if err := exec.Command(rundll, "url.dll,FileProtocolHandler", url).Start(); err != nil {
		showError("Es konnte kein Browser gestartet werden: " + err.Error())
		os.Exit(1)
	}
}
