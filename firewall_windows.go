package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

// The elevated process has two fixed operations. No paths or scripts come from
// the user, and the receiving process itself does not need elevation.
const firewallScript = `
$ErrorActionPreference = 'Stop'
Import-Module -Name (Join-Path $PSHOME 'Modules\NetSecurity\NetSecurity.psd1')
$app = $env:QUIETCLIP_EXE
$base = 'QuietClip-' + $env:QUIETCLIP_ID
$names = ($base + '-Text'),($base + '-Discovery')
$remove = $env:QUIETCLIP_ACTION -eq '--remove-network'
$shared = @{Program=$app; Direction='Inbound'; Enabled='True'; Action='Allow'; Profile=@('Private','Public'); RemoteAddress='LocalSubnet'; EdgeTraversalPolicy='Block'}
$added = @()
try {
 foreach ($name in $names) {
  $old = Get-NetFirewallRule -Name $name -ErrorAction SilentlyContinue
  if ($old) {
   if ((Get-NetFirewallApplicationFilter -AssociatedNetFirewallRule $old).Program -ne $app) {throw 'Other program'}
   if ($remove) {Remove-NetFirewallRule -Name $name}
   elseif ($old.Action -ne 'Allow' -or $old.Enabled -ne 'True') {throw 'Disabled rule'}
   continue
  }
  if ($remove) {continue}
  if ($name -eq $names[0]) {
   New-NetFirewallRule @shared -Name $name -DisplayName 'QuietClip - text from iPhone' -Protocol TCP -LocalPort 47831 -LocalAddress '10.0.0.0/8','172.16.0.0/12','192.168.0.0/16' | Out-Null
  } else {
   New-NetFirewallRule @shared -Name $name -DisplayName 'QuietClip - local discovery' -Protocol UDP -LocalPort 5353 -LocalAddress '224.0.0.251' | Out-Null
  }
  $added += $name
 }
} catch {
 foreach ($name in $added) {Remove-NetFirewallRule -Name $name -ErrorAction SilentlyContinue}
 exit 1
}
exit 0
`

func installID(path string) string {
	digest := sha256.Sum256([]byte(strings.ToLower(filepath.Clean(path))))
	return fmt.Sprintf("%x", digest[:8])
}
func networkHelper(action string) int {
	if (action != "--allow-network" && action != "--remove-network") || call(shell, "IsUserAnAdmin") == 0 {
		return 1
	}
	exe, err := os.Executable()
	if err != nil {
		return 1
	}
	var buf [512]uint16
	n := call(kernel, "GetSystemDirectoryW", ptr(&buf[0]), uintptr(len(buf)))
	if n == 0 || n >= uintptr(len(buf)) {
		return 1
	}
	system := syscall.UTF16ToString(buf[:])
	cmd := exec.Command(filepath.Join(system, "WindowsPowerShell", "v1.0", "powershell.exe"), "-NoLogo", "-NoProfile", "-NonInteractive", "-Command", firewallScript)
	cmd.Dir = system
	cmd.Env = append(os.Environ(), "QUIETCLIP_EXE="+exe, "QUIETCLIP_ID="+installID(exe), "QUIETCLIP_ACTION="+action)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if cmd.Run() != nil {
		return 1
	}
	return 0
}

type executeInfo struct {
	size, mask                    uint32
	owner                         uintptr
	verb, file, args, workingDir  *uint16
	show                          int32
	instance, list, cls, registry uintptr
	hotkey                        uint32
	icon                          uintptr
	process                       syscall.Handle
}

func askWindows(owner uintptr, remove bool) bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	action := "--allow-network"
	if remove {
		action = "--remove-network"
	}
	info := executeInfo{mask: 0x40 | 0x100 | 0x400, owner: owner, verb: wide("runas"), file: wide(exe), args: wide(action)}
	info.size = uint32(unsafe.Sizeof(info))
	success := call(shell, "ShellExecuteExW", ptr(&info))
	runtime.KeepAlive(&info)
	if success == 0 || info.process == 0 {
		return false
	}
	defer syscall.CloseHandle(info.process)
	if w, e := syscall.WaitForSingleObject(info.process, syscall.INFINITE); e != nil || w != 0 {
		return false
	}
	var code uint32
	return syscall.GetExitCodeProcess(info.process, &code) == nil && code == 0
}
