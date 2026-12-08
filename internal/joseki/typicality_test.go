package joseki

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"

	"go-practice/internal/game"
)

func Test九路天元の同梱配分は対称な候補全体で一致する(t *testing.T) {
	catalog, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	position := game.Snapshot{BoardSize: 9, CurrentPlayer: "W", Stones: map[string]string{"E5": "B"}}
	matches := catalog.MatchPlay(position)
	totals := make(map[string]float64)
	var sum float64
	for _, move := range matches.Typicality {
		totals[move.Coordinate] = move.Weight
		sum += move.Weight
	}
	for _, tc := range []struct {
		moves []string
		share float64
	}{
		{[]string{"C3", "C7", "G3", "G7"}, .18},
		{[]string{"D3", "D7", "F3", "F7", "C4", "C6", "G4", "G6"}, .41},
		{[]string{"E3", "E7", "C5", "G5"}, .41},
		{[]string{"D4", "D6", "F4", "F6"}, 0},
	} {
		var share float64
		for _, move := range tc.moves {
			share += totals[move] / sum
		}
		if math.Abs(share-tc.share) > 1e-10 {
			t.Errorf("%vの配分 = %v、期待値 = %v", tc.moves, share, tc.share)
		}
	}
}

func Test外部資料の配分は共通の候補を介して統合する(t *testing.T) {
	dir := t.TempDir()
	write := func(name, value string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct{ name, variations, candidates string }{
		{"a", "(;W[aa])(;W[bb])", `{"moves":["aa"],"share_bps":6000},{"moves":["bb"],"share_bps":4000}`},
		{"b", "(;W[aa])(;W[cc])", `{"moves":["aa"],"share_bps":2500},{"moves":["cc"],"share_bps":7500}`},
	} {
		write(tc.name+".sgf", "(;SZ[6];B[ff]"+tc.variations+")")
		write(tc.name+".json", fmt.Sprintf(`{"version":1,"branches":[{"prefix":["ff"],"candidates":[%s]}]}`, tc.candidates))
	}
	write("config.json", `[{"path":"a.sgf","scope":"whole","play":true,"typicality":"a.json"},{"path":"b.sgf","scope":"whole","play":true,"typicality":"b.json"},{"path":"a.sgf","scope":"whole","play":true,"typicality":"a.json"}]`)
	catalog, err := Load(filepath.Join(dir, "config.json"))
	if err != nil || len(catalog.Errors) != 0 {
		t.Fatalf("読み込み結果 = %+v, %v", catalog, err)
	}
	match := catalog.MatchPlay(game.Snapshot{BoardSize: 6, CurrentPlayer: "W", Stones: map[string]string{"F1": "B"}})
	weights := make(map[string]float64)
	for _, move := range match.Typicality {
		weights[move.Coordinate] = move.Weight
	}
	if math.Abs(weights["A6"]/weights["B5"]-1.5) > 1e-10 || math.Abs(weights["C4"]/weights["A6"]-3) > 1e-10 || len(weights) != 3 {
		t.Fatalf("統合後の重み = %v", weights)
	}
}
