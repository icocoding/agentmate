package codex

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"strings"

	"github.com/icocoding/agentmate/proxy/fileexport"
)

const ImageSourceLimit = 16 * 1024 * 1024
const ImagePreviewLimit = 68 * 1024

// ImageSources returns the native image inputs of a user message in display order.
func (i Item) ImageSources() []string {
	if i.Type != "userMessage" {
		return nil
	}
	var sources []string
	for _, part := range i.Content {
		switch {
		case part.Type == "localImage" && fileexport.IsAbsolute(fileexport.CleanRemotePath(part.Path)):
			sources = append(sources, part.Path)
		case part.Type == "image" && strings.HasPrefix(part.URL, "data:image/"):
			sources = append(sources, part.URL)
		}
		if len(sources) == 4 {
			break
		}
	}
	return sources
}

// PreviewSources also recognizes a viewed image. Keep this separate from
// ImageSources so viewed images never become user message attachments.
func (i Item) PreviewSources() []string {
	if i.Type == "imageView" && fileexport.IsAbsolute(fileexport.CleanRemotePath(i.ImagePath)) {
		return []string{i.ImagePath}
	}
	return i.ImageSources()
}

// NativeImagePreview reads either embedded image data or a native path.
// The caller supplies file access scoped to its authorized conversation.
func NativeImagePreview(source string, readFile func(string, int) []byte) []byte {
	if !strings.HasPrefix(source, "data:image/") {
		return ImagePreview(readFile(source, ImageSourceLimit))
	}
	header, encoded, found := strings.Cut(source, ",")
	if !found || !strings.HasSuffix(header, ";base64") || len(encoded) > base64.StdEncoding.EncodedLen(ImageSourceLimit) {
		return nil
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil
	}
	return ImagePreview(data)
}

// ImagePreview keeps thumbnails within the encrypted relay payload limit.
func ImagePreview(data []byte) []byte {
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width <= 0 || config.Height <= 0 ||
		int64(config.Width) > 24*1024*1024/int64(config.Height) {
		return nil
	}
	source, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	if len(data) <= ImagePreviewLimit && max(config.Width, config.Height) <= 1200 {
		return data
	}
	bounds := source.Bounds()
	for side := min(max(bounds.Dx(), bounds.Dy()), 1200); side >= 1; side /= 2 {
		width := max(1, side*bounds.Dx()/max(bounds.Dx(), bounds.Dy()))
		height := max(1, side*bounds.Dy()/max(bounds.Dx(), bounds.Dy()))
		target := image.NewRGBA(image.Rect(0, 0, width, height))
		for y := range height {
			for x := range width {
				r, g, b, a := source.At(bounds.Min.X+x*bounds.Dx()/width, bounds.Min.Y+y*bounds.Dy()/height).RGBA()
				white := 65535 - a
				target.SetRGBA(x, y, color.RGBA{uint8((r + white) >> 8), uint8((g + white) >> 8), uint8((b + white) >> 8), 255})
			}
		}
		for _, quality := range []int{88, 72, 55} {
			var output bytes.Buffer
			if jpeg.Encode(&output, target, &jpeg.Options{Quality: quality}) == nil && output.Len() <= ImagePreviewLimit {
				return output.Bytes()
			}
		}
	}
	return nil
}
