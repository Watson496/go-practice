package game

import (
	"errors"
	"slices"
	"testing"
)

func Test着手区間は開始局面の次から時系列で返す(t *testing.T) {
	session := mustNewTestSession(t, "interval", 9, 6.5)
	mustPlayTest(t, session, "C7")
	ancestor := session.Snapshot().CurrentNodeID
	mustPlayTest(t, session, "D7")
	mustPlayTest(t, session, "E7")
	moves, err := session.MovesSince(ancestor)
	if err != nil || !slices.EqualFunc(moves, []Move{{Color: "W", Coordinate: "D7"}, {Color: "B", Coordinate: "E7"}}, func(a, b Move) bool {
		return a.Color == b.Color && a.Coordinate == b.Coordinate
	}) {
		t.Fatalf("着手区間 = %+v、エラー = %v", moves, err)
	}
}

func Test着手区間は存在しない開始局面を拒否する(t *testing.T) {
	session := mustNewTestSession(t, "interval", 9, 6.5)
	if moves, err := session.MovesSince("missing"); !IsNodeNotFound(err) || len(moves) != 0 {
		t.Fatalf("存在しない開始局面の着手区間 = %+v、エラー = %v", moves, err)
	}
}

func Test着手区間は別の分岐の開始局面を拒否する(t *testing.T) {
	session := mustNewTestSession(t, "interval", 9, 6.5)
	mustPlayTest(t, session, "C7")
	sibling := session.Snapshot().CurrentNodeID
	if err := session.Navigate("root"); err != nil {
		t.Fatal(err)
	}
	mustPlayTest(t, session, "D7")
	if moves, err := session.MovesSince(sibling); !errors.Is(err, errMoveIntervalNotAncestor) || len(moves) != 0 {
		t.Fatalf("別の分岐からの着手区間 = %+v、エラー = %v", moves, err)
	}
}

func Test着手区間は空の区間を拒否する(t *testing.T) {
	session := mustNewTestSession(t, "interval", 9, 6.5)
	if moves, err := session.MovesSince("root"); !errors.Is(err, errMoveIntervalEmpty) || len(moves) != 0 {
		t.Fatalf("空の着手区間 = %+v、エラー = %v", moves, err)
	}
}
