// Command icon renders the TraduTray source artwork as a PNG application icon.
package main

import (
	"image"
	"image/color"
	"image/png"
	"log"
	"os"
)

const size = 256

func main() {
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	navy := color.RGBA{R: 23, G: 34, B: 59, A: 255}
	turquoise := color.RGBA{R: 67, G: 211, B: 188, A: 255}
	amber := color.RGBA{R: 255, G: 183, B: 104, A: 255}
	white := color.RGBA{R: 250, G: 252, B: 255, A: 255}

	roundRect(img, 8, 8, 248, 248, 54, navy)
	// Two overlapping speech bubbles give the mark a clear translation theme.
	roundRect(img, 34, 42, 174, 157, 28, turquoise)
	polygon(img, []image.Point{{58, 144}, {89, 144}, {52, 176}}, turquoise)
	roundRect(img, 87, 101, 224, 216, 28, amber)
	polygon(img, []image.Point{{190, 198}, {220, 198}, {218, 229}}, amber)

	// Paired arrows form a compact bidirectional translation mark.
	polygon(img, []image.Point{{67, 112}, {157, 112}, {157, 99}, {187, 122}, {157, 145}, {157, 132}, {67, 132}}, white)
	polygon(img, []image.Point{{189, 159}, {112, 159}, {112, 172}, {82, 149}, {112, 126}, {112, 139}, {189, 139}}, navy)

	file, err := os.Create("internal/desktop/assets/tradutray.png")
	if err != nil {
		log.Fatal(err)
	}
	defer file.Close()
	if err := png.Encode(file, img); err != nil {
		log.Fatal(err)
	}
}

func roundRect(img *image.RGBA, left, top, right, bottom, radius int, fill color.RGBA) {
	for y := top; y < bottom; y++ {
		for x := left; x < right; x++ {
			cx, cy := clamp(x, left+radius, right-radius-1), clamp(y, top+radius, bottom-radius-1)
			dx, dy := x-cx, y-cy
			if dx*dx+dy*dy <= radius*radius {
				img.SetRGBA(x, y, fill)
			}
		}
	}
}

func polygon(img *image.RGBA, points []image.Point, fill color.RGBA) {
	minX, maxX := points[0].X, points[0].X
	minY, maxY := points[0].Y, points[0].Y
	for _, point := range points[1:] {
		minX, maxX = min(minX, point.X), max(maxX, point.X)
		minY, maxY = min(minY, point.Y), max(maxY, point.Y)
	}
	for y := minY; y <= maxY; y++ {
		for x := minX; x <= maxX; x++ {
			if contains(points, x, y) {
				img.SetRGBA(x, y, fill)
			}
		}
	}
}

func contains(points []image.Point, x, y int) bool {
	inside := false
	for i, j := 0, len(points)-1; i < len(points); j, i = i, i+1 {
		pi, pj := points[i], points[j]
		if (pi.Y > y) != (pj.Y > y) && x < (pj.X-pi.X)*(y-pi.Y)/(pj.Y-pi.Y)+pi.X {
			inside = !inside
		}
	}
	return inside
}

func clamp(value, lower, upper int) int { return max(lower, min(value, upper)) }
