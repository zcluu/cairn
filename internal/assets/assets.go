// Package assets 放要对外直接下载的小文件：钩子安装脚本和客户端。
// 它们会被嵌进二进制，通过 /install-hooks.sh、/install-hooks.ps1、/rd_hook.py 提供。
package assets

import (
	"embed"
)

//go:embed install.sh install.ps1 uninstall.ps1 uninstall-hooks.sh rd_hook.py cairn_mcp.py cairn_key.py
var files embed.FS

// Get 读取一个资源，不存在时返回 false。
func Get(name string) ([]byte, bool) {
	// 老名字继续能用，免得之前的链接失效
	switch name {
	case "install-hooks.sh":
		name = "install.sh"
	case "install-hooks.ps1":
		name = "install.ps1"
	case "uninstall-hooks.ps1":
		name = "uninstall.ps1"
	case "uninstall.sh":
		name = "uninstall-hooks.sh"
	}

	switch name {
	case "install.sh", "install.ps1", "uninstall.ps1", "uninstall-hooks.sh",
		"rd_hook.py", "cairn_mcp.py", "cairn_key.py":
		b, err := files.ReadFile(name)
		if err != nil {
			return nil, false
		}
		return b, true
	}
	return nil, false
}
