package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"go-practice/internal/apicontract"
	"go-practice/internal/game"
	"go-practice/internal/joseki"
)

// LoadJoseki はHTTPサーバーの起動前に定石資料を読み込む。
func (server *Server) LoadJoseki(path string) error {
	catalog, err := joseki.Load(path)
	if err != nil {
		return err
	}
	for _, failure := range catalog.Errors {
		slog.Warn("定石資料を読み込めません", "path", failure.Path, "error", failure.Message)
	}
	server.joseki = catalog
	return nil
}

func (server *Server) josekiInput(input apicontract.JosekiSearchRequest) (joseki.Search, *agentPositionError) {
	query := joseki.Search{BoardSize: input.BoardSize, Stones: input.Stones, Turn: input.Turn, Moves: input.Moves, Region: input.Region, Text: input.Text, Offset: input.Offset}
	if err := query.ValidateContext(input.ContextID, input.FromNodeID); err != nil {
		return query, &agentPositionError{http.StatusBadRequest, err.Error()}
	}
	if input.ContextID == "" {
		return query, nil
	}
	position, err := server.selectedPosition(input.ContextID)
	if err != nil {
		return query, err
	}
	snapshot := position.session.Snapshot()
	query.BoardSize = snapshot.BoardSize
	if input.FromNodeID == "" {
		query.Stones, query.Turn = snapshot.Stones, snapshot.CurrentPlayer
		return query, nil
	}
	moves, moveErr := position.session.MovesSince(input.FromNodeID)
	if game.IsNodeNotFound(moveErr) {
		return query, &agentPositionError{http.StatusNotFound, positionNotFoundMessage}
	}
	if moveErr != nil {
		return query, &agentPositionError{http.StatusBadRequest, moveErr.Error()}
	}
	query.Moves = moves
	query.EndStones, query.EndTurn = snapshot.Stones, snapshot.CurrentPlayer
	return query, nil
}

func (server *Server) searchJoseki(w http.ResponseWriter, r *http.Request) {
	var input apicontract.JosekiSearchRequest
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, decodeJSONErrorStatus(err), err.Error())
		return
	}
	query, err := server.josekiInput(input)
	if err != nil {
		writeError(w, err.status, err.Error())
		return
	}
	result, searchErr := server.joseki.Search(r.Context(), query)
	switch {
	case errors.Is(searchErr, context.Canceled):
		w.WriteHeader(clientClosedRequestStatus)
		return
	case errors.Is(searchErr, context.DeadlineExceeded):
		writeError(w, http.StatusGatewayTimeout, "定石資料の検索が制限時間内に完了しませんでした")
		return
	case searchErr != nil:
		writeError(w, http.StatusBadRequest, searchErr.Error())
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (server *Server) getJoseki(w http.ResponseWriter, r *http.Request) {
	var input apicontract.JosekiDetailRequest
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, decodeJSONErrorStatus(err), err.Error())
		return
	}
	var compare *joseki.BoardComparison
	if input.Compare != nil {
		query, err := server.josekiInput(apicontract.JosekiSearchRequest{JosekiPositionRequest: *input.Compare})
		if err != nil {
			writeError(w, err.status, err.Error())
			return
		}
		compare = &joseki.BoardComparison{BoardSize: query.BoardSize, Stones: query.Stones, Turn: query.Turn, Region: query.Region}
	}
	result, err := server.joseki.Detail(*input.Reference, compare, input.ChildOffset)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, joseki.ErrReferenceNotFound) {
			status = http.StatusNotFound
		}
		writeError(w, status, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (server *Server) validateJosekiDistribution(w http.ResponseWriter, r *http.Request) {
	var input struct {
		File         *int   `json:"file"`
		Distribution string `json:"distribution"`
	}
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, decodeJSONErrorStatus(err), err.Error())
		return
	}
	if input.File == nil {
		writeError(w, http.StatusBadRequest, "資料番号を指定してください")
		return
	}
	result, err := server.joseki.ValidateDistribution(*input.File, []byte(input.Distribution))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, result)
}
