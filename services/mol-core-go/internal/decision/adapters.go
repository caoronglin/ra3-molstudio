package decision

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"
)

const (
	defaultHTTPTimeout    = 10 * time.Second
	defaultONNXTimeout    = 30 * time.Second
	maxExternalRespBytes  = 1 << 20 // 1 MiB
	defaultESM2ModelLabel = "esm2_t6_8M_UR50D"
)

// externalScoreRequest is the canonical JSON payload sent to both HTTP and
// local ONNX/CLI ESM-2 scoring adapters.
type externalScoreRequest struct {
	Mutation      string  `json:"mutation"`
	Sequence      string  `json:"sequence"`
	Model         string  `json:"model,omitempty"`
	BurialCN10    int     `json:"burialCn10"`
	PocketDistAng float64 `json:"pocketDistAng"`
	Conservation  float64 `json:"conservation"`
}

// externalScoreWire accepts flexible JSON responses from external ESM-2 or
// force-field scoring services.
type externalScoreWire struct {
	Provider    string   `json:"provider,omitempty"`
	Model       string   `json:"model,omitempty"`
	DDGKcalMol  float64  `json:"ddgKcalMol,omitempty"`
	LogOdds     *float64 `json:"logOdds,omitempty"`
	Score       *float64 `json:"score,omitempty"`
	DisruptProb *float64 `json:"disruptProb,omitempty"`
	Error       string   `json:"error,omitempty"`
}

// LogOddsToDisruptProb maps an ESM-2 masked-marginal log-odds score
// (log P(mt) - log P(wt), typically ~0 for neutral and <= -5 for deleterious)
// onto a calibrated 0..100 disruption probability.
func LogOddsToDisruptProb(logOdds float64) float64 {
	p := 100.0 / (1.0 + math.Exp(0.65*(logOdds+2.5)))
	return clamp(p, 0, 100)
}

func decodeExternalWire(raw []byte, defaultProvider string) (ExternalScore, error) {
	var wire externalScoreWire
	if err := json.Unmarshal(raw, &wire); err != nil {
		return ExternalScore{}, fmt.Errorf("decode external score JSON: %w", err)
	}
	if strings.TrimSpace(wire.Error) != "" {
		return ExternalScore{}, errors.New(strings.TrimSpace(wire.Error))
	}
	var logOdds float64
	hasLogOdds := false
	if wire.LogOdds != nil {
		logOdds = *wire.LogOdds
		hasLogOdds = true
	} else if wire.Score != nil {
		logOdds = *wire.Score
		hasLogOdds = true
	}
	var disruptProb float64
	if wire.DisruptProb != nil {
		disruptProb = clamp(*wire.DisruptProb, 0, 100)
	} else if hasLogOdds {
		disruptProb = LogOddsToDisruptProb(logOdds)
	} else {
		return ExternalScore{}, errors.New("external scorer response missing both disruptProb and logOdds/score")
	}
	prov := strings.TrimSpace(wire.Provider)
	if prov == "" {
		prov = strings.TrimSpace(wire.Model)
	}
	if prov == "" {
		prov = defaultProvider
	}
	return ExternalScore{
		Provider:    prov,
		DDGKcalMol:  math.Round(wire.DDGKcalMol*100) / 100,
		LogOdds:     math.Round(logOdds*1000) / 1000,
		DisruptProb: disruptProb,
	}, nil
}

// HTTPESM2Scorer is a plug-and-play ExternalScorer that queries an HTTP JSON
// ESM-2 microservice (e.g. FastAPI, Triton, vLLM, or NVIDIA NIM sidecar).
type HTTPESM2Scorer struct {
	Endpoint  string
	ModelName string
	APIKey    string
	Sequence  string
	Timeout   time.Duration
	Client    *http.Client
}

// Name returns the provider label for provenance headers and metadata.
func (s *HTTPESM2Scorer) Name() string {
	if strings.TrimSpace(s.ModelName) != "" {
		return "http:" + strings.TrimSpace(s.ModelName)
	}
	return "http:" + defaultESM2ModelLabel
}

// Score evaluates a mutation against the configured HTTP ESM-2 endpoint.
func (s *HTTPESM2Scorer) Score(in MutationInput) (ExternalScore, error) {
	timeout := s.Timeout
	if timeout <= 0 {
		timeout = defaultHTTPTimeout
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	return s.ScoreContext(ctx, in)
}

// ScoreContext evaluates a mutation with an explicit context deadline.
func (s *HTTPESM2Scorer) ScoreContext(ctx context.Context, in MutationInput) (ExternalScore, error) {
	endpoint := strings.TrimSpace(s.Endpoint)
	if endpoint == "" {
		return ExternalScore{}, errors.New("HTTPESM2Scorer: empty endpoint")
	}
	seq := s.Sequence
	if seq == "" {
		seq = ZmRA3Sequence
	}
	model := strings.TrimSpace(s.ModelName)
	if model == "" {
		model = defaultESM2ModelLabel
	}
	payload, err := json.Marshal(externalScoreRequest{
		Mutation:      strings.ToUpper(strings.TrimSpace(in.Mutation)),
		Sequence:      seq,
		Model:         model,
		BurialCN10:    in.BurialCN10,
		PocketDistAng: in.PocketDistAng,
		Conservation:  in.Conservation,
	})
	if err != nil {
		return ExternalScore{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return ExternalScore{}, fmt.Errorf("build HTTP ESM-2 request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if key := strings.TrimSpace(s.APIKey); key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	client := s.Client
	if client == nil {
		client = &http.Client{Timeout: defaultHTTPTimeout}
	}
	resp, err := client.Do(req)
	if err != nil {
		return ExternalScore{}, fmt.Errorf("HTTP ESM-2 request failed: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxExternalRespBytes))
	if err != nil {
		return ExternalScore{}, fmt.Errorf("read HTTP ESM-2 response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return ExternalScore{}, fmt.Errorf("HTTP ESM-2 status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return decodeExternalWire(body, s.Name())
}

// LocalONNXESM2Scorer is a zero-CGO ExternalScorer that runs a local ONNX
// Runtime scoring command (for example `python3 scripts/esm2_onnx_scorer.py
// --model esm2.onnx`) over stdin/stdout JSON. Keeping execution out-of-process
// preserves MolStudio's CGO_ENABLED=0 cross-platform builds.
type LocalONNXESM2Scorer struct {
	Command   string
	Args      []string
	ModelPath string
	ModelName string
	Sequence  string
	Timeout   time.Duration
}

// Name returns the local ONNX provider label.
func (s *LocalONNXESM2Scorer) Name() string {
	if strings.TrimSpace(s.ModelName) != "" {
		return "onnx:" + strings.TrimSpace(s.ModelName)
	}
	return "onnx:" + defaultESM2ModelLabel
}

// Score executes the configured local ONNX runner with a JSON payload on stdin
// and parses the ExternalScore JSON emitted on stdout.
func (s *LocalONNXESM2Scorer) Score(in MutationInput) (ExternalScore, error) {
	timeout := s.Timeout
	if timeout <= 0 {
		timeout = defaultONNXTimeout
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	return s.ScoreContext(ctx, in)
}

// ScoreContext executes the local ONNX runner with an explicit context.
func (s *LocalONNXESM2Scorer) ScoreContext(ctx context.Context, in MutationInput) (ExternalScore, error) {
	cmdName := strings.TrimSpace(s.Command)
	if cmdName == "" {
		return ExternalScore{}, errors.New("LocalONNXESM2Scorer: empty command")
	}
	seq := s.Sequence
	if seq == "" {
		seq = ZmRA3Sequence
	}
	model := strings.TrimSpace(s.ModelName)
	if model == "" {
		model = defaultESM2ModelLabel
	}
	payload, err := json.Marshal(externalScoreRequest{
		Mutation:      strings.ToUpper(strings.TrimSpace(in.Mutation)),
		Sequence:      seq,
		Model:         model,
		BurialCN10:    in.BurialCN10,
		PocketDistAng: in.PocketDistAng,
		Conservation:  in.Conservation,
	})
	if err != nil {
		return ExternalScore{}, err
	}
	args := append([]string(nil), s.Args...)
	if mp := strings.TrimSpace(s.ModelPath); mp != "" {
		args = append(args, "--model", mp)
	}
	cmd := exec.CommandContext(ctx, cmdName, args...)
	cmd.Stdin = bytes.NewReader(payload)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		errMsg := strings.TrimSpace(stderr.String())
		if errMsg != "" {
			return ExternalScore{}, fmt.Errorf("local ONNX scorer failed: %w (%s)", err, errMsg)
		}
		return ExternalScore{}, fmt.Errorf("local ONNX scorer failed: %w", err)
	}
	return decodeExternalWire(stdout.Bytes(), s.Name())
}

// ExternalScorerFromEnv constructs an optional ExternalScorer from environment
// variables. When unset, it returns nil so MolStudio runs 100% offline.
//
// Supported environment variables:
//   - MOLSTUDIO_ESM2_HTTP_URL (optional MOLSTUDIO_ESM2_API_KEY, MOLSTUDIO_ESM2_MODEL)
//   - MOLSTUDIO_ESM2_ONNX_CMD (or MOLSTUDIO_ESM2_ONNX_MODEL with python3 scripts/esm2_onnx_scorer.py)
func ExternalScorerFromEnv() ExternalScorer {
	if learnedPath := strings.TrimSpace(os.Getenv("MOLSTUDIO_LEARNED_MODEL")); learnedPath != "" {
		if scorer, err := LoadLearnedScorer(learnedPath); err == nil {
			return scorer
		}
	}
	if url := strings.TrimSpace(os.Getenv("MOLSTUDIO_ESM2_HTTP_URL")); url != "" {
		return &HTTPESM2Scorer{
			Endpoint:  url,
			APIKey:    strings.TrimSpace(os.Getenv("MOLSTUDIO_ESM2_API_KEY")),
			ModelName: strings.TrimSpace(os.Getenv("MOLSTUDIO_ESM2_MODEL")),
		}
	}
	if cmd := strings.TrimSpace(os.Getenv("MOLSTUDIO_ESM2_ONNX_CMD")); cmd != "" {
		fields := strings.Fields(cmd)
		return &LocalONNXESM2Scorer{
			Command:   fields[0],
			Args:      fields[1:],
			ModelPath: strings.TrimSpace(os.Getenv("MOLSTUDIO_ESM2_ONNX_MODEL")),
			ModelName: strings.TrimSpace(os.Getenv("MOLSTUDIO_ESM2_MODEL")),
		}
	}
	if modelPath := strings.TrimSpace(os.Getenv("MOLSTUDIO_ESM2_ONNX_MODEL")); modelPath != "" {
		return &LocalONNXESM2Scorer{
			Command:   "python3",
			Args:      []string{"scripts/esm2_onnx_scorer.py"},
			ModelPath: modelPath,
			ModelName: strings.TrimSpace(os.Getenv("MOLSTUDIO_ESM2_MODEL")),
		}
	}
	return nil
}
