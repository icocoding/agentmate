package session

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/icocoding/agentmate/proxy/codex"
	"github.com/icocoding/agentmate/proxy/fileexport"
	"golang.org/x/sys/unix"
)

const maxFile = 12 << 20
const fileChunk = 96 << 10

var fileLinks = regexp.MustCompile(`!?\[[^\]\r\n]*\]\(\s*(<[^>\r\n]+>|[^\s()]+)(?:\s+["'][^\r\n]*?["'])?\s*\)`)
var fileLocation = regexp.MustCompile(`(?::[0-9]+(?::[0-9]+)?|#L[0-9]+(?:-L?[0-9]+)?)$`)

func filePath(value string, root bool) bool {
	return value == "" && root || value != "" && value != "." && len(value) < 4096 && utf8.ValidString(value) &&
		!strings.ContainsAny(value, "\\:") && !strings.ContainsFunc(value, unicode.IsControl) &&
		path.Clean(value) == value && filepath.IsLocal(filepath.FromSlash(value))
}

func openScopedFile(root, rel string, directory bool) (*os.File, error) {
	fd, err := unix.Open(root, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	if rel != "" {
		parts := strings.Split(rel, "/")
		for i, name := range parts {
			flags := unix.O_RDONLY | unix.O_NOFOLLOW | unix.O_CLOEXEC | unix.O_NONBLOCK
			if i+1 < len(parts) || directory {
				flags |= unix.O_DIRECTORY
			}
			next, err := unix.Openat(fd, name, flags, 0)
			_ = unix.Close(fd)
			if err != nil {
				return nil, err
			}
			fd = next
		}
	}
	return os.NewFile(uintptr(fd), filepath.Base(rel)), nil
}

// ReadFileExport exposes the existing scoped file reader to the opt-in CLI
// export server. The handler separately checks its service token.
func ReadFileExport(root, relative string, limit int) []byte {
	if !filePath(relative, false) {
		return nil
	}
	file, err := openScopedFile(root, relative, false)
	if err != nil {
		return nil
	}
	defer file.Close()
	var info unix.Stat_t
	if unix.Fstat(int(file.Fd()), &info) != nil || info.Mode&unix.S_IFMT != unix.S_IFREG ||
		info.Nlink != 1 || info.Size < 0 || info.Size > int64(limit) {
		return nil
	}
	data, err := io.ReadAll(io.LimitReader(file, int64(limit)+1))
	if err != nil || len(data) > limit {
		return nil
	}
	return data
}

func normalizeRemoteReference(value string) string {
	value = strings.ReplaceAll(strings.Trim(value, "<>"), "\\", "/")
	if fileexport.IsAbsolute(value) && !strings.HasPrefix(value, "/") {
		value = "/" + value
	}
	normalized := normalizeFileReference(value)
	if len(normalized) > 3 && normalized[0] == '/' && normalized[2] == ':' && fileexport.IsAbsolute(normalized[1:]) {
		normalized = normalized[1:]
	}
	return fileexport.CleanRemotePath(normalized)
}

func normalizeFileReference(value string) string {
	value = strings.Trim(value, "<>")
	u, err := url.Parse(fileLocation.ReplaceAllString(value, ""))
	if err != nil || u.User != nil || u.Fragment != "" || u.RawQuery != "" ||
		(u.Scheme != "" && u.Scheme != "file" && u.Scheme != "sandbox") ||
		(u.Host != "" && !(u.Scheme == "file" && u.Host == "localhost")) {
		return ""
	}
	return u.Path
}

func (e *Engine) files(ctx context.Context, device string, grants *map[string]Grant, method string, p params) Result {
	grant := e.readGrant(ctx, grants, p)
	project, ok := e.project(p.Project)
	if !ok || !grant.Read || grant.Project != p.Project || !e.grant(grants, p.Project, true).Read {
		return forbidden()
	}
	thread, denial := e.authorizedThread(ctx, grant)
	if !denial.OK {
		return denial
	}
	if method == "files.read" {
		p.Path = e.linkedFile(ctx, thread, p)
	}
	if project.Native.ID != "" {
		if method == "files.read" {
			current, err := canonicalDirectory(thread.CWD)
			if err != nil || !project.Native.ContainsThread(thread) {
				return forbidden()
			}
			project.Path = current
		} else {
			project.Path = project.Native.LocalFilesRoot(thread)
			if project.Path == "" {
				return Reject("PROJECT_FILES_UNAVAILABLE", "会话没有可用的已授权项目目录")
			}
		}
	}
	return e.scopedFiles(device, project, thread.ID, method, p)
}

func (e *Engine) scopedFiles(device string, project Project, thread string, method string, p params) Result {
	list := method == "project.files.list"
	if !filePath(p.Path, list) || p.Offset < 0 || p.Offset > maxFile {
		return Reject("FILE_UNAVAILABLE", "无法读取这个项目路径或消息文件")
	}
	scope := device + "\x00" + thread + "\x00" + method + "\x00" + p.Path + "\x00" + p.Message
	if project.Native.ID != "" && method != "files.read" {
		scope += "\x00" + project.ID + "\x00" + project.Path
	}
	cursor, ok := e.parse(scope, p.Cursor)
	if !ok {
		return Reject("CURSOR_INVALID", "文件路径已变化，请重新读取")
	}
	file, err := openScopedFile(project.Path, p.Path, list)
	if err != nil {
		return Reject("FILE_UNAVAILABLE", "无法打开此项目文件")
	}
	defer file.Close()
	if list {
		return e.fileDirectory(file, scope, cursor.After, limit(p.Limit, 64))
	}
	var info unix.Stat_t
	if unix.Fstat(int(file.Fd()), &info) != nil || info.Mode&unix.S_IFMT != unix.S_IFREG ||
		info.Nlink != 1 || info.Size > maxFile || p.Offset > int(info.Size) {
		return Reject("FILE_UNAVAILABLE", "文件无法预览或大小超过限制")
	}
	data, err := io.ReadAll(io.LimitReader(file, maxFile+1))
	if err != nil || len(data) > maxFile || p.Offset > len(data) {
		return Reject("FILE_UNAVAILABLE", "无法读取项目文件")
	}
	return e.fileData(scope, cursor, p, p.Path, data)
}

func (e *Engine) fileData(scope string, cursor pageCursor, p params, fileName string, data []byte) Result {
	digest := Fingerprint(data)
	if (p.Cursor == "" && p.Offset != 0) || (p.Cursor != "" && cursor.After != digest) {
		return Reject("CURSOR_INVALID", "文件已变化，请重新读取")
	}
	end := min(p.Offset+fileChunk, len(data))
	response := map[string]any{
		"name": path.Base(fileName), "mime": http.DetectContentType(data), "offset": p.Offset,
		"size": len(data), "data": base64.StdEncoding.EncodeToString(data[p.Offset:end]),
	}
	if end < len(data) {
		response["next_cursor"] = e.sign(scope, pageCursor{After: digest})
	}
	return success(response)
}

func messageAttachments(entry codex.Entry, text string) (string, []map[string]string) {
	var files []map[string]string
	seen := map[string]bool{}
	add := func(ref string) {
		reference := filepath.ToSlash(ref)
		if filepath.IsAbs(ref) && strings.Contains(reference, "/"+attachmentFolder+"/") && !seen[reference] {
			seen[reference] = true
			files = append(files, map[string]string{"name": filepath.Base(ref), "reference": reference})
		}
	}
	const heading = "手机附件（项目路径）\n"
	index := strings.LastIndex(text, "\n\n"+heading)
	if strings.HasPrefix(text, heading) {
		index = 0
	}
	if index >= 0 {
		appendix := strings.TrimPrefix(strings.TrimPrefix(text[index:], "\n\n"), heading)
		allPaths := true
		for _, line := range strings.Split(appendix, "\n") {
			ref, ok := strings.CutPrefix(line, "- ")
			if !ok || !filepath.IsAbs(ref) || !strings.Contains(filepath.ToSlash(ref), "/"+attachmentFolder+"/") {
				allPaths = false
				break
			}
		}
		if allPaths {
			for _, line := range strings.Split(appendix, "\n") {
				add(strings.TrimPrefix(line, "- "))
			}
			text = text[:index]
		}
	}
	for _, item := range entry.Item.Content {
		if item.Type == "localImage" {
			add(item.Path)
		}
	}
	return text, files
}

func (e *Engine) linkedFile(ctx context.Context, thread codex.Thread, p params) string {
	want := e.linkedReference(ctx, thread, p, normalizeFileReference)
	if filepath.IsAbs(want) {
		relative, err := filepath.Rel(thread.CWD, want)
		if err != nil {
			return ""
		}
		return filepath.ToSlash(relative)
	}
	return want
}

func (e *Engine) linkedReference(ctx context.Context, thread codex.Thread, p params, normalize func(string) string) string {
	want := normalize(p.FileRef)
	if want == "" || p.Message == "" || len(p.Message) > 1024 || len(p.FileRef) > 4096 {
		return ""
	}
	cursor := ""
	for range 20 {
		page, err := codex.History(ctx, e.host.Call, thread.ID, cursor, 50)
		if err != nil {
			break
		}
		for _, item := range page.Data {
			if item.TurnID+"/"+item.Item.ID != p.Message || (item.Item.Type != "agentMessage" && item.Item.Type != "userMessage" && item.Item.Type != "plan") {
				continue
			}
			text := item.Item.Text
			for _, content := range item.Item.Content {
				if content.Type == "text" {
					text += "\n" + content.Text
				}
			}
			if item.Item.Type == "userMessage" {
				_, attachments := messageAttachments(item, strings.TrimPrefix(text, "\n"))
				for _, attachment := range attachments {
					if normalize(attachment["reference"]) == want {
						return want
					}
				}
			}
			for _, link := range fileLinks.FindAllStringSubmatch(text, -1) {
				if normalize(link[1]) == want {
					return want
				}
			}
			return ""
		}
		if page.Next == "" || page.Next == cursor {
			break
		}
		cursor = page.Next
	}
	return ""
}

type fileEntry struct {
	Name      string `json:"name"`
	Directory bool   `json:"directory"`
}

func (f fileEntry) key() string {
	if f.Directory {
		return "0" + f.Name
	}
	return "1" + f.Name
}

func (e *Engine) fileDirectory(file *os.File, scope, anchor string, count int) Result {
	const limit = 16384
	entries, err := file.ReadDir(limit + 1)
	if (err != nil && !errors.Is(err, io.EOF)) || len(entries) > limit {
		return Reject("FILE_UNAVAILABLE", "无法列出项目目录")
	}
	rows := []fileEntry{}
	for _, item := range entries {
		if filePath(item.Name(), false) && (item.IsDir() || item.Type().IsRegular()) {
			if row := (fileEntry{item.Name(), item.IsDir()}); row.key() > anchor {
				rows = append(rows, row)
			}
		}
	}
	slices.SortFunc(rows, func(a, b fileEntry) int { return strings.Compare(a.key(), b.key()) })
	response := map[string]any{"entries": rows[:min(count, len(rows))]}
	if len(rows) > count {
		response["next_cursor"] = e.sign(scope, pageCursor{After: rows[count-1].key()})
	}
	return success(response)
}
