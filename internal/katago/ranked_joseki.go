package katago

import (
	"context"
	"fmt"
	"math"

	"go-practice/internal/coordinate"
	"go-practice/internal/game"
	"go-practice/internal/joseki"
)

// 倍率と目差の閾値は試し打ち用の暫定値。
const (
	josekiPenalty   = 0.8
	josekiLossLimit = 2.0
	josekiVisits    = 8
)

func applyJosekiWeights(ctx context.Context, analyzer RankedPositionAnalyzer, position game.Snapshot, candidates []game.AICandidate, reference string, rank int, matches joseki.PlayMatch) error {
	eligible := make(map[int]bool)
	var indices []int
	moves := []string{reference}
	for i, c := range candidates {
		switch {
		case matches.Votes[c.Coordinate] < 0:
			candidates[i].Weight *= josekiPenalty
		case matches.Votes[c.Coordinate] > 0 && c.Coordinate == reference:
			eligible[i] = true
		case matches.Votes[c.Coordinate] > 0:
			indices = append(indices, i)
			moves = append(moves, c.Coordinate)
		}
	}
	if len(indices) > 0 {
		evaluation, err := analyzer.AnalyzeRankedPosition(ctx, position, RankedAnalysisRequest{AfterMoves: moves, AfterMoveVisits: josekiVisits})
		if err != nil {
			return fmt.Errorf("定石候補の目差を評価できません：%w", err)
		}
		scores := evaluation.AfterMoveScores
		if len(scores) != len(moves) {
			return fmt.Errorf("定石候補の目差評価の件数が一致しません")
		}
		for j, i := range indices {
			if scores[0]-scores[j+1] <= josekiLossLimit {
				eligible[i] = true
			}
		}
	}

	typicality := make(map[string]joseki.TypicalMove, len(matches.Typicality))
	for _, move := range matches.Typicality {
		typicality[move.Coordinate] = move
	}
	// 級位が下がるほど定石手に確率を移し、定石手内では典型性を強く反映する。
	r := float64(rank)
	transfer := 1 / (1 + 4.6*math.Exp(-.09*r))
	strength := 1 / (1 + math.Exp(-math.Log(3)*r/8))

	groups := make(map[int][]int)
	for i, candidate := range candidates {
		group := -1
		if matches.Corners != nil {
			var matched bool
			group, matched = matches.Corners[candidate.Coordinate]
			if !matched {
				point, _ := coordinate.Point(candidate.Coordinate, position.BoardSize)
				group = nearestJosekiCorner(point, position.BoardSize)
			}
		}
		groups[group] = append(groups[group], i)
	}
	for _, group := range groups {
		applyJosekiGroupWeights(candidates, group, eligible, typicality, transfer, strength)
	}
	return nil
}

func nearestJosekiCorner(point, size int) int {
	corner := 0
	if 2*(point%size) > size-1 {
		corner += size - 1
	}
	if 2*(point/size) > size-1 {
		corner += size * (size - 1)
	}
	return corner
}

func applyJosekiGroupWeights(candidates []game.AICandidate, group []int, eligible map[int]bool, typicality map[string]joseki.TypicalMove, transfer, strength float64) {
	type component struct{ baseline, target float64 }
	totals := make(map[string]component)
	var standard, other float64
	for _, i := range group {
		c := candidates[i]
		if !eligible[i] {
			other += c.Weight
			continue
		}
		standard += c.Weight
		if move := typicality[c.Coordinate]; move.Group != "" {
			sum := totals[move.Group]
			sum.baseline += c.Weight
			sum.target += move.Weight
			totals[move.Group] = sum
		}
	}
	if standard == 0 {
		return
	}
	multiplier := 1.0
	if other > 0 {
		// 定石外の重みを基準に、抽選確率が q₀ + ρ(1 − q₀) になる倍率を求める。
		multiplier = (1 + transfer*other/standard) / (1 - transfer)
	}
	for _, i := range group {
		if !eligible[i] {
			continue
		}
		c := &candidates[i]
		move := typicality[c.Coordinate]
		weight := c.Weight
		if sum := totals[move.Group]; sum.target > 0 {
			weight = (1-strength)*weight + strength*sum.baseline*move.Weight/sum.target
		}
		c.Weight = multiplier * weight
	}
}
