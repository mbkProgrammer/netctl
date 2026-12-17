//go:build windows

package syswin

import (
	"fmt"
	"os"
	"strings"

	"golang.org/x/sys/windows"
)

// IsAdmin returns true if the current process is running with elevated (Administrator) privileges.
func IsAdmin() bool {
	return windows.GetCurrentProcessToken().IsElevated()
}

// RelaunchAsAdmin launches a new elevated instance of the current executable via UAC.
func RelaunchAsAdmin() error {
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("cannot locate executable: %w", err)
	}
	cwd, err := os.Getwd()
	if err != nil {
		cwd = ""
	}

	var quotedArgs []string
	for _, a := range os.Args[1:] {
		if strings.ContainsAny(a, " \t\"") {
			escaped := strings.ReplaceAll(a, `"`, `\"`)
			quotedArgs = append(quotedArgs, `"`+escaped+`"`)
		} else {
			quotedArgs = append(quotedArgs, a)
		}
	}
	argsStr := strings.Join(quotedArgs, " ")

	verbPtr, err := windows.UTF16PtrFromString("runas")
	if err != nil {
		return err
	}
	exePtr, err := windows.UTF16PtrFromString(exe)
	if err != nil {
		return err
	}
	var argsPtr *uint16
	if argsStr != "" {
		argsPtr, err = windows.UTF16PtrFromString(argsStr)
		if err != nil {
			return err
		}
	}
	var cwdPtr *uint16
	if cwd != "" {
		cwdPtr, err = windows.UTF16PtrFromString(cwd)
		if err != nil {
			return err
		}
	}

	if err := windows.ShellExecute(0, verbPtr, exePtr, argsPtr, cwdPtr, windows.SW_SHOWNORMAL); err != nil {
		return fmt.Errorf("elevation cancelled or failed: %w", err)
	}
	return nil
}
