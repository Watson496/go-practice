// Package katago はKataGoとの通信と解析結果の検証を扱う。
package katago

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"os/exec"
	"time"
)

type Options struct {
	BinaryPath     string
	ModelPath      string
	HumanModelPath string
	ConfigPath     string
	OverrideConfig string
}

type move [2]string

type rules struct {
	Ko                 string `json:"ko"`
	Scoring            string `json:"scoring"`
	Suicide            bool   `json:"suicide"`
	WhiteHandicapBonus string `json:"whiteHandicapBonus"`
}

var applicationRules = rules{Ko: "POSITIONAL", Scoring: "AREA", Suicide: false, WhiteHandicapBonus: "0"}

type query struct {
	ID               string         `json:"id"`
	InitialStones    []move         `json:"initialStones,omitempty"`
	InitialPlayer    string         `json:"initialPlayer,omitempty"`
	Moves            []move         `json:"moves"`
	Rules            rules          `json:"rules"`
	Komi             float64        `json:"komi"`
	BoardXSize       int            `json:"boardXSize"`
	BoardYSize       int            `json:"boardYSize"`
	AnalyzeTurns     []int          `json:"analyzeTurns"`
	MaxVisits        int            `json:"maxVisits"`
	IncludePolicy    bool           `json:"includePolicy,omitempty"`
	AllowMoves       []allowedMoves `json:"allowMoves,omitempty"`
	IncludeOwnership bool           `json:"includeOwnership"`
	OverrideSettings map[string]any `json:"overrideSettings,omitempty"`
}

type allowedMoves struct {
	Player     string   `json:"player"`
	Moves      []string `json:"moves"`
	UntilDepth int      `json:"untilDepth"`
}

type result map[string]any

const maximumDiagnosticOutputLength = 4000

func analyze(ctx context.Context, options Options, request query) (result, error) {
	results, err := analyzeBatch(ctx, options, []query{request})
	if err != nil {
		return nil, err
	}
	return results[0], nil
}

func analyzeBatch(ctx context.Context, options Options, queries []query) ([]result, error) {
	started := time.Now()
	commandArgs := []string{
		"analysis",
		"-model", options.ModelPath,
		"-config", options.ConfigPath,
		"-quit-without-waiting",
	}
	if options.OverrideConfig != "" {
		commandArgs = append(commandArgs, "-override-config", options.OverrideConfig)
	}
	if options.HumanModelPath != "" {
		commandArgs = append(commandArgs, "-human-model", options.HumanModelPath)
	}
	command := exec.CommandContext(ctx, options.BinaryPath, commandArgs...)
	configureProcessTermination(command)
	stdin, err := command.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("KataGoの標準入力を開けません：%w", err)
	}
	stdout, err := command.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("KataGoの標準出力を開けません：%w", err)
	}
	stderr := newTailBuffer(maximumDiagnosticOutputLength)
	command.Stderr = &stderr

	if err := command.Start(); err != nil {
		return nil, fmt.Errorf("KataGoを起動できません：%w", err)
	}
	writeDone := make(chan error, 1)
	go func() {
		encoder := json.NewEncoder(stdin)
		for _, request := range queries {
			settings := map[string]any{"reportAnalysisWinratesAs": "BLACK"}
			maps.Copy(settings, request.OverrideSettings)
			request.OverrideSettings = settings
			if err := encoder.Encode(request); err != nil {
				_ = stdin.Close()
				writeDone <- err
				return
			}
		}
		writeDone <- nil
	}()
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 64*1024), 16*1024*1024)
	byID := make(map[string]result, len(queries))
	var readErr error
	if len(queries) == 1 {
		var response result
		response, readErr = scanResult(scanner)
		byID[queries[0].ID] = response
	} else {
		for range queries {
			var response result
			response, readErr = scanResult(scanner)
			if readErr != nil {
				break
			}
			id, _ := response["id"].(string)
			byID[id] = response
		}
	}
	_ = stdin.Close()
	if readErr != nil {
		_ = command.Process.Kill()
	}
	writeErr := <-writeDone
	waitErr := command.Wait()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if readErr != nil {
		return nil, fmt.Errorf("KataGoの解析結果を読み込めません：%w。標準エラー出力：%s", readErr, stderr.String())
	}
	if writeErr != nil {
		return nil, fmt.Errorf("KataGoへ解析要求を送信できません：%w", writeErr)
	}
	if waitErr != nil {
		return nil, fmt.Errorf("KataGoが異常終了しました：%w。標準エラー出力：%s", waitErr, stderr.String())
	}
	results := make([]result, len(queries))
	for i, request := range queries {
		response, ok := byID[request.ID]
		if !ok {
			return nil, fmt.Errorf("KataGoの解析結果に要求ID %q がありません", request.ID)
		}
		results[i] = response
	}
	slog.Debug("KataGo解析が完了しました", "queries", len(queries), "duration", time.Since(started))
	return results, nil
}

func readResult(reader io.Reader) (result, error) {
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 64*1024), 16*1024*1024)
	return scanResult(scanner)
}

func scanResult(scanner *bufio.Scanner) (result, error) {
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		if !bytes.HasPrefix(bytes.TrimSpace(line), []byte("{")) {
			continue
		}
		var result result
		if err := json.Unmarshal(line, &result); err != nil {
			return nil, fmt.Errorf("KataGoのJSONを解釈できません：%w", err)
		}
		if errorMessage, ok := result["error"].(string); ok && errorMessage != "" {
			return nil, fmt.Errorf("KataGoが解析要求を拒否しました：%s", errorMessage)
		}
		if warning, ok := result["warning"].(string); ok && warning != "" {
			continue
		}
		return result, nil
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return nil, fmt.Errorf("KataGoの解析結果がありません：%w", io.ErrUnexpectedEOF)
}

type tailBuffer struct {
	data  []byte
	limit int
}

func newTailBuffer(limit int) tailBuffer {
	return tailBuffer{data: make([]byte, 0, limit), limit: limit}
}

func (buffer *tailBuffer) Write(data []byte) (int, error) {
	written := len(data)
	if buffer.limit <= 0 {
		return written, nil
	}
	if len(data) >= buffer.limit {
		buffer.data = append(buffer.data[:0], data[len(data)-buffer.limit:]...)
		return written, nil
	}
	overflow := len(buffer.data) + len(data) - buffer.limit
	if overflow > 0 {
		copy(buffer.data, buffer.data[overflow:])
		buffer.data = buffer.data[:len(buffer.data)-overflow]
	}
	buffer.data = append(buffer.data, data...)
	return written, nil
}

func (buffer *tailBuffer) String() string { return string(buffer.data) }
