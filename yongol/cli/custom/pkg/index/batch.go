package index

import (
	"context"
	"errors"
	"fmt"
	tm "github.com/tangine/tangine/go/pkg/tangine"
	"os/exec"
	"time"
)

type batchMode struct {
	ctx       context.Context // nil means it cannot be canceled
	requested int
	strict    bool
	converted *int
	notes     *runNotes // nil unless the run writes the issue report
}

func (m batchMode) size() int {
	if m.requested == 0 {
		return 4
	}
	return m.requested
}

const maxBatch = 8
const gib = int64(1 << 30)

type gpuStats struct{ free, total, weights int64 }

func probeGPU() (gpuStats, error) {
	var g gpuStats
	if setting("OCR_MODEL") == "" {
		return g, errors.New("MDMAN_OCR_MODEL is unset")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, pythonName(), "-P", "-c", `
from pathlib import Path
import os, torch
root=Path(os.environ["MDMAN_OCR_MODEL"])
weights=sum(f.stat().st_size for f in root.glob("*.safetensors"))
if torch.cuda.is_available() and torch.cuda.is_bf16_supported(including_emulation=False):
    print(*torch.cuda.mem_get_info(0), weights)
`)
	cmd.Env = append(cmd.Environ(), ocrModelEnv())
	data, err := cmd.Output()
	if err != nil {
		return g, err
	}
	if _, err = fmt.Sscan(string(data), &g.free, &g.total, &g.weights); err != nil {
		return g, errors.New("CUDA/BF16 unavailable")
	}
	return g, nil
}
func selectBatch(serial bool, value any, specified bool, probe func() (gpuStats, error)) (batchMode, error) {
	ctx := tm.NewContext()
	ctx.Set("serial", serial)
	ctx.Set("specified", specified)
	if v, _ := CheckingBatchConflict(ctx, nil); v > 0 {
		return batchMode{}, errors.New("--parallel and --serial are mutually exclusive")
	}
	if !specified {
		if serial {
			return batchMode{requested: 1}, nil
		}
		return batchMode{}, nil
	}
	n, ok := value.(int64)
	ctx.Set("count", n)
	if v, _ := CheckingInvalidCount(ctx, nil); !ok || v > 0 {
		return batchMode{}, fmt.Errorf("--parallel %v: expected a positive integer", value)
	}
	g, err := probe()
	if err != nil {
		return batchMode{}, fmt.Errorf("--parallel %d: GPU maximum unknown (implementation max %d): %w", n, maxBatch, err)
	}
	if g.weights <= 0 || g.total <= 0 || g.free < 0 || g.free > g.total {
		return batchMode{}, fmt.Errorf("--parallel %d: GPU maximum unknown (implementation max %d): invalid VRAM or missing safetensors", n, maxBatch)
	}
	budget := min(g.total*72/100, 12*gib, g.free)
	hardware := max(0, (budget-max(2*gib, g.weights)-gib)/gib)
	upper := min(hardware, maxBatch)
	ctx.Set("upper", upper)
	if v, _ := CheckingExceedsGPU(ctx, nil); v > 0 {
		return batchMode{}, fmt.Errorf("--parallel %d exceeds maximum %d (hardware estimate %d, implementation max %d, free/total %d/%d MiB, budget %d MiB, model reserve %d MiB, headroom 1 GiB, 1 GiB/image); lower N or use --serial", n, upper, hardware, maxBatch, g.free>>20, g.total>>20, budget>>20, max(2*gib, g.weights)>>20)
	}
	return batchMode{requested: int(n), strict: true}, nil
}

var errParallelOOM = errors.New("GPU out of memory during explicit parallel OCR")
