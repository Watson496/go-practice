package joseki

import "testing"

func Test対称変換ごとに交点を所定の位置へ写す(t *testing.T) {
	wantCoordinates := [boardSymmetryCount]string{"G10", "L10", "G8", "L8", "H11", "K11", "H7", "K7"}
	for symmetry, want := range wantCoordinates {
		mapping := transform{source: 9, target: 13, symmetry: symmetry, xOffset: 4}
		if got := mapping.coord("C6"); got != want {
			t.Errorf("対称変換 %d で C6 を写した交点 = %q、期待値 = %q", symmetry, got, want)
		}
	}
}

func Test対称変換と移動を逆変換で元に戻す(t *testing.T) {
	for symmetry := range boardSymmetryCount {
		mapping := transform{source: 9, target: 13, symmetry: symmetry, xOffset: 4}
		for source := range mapping.source * mapping.source {
			target, ok := mapping.point(source)
			if !ok {
				t.Fatalf("対称変換 %d で交点 %d が盤外になりました", symmetry, source)
			}
			if got := mapping.inverse(target); got != source {
				t.Fatalf("対称変換 %d で写した交点 %d を戻した結果 = %d、期待値 = %d", symmetry, target, got, source)
			}
		}
	}
}
