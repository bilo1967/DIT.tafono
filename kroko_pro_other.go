//go:build !windows

package main

import "os/exec"

func hideKrokoProConsole(cmd *exec.Cmd) {}
