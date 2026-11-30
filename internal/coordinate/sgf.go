package coordinate

import "strings"

// SGFPointRange はSGFの単独座標または圧縮範囲を盤の左上を原点とする両端の座標に変換する。
func SGFPointRange(value string, size int) (x1, y1, x2, y2 int, ok bool) {
	first, last, compressed := strings.Cut(value, ":")
	x1, y1, ok = ParseSGFPoint(first)
	if !ok || x1 >= size || y1 >= size {
		return 0, 0, 0, 0, false
	}
	if !compressed {
		return x1, y1, x1, y1, ok
	}
	x2, y2, ok = ParseSGFPoint(last)
	return x1, y1, x2, y2, ok && x1 <= x2 && y1 <= y2 && x2 < size && y2 < size
}

// ParseSGFPoint はSGFの単独座標を盤の左上を原点とする位置に変換する。
func ParseSGFPoint(value string) (x, y int, ok bool) {
	if len(value) != 2 || value[0] < 'a' || value[0] > 'z' || value[1] < 'a' || value[1] > 'z' {
		return 0, 0, false
	}
	x, y = int(value[0]-'a'), int(value[1]-'a')
	return x, y, true
}
