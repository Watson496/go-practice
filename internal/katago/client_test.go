package katago

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go-practice/internal/coordinate"
	"go-practice/internal/game"
)

func TestKataGo補助プロセス(t *testing.T) {
	if os.Getenv("GO_PRACTICE_KATAGO_HELPER") != "1" {
		return
	}
	var input query
	if err := json.NewDecoder(os.Stdin).Decode(&input); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	if input.OverrideSettings["reportAnalysisWinratesAs"] != "BLACK" {
		fmt.Fprintln(os.Stderr, "解析結果の視点が黒に固定されていません")
		os.Exit(2)
	}
	if input.Rules != applicationRules {
		fmt.Fprintf(os.Stderr, "解析規則が一致しません：%+v\n", input.Rules)
		os.Exit(2)
	}
	if len(input.Moves) > 0 && (input.InitialPlayer != "W" ||
		len(input.InitialStones) != 1 || input.InitialStones[0] != (move{"B", "C3"}) ||
		len(input.Moves) != 1 || input.Moves[0] != (move{"W", "A1"}) ||
		len(input.AnalyzeTurns) != 1 || input.AnalyzeTurns[0] != 1) {
		fmt.Fprintf(os.Stderr, "開始手番・初期配置・着手列・解析対象手数が一致しません：%+v\n", input)
		os.Exit(2)
	}
	currentPlayer := input.InitialPlayer
	if currentPlayer == "" {
		currentPlayer = "B"
	}
	for range input.Moves {
		if currentPlayer == "B" {
			currentPlayer = "W"
		} else {
			currentPlayer = "B"
		}
	}
	ownership := make([]float64, input.BoardXSize*input.BoardYSize)
	selectedMove := "D4"
	output := map[string]any{
		"id": input.ID, "turnNumber": len(input.Moves), "ownership": ownership,
		"rootInfo": map[string]any{
			"currentPlayer": currentPlayer, "scoreLead": 0, "winrate": 0.5, "visits": input.MaxVisits,
		},
		"moveInfos": []map[string]any{{"move": selectedMove, "visits": input.MaxVisits, "scoreLead": 0, "winrate": 0.5, "prior": 1, "pv": []string{selectedMove}}},
	}
	if profile := os.Getenv("GO_PRACTICE_KATAGO_EXPECTED_HUMAN_PROFILE"); profile != "" {
		modelArg := slices.Index(os.Args, "-human-model")
		if modelArg < 0 || modelArg+1 >= len(os.Args) || os.Args[modelArg+1] != "human" {
			fmt.Fprintln(os.Stderr, "HumanSLモデルが起動引数に指定されていません")
			os.Exit(2)
		}
		if input.OverrideSettings["humanSLProfile"] != profile || !input.IncludePolicy {
			fmt.Fprintf(os.Stderr, "HumanSLのプロファイルまたは着手確率の要求が一致しません：%+v\n", input)
			os.Exit(2)
		}
		policy := make([]float64, len(ownership)+1)
		for coordinateName, weight := range map[string]float64{"D4": .499, "C3": .001, "A5": .5} {
			point, _ := coordinate.Point(coordinateName, input.BoardXSize)
			policy[point] = weight
		}
		output["policy"], output["humanPolicy"] = policy, policy
	}
	if err := json.NewEncoder(os.Stdout).Encode(output); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	os.Exit(0)
}

func TestKataGoプロセスを介して局面を解析し着手を選ぶ(t *testing.T) {
	t.Setenv("GO_PRACTICE_KATAGO_HELPER", "1")
	helper := filepath.Join(t.TempDir(), "katago-helper")
	script := "#!/bin/sh\nexec \"" + os.Args[0] + "\" -test.run=TestKataGo補助プロセス -- \"$@\"\n"
	if err := os.WriteFile(helper, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	player := Player{Options: Options{BinaryPath: helper, ModelPath: "model", HumanModelPath: "human", ConfigPath: "config"}}
	position, err := game.NewConfiguredSession("解析境界", 5, 5.5, 0)
	if err != nil {
		t.Fatal(err)
	}
	summary, err := player.AnalyzePosition(context.Background(), position.Snapshot(), 7)
	if err != nil {
		t.Fatal(err)
	}
	if summary.Visits != 7 || summary.CurrentPlayer != "B" || len(summary.Ownership) != 25 || len(summary.Candidates) != 1 || summary.Candidates[0].Move != "D4" {
		t.Fatalf("解析結果 = %+v", summary)
	}
	t.Setenv("GO_PRACTICE_KATAGO_EXPECTED_HUMAN_PROFILE", "rank_20k")
	selection, err := SelectMoveDetails(context.Background(), player, position.Snapshot(), 31)
	t.Setenv("GO_PRACTICE_KATAGO_EXPECTED_HUMAN_PROFILE", "")
	if err != nil {
		t.Fatal(err)
	}
	if selection.EngineMove != "D4" || selection.SelectedMove != "D4" || selection.AnalysisVisits != rankedVisits {
		t.Fatalf("着手選択 = %+v", selection)
	}

	if candidates := selection.Candidates(); len(candidates) != 2 || candidates[0].Coordinate != "D4" || candidates[1].Coordinate != "C3" {
		t.Fatalf("天元を含む5路盤の初手候補 = %+v", candidates)
	}

	configured, err := game.NewSessionWithSetup("配置と開始手番の解析境界", 5, 5.5, 0, map[string]string{"C3": "B"}, "W")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := configured.Play("A1"); err != nil {
		t.Fatal(err)
	}
	summary, err = player.AnalyzePosition(context.Background(), configured.Snapshot(), 7)
	if err != nil {
		t.Fatal(err)
	}
	if summary.CurrentPlayer != "B" || summary.TurnNumber != 1 {
		t.Fatalf("白番で開始した局面の解析結果 = %+v", summary)
	}
}

func TestKataGoの解析結果を読み取る(t *testing.T) {
	t.Parallel()

	result, err := scanResult(bufio.NewScanner(strings.NewReader("\n{\"id\":\"test\",\"turnNumber\":3}\n")))
	if err != nil {
		t.Fatalf("解析結果の読み取りでエラーが発生した：%v", err)
	}
	if result["id"] != "test" {
		t.Fatalf("結果の識別子 = %#v、期待値 = test", result["id"])
	}
}

func Test解析結果の読取時にKataGoの診断行を除外する(t *testing.T) {
	t.Parallel()

	result, err := scanResult(bufio.NewScanner(strings.NewReader("Engine ready\n{\"id\":\"test\",\"turnNumber\":3}\n")))
	if err != nil {
		t.Fatalf("解析結果の読み取りでエラーが発生した：%v", err)
	}
	if result["id"] != "test" {
		t.Fatalf("結果の識別子 = %#v、期待値 = test", result["id"])
	}
}

func Test解析結果に含まれるKataGoのエラーを報告する(t *testing.T) {
	t.Parallel()

	_, err := scanResult(bufio.NewScanner(strings.NewReader("{\"id\":\"test\",\"error\":\"bad query\"}\n")))
	if err == nil {
		t.Fatal("KataGoが拒否した解析結果を受け付けました")
	}
}

func Test警告行を除外して解析結果を返す(t *testing.T) {
	t.Parallel()

	input := "{\"id\":\"test\",\"field\":\"focusMoves\",\"warning\":\"example warning\"}\n" +
		"{\"id\":\"test\",\"rootInfo\":{},\"moveInfos\":[],\"turnNumber\":0}\n"
	result, err := scanResult(bufio.NewScanner(strings.NewReader(input)))
	if err != nil {
		t.Fatalf("解析結果の読み取りでエラーが発生した：%v", err)
	}
	if _, exists := result["rootInfo"]; !exists {
		t.Fatalf("警告の次にある解析結果を返していない：%#v", result)
	}
	if _, exists := result["warning"]; exists {
		t.Fatalf("警告が解析結果に混入している：%#v", result)
	}
}

func Test標準エラー出力は末尾だけを保持する(t *testing.T) {
	t.Parallel()

	buffer := newTailBuffer(5)
	for _, value := range []string{"ab", "cdef", "ghijkl"} {
		written, err := buffer.Write([]byte(value))
		if err != nil || written != len(value) {
			t.Fatalf("書込結果 = %d、%v", written, err)
		}
	}
	if actual := buffer.String(); actual != "hijkl" {
		t.Fatalf("保持した末尾 = %q、期待値 = %q", actual, "hijkl")
	}
}

func Test解析に使うファイルが変わると解析版も変わる(t *testing.T) {
	directory := t.TempDir()
	binaryPath := filepath.Join(directory, "katago")
	modelPath := filepath.Join(directory, "model.bin")
	configPath := filepath.Join(directory, "analysis.cfg")
	for _, path := range []string{binaryPath, modelPath, configPath} {
		if err := os.WriteFile(path, []byte("初期内容"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	player := Player{Options: Options{
		BinaryPath:     binaryPath,
		ModelPath:      modelPath,
		ConfigPath:     configPath,
		OverrideConfig: "maxVisits=100",
	}}
	before := player.AnalysisVersion()
	if !strings.Contains(before, "perspective=black;ko=POSITIONAL;scoring=AREA;suicide=false;whiteHandicapBonus=0") || !strings.Contains(before, "override:") || strings.Contains(before, "maxVisits=100") {
		t.Fatalf("解析版に解析条件が含まれていない：%q", before)
	}
	for _, path := range []string{binaryPath, modelPath, configPath} {
		if strings.Contains(before, path) {
			t.Fatalf("解析版にローカルパス%qが含まれている：%q", path, before)
		}
	}
	changedOverride := player
	changedOverride.Options.OverrideConfig = "maxVisits=101"
	if changedOverride.AnalysisVersion() == before {
		t.Fatal("KataGoの追加設定を変更しても解析版が変わらない")
	}
	if err := os.WriteFile(modelPath, []byte("変更後の長い内容"), 0o600); err != nil {
		t.Fatal(err)
	}
	after := player.AnalysisVersion()
	if after == before {
		t.Fatalf("解析ファイルを変更しても解析版が変わらない：%q", after)
	}
	if err := os.Remove(configPath); err != nil {
		t.Fatal(err)
	}
	if missing := player.AnalysisVersion(); strings.Contains(missing, configPath) || !strings.Contains(missing, "config:") || !strings.Contains(missing, ":unavailable") {
		t.Fatalf("読めない解析ファイルが解析版に反映されていない：%q", missing)
	}
}

func Test一括解析の応答を要求順に返す(t *testing.T) {
	helper := filepath.Join(t.TempDir(), "katago-helper")
	script := `#!/bin/sh
IFS= read -r first
IFS= read -r second
printf '%s\n' 'Engine ready' '{"id":"first","warning":"解析中"}' '{"id":"second","turnNumber":2}' '{"id":"first","turnNumber":1}'
`
	if err := os.WriteFile(helper, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	responses, err := analyzeBatch(context.Background(), Options{BinaryPath: helper}, []query{{ID: "first"}, {ID: "second"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(responses) != 2 || responses[0]["id"] != "first" || responses[1]["id"] != "second" {
		t.Fatalf("一括解析の応答 = %#v", responses)
	}
}
