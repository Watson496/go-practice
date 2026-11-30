package apicontract

import "go-practice/internal/game"

// JosekiReference は詳細を取得する資料と変換先を指定する。
type JosekiReference struct {
	File       int  `json:"file" required:"true"`
	Node       int  `json:"node" required:"true"`
	BoardSize  int  `json:"boardSize" required:"true"`
	Symmetry   int  `json:"symmetry"`
	XOffset    int  `json:"xOffset"`
	YOffset    int  `json:"yOffset"`
	SwapColors bool `json:"swapColors"`
}

// JosekiPositionRequest は比較する実戦局面または仮の盤面を指定する。
type JosekiPositionRequest struct {
	BoardSize int               `json:"boardSize,omitempty"`
	Stones    map[string]string `json:"stones,omitempty"`
	Turn      string            `json:"turn,omitempty"`
	Region    []string          `json:"region,omitempty"`
	ContextID string            `json:"contextId,omitempty"`
}

// JosekiDetailRequest は資料の詳細取得と任意の盤面比較を指定する。
type JosekiDetailRequest struct {
	Reference   *JosekiReference       `json:"reference" null:"reject" required:"true"`
	Compare     *JosekiPositionRequest `json:"compare,omitempty" null:"reject"`
	ChildOffset int                    `json:"childOffset,omitempty"`
}

// JosekiSearchRequest は定石資料の検索条件を指定する。
type JosekiSearchRequest struct {
	JosekiPositionRequest
	Moves      []game.Move `json:"moves,omitempty"`
	Text       string      `json:"text,omitempty"`
	Offset     int         `json:"offset,omitempty"`
	FromNodeID string      `json:"fromNodeId,omitempty"`
}
