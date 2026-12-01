//go:build !windows

package kroko

import "os/exec"

const krokoServerName = "kroko-onnx-online-websocket-server"

func hideKrokoProConsole(cmd *exec.Cmd) {}
