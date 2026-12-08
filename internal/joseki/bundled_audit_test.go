package joseki

import (
	"io/fs"
	"strings"
	"testing"

	"go-practice/internal/coordinate"
	"go-practice/internal/game"
	"go-practice/internal/sgf"
)

func Test同梱着手の読み込み漏れを確認する(t *testing.T) {
	catalog, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	var recommendations, discouragements Catalog
	for _, entry := range catalog.play {
		entry.share = share{}
		if entry.bad {
			discouragements.play = append(discouragements.play, entry)
		} else {
			recommendations.play = append(recommendations.play, entry)
		}
	}
	paths, err := fs.Glob(bundledPlay, "bundled/*.sgf")
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range paths {
		data, err := bundledPlay.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		nodes, err := sgf.DecodeReference(data)
		if err != nil {
			t.Fatal(err)
		}

		for _, node := range nodes {
			if node.Move == nil || node.Parent < 0 {
				continue
			}
			parent := nodes[node.Parent]
			if strings.HasSuffix(path, "-local.sgf") && strings.Trim(parent.Board, "\x00") == "" {
				continue
			}
			stones := make(map[string]string)
			for point := range len(parent.Board) {
				if stone := parent.Board[point]; stone != 0 {
					stones[coordinate.FromPoint(point, node.BoardSize)] = string(stone)
				}
			}
			position := game.Snapshot{
				BoardSize:     node.BoardSize,
				CurrentPlayer: parent.Turn,
				Stones:        stones,
			}
			expected := 1
			for _, property := range node.Properties {
				if property.Ident == "BM" || property.Ident == "DO" {
					expected = -1
				}
			}
			move := node.Move.Coordinate
			got := catalog.PlayMoves(position)[move]
			if got == expected {
				continue
			}
			// 推薦と悪手の両方が成立したときも、それぞれが読み込まれていることを確かめる。
			if got == 0 && recommendations.PlayMoves(position)[move] == 1 && discouragements.PlayMoves(position)[move] == -1 {
				continue
			}
			t.Errorf("%s: %s の定石照合結果 = %d、期待値 = %d", path, move, got, expected)
		}
	}
}
