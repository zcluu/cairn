package api

import (
	"encoding/base64"
	"fmt"
	"os"
	"researchd/internal/auth"
	"researchd/internal/store"
	"strings"
)

func mcpToolsFile() []map[string]any {
	return []map[string]any{
		// ---------------------------------------------------------- 文件
		mcpTool("file_list", "列出文件库", map[string]any{}),
		mcpTool("file_upload", "上传一个小文件（base64，最大 64MB）", map[string]any{
			"name": mcpStr("文件名，带扩展名"), "content_base64": mcpStr("文件内容的 base64"),
			"mount": mcpStr("挂到哪个分类，默认未分类"),
		}, "name", "content_base64"),
		mcpTool("file_upload_ticket", "生成一条 10 分钟有效的上传命令，适合大文件：字节不经过模型，传完直接给文件 id", map[string]any{
			"name": mcpStr("文件名，带扩展名"), "mount": mcpStr("挂到哪个分类，默认未分类"),
		}, "name"),
		mcpTool("file_delete", "从文件库删除一个文件", map[string]any{"id": mcpStr("文件 id")}, "id"),
	}
}

func (s *Server) mcpFile(name string, a args, base string) (string, bool) {
	switch name {
	case "file_list":
		list, err := s.st.Files()
		if err != nil {
			return mcpFail(err.Error())
		}
		return mcpOK(list)

	case "file_upload":
		name, b64 := a.str("name"), a.str("content_base64")
		if name == "" || b64 == "" {
			return mcpFail("name 和 content_base64 必填")
		}
		if i := strings.Index(b64, ","); strings.HasPrefix(b64, "data:") && i > 0 {
			b64 = b64[i+1:]
		}
		data, err := base64.StdEncoding.DecodeString(b64)
		if err != nil {
			return mcpFail("content_base64 解码失败")
		}
		if len(data) > 64<<20 {
			return mcpFail("文件不能超过 64MB")
		}
		id, err := s.saveFile(name, a.str("mount"), data)
		if err != nil {
			return mcpFail(err.Error())
		}
		return mcpOK(map[string]string{"id": id})

	case "file_upload_ticket":
		name := a.str("name")
		if name == "" {
			return mcpFail("name 必填")
		}
		mount := a.str("mount")
		if mount == "" {
			mount = "未分类"
		}
		ticket, exp := s.auth.SignTicket(name, mount, auth.TicketTTL)
		link := base + "/api/upload?ticket=" + ticket
		return fmt.Sprintf("上传地址（10 分钟内有效，到期 %s）：\n%s\n\n在 shell 里执行，字节不经过模型：\n"+
			"curl -X PUT --data-binary @\"<本地文件路径>\" \"%s\"\n\n返回里带文件 id 和下载地址。",
			exp.In(store.CST).Format("2006-01-02 15:04"), link, link), false

	case "file_delete":
		id := a.str("id")
		if id == "" {
			return mcpFail("id 必填")
		}
		if _, p, err := s.st.FilePath(id); err == nil && p != "" {
			_ = os.Remove(p)
		}
		if err := s.st.DeleteFile(id); err != nil {
			return mcpFail(err.Error())
		}
		s.hub.Broadcast("files")
		return mcpOK(map[string]string{"ok": "true"})
	}
	return mcpFail("未知工具：" + name)
}

func (s *Server) saveFile(name, mount string, data []byte) (string, error) {
	return s.writeUpload(name, mount, "MCP", "", data)
}
