//go:build windows

package kroko

import (
 "os/exec"
 "syscall"
)

// The Kroko Pro server is a console application. Launch it without creating
// a visible command prompt from the SA.DIT graphical application.
const krokoServerName = "kroko-onnx-online-websocket-server.exe"

func hideKrokoProConsole(cmd *exec.Cmd) {
 cmd.SysProcAttr = &syscall.SysProcAttr{
  HideWindow: true,
  CreationFlags: 0x08000000, // CREATE_NO_WINDOW
 }
}
