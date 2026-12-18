package board

import (
	"bytes"
	"image"
	"image/png"
	"testing"
)

func TestAgentReplyImageReencodesAnOriginalOverByteLimit(t *testing.T) {
	source := image.NewRGBA(image.Rect(0, 0, 1280, 1024))
	for i := 3; i < len(source.Pix); i += 4 {
		source.Pix[i] = 255
	}
	var original bytes.Buffer
	encoder := png.Encoder{CompressionLevel: png.NoCompression}
	if err := encoder.Encode(&original, source); err != nil {
		t.Fatal(err)
	}
	if original.Len() <= maxAgentImageBytes {
		t.Fatalf("fixture must exceed the byte limit: %d", original.Len())
	}
	result, err := deriveAgentReplyImage(ReplyImage{MediaType: "image/png", Data: original.Bytes()})
	if err != nil {
		t.Fatal(err)
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(result.Data))
	if err != nil || format != "jpeg" || result.MediaType != "image/jpeg" || len(result.Data) > maxAgentImageBytes {
		t.Fatalf("expected a bounded JPEG, got %s, %d bytes: %v", result.MediaType, len(result.Data), err)
	}
	if config.Width != source.Bounds().Dx() || config.Height != source.Bounds().Dy() {
		t.Fatalf("unnecessarily reduced image dimensions to %dx%d", config.Width, config.Height)
	}
}
