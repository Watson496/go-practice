package mcp

import (
	"context"
	"go-practice/internal/game"
	"go-practice/internal/katago"
	"go-practice/internal/katagotest"
)

func (a *cancellableMCPAI) AnalyzeRankedPosition(ctx context.Context, position game.Snapshot, request katago.RankedAnalysisRequest) (katago.RankedAnalysis, error) {
	return katagotest.AnalyzeRanked(ctx, a, position, request)
}

func (a mcpIntegrationAI) AnalyzeRankedPosition(ctx context.Context, position game.Snapshot, request katago.RankedAnalysisRequest) (katago.RankedAnalysis, error) {
	return katagotest.AnalyzeRanked(ctx, a, position, request)
}
