package labelmaker

import (
	_ "embed"
	"fmt"
	"image"
	"image/color"
	"strconv"
	"strings"

	"github.com/boombuler/barcode"
)

const arucoPrefix = "aruco:5x5_1000:"

//go:embed aruco_5x5_1000.txt
var arucoDictionary string

type arucoMarker struct {
	content string
	bits    uint64
}

func (m arucoMarker) Metadata() barcode.Metadata {
	return barcode.Metadata{CodeKind: "ArUco 5x5_1000", Dimensions: 2}
}
func (m arucoMarker) Content() string         { return m.content }
func (m arucoMarker) ColorModel() color.Model { return color.Gray16Model }
func (m arucoMarker) Bounds() image.Rectangle { return image.Rect(0, 0, 9, 9) }

func (m arucoMarker) At(x, y int) color.Color {
	inside := func(p image.Rectangle) bool { return image.Pt(x, y).In(p) }
	if !inside(image.Rect(1, 1, 8, 8)) {
		return color.White
	}
	if inside(image.Rect(2, 2, 7, 7)) && m.bits>>(24-(y-2)*5-(x-2))&1 == 0 {
		return color.White
	}
	return color.Black
}

func generateAruco(content string) (barcode.Barcode, error) {
	digits, err := normalizeNumeric(strings.TrimPrefix(content, arucoPrefix), 1)
	if err != nil {
		return nil, err
	}
	markers := strings.Fields(arucoDictionary)
	id, err := strconv.Atoi(digits)
	if err != nil || id >= len(markers) {
		return nil, fmt.Errorf("ArUco 5x5_1000 requires a marker ID from 0 to 999, got %q", content)
	}
	bits, err := strconv.ParseUint(markers[id], 16, 25)
	return arucoMarker{content, bits}, err
}
