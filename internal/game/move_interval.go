package game

import (
	"errors"
	"slices"
)

var (
	errMoveIntervalNotAncestor = errors.New("開始局面は終了局面の祖先を指定してください")
	errMoveIntervalEmpty       = errors.New("指定した区間に着手がありません")
)

// MovesSince は指定された祖先の次から現在局面までの着手を時間順に返す。
func (session *Session) MovesSince(ancestorID string) ([]Move, error) {
	if _, ok := session.treeNodes[ancestorID]; !ok {
		return nil, newCategorizedError(errorCategoryNodeNotFound, gameTreePositionNotFoundMessage)
	}
	moves, err := treePath(session.treeNodes, session.currentNodeID, ancestorID)
	if err != nil {
		return nil, errMoveIntervalNotAncestor
	}
	if len(moves) == 0 {
		return nil, errMoveIntervalEmpty
	}
	for i := range moves {
		moves[i].Captured = slices.Clone(moves[i].Captured)
	}
	return moves, nil
}
