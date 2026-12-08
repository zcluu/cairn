//go:build windows

package main

import (
	"os"
	"syscall"
)

/* 桌面壳把 PID 传进来，壳一退出（含被强杀），服务跟着退，
   免得留下孤儿进程占着端口和数据库。 */

var (
	kernel32       = syscall.NewLazyDLL("kernel32.dll")
	procOpenProc   = kernel32.NewProc("OpenProcess")
	procWaitForOne = kernel32.NewProc("WaitForSingleObject")
	procCloseHand  = kernel32.NewProc("CloseHandle")
)

const (
	synchronize = 0x00100000
	infinite    = 0xFFFFFFFF
)

func watchParent(pid int) {
	h, _, _ := procOpenProc.Call(uintptr(synchronize), 0, uintptr(pid))
	if h == 0 {
		os.Exit(0)
		return
	}
	go func() {
		procWaitForOne.Call(h, infinite)
		procCloseHand.Call(h)
		os.Exit(0)
	}()
}
