//go:build !windows

package main

import (
	"os"
	"syscall"
	"time"
)

// 非 Windows 上退化成轮询：父进程没了就自己退出。
func watchParent(pid int) {
	go func() {
		for {
			time.Sleep(3 * time.Second)
			if err := syscall.Kill(pid, 0); err != nil {
				os.Exit(0)
			}
		}
	}()
}
