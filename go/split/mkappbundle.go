//go:build ignore

package main

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"time"
)

const infoPlistTemplate = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleDevelopmentRegion</key>
	<string>en</string>
	<key>CFBundleDisplayName</key>
	<string>Split</string>
	<key>CFBundleExecutable</key>
	<string>split</string>
	<key>CFBundleIconFile</key>
	<string>split</string>
	<key>CFBundleIdentifier</key>
	<string>us.kreft.split</string>
	<key>CFBundleInfoDictionaryVersion</key>
	<string>6.0</string>
	<key>CFBundleName</key>
	<string>Split</string>
	<key>CFBundlePackageType</key>
	<string>APPL</string>
	<key>CFBundleShortVersionString</key>
	<string>1.0</string>
	<key>CFBundleVersion</key>
	<string>1.0</string>
	<key>LSMinimumSystemVersion</key>
	<string>11.0</string>
	<key>NSHighResolutionCapable</key>
	<true/>
	<key>NSAppTransportSecurity</key>
	<dict>
		<key>NSAllowsLocalNetworking</key>
		<true/>
		<key>NSAllowsArbitraryLoadsInWebContent</key>
		<true/>
	</dict>
	<key>CFBundleDocumentTypes</key>
	<array>
		<dict>
			<key>CFBundleTypeName</key>
			<string>Video File</string>
			<key>CFBundleTypeRole</key>
			<string>Viewer</string>
			<key>LSHandlerRank</key>
			<string>Alternate</string>
			<key>LSItemContentTypes</key>
			<array>
				<string>public.movie</string>
				<string>public.mpeg-4</string>
				<string>com.apple.quicktime-movie</string>
			</array>
		</dict>
	</array>
</dict>
</plist>
`

func resizeRGBA(src image.Image, w, h int) *image.RGBA {
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		sy := (float64(y)+0.5)*float64(sh)/float64(h) - 0.5
		if sy < 0 {
			sy = 0
		}
		y0 := int(sy)
		y1 := y0 + 1
		if y1 >= sh {
			y1 = sh - 1
		}
		fy := sy - float64(y0)
		for x := 0; x < w; x++ {
			sx := (float64(x)+0.5)*float64(sw)/float64(w) - 0.5
			if sx < 0 {
				sx = 0
			}
			x0 := int(sx)
			x1 := x0 + 1
			if x1 >= sw {
				x1 = sw - 1
			}
			fx := sx - float64(x0)

			c00 := color.NRGBAModel.Convert(src.At(sb.Min.X+x0, sb.Min.Y+y0)).(color.NRGBA)
			c10 := color.NRGBAModel.Convert(src.At(sb.Min.X+x1, sb.Min.Y+y0)).(color.NRGBA)
			c01 := color.NRGBAModel.Convert(src.At(sb.Min.X+x0, sb.Min.Y+y1)).(color.NRGBA)
			c11 := color.NRGBAModel.Convert(src.At(sb.Min.X+x1, sb.Min.Y+y1)).(color.NRGBA)

			lerp := func(a, b, c, d uint8) uint8 {
				top := float64(a)*(1-fx) + float64(b)*fx
				bot := float64(c)*(1-fx) + float64(d)*fx
				v := top*(1-fy) + bot*fy + 0.5
				if v < 0 {
					return 0
				}
				if v > 255 {
					return 255
				}
				return uint8(v)
			}
			a0 := float64(c00.A) * (1 - fx) * (1 - fy)
			a1 := float64(c10.A) * fx * (1 - fy)
			a2 := float64(c01.A) * (1 - fx) * fy
			a3 := float64(c11.A) * fx * fy
			alpha := uint8(a0 + a1 + a2 + a3 + 0.5)
			out := color.NRGBA{
				R: lerp(c00.R, c10.R, c01.R, c11.R),
				G: lerp(c00.G, c10.G, c01.G, c11.G),
				B: lerp(c00.B, c10.B, c01.B, c11.B),
				A: alpha,
			}
			dst.Set(x, y, out)
		}
	}
	return dst
}

func buildICNS(pngBytes []byte) ([]byte, error) {
	img, err := png.Decode(bytes.NewReader(pngBytes))
	if err != nil {
		return nil, fmt.Errorf("decode png: %w", err)
	}

	var png128Buf bytes.Buffer
	if err := png.Encode(&png128Buf, resizeRGBA(img, 128, 128)); err != nil {
		return nil, err
	}

	var png256 []byte
	if img.Bounds().Dx() == 256 && img.Bounds().Dy() == 256 {
		png256 = pngBytes
	} else {
		var buf bytes.Buffer
		if err := png.Encode(&buf, resizeRGBA(img, 256, 256)); err != nil {
			return nil, err
		}
		png256 = buf.Bytes()
	}

	var png512Buf bytes.Buffer
	if err := png.Encode(&png512Buf, resizeRGBA(img, 512, 512)); err != nil {
		return nil, err
	}

	type chunk struct {
		tag  [4]byte
		data []byte
	}
	chunks := []chunk{
		{[4]byte{'i', 'c', '0', '7'}, png128Buf.Bytes()},
		{[4]byte{'i', 'c', '0', '8'}, png256},
		{[4]byte{'i', 'c', '0', '9'}, png512Buf.Bytes()},
	}

	totalLen := uint32(8)
	for _, ch := range chunks {
		totalLen += uint32(8 + len(ch.data))
	}

	var out bytes.Buffer
	out.Grow(int(totalLen))
	out.WriteString("icns")
	_ = binary.Write(&out, binary.BigEndian, totalLen)
	for _, ch := range chunks {
		out.Write(ch.tag[:])
		_ = binary.Write(&out, binary.BigEndian, uint32(8+len(ch.data)))
		out.Write(ch.data)
	}
	return out.Bytes(), nil
}

func writeZipDir(zw *zip.Writer, name string, mod time.Time) error {
	hdr := &zip.FileHeader{
		Name:     name,
		Modified: mod,
	}
	hdr.SetMode(os.ModeDir | 0o755)
	_, err := zw.CreateHeader(hdr)
	return err
}

func writeZipFile(zw *zip.Writer, name string, mode os.FileMode, data []byte, mod time.Time) error {
	hdr := &zip.FileHeader{
		Name:     name,
		Method:   zip.Deflate,
		Modified: mod,
	}
	hdr.SetMode(mode)
	w, err := zw.CreateHeader(hdr)
	if err != nil {
		return err
	}
	_, err = w.Write(data)
	return err
}

func main() {
	binPath := flag.String("bin", "", "path to darwin executable binary")
	pngPath := flag.String("png", "", "path to source split.png icon")
	outPath := flag.String("out", "", "output .zip path")
	flag.Parse()

	if *binPath == "" || *pngPath == "" || *outPath == "" {
		fmt.Fprintln(os.Stderr, "usage: mkappbundle -bin <split> -png <split.png> -out <Split-mac.zip>")
		os.Exit(2)
	}

	binData, err := os.ReadFile(*binPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "read binary: %v\n", err)
		os.Exit(1)
	}
	pngData, err := os.ReadFile(*pngPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "read png: %v\n", err)
		os.Exit(1)
	}
	icnsData, err := buildICNS(pngData)
	if err != nil {
		fmt.Fprintf(os.Stderr, "build icns: %v\n", err)
		os.Exit(1)
	}

	if err := os.MkdirAll(filepath.Dir(*outPath), 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "mkdir: %v\n", err)
		os.Exit(1)
	}
	f, err := os.Create(*outPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "create zip: %v\n", err)
		os.Exit(1)
	}

	zw := zip.NewWriter(f)
	now := time.Now()
	steps := []error{
		writeZipDir(zw, "Split.app/", now),
		writeZipDir(zw, "Split.app/Contents/", now),
		writeZipDir(zw, "Split.app/Contents/MacOS/", now),
		writeZipDir(zw, "Split.app/Contents/Resources/", now),
		writeZipFile(zw, "Split.app/Contents/Info.plist", 0o644, []byte(infoPlistTemplate), now),
		writeZipFile(zw, "Split.app/Contents/Resources/split.icns", 0o644, icnsData, now),
		writeZipFile(zw, "Split.app/Contents/MacOS/split", 0o755, binData, now),
	}
	for _, sErr := range steps {
		if sErr != nil {
			_ = zw.Close()
			_ = f.Close()
			fmt.Fprintf(os.Stderr, "write zip entry: %v\n", sErr)
			os.Exit(1)
		}
	}
	if err := zw.Close(); err != nil {
		_ = f.Close()
		fmt.Fprintf(os.Stderr, "close zip: %v\n", err)
		os.Exit(1)
	}
	if err := f.Close(); err != nil {
		fmt.Fprintf(os.Stderr, "close file: %v\n", err)
		os.Exit(1)
	}
}
