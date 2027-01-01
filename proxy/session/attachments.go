package session

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/icocoding/agentmate/proxy/codex"
	"github.com/icocoding/agentmate/proxy/dsh"
	"github.com/icocoding/agentmate/proxy/localstate"
	"golang.org/x/sys/unix"
)

const uploadMax = 8 << 20
const uploadChunk = 48 << 10
const attachmentFolder = ".agentmate-attachments"

type uploadInfo struct {
	Name string `json:"name"`
	Size int    `json:"size"`
}

func uploadName(name string) bool {
	return len(name) <= 200 && !strings.Contains(name, "/") && filePath(name, false)
}

func attachmentScope(device string, p params) string {
	return Fingerprint([]byte(device + "\x00" + p.Project + "\x00" + p.Thread))
}

func (e *Engine) putAttachment(ctx context.Context, device string, grants *map[string]Grant, p params) Result {
	g := e.grant(grants, p.Project, true)
	if p.Thread == "" {
		if !g.Create {
			return forbidden()
		}
	} else {
		thread := e.readGrant(ctx, grants, p)
		if !g.Send || !thread.Send || thread.Project != p.Project || p.Project == unassigned {
			return forbidden()
		}
		if _, allowed := e.authorizedThread(ctx, thread); !allowed.OK {
			return allowed
		}
	}
	return e.storeUpload(device, p)
}

func (e *Engine) storeUpload(device string, p params) Result {
	invalid := Reject("BAD_ATTACHMENT", "附件名称、大小或分段无效")
	if !requestID.MatchString(p.Upload) || !uploadName(p.FileName) || p.FileSize < 1 ||
		p.FileSize > uploadMax || p.Offset < 0 || p.Offset >= p.FileSize {
		return invalid
	}
	chunk, err := base64.StdEncoding.Strict().DecodeString(p.Chunk)
	if err != nil || len(chunk) == 0 || len(chunk) > uploadChunk || len(chunk) > p.FileSize-p.Offset {
		return invalid
	}
	scope := attachmentScope(device, p)
	root := filepath.Join(e.state.Path, "uploads")
	dir := filepath.Join(root, scope+"-"+p.Upload)
	meta := uploadInfo{p.FileName, p.FileSize}
	saved, err := localstate.Read(filepath.Join(dir, "info.json"), 1024)
	storage := Reject("ATTACHMENT_STORAGE", "电脑无法保存附件")
	if errors.Is(err, os.ErrNotExist) && p.Offset == 0 {
		if err := os.MkdirAll(root, 0700); err != nil {
			return storage
		}
		if !spaceForUpload(root, scope) {
			return Reject("ATTACHMENT_STORAGE", "电脑临时附件已达到上限")
		}
		if err := os.Mkdir(dir, 0700); err != nil && !errors.Is(err, os.ErrExist) {
			return storage
		}
		spool := localstate.Dir{Path: dir}
		if err := spool.Save("info.json", meta); err != nil {
			return storage
		}
	} else {
		var old uploadInfo
		if err != nil || json.Unmarshal(saved, &old) != nil || old != meta {
			return invalid
		}
	}
	file, err := openUpload(dir, unix.O_RDWR|unix.O_CREAT)
	if err != nil {
		return storage
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return storage
	}
	size := int(info.Size())
	if size < p.Offset || size > meta.Size {
		return invalid
	}
	present := min(size-p.Offset, len(chunk))
	if present > 0 {
		existing := make([]byte, present)
		if _, err := file.ReadAt(existing, int64(p.Offset)); err != nil || !bytes.Equal(existing, chunk[:present]) {
			return invalid
		}
	}
	if present < len(chunk) {
		if n, err := file.WriteAt(chunk[present:], int64(p.Offset+present)); err != nil || n != len(chunk)-present {
			return storage
		}
		if file.Sync() != nil {
			return storage
		}
	}
	return success(map[string]int{"next_offset": max(size, p.Offset+len(chunk))})
}

func openUpload(dir string, flags int) (*os.File, error) {
	d, err := openScopedFile(dir, "", true)
	if err != nil {
		return nil, err
	}
	defer d.Close()
	fd, err := unix.Openat(int(d.Fd()), "content", flags|unix.O_NOFOLLOW|unix.O_CLOEXEC|unix.O_NONBLOCK, 0600)
	if err != nil {
		return nil, err
	}
	var info unix.Stat_t
	if unix.Fstat(fd, &info) != nil || info.Mode&unix.S_IFMT != unix.S_IFREG ||
		info.Nlink != 1 || info.Mode&0077 != 0 || info.Uid != uint32(os.Geteuid()) {
		_ = unix.Close(fd)
		return nil, errors.New("invalid private upload")
	}
	return os.NewFile(uintptr(fd), "content"), nil
}

func spaceForUpload(root, scope string) bool {
	entries, err := os.ReadDir(root)
	if err != nil {
		return false
	}
	total, own := 0, 0
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		key, id, ok := strings.Cut(entry.Name(), "-")
		if !ok || len(key) != 64 || !requestID.MatchString(id) {
			continue
		}
		info, err := entry.Info()
		if err == nil && time.Since(info.ModTime()) > 24*time.Hour {
			if os.RemoveAll(filepath.Join(root, entry.Name())) == nil {
				continue
			}
		}
		total++
		if key == scope {
			own++
		}
	}
	return own < 16 && total < 128
}

type uploadedFile struct {
	id, name string
	data     []byte
}

func (e *Engine) uploadedFiles(device string, p params) ([]uploadedFile, *Failure) {
	invalid := Reject("BAD_ATTACHMENT", "附件未上传完整或已失效").Error
	if len(p.Attachments) > 4 {
		return nil, invalid
	}
	scope := attachmentScope(device, p)
	total := 0
	files := make([]uploadedFile, 0, len(p.Attachments))
	seen := map[string]bool{}
	for _, id := range p.Attachments {
		if seen[id] || !requestID.MatchString(id) {
			return nil, invalid
		}
		seen[id] = true
		dir := filepath.Join(e.state.Path, "uploads", scope+"-"+id)
		raw, err := localstate.Read(filepath.Join(dir, "info.json"), 1024)
		var meta uploadInfo
		if err != nil || json.Unmarshal(raw, &meta) != nil || !uploadName(meta.Name) ||
			meta.Size < 1 || meta.Size > uploadMax {
			return nil, invalid
		}
		total += meta.Size
		if total > uploadMax {
			return nil, invalid
		}
		content, err := openUpload(dir, unix.O_RDONLY)
		if err != nil {
			return nil, invalid
		}
		data, err := io.ReadAll(io.LimitReader(content, int64(meta.Size)+1))
		_ = content.Close()
		if err != nil || len(data) != meta.Size {
			return nil, invalid
		}
		files = append(files, uploadedFile{id, meta.Name, data})
	}
	return files, nil
}

func (e *Engine) prepareAttachments(device, cwd string, p params) ([]map[string]any, *Failure) {
	files, failure := e.uploadedFiles(device, p)
	if failure != nil {
		return nil, failure
	}
	scope := attachmentScope(device, p)
	paths := make([]codex.LocalAttachment, 0, len(files))
	for _, file := range files {
		rel := filepath.ToSlash(filepath.Join(attachmentFolder, scope, file.id, file.name))
		if err := publishAttachment(cwd, rel, file.data); err != nil {
			return nil, Reject("ATTACHMENT_PROJECT_COPY", "无法把附件保存到当前项目").Error
		}
		paths = append(paths, codex.LocalAttachment{Path: filepath.Join(cwd, filepath.FromSlash(rel)), Image: codex.IsAttachmentImage(file.data)})
	}
	return codex.AttachmentInputs(p.Text, paths, true), nil
}

func (e *Engine) dshImages(device string, p params) ([]dsh.Image, *Failure) {
	files, failure := e.uploadedFiles(device, p)
	if failure != nil {
		return nil, failure
	}
	images := make([]dsh.Image, 0, len(files))
	for _, file := range files {
		media := http.DetectContentType(file.data)
		switch media {
		case "image/png", "image/jpeg", "image/webp", "image/gif":
			images = append(images, dsh.Image{MediaType: media, Data: file.data})
		default:
			return nil, Reject("DSH_IMAGE_FORMAT", "请选择 PNG、JPEG、WebP 或 GIF 图片").Error
		}
	}
	return images, nil
}

func publishAttachment(root, rel string, data []byte) error {
	parent, err := unix.Open(root, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return err
	}
	defer func() { _ = unix.Close(parent) }()
	for _, name := range strings.Split(filepath.Dir(rel), string(filepath.Separator)) {
		if err := unix.Mkdirat(parent, name, 0700); err != nil && !errors.Is(err, unix.EEXIST) {
			return err
		}
		next, err := unix.Openat(parent, name, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
		if err != nil {
			return err
		}
		_ = unix.Close(parent)
		parent = next
	}
	var random [12]byte
	if _, err := rand.Read(random[:]); err != nil {
		return err
	}
	name := fmt.Sprintf(".incoming-%x", random)
	fd, err := unix.Openat(parent, name, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0600)
	if err != nil {
		return err
	}
	defer unix.Unlinkat(parent, name, 0)
	file := os.NewFile(uintptr(fd), name)
	_, writeErr := file.Write(data)
	syncErr := file.Sync()
	closeErr := file.Close()
	if err := errors.Join(writeErr, syncErr, closeErr); err != nil {
		return err
	}
	err = unix.Linkat(parent, name, parent, filepath.Base(rel), 0)
	if errors.Is(err, unix.EEXIST) {
		prior, openErr := openScopedFile(root, rel, false)
		if openErr != nil {
			return err
		}
		defer prior.Close()
		var info unix.Stat_t
		if unix.Fstat(int(prior.Fd()), &info) == nil && info.Mode&unix.S_IFMT == unix.S_IFREG && info.Nlink == 1 {
			old, readErr := io.ReadAll(io.LimitReader(prior, int64(len(data))+1))
			if readErr == nil && bytes.Equal(old, data) {
				return nil
			}
		}
	}
	return err
}
