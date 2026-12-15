package apiserver

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"ra3-molstudio/services/mol-core-go/internal/version"
)

const (
	defaultMaxBodyBytes = int64(1 << 20)
	provenanceHeader    = "X-Provenance"
)

type bodyTrace struct {
	io.ReadCloser
	raw       []byte
	canonical []byte
	tooLarge  bool
}

func (b *bodyTrace) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if n > 0 {
		b.raw = append(b.raw, p[:n]...)
	}
	var maxErr *http.MaxBytesError
	if errors.As(err, &maxErr) {
		b.tooLarge = true
	}
	return n, err
}

type auditWriter struct {
	http.ResponseWriter
	r           *http.Request
	trace       *bodyTrace
	function    string
	inputHash   string
	wroteHeader bool
	status      int
}

func (w *auditWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *auditWriter) setInputBytes(raw []byte) {
	sum := sha256.Sum256(raw)
	w.inputHash = "0x" + hex.EncodeToString(sum[:])
}

func (w *auditWriter) SetInputSHA256(h string) {
	w.inputHash = h
}

func (w *auditWriter) WriteHeader(code int) {
	if w.wroteHeader {
		return
	}
	if w.trace != nil && w.trace.tooLarge {
		code = http.StatusRequestEntityTooLarge
	}
	w.status = code
	w.wroteHeader = true
	if strings.HasPrefix(w.Header().Get("Content-Type"), "application/json") {
		w.attachProvenance()
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *auditWriter) Write(b []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	if w.trace != nil && w.trace.tooLarge {
		return 0, &http.MaxBytesError{Limit: defaultMaxBodyBytes}
	}
	return w.ResponseWriter.Write(b)
}

func (w *auditWriter) attachProvenance() {
	if w.Header().Get(provenanceHeader) != "" {
		return
	}
	inputHash := w.inputHash
	if inputHash == "" && w.trace != nil {
		raw := w.trace.canonical
		if len(raw) == 0 {
			raw = w.trace.raw
		}
		if len(raw) == 0 && w.r != nil {
			// GET computations are keyed by their query parameters and path.
			raw = []byte(w.r.URL.Path + "?" + w.r.URL.RawQuery)
		}
		sum := sha256.Sum256(raw)
		inputHash = "0x" + hex.EncodeToString(sum[:])
	}
	prov := map[string]any{
		"function":       w.function,
		"inputSha256":    inputHash,
		"backendVersion": version.String,
		"computedAt":     time.Now().UTC().Format(time.RFC3339),
		"offline":        false,
	}
	raw, err := json.Marshal(prov)
	if err != nil {
		raw = []byte(`{"function":"unknown","offline":false}`)
	}
	w.Header().Set(provenanceHeader, string(raw))
	w.Header().Set("X-Computation-Function", w.function)
	w.Header().Set("X-Input-SHA256", inputHash)
	w.Header().Set("X-Backend-Version", version.String)
	w.Header().Set("X-Computed-At", prov["computedAt"].(string))
}

func functionForRequest(r *http.Request) string {
	p := r.URL.Path
	switch {
	case p == "/api/v1/decision/evaluate":
		return "decision.EvaluateMutation"
	case p == "/api/v1/decision/evaluate-any":
		return "decision.EvaluateAnyMutation"
	case p == "/api/v1/decision/scan":
		return "decision.ScanZmRA3Profile"
	case p == "/api/v1/decision/rank":
		return "decision.RankBreedingTargets"
	case p == "/api/v1/decision/dms-matrix":
		return "decision.ComputeDMSMatrix"
	case p == "/api/v1/decision/scorer":
		return "decision.ExternalScorerStatus"
	case p == "/api/v1/geom/superpose":
		return "geom.SuperposeResidues"
	case p == "/api/v1/geom/rmsd":
		return "geom.KabschRMSD"
	case p == "/api/v1/geom/interface":
		return "geom.DetectChainInterface"
	case p == "/api/v1/geom/md-stats":
		return "geom.ComputeTrajectoryStats"
	case p == "/api/v1/qc/bio-audit":
		return "qc.RunBioAudit"
	case p == "/api/v1/qc/druggability":
		return "qc.AnalyzeDruggability"
	case p == "/api/v1/qc/contact-map":
		return "qc.ComputeContactSummary"
	case p == "/api/v1/qc/sequence-props":
		return "qc.ComputeSequenceProps"
	case p == "/api/v1/msa/conservation":
		return "msa.ComputeConservation"
	case p == "/api/v1/provenance/snapshot":
		return "provenance.CreateSnapshot"
	case p == "/api/v1/provenance/verify":
		return "provenance.VerifySnapshot"
	case p == "/api/v1/tooluniverse/invoke":
		return "tooluniverse.Invoke"
	case p == "/api/v1/pymol/compile":
		return "pymol.Compile"
	case p == "/api/v1/pymol/export":
		return "pymol.ExportPML"
	case p == "/api/v1/chimerax/export":
		return "pymol.ExportCXC"
	case p == "/api/v1/parse":
		return "parser.ParseAuto"
	case p == "/mcp":
		return "mcp.JSONRPC"
	default:
		return "apiserver." + strings.Trim(strings.ReplaceAll(p, "/", "."), ".")
	}
}

func decodeJSONBody(r *http.Request, dst any) error {
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		return err
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return io.EOF
	}
	var generic any
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.UseNumber()
	if err := dec.Decode(&generic); err != nil {
		return err
	}
	canonical, err := json.Marshal(generic)
	if err != nil {
		return err
	}
	if tr, ok := r.Body.(*bodyTrace); ok {
		tr.canonical = canonical
	}
	return json.Unmarshal(canonical, dst)
}

type tokenBucket struct {
	mu       sync.Mutex
	rate     float64
	burst    float64
	tokens   float64
	lastTime time.Time
}

func newTokenBucket(rate, burst float64) *tokenBucket {
	if rate <= 0 {
		rate = 20
	}
	if burst <= 0 {
		burst = 40
	}
	return &tokenBucket{rate: rate, burst: burst, tokens: burst, lastTime: time.Now()}
}

func (b *tokenBucket) allow(now time.Time) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	elapsed := now.Sub(b.lastTime).Seconds()
	if elapsed > 0 {
		b.tokens = minFloat(b.burst, b.tokens+elapsed*b.rate)
		b.lastTime = now
	}
	if b.tokens >= 1 {
		b.tokens--
		return true
	}
	return false
}

func minFloat(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}

func (s *Server) securityMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		if r.Method == http.MethodOptions {
			next.ServeHTTP(w, r)
			return
		}
		if r.ContentLength > defaultMaxBodyBytes {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "request body exceeds 1 MiB limit"})
			return
		}
		original := w
		trace := &bodyTrace{ReadCloser: http.MaxBytesReader(w, r.Body, defaultMaxBodyBytes)}
		r.Body = trace
		aw := &auditWriter{ResponseWriter: original, r: r, trace: trace, function: functionForRequest(r)}
		w = aw

		if r.URL.Path == "/mcp" && !s.mcpLimiter.allow(time.Now()) {
			w.Header().Set("Retry-After", "1")
			writeJSON(w, http.StatusTooManyRequests, map[string]any{
				"jsonrpc": "2.0", "id": nil,
				"error": map[string]any{"code": -32005, "message": "MCP rate limit exceeded (default 20 rps, burst 40)"},
			})
			return
		}
		if s.requiresSession(r) {
			if _, ok := s.authMgr.ResolveRequest(r); !ok {
				w.Header().Set("WWW-Authenticate", `Bearer realm="ra3-molstudio"`)
				if r.URL.Path == "/mcp" {
					writeJSON(w, http.StatusUnauthorized, map[string]any{
						"jsonrpc": "2.0", "id": nil,
						"error": map[string]any{"code": -32001, "message": "authentication required"},
					})
				} else {
					writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
				}
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) requiresSession(r *http.Request) bool {
	if !s.authMgr.Config().Enabled {
		return false
	}
	p := r.URL.Path
	if p == "/mcp" {
		return true
	}
	if strings.HasPrefix(p, "/api/v1/projects") {
		return true
	}
	if p == "/api/v1/provenance/snapshot" && r.Method == http.MethodPost {
		return true
	}
	return false
}

func (s *Server) corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" && !s.originAllowed(origin) {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "CORS origin not allowed"})
			return
		}
		if origin != "" && s.originAllowed(origin) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
			w.Header().Set("Access-Control-Expose-Headers", "X-Provenance, X-Computation-Function, X-Input-SHA256, X-Computed-At, X-Backend-Version")
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Set("Access-Control-Max-Age", "600")
		}
		if r.Method == http.MethodOptions {
			if origin != "" && !s.originAllowed(origin) {
				writeJSON(w, http.StatusForbidden, map[string]string{"error": "CORS origin not allowed"})
				return
			}
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) originAllowed(origin string) bool {
	if origin == "null" {
		return s.allowFileOrigin
	}
	for _, allowed := range s.allowedOrigins {
		if allowed == "*" { // only possible through explicit test configuration; never default
			return true
		}
		if strings.TrimRight(allowed, "/") == strings.TrimRight(origin, "/") {
			return true
		}
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	host := u.Hostname()
	return (u.Scheme == "http" && (host == "localhost" || host == "127.0.0.1" || host == "::1"))
}
