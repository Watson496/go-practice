// Package katagotest は外部KataGoのテストダブルを組み立てる。
package katagotest

import (
	"context"

	"go-practice/internal/coordinate"
	"go-practice/internal/game"
	"go-practice/internal/katago"
)

// AnalyzeRanked は既存の局面解析フィクスチャから着手解析の応答を組み立てる。
func AnalyzeRanked(ctx context.Context, analyzer katago.PositionAnalyzer, position game.Snapshot, request katago.RankedAnalysisRequest) (katago.RankedAnalysis, error) {
	if len(request.AfterMoves) > 0 {
		return katago.RankedAnalysis{AfterMoveScores: make([]float64, len(request.AfterMoves))}, nil
	}
	if len(request.AllowedMoves) > 0 {
		return katago.RankedAnalysis{}, nil
	}
	summary, err := analyzer.AnalyzePosition(ctx, position, 64)
	if err != nil {
		return katago.RankedAnalysis{}, err
	}
	size := position.BoardSize
	policy := make([]float64, size*size+1)
	if len(summary.Ownership) != size*size {
		summary.Ownership = make([]float64, size*size)
	}
	for _, candidate := range summary.Candidates {
		point, ok := coordinate.Point(candidate.Move, size)
		if _, occupied := position.Stones[candidate.Move]; ok && !occupied {
			policy[point] = candidate.Prior
		}
	}
	return katago.RankedAnalysis{Summary: summary, Policy: policy, HumanPolicy: policy}, nil
}
