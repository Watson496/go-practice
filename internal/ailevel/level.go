// Package ailevel はアプリで扱うAIレベルの範囲を定義する。
package ailevel

import "fmt"

const (
	Minimum  = 1
	Maximum  = 59
	firstDan = 51
	Default  = firstDan - 20
)

// Valid はAIレベルが対応範囲にあるかを返す。
func Valid(level int) bool {
	return level >= Minimum && level <= Maximum
}

// Validate はAIレベルが対応範囲内かを検査する。
func Validate(level int) error {
	if !Valid(level) {
		return fmt.Errorf("AIレベルは%d以上%d以下にしてください", Minimum, Maximum)
	}
	return nil
}

// Rank は段級位を級の尺度で返す。0は初段、負数は二段以上を表す。
func Rank(level int) (int, bool) {
	return firstDan - level, Valid(level)
}

// Description はAIレベルと段級位の対応を説明する。
func Description() string {
	weakest, _ := Rank(Minimum)
	strongest, _ := Rank(Maximum)
	return fmt.Sprintf("%d〜%dは%d級から1級、%d〜%dは初段から%d段", Minimum, firstDan-1, weakest, firstDan, Maximum, 1-strongest)
}
