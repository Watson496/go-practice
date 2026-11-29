package katago

import (
	"math"
	"strings"

	"go-practice/internal/coordinate"
	"go-practice/internal/game"
)

const replyToPassMaximumGain = 0.25

// rankedReplyToPass は抽選した手の推定目差がパスを十分に上回るかで応手を決める。
func rankedReplyToPass(selected string, candidates []CandidateSummary) string {
	scores := make(map[string]float64)
	for _, candidate := range candidates {
		if candidate.Visits >= 2 {
			scores[strings.ToLower(candidate.Move)] = candidate.ScoreLead
		}
	}
	score, hasMove := scores[strings.ToLower(selected)]
	pass, hasPass := scores["pass"]
	if hasMove && hasPass && score-pass <= replyToPassMaximumGain {
		return "pass"
	}
	return selected
}

// firstPassCandidates は通常モデルが先にパスしたい局面の盤上候補とパスの確率を返す。
func firstPassCandidates(position game.Snapshot, candidates []game.AICandidate, rank int) ([]game.AICandidate, float64) {
	size := position.BoardSize
	var own, opposing []int
	for vertex, color := range position.Stones {
		point, ok := coordinate.Point(vertex, size)
		if !ok {
			continue
		}
		if color == position.CurrentPlayer {
			own = append(own, point)
		} else {
			opposing = append(opposing, point)
		}
	}
	if len(own) == 0 || len(opposing) == 0 {
		return nil, 1
	}
	enclosed := make(map[string]bool)
	for _, vertex := range game.TerritoryCoordinates(size, position.Stones)[position.CurrentPlayer] {
		enclosed[vertex] = true
	}
	var remaining []game.AICandidate
	var total, continuation float64
	for _, candidate := range candidates {
		total += candidate.Weight
		point, _ := coordinate.Point(candidate.Coordinate, size)
		if enclosed[candidate.Coordinate] {
			continue
		}
		distance := nearestSquaredDistance(point, own, size) + nearestSquaredDistance(point, opposing, size)
		candidate.Weight *= math.Exp(-distance / 4)
		continuation += candidate.Weight
		remaining = append(remaining, candidate)
	}
	if continuation == 0 {
		return nil, 1
	}
	const rankCenter = 20
	const rankWidth = 5
	rankEffect := rankWidth * math.Log1p(math.Exp(float64(rank-rankCenter)/rankWidth))
	weightedEffect := (continuation / total) * rankEffect
	return remaining, math.Exp(-weightedEffect * weightedEffect / 45)
}
