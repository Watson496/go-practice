package katago

import (
	"context"
	"math"
	"testing"

	"go-practice/internal/coordinate"
	"go-practice/internal/game"
)

func Test先パスの抽選から自分の石で囲まれた空点を外す(t *testing.T) {
	position := game.Snapshot{
		BoardSize: 5, CurrentPlayer: "W",
		Stones: map[string]string{"A2": "W", "B1": "W", "C3": "B"},
	}
	options := []game.AICandidate{
		{Coordinate: "A1", Weight: 1},
		{Coordinate: "B2", Weight: 1},
	}
	moves, at50 := firstPassCandidates(position, options, 50)
	if len(moves) != 1 || moves[0].Coordinate != "B2" {
		t.Fatalf("パス以外の候補 = %+v", moves)
	}
	_, at40 := firstPassCandidates(position, options, 40)
	_, at20 := firstPassCandidates(position, options, 20)
	_, at15 := firstPassCandidates(position, options, 15)
	if !(0 < at50 && at50 < at40 && at40 < at20 && at20 < at15 && at15 < 1) {
		t.Fatalf("パス確率 = 50級 %g、40級 %g、20級 %g、15級 %g", at50, at40, at20, at15)
	}
	if _, pass := firstPassCandidates(position, options[:1], 50); pass != 1 {
		t.Fatalf("盤上候補がすべて囲われているときのパス確率 = %g", pass)
	}
}

type firstPassAnalysis struct{}

func (firstPassAnalysis) AnalyzeRankedPosition(_ context.Context, position game.Snapshot, request RankedAnalysisRequest) (RankedAnalysis, error) {
	if len(request.AfterMoves) > 0 {
		return RankedAnalysis{AfterMoveScores: make([]float64, len(request.AfterMoves))}, nil
	}
	policy := make([]float64, position.BoardSize*position.BoardSize+1)
	point, _ := coordinate.Point("B2", position.BoardSize)
	policy[point] = 1
	return RankedAnalysis{
		Summary: Summary{Visits: 64, Ownership: make([]float64, len(policy)-1),
			Candidates: []CandidateSummary{{Move: "pass"}}},
		Policy: policy, HumanPolicy: policy,
	}, nil
}

func Test通常モデルが先にパスを選んだときに確率の境界で着手が変わる(t *testing.T) {
	position := game.Snapshot{
		BoardSize: 5, CurrentPlayer: "W",
		Stones: map[string]string{"A2": "W", "B1": "W", "C3": "B"},
	}
	for _, rank := range []int{15, 50} {
		_, probability := firstPassCandidates(position, []game.AICandidate{{Coordinate: "B2", Weight: 1}}, rank)
		for _, test := range []struct {
			draw float64
			want string
		}{
			{math.Nextafter(probability, 0), "pass"},
			{probability, "B2"},
		} {
			selection, err := selectRankedMove(t.Context(), firstPassAnalysis{}, position, rank, func() float64 {
				return test.draw
			})
			if err != nil {
				t.Fatal(err)
			}
			if selection.SelectedMove != test.want {
				t.Fatalf("%d級の抽選値 %g の着手 = %s、期待値 = %s", rank, test.draw, selection.SelectedMove, test.want)
			}
		}
	}
}

func Test相手のパスに返す手を盤上の候補との目差で決める(t *testing.T) {
	position := game.Snapshot{
		BoardSize: 5, CurrentPlayer: "W",
		Moves: []game.Move{{Color: "B", Coordinate: "pass"}},
	}
	policy := make([]float64, 26)
	point, _ := coordinate.Point("C3", position.BoardSize)
	policy[point] = 1
	for _, test := range []struct {
		name   string
		gain   float64
		visits int
		want   string
	}{
		{"境界未満", replyToPassMaximumGain / 2, 2, "pass"},
		{"境界ちょうど", replyToPassMaximumGain, 2, "pass"},
		{"境界を超える", replyToPassMaximumGain * 1.5, 2, "C3"},
		{"探索数が不足する", replyToPassMaximumGain / 2, 1, "C3"},
	} {
		t.Run(test.name, func(t *testing.T) {
			analyzer := rankedAnalysisStub(func(request RankedAnalysisRequest) RankedAnalysis {
				if len(request.AllowedMoves) > 0 {
					return RankedAnalysis{Summary: Summary{Candidates: []CandidateSummary{
						{Move: "C3", ScoreLead: test.gain, Visits: test.visits},
						{Move: "pass", Visits: 2},
					}}}
				}
				return RankedAnalysis{
					Summary: Summary{Visits: rankedVisits, Ownership: make([]float64, 25),
						Candidates: []CandidateSummary{{Move: "C3"}}},
					Policy: policy, HumanPolicy: policy,
				}
			})
			selection, err := selectRankedMove(t.Context(), analyzer, position, weakestHumanSLRank, func() float64 { return 0 })
			if err != nil {
				t.Fatal(err)
			}
			if selection.SelectedMove != test.want {
				t.Fatalf("応手 = %s、期待値 = %s", selection.SelectedMove, test.want)
			}
		})
	}
}
