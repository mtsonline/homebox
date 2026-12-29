package labelmaker

import (
	"image/color"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGenerateAruco(t *testing.T) {
	want := `
.........
.#######.
.##.#..#.
.#...#.#.
.##.####.
.#.##..#.
.##....#.
.#######.
.........
`
	for _, content := range []string{"17", "000-017", "aruco:5x5_1000:17"} {
		img, err := GenerateBarcode(BarcodeAruco, content, BarcodeOptions{Width: 9, Height: 9})
		require.NoError(t, err, content)
		assert.Equal(t, want, render(img.At), content)
	}
	for _, content := range []string{"", "1000", "drill", "https://example.com"} {
		_, err := GenerateBarcode(BarcodeAruco, content, DefaultBarcodeOptions())
		assert.Error(t, err, content)
	}
}

func render(at func(x, y int) color.Color) string {
	b := strings.Builder{}
	b.WriteByte('\n')
	for y := range 9 {
		for x := range 9 {
			if r, _, _, _ := at(x, y).RGBA(); r == 0 {
				b.WriteByte('#')
			} else {
				b.WriteByte('.')
			}
		}
		b.WriteByte('\n')
	}
	return b.String()
}
