package codex

import (
	"bytes"
	"path/filepath"
	"strings"
)

type LocalAttachment struct {
	Path  string
	Image bool
}

func AttachmentInputs(text string, attachments []LocalAttachment, includePhotoReferences bool) []map[string]any {
	var photos []map[string]any
	var files []string
	for _, attachment := range attachments {
		if attachment.Image {
			photos = append(photos, map[string]any{"type": "localImage", "path": attachment.Path})
		}
		if !attachment.Image || includePhotoReferences {
			files = append(files, attachment.Path)
		}
	}

	if len(files) != 0 {
		var note strings.Builder
		note.WriteString(text)
		if text != "" {
			note.WriteString("\n\n")
		}
		note.WriteString("手机附件（项目路径）")
		for _, path := range files {
			note.WriteString("\n- ")
			note.WriteString(filepath.ToSlash(path))
		}
		text = note.String()
	}
	if strings.TrimSpace(text) == "" && len(photos) != 0 {
		return photos
	}
	return append([]map[string]any{
		{"type": "text", "text": text, "text_elements": []any{}},
	}, photos...)
}

func IsAttachmentImage(data []byte) bool {
	n := len(data)

	return bytes.HasPrefix(data, []byte{0xff, 0xd8, 0xff}) ||
		bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")) ||
		(n >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP") ||
		bytes.HasPrefix(data, []byte("GIF87a")) ||
		bytes.HasPrefix(data, []byte("GIF89a"))
}
