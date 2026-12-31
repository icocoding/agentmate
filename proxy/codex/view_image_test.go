package codex

import "testing"

func TestViewImagePreviewSources(t *testing.T) {
	item := Item{Type: "imageView", ImagePath: "/workspace/output/chart.png"}
	if paths := item.PreviewSources(); len(paths) != 1 || paths[0] != item.ImagePath || len(item.ImageSources()) != 0 {
		t.Fatal("wrong image source or leaked as a message")
	}
	for _, src := range []string{"", "http://example.org/image", "../chart.png"} {
		item.ImagePath = src
		if len(item.PreviewSources()) != 0 {
			t.Fatal("accepted a non-native image")
		}
	}
}
