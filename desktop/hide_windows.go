//go:build windows

package main

import (
	"os/exec"
	"syscall"
)

// hideConsole 让控制台子进程不弹黑窗；CREATE_NO_WINDOW 沿用子进程标准句柄，
// 服务端日志仍经管道回到本进程。
func hideConsole(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
}
