//go:build windows

package main

import (
 "os/exec"
 "syscall"
)

// The Kroko Pro server is a console application. Launch it without creating
// a visible command prompt from the SA.DIT graphical application.
func hideKrokoProConsole(cmd *exec.Cmd) {
 cmd.SysProcAttr = &syscall.SysProcAttr{
  HideWindow: true,
  CreationFlags: 0x08000000, // CREATE_NO_WINDOW
 }
}
