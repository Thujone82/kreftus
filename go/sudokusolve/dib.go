package main

import (
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
)

// decodeDIB decodes a Windows BITMAPINFOHEADER / BITMAPV5HEADER DIB byte slice
// (as returned by CF_DIB / CF_DIBV5) into an *image.RGBA. Supports 24-bit and
// 32-bit BI_RGB / BI_BITFIELDS layouts in both bottom-up and top-down order.
func decodeDIB(data []byte) (image.Image, error) {
	if len(data) < 40 {
		return nil, fmt.Errorf("DIB data too short (%d bytes)", len(data))
	}

	biSize := int(binary.LittleEndian.Uint32(data[0:4]))
	if biSize < 40 || biSize > len(data) {
		return nil, fmt.Errorf("unsupported DIB header size %d", biSize)
	}

	width := int(int32(binary.LittleEndian.Uint32(data[4:8])))
	rawHeight := int(int32(binary.LittleEndian.Uint32(data[8:12])))
	bpp := int(binary.LittleEndian.Uint16(data[14:16]))
	compression := binary.LittleEndian.Uint32(data[16:20])
	clrUsed := int(binary.LittleEndian.Uint32(data[32:36]))

	if bpp != 24 && bpp != 32 {
		return nil, fmt.Errorf("unsupported DIB bit depth %d", bpp)
	}
	// 0 = BI_RGB, 3 = BI_BITFIELDS
	if compression != 0 && compression != 3 {
		return nil, fmt.Errorf("unsupported DIB compression %d", compression)
	}

	topDown := false
	height := rawHeight
	if height < 0 {
		topDown = true
		height = -height
	}
	if width <= 0 || width > 16384 || height <= 0 || height > 16384 {
		return nil, fmt.Errorf("invalid DIB dimensions %dx%d", width, height)
	}

	offset := biSize
	if biSize == 40 && compression == 3 {
		offset += 12
	}
	if clrUsed > 0 {
		offset += clrUsed * 4
	}

	stride := ((width*bpp + 31) / 32) * 4
	if offset < 0 || offset+stride*height > len(data) {
		return nil, fmt.Errorf("DIB pixel data truncated")
	}

	dst := image.NewRGBA(image.Rect(0, 0, width, height))
	bytesPerPx := bpp / 8
	for y := 0; y < height; y++ {
		srcY := height - 1 - y
		if topDown {
			srcY = y
		}
		rowOff := offset + srcY*stride
		for x := 0; x < width; x++ {
			p := rowOff + x*bytesPerPx
			b := data[p]
			g := data[p+1]
			r := data[p+2]
			// Windows CF_DIB 32-bit screenshots commonly leave alpha as 0x00 for opaque pixels.
			dst.SetRGBA(x, y, color.RGBA{R: r, G: g, B: b, A: 255})
		}
	}
	return dst, nil
}
