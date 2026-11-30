package joseki

import (
	"fmt"
	"slices"
	"strings"

	"go-practice/internal/coordinate"
)

const (
	symmetryFlipX = 1 << iota
	symmetryFlipY
	symmetrySwapAxes
	boardSymmetryCount
)

type transform struct {
	source, target   int
	symmetry         int
	xOffset, yOffset int
	flipped          bool
}

func referenceTransform(ref Reference, sourceSize int) transform {
	return transform{
		source: sourceSize, target: ref.BoardSize, symmetry: ref.Symmetry,
		xOffset: ref.XOffset, yOffset: ref.YOffset, flipped: ref.SwapColors,
	}
}

// point は資料の座標を指定された盤に写す。
func (t transform) point(point int) (int, bool) {
	x, y := point%t.source, point/t.source
	x, y = t.symmetryCoordinates(x, y, false)
	x, y = x+t.xOffset, y+t.yOffset
	return y*t.target + x, x >= 0 && x < t.target && y >= 0 && y < t.target
}

func (t transform) color(color string) string {
	if len(color) == 1 {
		return string(t.colorByte(color[0]))
	}
	return color
}

func (t transform) colorByte(color byte) byte {
	if t.flipped {
		switch color {
		case 'B':
			return 'W'
		case 'W':
			return 'B'
		}
	}
	return color
}

func (t transform) coord(value string) string {
	if value == "pass" {
		return value
	}
	point, ok := coordinate.Point(value, t.source)
	if !ok {
		return ""
	}
	point, ok = t.point(point)
	if !ok {
		return ""
	}
	return coordinate.FromPoint(point, t.target)
}

func (t transform) stones(board string) []byte {
	stones := make([]byte, t.target*t.target)
	for point := range len(board) {
		if board[point] == 0 {
			continue
		}
		if mapped, ok := t.point(point); ok {
			stones[mapped] = t.colorByte(board[point])
		}
	}
	return stones
}

func region(values []string, size int) ([]int, error) {
	set := make(map[int]bool)
	for _, value := range values {
		left, right, rect := strings.Cut(value, ":")
		a, ok := coordinate.Point(left, size)
		if !ok {
			return nil, fmt.Errorf("比較範囲の座標%qが不正です", left)
		}
		if !rect {
			set[a] = true
			continue
		}
		b, ok := coordinate.Point(right, size)
		if !ok {
			return nil, fmt.Errorf("比較範囲の座標%qが不正です", right)
		}
		for y := min(a/size, b/size); y <= max(a/size, b/size); y++ {
			for x := min(a%size, b%size); x <= max(a%size, b%size); x++ {
				set[y*size+x] = true
			}
		}
	}
	var points []int
	for point := range set {
		points = append(points, point)
	}
	slices.Sort(points)
	return points, nil
}

func comparisonPoints(points []int, size int) []int {
	if len(points) > 0 {
		return points
	}
	points = make([]int, size*size)
	for p := range points {
		points[p] = p
	}
	return points
}

func comparisonRegionAllowed(sourceSize, targetSize int, points []int) bool {
	return sourceSize == targetSize || len(points) > 0
}

func transforms(source, target int, points []int) []transform {
	if !comparisonRegionAllowed(source, target, points) {
		return nil
	}
	offsets := boardOffsets(source, target)
	var result []transform
	for _, x := range offsets {
		for _, y := range offsets {
			t := transform{source: source, target: target, xOffset: x, yOffset: y}
			if !t.containsRegion(points) {
				continue
			}
			for symmetry := range boardSymmetryCount {
				for _, flip := range []bool{false, true} {
					t.symmetry, t.flipped = symmetry, flip
					result = append(result, t)
				}
			}
		}
	}
	return result
}

func boardOffsets(source, target int) []int {
	if source == target {
		return []int{0}
	}
	return []int{0, target - source}
}

func (t transform) hasValidOffsets() bool {
	offsets := boardOffsets(t.source, t.target)
	return slices.Contains(offsets, t.xOffset) && slices.Contains(offsets, t.yOffset)
}

func (t transform) containsRegion(points []int) bool {
	for _, point := range points {
		x, y := point%t.target-t.xOffset, point/t.target-t.yOffset
		if x < 0 || y < 0 || x >= t.source || y >= t.source {
			return false
		}
	}
	return true
}

func (t transform) inverse(point int) int {
	x, y := point%t.target-t.xOffset, point/t.target-t.yOffset
	x, y = t.symmetryCoordinates(x, y, true)
	return y*t.source + x
}

func (t transform) symmetryCoordinates(x, y int, inverse bool) (int, int) {
	flipX := t.symmetry&symmetryFlipX != 0
	flipY := t.symmetry&symmetryFlipY != 0
	if t.symmetry&symmetrySwapAxes != 0 {
		x, y = y, x
		// 逆変換では反転してから軸を交換するため、先に交換した軸に合わせて反転方向を入れ替える。
		if inverse {
			flipX, flipY = flipY, flipX
		}
	}
	if flipX {
		x = t.source - 1 - x
	}
	if flipY {
		y = t.source - 1 - y
	}
	return x, y
}
