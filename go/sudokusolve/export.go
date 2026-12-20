package main

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"strconv"

	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"
)

func drawCenteredTextRGBA(dst *image.RGBA, label string, face font.Face, x, y, w, h int, clr color.Color) {
	b, _ := font.BoundString(face, label)
	inkW := (b.Max.X - b.Min.X).Round()
	inkH := (b.Max.Y - b.Min.Y).Round()
	penX := x + (w-inkW)/2 - b.Min.X.Round()
	penY := y + (h-inkH)/2 - b.Min.Y.Round()
	d := font.Drawer{
		Dst:  dst,
		Src:  image.NewUniform(clr),
		Face: face,
		Dot:  fixed.P(penX, penY),
	}
	d.DrawString(label)
}

// renderPrintablePNG renders a clean, high-contrast black-on-white 990x990
// Sudoku board suitable for printing. Initial givens render in crisp black,
// while solved or hinted digits render in dark slate-blue.
func renderPrintablePNG(grid *Board, initial *[9][9]bool) *image.RGBA {
	const (
		margin   = 45
		cellSize = 100
		gridSize = 9 * cellSize
		canvas   = gridSize + 2*margin
	)

	img := image.NewRGBA(image.Rect(0, 0, canvas, canvas))
	draw.Draw(img, img.Bounds(), &image.Uniform{color.RGBA{255, 255, 255, 255}}, image.Point{}, draw.Src)

	minorCol := color.RGBA{175, 182, 195, 255}
	majorCol := color.RGBA{20, 24, 32, 255}

	// Minor grid lines (2px)
	for i := 1; i < 9; i++ {
		if i%3 == 0 {
			continue
		}
		x := margin + i*cellSize
		y := margin + i*cellSize
		draw.Draw(img, image.Rect(x-1, margin, x+1, margin+gridSize), &image.Uniform{minorCol}, image.Point{}, draw.Src)
		draw.Draw(img, image.Rect(margin, y-1, margin+gridSize, y+1), &image.Uniform{minorCol}, image.Point{}, draw.Src)
	}

	// Major box & outer border lines (6px)
	for i := 0; i <= 9; i += 3 {
		x := margin + i*cellSize
		y := margin + i*cellSize
		draw.Draw(img, image.Rect(x-3, margin-3, x+3, margin+gridSize+3), &image.Uniform{majorCol}, image.Point{}, draw.Src)
		draw.Draw(img, image.Rect(margin-3, y-3, margin+gridSize+3, y+3), &image.Uniform{majorCol}, image.Point{}, draw.Src)
	}

	givenCol := color.RGBA{18, 20, 26, 255}
	solvedCol := color.RGBA{28, 88, 145, 255}

	for r := 0; r < 9; r++ {
		for c := 0; c < 9; c++ {
			v := grid[r][c]
			if v < 1 || v > 9 {
				continue
			}
			clr := solvedCol
			if initial != nil && initial[r][c] {
				clr = givenCol
			}
			x := margin + c*cellSize
			y := margin + r*cellSize
			drawCenteredTextRGBA(img, strconv.Itoa(v), printDigitFace, x, y, cellSize, cellSize, clr)
		}
	}

	return img
}

func savePrintablePNG(grid *Board, initial *[9][9]bool, path string) error {
	img := renderPrintablePNG(grid, initial)
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		return err
	}
	return f.Close()
}
