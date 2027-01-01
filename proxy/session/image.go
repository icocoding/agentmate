package session

import (
	"context"
	"encoding/base64"
	"errors"
	"path/filepath"
	"slices"
	"strings"

	"github.com/icocoding/agentmate/proxy/codex"
)

func (e *Engine) dshImagePreview(ctx context.Context, project Project, p params) Result {
	if p.ImageIndex == nil || *p.ImageIndex < 0 || *p.ImageIndex >= 4 {
		return Reject("BAD_REQUEST", "请指定消息中的一张图片")
	}
	row, err := e.nativeDSH(ctx, project, dshNative(project.ID, p.Thread))
	if err != nil {
		return dshError(err)
	}
	unavailable := Reject("IMAGE_UNAVAILABLE", "这张图片暂时无法预览")
	for _, message := range row.Messages {
		if dshMessageID(message) != p.Message || *p.ImageIndex >= len(message.Images) {
			continue
		}
		// The phone supplies only a message and an index. Resolve the hash
		// from the authorized journal, never from a caller-supplied path.
		hash := message.Images[*p.ImageIndex]
		data := ReadFileExport(e.dsh.DataHome(), "attachments/v1/objects/"+hash[:2]+"/"+hash, codex.ImageSourceLimit)
		if Fingerprint(data) != hash {
			return unavailable
		}
		if preview := codex.ImagePreview(data); preview != nil {
			return success(map[string]string{"data": base64.StdEncoding.EncodeToString(preview)})
		}
	}
	return unavailable
}

func nativeImages(item codex.Item, attachments []map[string]string) []string {
	return slices.DeleteFunc(item.ImageSources(), func(source string) bool {
		return slices.ContainsFunc(attachments, func(attachment map[string]string) bool {
			return attachment["reference"] == filepath.ToSlash(source)
		})
	})
}

func (e *Engine) messageImage(ctx context.Context, grants *map[string]Grant, p params, remoteRead func(codex.Thread, string, int) []byte) Result {
	turnID, itemID, validID := strings.Cut(p.Message, "/")
	if !validID || turnID == "" || itemID == "" || len(p.Message) > 1024 || p.ImageIndex == nil ||
		*p.ImageIndex < 0 || *p.ImageIndex >= 4 {
		return Reject("BAD_REQUEST", "请指定消息中的一张图片")
	}
	grant := e.readGrant(ctx, grants, p)
	if !grant.Read || grant.Project != p.Project || !e.grant(grants, p.Project, true).Read {
		return forbidden()
	}
	thread, permission := e.authorizedThread(ctx, grant)
	if !permission.OK {
		return permission
	}
	unavailable := Reject("IMAGE_UNAVAILABLE", "这张图片暂时无法预览")
	entries, err := codex.ReadItems(ctx, e.host.Call, thread.ID, turnID, []string{itemID})
	if errors.Is(err, codex.ErrItemsNotFound) {
		return unavailable
	}
	if err != nil {
		return hostFailure(err)
	}
	entry := entries[itemID]
	_, _, attachments := messageContent(entry)
	sources := nativeImages(entry.Item, attachments)
	if entry.Item.Type == "imageView" {
		sources = entry.Item.PreviewSources()
	}
	if *p.ImageIndex >= len(sources) {
		return unavailable
	}
	preview := codex.NativeImagePreview(sources[*p.ImageIndex], func(source string, limit int) []byte {
		if remoteRead != nil {
			return remoteRead(thread, source, limit)
		}
		if _, ok := e.project(p.Project); !ok {
			return nil
		}
		root, err := canonicalDirectory(thread.CWD)
		if err != nil || !filepath.IsAbs(source) {
			return nil
		}
		relative, err := filepath.Rel(root, source)
		if err != nil {
			return nil
		}
		path := filepath.ToSlash(relative)
		folder, _, nested := strings.Cut(path, "/")
		if !nested || folder != "output" && folder != "outputs" {
			return nil
		}
		return ReadFileExport(root, path, limit)
	})
	if preview == nil {
		return unavailable
	}
	return success(map[string]string{"data": base64.StdEncoding.EncodeToString(preview)})
}
