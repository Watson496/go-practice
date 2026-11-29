package api

import (
	"context"
	"go-practice/internal/game"
	"go-practice/internal/katago"
	"go-practice/internal/katagotest"
)

func (a *agentBlockingAnalyzer) AnalyzeRankedPosition(ctx context.Context, position game.Snapshot, request katago.RankedAnalysisRequest) (katago.RankedAnalysis, error) {
	return katagotest.AnalyzeRanked(ctx, a, position, request)
}

func (a *agentRetryAnalyzer) AnalyzeRankedPosition(ctx context.Context, position game.Snapshot, request katago.RankedAnalysisRequest) (katago.RankedAnalysis, error) {
	return katagotest.AnalyzeRanked(ctx, a, position, request)
}

func (a *cancellableBlockingAnalyzer) AnalyzeRankedPosition(ctx context.Context, position game.Snapshot, request katago.RankedAnalysisRequest) (katago.RankedAnalysis, error) {
	return katagotest.AnalyzeRanked(ctx, a, position, request)
}

func (a *countedBlockingAnalyzer) AnalyzeRankedPosition(ctx context.Context, position game.Snapshot, request katago.RankedAnalysisRequest) (katago.RankedAnalysis, error) {
	return katagotest.AnalyzeRanked(ctx, a, position, request)
}

func (a *lateResultEngine) AnalyzeRankedPosition(ctx context.Context, position game.Snapshot, request katago.RankedAnalysisRequest) (katago.RankedAnalysis, error) {
	return katagotest.AnalyzeRanked(ctx, a, position, request)
}

func (a *restartableAIAnalyzer) AnalyzeRankedPosition(ctx context.Context, position game.Snapshot, request katago.RankedAnalysisRequest) (katago.RankedAnalysis, error) {
	return katagotest.AnalyzeRanked(ctx, a, position, request)
}

func (a *restartableAnalyzer) AnalyzeRankedPosition(ctx context.Context, position game.Snapshot, request katago.RankedAnalysisRequest) (katago.RankedAnalysis, error) {
	return katagotest.AnalyzeRanked(ctx, a, position, request)
}

func (a blockingAnalyzer) AnalyzeRankedPosition(ctx context.Context, position game.Snapshot, request katago.RankedAnalysisRequest) (katago.RankedAnalysis, error) {
	return katagotest.AnalyzeRanked(ctx, a, position, request)
}

func (a cancellingAnalyzer) AnalyzeRankedPosition(ctx context.Context, position game.Snapshot, request katago.RankedAnalysisRequest) (katago.RankedAnalysis, error) {
	return katagotest.AnalyzeRanked(ctx, a, position, request)
}

func (a deadStoneAnalyzer) AnalyzeRankedPosition(ctx context.Context, position game.Snapshot, request katago.RankedAnalysisRequest) (katago.RankedAnalysis, error) {
	return katagotest.AnalyzeRanked(ctx, a, position, request)
}

func (a deadlineAnalyzer) AnalyzeRankedPosition(ctx context.Context, position game.Snapshot, request katago.RankedAnalysisRequest) (katago.RankedAnalysis, error) {
	return katagotest.AnalyzeRanked(ctx, a, position, request)
}

func (a detailedFixedAnalyzer) AnalyzeRankedPosition(ctx context.Context, position game.Snapshot, request katago.RankedAnalysisRequest) (katago.RankedAnalysis, error) {
	return katagotest.AnalyzeRanked(ctx, a, position, request)
}

func (a fixedAnalyzer) AnalyzeRankedPosition(ctx context.Context, position game.Snapshot, request katago.RankedAnalysisRequest) (katago.RankedAnalysis, error) {
	return katagotest.AnalyzeRanked(ctx, a, position, request)
}

func (a invalidCoordinateAnalysisAnalyzer) AnalyzeRankedPosition(ctx context.Context, position game.Snapshot, request katago.RankedAnalysisRequest) (katago.RankedAnalysis, error) {
	return katagotest.AnalyzeRanked(ctx, a, position, request)
}

func (a invalidWinrateAnalysisAnalyzer) AnalyzeRankedPosition(ctx context.Context, position game.Snapshot, request katago.RankedAnalysisRequest) (katago.RankedAnalysis, error) {
	return katagotest.AnalyzeRanked(ctx, a, position, request)
}

func (a mismatchedPositionAnalysisAnalyzer) AnalyzeRankedPosition(ctx context.Context, position game.Snapshot, request katago.RankedAnalysisRequest) (katago.RankedAnalysis, error) {
	return katagotest.AnalyzeRanked(ctx, a, position, request)
}

func (a missingOwnershipAnalysisAnalyzer) AnalyzeRankedPosition(ctx context.Context, position game.Snapshot, request katago.RankedAnalysisRequest) (katago.RankedAnalysis, error) {
	return katagotest.AnalyzeRanked(ctx, a, position, request)
}

func (a moveNumberAnalyzer) AnalyzeRankedPosition(ctx context.Context, position game.Snapshot, request katago.RankedAnalysisRequest) (katago.RankedAnalysis, error) {
	return katagotest.AnalyzeRanked(ctx, a, position, request)
}

func (a reportedVisitsAnalyzer) AnalyzeRankedPosition(ctx context.Context, position game.Snapshot, request katago.RankedAnalysisRequest) (katago.RankedAnalysis, error) {
	return katagotest.AnalyzeRanked(ctx, a, position, request)
}

func (a zeroVisitAnalysisAnalyzer) AnalyzeRankedPosition(ctx context.Context, position game.Snapshot, request katago.RankedAnalysisRequest) (katago.RankedAnalysis, error) {
	return katagotest.AnalyzeRanked(ctx, a, position, request)
}

func (a zeroVisitAnalyzer) AnalyzeRankedPosition(ctx context.Context, position game.Snapshot, request katago.RankedAnalysisRequest) (katago.RankedAnalysis, error) {
	return katagotest.AnalyzeRanked(ctx, a, position, request)
}
