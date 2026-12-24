package index

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	tm "github.com/tangine/tangine/go/pkg/tangine"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// One model per sync, with ordered replies for a bounded window. Only a completed file may enter the cache.
type ocrWorker struct {
	mode      batchMode
	cmd       *exec.Cmd
	input     io.WriteCloser
	output    *json.Decoder
	pending   []string
	recovered bool
	release   func() bool // detaches the running process from the cancellation
}

func minOCRLines() (int, error) {
	raw := strings.TrimSpace(setting("OCR_MIN_LINES"))
	if raw == "" {
		return 3, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("MDMAN_OCR_MIN_LINES must be a non-negative integer")
	}
	return n, nil
}

func (w *ocrWorker) start() error {
	lines, err := minOCRLines()
	if err != nil {
		return err
	}
	cmd := exec.Command(pythonName(), "-P", "-u", "-c", paddleScript, strconv.Itoa(lines), strconv.Itoa(w.mode.size()))
	return w.open(cmd)
}

func (w *ocrWorker) open(cmd *exec.Cmd) error {
	cmd.Env = append(cmd.Environ(), ocrModelEnv(), "PYTHONIOENCODING=utf-8", "HF_HUB_OFFLINE=1", "HF_HUB_DISABLE_TELEMETRY=1", "TRANSFORMERS_OFFLINE=1")
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		in.Close()
		return err
	}
	if err = cmd.Start(); err != nil {
		in.Close()
		out.Close()
		return err
	}
	w.cmd, w.input, w.output = cmd, in, json.NewDecoder(out)
	// Reading a reply has no time limit, so end the process to end the read.
	w.release = context.AfterFunc(w.mode.context(), func() { killOCR(cmd) })
	return nil
}

func (w *ocrWorker) stop() {
	if w.cmd == nil {
		return
	}
	if w.release != nil {
		w.release()
	}
	_ = w.input.Close()
	done := make(chan struct{})
	go func() { _ = w.cmd.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		killOCR(w.cmd)
		<-done
	}
	*w = ocrWorker{mode: w.mode}
}

func killOCR(cmd *exec.Cmd) {
	// A Windows venv python.exe can be a launcher with a GPU-owning child.
	if runtime.GOOS == "windows" {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		_ = exec.CommandContext(ctx, "taskkill.exe", "/PID", strconv.Itoa(cmd.Process.Pid), "/T", "/F").Run()
	}
	_ = cmd.Process.Kill()
}

type ocrReply struct {
	Code   int
	Ask    string
	Facts  map[string]any
	Native string
	Count  int
	Number int
	Failed string

	Page  *string
	Done  bool
	Error string
}

func (w *ocrWorker) read() (ocrReply, error) {
	for {
		var reply ocrReply
		if err := w.output.Decode(&reply); err != nil {
			return reply, err
		}
		if reply.Ask == "" {
			return reply, nil
		}
		ctx := tm.NewContext()
		for k, v := range reply.Facts {
			if n, ok := v.(float64); ok {
				v = int64(n)
			}
			ctx.Set(k, v)
		}
		ctx.Set("strict", w.mode.strict)
		var routes []decision
		switch reply.Ask {
		case "page":
			routes = []decision{{scanPageGraph, "ocr"}, {readPageGraph, "ocr"}}
		case "output":
			routes = []decision{{emptyRecognitionGraph, "empty"}}
		case "detect":
			routes = []decision{{rawImageGraph, "ocr"}, {detectImageGraph, "detect"}}
		case "image":
			routes = []decision{{readImageGraph, "ocr"}}
		case "recover":
			routes = []decision{{stopOCRGraph, "stop"}, {retrySingleGraph, "single"}, {batchOCRGraph, "batch"}, {retryResolutionGraph, "resolution"}, {resizeOCRGraph, "resolution"}, {splitOCRGraph, "split"}}
		default:
			return reply, errors.New("invalid OCR question")
		}
		action, err := decide(ctx, routes)
		if err != nil {
			return reply, err
		}
		if err = json.NewEncoder(w.input).Encode(action); err != nil {
			return reply, err
		}
		if reply.Ask == "recover" {
			label := action
			if label == "" {
				label = "failed"
			}
			fmt.Fprintf(os.Stderr, "OCR cause=%v action=%s\n", reply.Facts["cause"], label)
			w.recovered = w.recovered || action != "" && action != "stop"
		}
	}
}

func (w *ocrWorker) request(paths []string) (string, error) {
	absolute := make([]string, len(paths))
	for i, path := range paths {
		abs, err := filepath.Abs(path)
		if err != nil {
			return "", err
		}
		absolute[i] = abs
	}
	if w.cmd == nil {
		if err := w.start(); err != nil {
			return "", err
		}
	}
	if err := json.NewEncoder(w.input).Encode(absolute); err != nil {
		w.stop()
		return "", err
	}
	w.pending = paths
	return w.next(paths[0])
}

func (w *ocrWorker) next(path string) (string, error) {
	if len(w.pending) == 0 || w.pending[0] != path {
		w.stop()
		return "", errors.New("OCR reply out of order")
	}
	w.pending = w.pending[1:]
	var body strings.Builder

	for {
		result, err := w.read()
		if err != nil {
			w.stop()
			return "", fmt.Errorf("OCR page %w", err)
		}
		if verdict(stopOCRGraph, "cause", result.Error, "strict", w.mode.strict) {
			return "", fmt.Errorf("--parallel %d: %w; lower N or use --serial", w.mode.size(), errParallelOOM)
		}
		if result.Error != "" {
			return "", fmt.Errorf("OCR: %s", ocrIssue(result.Error))
		}
		if result.Done {
			if body.Len() == 0 {
				return "", nil
			}
			return cleanBody(paddle, body.String())
		}
		if verdict(missingOutputGraph, "missing", result.Page == nil) {
			w.stop()
			return "", errors.New("invalid OCR response")
		}
		body.WriteString(*result.Page)
	}
}

type decision struct {
	graph  *tm.Graph
	action string
}

func decide(ctx tm.Context, routes []decision) (string, error) {
	for _, route := range routes {
		v, _, err := route.graph.Evaluate(ctx)
		if err != nil {
			return "", err
		}
		if v > 0 {
			return route.action, nil
		}
	}
	return "", nil
}

func verdict(graph *tm.Graph, pairs ...any) bool {
	ctx := tm.NewContext()
	for i := 0; i < len(pairs); i += 2 {
		ctx.Set(pairs[i].(string), pairs[i+1])
	}
	v, _, err := graph.Evaluate(ctx)
	if err != nil {
		panic(err)
	}
	return v > 0
}

func ocrIssue(cause string) string {
	if verdict(truncatedGraph, "cause", cause) {
		return cause + " (출력 잘림, 페이지 분할 확인)"
	}
	if verdict(memoryPressureGraph, "cause", cause) {
		return cause + " (VRAM 부족, --serial 또는 더 작은 --parallel 사용)"
	}
	return cause
}
