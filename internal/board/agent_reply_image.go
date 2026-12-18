package board

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"

	"golang.org/x/image/draw"
)

const (
	maxAgentImageEdge  = 2048
	maxAgentImageBytes = 7 << 19 // 3.5 MiB before MCP base64 encoding.
)

// An empty result means the original already fits both limits.
func deriveAgentReplyImage(original ReplyImage) (ReplyImage, error) {
	dimensions, _, err := image.DecodeConfig(bytes.NewReader(original.Data))
	if err != nil {
		return ReplyImage{}, err
	}
	longEdge := max(dimensions.Width, dimensions.Height)
	if longEdge <= maxAgentImageEdge && len(original.Data) <= maxAgentImageBytes {
		return ReplyImage{}, nil
	}
	source, _, err := image.Decode(bytes.NewReader(original.Data))
	if err != nil {
		return ReplyImage{}, err
	}
	edge := min(longEdge, maxAgentImageEdge)
	bounds := func(edge int) image.Rectangle {
		return image.Rect(0, 0, max(1, dimensions.Width*edge/longEdge), max(1, dimensions.Height*edge/longEdge))
	}
	resized := image.NewRGBA(bounds(edge))
	draw.CatmullRom.Scale(resized, resized.Bounds(), source, source.Bounds(), draw.Src, nil)

	var encoded bytes.Buffer
	if !resized.Opaque() {
		if err := png.Encode(&encoded, resized); err != nil {
			return ReplyImage{}, err
		}
		if encoded.Len() <= maxAgentImageBytes {
			return ReplyImage{MediaType: "image/png", Data: encoded.Bytes()}, nil
		}
		// JPEG cannot carry alpha. Composite over white to keep screenshot text legible.
		opaque := image.NewRGBA(resized.Bounds())
		draw.Draw(opaque, opaque.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
		draw.Draw(opaque, opaque.Bounds(), resized, image.Point{}, draw.Over)
		resized = opaque
	}
	for {
		for _, quality := range []int{85, 70, 55} {
			encoded.Reset()
			if err := jpeg.Encode(&encoded, resized, &jpeg.Options{Quality: quality}); err != nil {
				return ReplyImage{}, err
			}
			if encoded.Len() <= maxAgentImageBytes {
				return ReplyImage{MediaType: "image/jpeg", Data: encoded.Bytes()}, nil
			}
		}
		// If lowering JPEG quality was insufficient, reduce both dimensions.
		edge = edge * 3 / 4
		smaller := image.NewRGBA(bounds(edge))
		draw.CatmullRom.Scale(smaller, smaller.Bounds(), resized, resized.Bounds(), draw.Src, nil)
		resized = smaller
	}
}
