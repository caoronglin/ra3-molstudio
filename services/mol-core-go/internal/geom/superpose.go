package geom

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"

	"ra3-molstudio/services/mol-core-go/internal/parser"
)

// SuperposeMetrics is the reproducible result of correspondence-first rigid
// body superposition. TM_norm_min/max are normalized by the longer/shorter
// chain respectively; tmByTarget is normalized by the target length and is
// the historical tmScore field.
type SuperposeMetrics struct {
	AlignedPairs int     `json:"alignedPairs"`
	Coverage     float64 `json:"coverage"`
	// CoverageMobile = alignedPairs / mobile length.
	CoverageMobile float64 `json:"coverageMobile"`
	// CoverageTarget = alignedPairs / target length.
	CoverageTarget float64       `json:"coverageTarget"`
	MobileLength   int           `json:"mobileLength"`
	TargetLength   int           `json:"targetLength"`
	RMSDAng        float64       `json:"rmsdAng"`
	TMScore        float64       `json:"tmScore"`
	TMNormMax      float64       `json:"tmNormMax"`
	TMNormMin      float64       `json:"tmNormMin"`
	TMByMobile     float64       `json:"tmByMobile"`
	TMByTarget     float64       `json:"tmByTarget"`
	GDTTS          float64       `json:"gdtTs"`
	LDDT           float64       `json:"lddt"`
	PerResDist     []float64     `json:"perResDist"`
	PerResLDDT     []float64     `json:"perResLddt,omitempty"`
	Pairs          []ResiduePair `json:"pairs,omitempty"`
	Iterations     int           `json:"iterations"`
	Method         string        `json:"method"`
	Rotation       [3][3]float64 `json:"rotation"`
	Translation    Vec3          `json:"translation"`
}

// ResiduePair records one accepted correspondence. MobileIndex and
// TargetIndex are zero-based positions in the supplied arrays.
type ResiduePair struct {
	MobileIndex  int     `json:"mobileIndex"`
	TargetIndex  int     `json:"targetIndex"`
	MobileResSeq int     `json:"mobileResSeq,omitempty"`
	TargetResSeq int     `json:"targetResSeq,omitempty"`
	MobileChain  string  `json:"mobileChain,omitempty"`
	TargetChain  string  `json:"targetChain,omitempty"`
	DistanceAng  float64 `json:"distanceAng"`
}

// ResidueCA carries the sequence and PDB numbering needed to establish
// correspondence before fitting.
type ResidueCA struct {
	ChainID string
	ResSeq  int
	AA      byte
	Coord   Vec3
}

// ExtractCAResidues returns Cα residues from the first protein chain that has
// at least three Cα atoms. Alternative conformers are de-duplicated by chain,
// residue number and residue name, retaining the first A conformer encountered.
func ExtractCAResidues(atoms []parser.Atom) []ResidueCA {
	byChain := map[string][]ResidueCA{}
	seen := map[string]bool{}
	for _, a := range atoms {
		if a.Name != "CA" || a.IsHetAtm {
			continue
		}
		chain := a.ChainID
		if chain == "" {
			chain = "A"
		}
		key := fmt.Sprintf("%s:%d:%s", chain, a.ResSeq, a.ResName)
		if seen[key] {
			continue
		}
		seen[key] = true
		aa := aa3To1(a.ResName)
		byChain[chain] = append(byChain[chain], ResidueCA{
			ChainID: chain,
			ResSeq:  a.ResSeq,
			AA:      aa,
			Coord:   Vec3{a.X, a.Y, a.Z},
		})
	}
	var best []ResidueCA
	for _, residues := range byChain {
		if len(residues) > len(best) {
			best = residues
		}
	}
	return best
}

var residueAA3 = map[string]byte{
	"ALA": 'A', "ARG": 'R', "ASN": 'N', "ASP": 'D', "CYS": 'C',
	"GLN": 'Q', "GLU": 'E', "GLY": 'G', "HIS": 'H', "ILE": 'I',
	"LEU": 'L', "LYS": 'K', "MET": 'M', "MSE": 'M', "PHE": 'F',
	"PRO": 'P', "SER": 'S', "THR": 'T', "TRP": 'W', "TYR": 'Y',
	"VAL": 'V',
}

func aa3To1(resName string) byte {
	if aa, ok := residueAA3[strings.ToUpper(strings.TrimSpace(resName))]; ok {
		return aa
	}
	return 'X'
}

// ComputeSuperposeMetrics preserves the original coordinate-only API. When
// sequences are unavailable it searches ordered offsets and rigid-motion
// invariant distance fingerprints instead of assuming equal array indices.
func ComputeSuperposeMetrics(mobile, target []Vec3) (SuperposeMetrics, error) {
	return ComputeSuperposeMetricsWithSequences(mobile, target, "", "")
}

// ComputeSuperposeMetricsWithSequences establishes residue correspondences
// with global Needleman–Wunsch alignment (BLOSUM62, gap open -11, extension
// -1), then performs four rounds of cutoff-based iterative refinement.
func ComputeSuperposeMetricsWithSequences(mobile, target []Vec3, mobileSeq, targetSeq string) (SuperposeMetrics, error) {
	mr := make([]ResidueCA, len(mobile))
	tr := make([]ResidueCA, len(target))
	for i, p := range mobile {
		aa := byte('X')
		if i < len(mobileSeq) {
			aa = normalizeAA(mobileSeq[i])
		}
		mr[i] = ResidueCA{AA: aa, Coord: p}
	}
	for i, p := range target {
		aa := byte('X')
		if i < len(targetSeq) {
			aa = normalizeAA(targetSeq[i])
		}
		tr[i] = ResidueCA{AA: aa, Coord: p}
	}
	return SuperposeResidues(mr, tr)
}

func normalizeAA(b byte) byte {
	b = byte(strings.ToUpper(string(b))[0])
	if strings.ContainsRune(blosumOrder, rune(b)) {
		return b
	}
	return 'X'
}

type indexPair struct{ m, t int }

// SuperposeResidues is the sequence-aware entry point.
func SuperposeResidues(mobile, target []ResidueCA) (SuperposeMetrics, error) {
	if len(mobile) < 3 || len(target) < 3 {
		return SuperposeMetrics{}, errors.New("at least 3 C-alpha residues in each structure required for structural superposition")
	}

	candidates := make([][]indexPair, 0, 4)
	mseq := make([]byte, len(mobile))
	tseq := make([]byte, len(target))
	hasM, hasT := false, false
	for i := range mobile {
		mseq[i] = mobile[i].AA
		if mseq[i] != 0 && mseq[i] != 'X' {
			hasM = true
		}
	}
	for i := range target {
		tseq[i] = target[i].AA
		if tseq[i] != 0 && tseq[i] != 'X' {
			hasT = true
		}
	}
	method := "offset-search+iterative-Kabsch"
	if hasM && hasT {
		pairs := needlemanWunsch(mseq, tseq)
		if len(pairs) >= 3 {
			candidates = append(candidates, pairs)
			method = "Needleman-Wunsch BLOSUM62 affine-gap + iterative-Kabsch"
		}
	}

	// Ordered offset search handles truncated constructs when sequence data
	// were not supplied. Only plausible overlaps are considered.
	if p := bestOffsetPairs(mobile, target); len(p) >= 3 {
		candidates = append(candidates, p)
	}
	// Distance fingerprints are invariant to rigid motion and input order;
	// they recover exact/near-exact correspondences for shuffled arrays.
	if p := fingerprintPairs(mobile, target); len(p) >= 3 {
		candidates = append(candidates, p)
	}
	if len(candidates) == 0 {
		return SuperposeMetrics{}, errors.New("no plausible residue correspondence found (need at least 3 pairs)")
	}

	d0Target := tmD0(float64(len(target)))
	d0Mobile := tmD0(float64(len(mobile)))
	bestScore := -1.0
	var best SuperposeMetrics
	var bestFit AlignmentResult
	consider := func(initial []indexPair, fitRes *AlignmentResult, iterations int) {
		if fitRes == nil {
			return
		}
		// Score the sequence/offset/structure-derived mapping, retaining
		// pairs inside 2*d0 after fitting. Close pairs dominate TM; distant
		// pairs still contribute their (small) positive TM term.
		scoring := selectScoringPairs(mobile, target, initial, fitRes, 2*d0Target)
		if len(scoring) < 3 {
			return
		}
		transformed := transformAll(mobile, fitRes)
		tmSumTarget := 0.0
		for _, p := range scoring {
			d := distance(transformed[p.m], target[p.t].Coord)
			tmSumTarget += 1.0 / (1.0 + (d/d0Target)*(d/d0Target))
		}
		if tmSumTarget > bestScore {
			bestScore = tmSumTarget
			bestFit = *fitRes
			best = buildMetrics(mobile, target, scoring, transformed, d0Mobile, d0Target)
			best.Iterations = iterations
			best.Method = method
		}
	}
	for _, initial := range candidates {
		fitPairs, iterations, fitRes := refinePairs(mobile, target, initial)
		if len(fitPairs) < 3 || fitRes == nil {
			continue
		}
		consider(initial, fitRes, iterations)
		for _, gapOpen := range []float64{-0.6, 0.0} {
			dpPairs, dpIterations, dpRes := refineStructural(mobile, target, fitRes, d0Target, gapOpen)
			consider(dpPairs, dpRes, iterations+dpIterations)
		}
	}
	if best.AlignedPairs == 0 {
		return SuperposeMetrics{}, errors.New("Kabsch fitting failed: fewer than 3 residue pairs remained")
	}
	best.Rotation = bestFit.Rotation
	best.Translation = bestFit.Translation
	return best, nil
}

func tmD0(L float64) float64 {
	d0 := 1.24*math.Cbrt(math.Max(16.0, L)-15.0) - 1.8
	if d0 < 0.5 {
		return 0.5
	}
	return d0
}

func transformAll(mobile []ResidueCA, res *AlignmentResult) []Vec3 {
	out := make([]Vec3, len(mobile))
	for i, r := range mobile {
		p := r.Coord
		px, py, pz := p[0], p[1], p[2]
		out[i] = Vec3{
			res.Rotation[0][0]*px + res.Rotation[0][1]*py + res.Rotation[0][2]*pz + res.Translation[0],
			res.Rotation[1][0]*px + res.Rotation[1][1]*py + res.Rotation[1][2]*pz + res.Translation[1],
			res.Rotation[2][0]*px + res.Rotation[2][1]*py + res.Rotation[2][2]*pz + res.Translation[2],
		}
	}
	return out
}

func distance(a, b Vec3) float64 {
	dx, dy, dz := a[0]-b[0], a[1]-b[1], a[2]-b[2]
	return math.Sqrt(dx*dx + dy*dy + dz*dz)
}

func pairCoords(mobile, target []ResidueCA, pairs []indexPair) ([]Vec3, []Vec3) {
	m := make([]Vec3, len(pairs))
	t := make([]Vec3, len(pairs))
	for i, p := range pairs {
		m[i] = mobile[p.m].Coord
		t[i] = target[p.t].Coord
	}
	return m, t
}

func refinePairs(mobile, target []ResidueCA, initial []indexPair) ([]indexPair, int, *AlignmentResult) {
	current := append([]indexPair(nil), initial...)
	var lastRes *AlignmentResult
	iterations := 0
	for round := 0; round < 5; round++ {
		if len(current) < 3 {
			return nil, iterations, nil
		}
		m, t := pairCoords(mobile, target, current)
		res, err := KabschRMSD(m, t)
		if err != nil {
			return nil, iterations, nil
		}
		lastRes = res
		iterations++
		transformed := transformAll(mobile, res)
		next := mutualNearestPairs(transformed, target, 4.5)
		if len(next) < 3 {
			// Keep the current correspondence rather than collapsing an
			// already valid global alignment.
			return current, iterations, res
		}
		same := pairsEqual(current, next)
		current = next
		if same {
			break
		}
	}
	if lastRes == nil {
		return nil, iterations, nil
	}
	return current, iterations, lastRes
}

func mutualNearestPairs(mobile []Vec3, target []ResidueCA, cutoff float64) []indexPair {
	cutSq := cutoff * cutoff
	nearestT := make([]int, len(mobile))
	nearestD := make([]float64, len(mobile))
	for i, p := range mobile {
		best, bestD := -1, cutSq
		for j, q := range target {
			dx, dy, dz := p[0]-q.Coord[0], p[1]-q.Coord[1], p[2]-q.Coord[2]
			d := dx*dx + dy*dy + dz*dz
			if d < bestD {
				best, bestD = j, d
			}
		}
		nearestT[i] = best
		nearestD[i] = math.Sqrt(bestD)
	}
	targetBestM := make([]int, len(target))
	for j := range target {
		best, bestD := -1, cutSq
		for i, p := range mobile {
			dx, dy, dz := p[0]-target[j].Coord[0], p[1]-target[j].Coord[1], p[2]-target[j].Coord[2]
			d := dx*dx + dy*dy + dz*dz
			if d < bestD {
				best, bestD = i, d
			}
		}
		targetBestM[j] = best
	}
	out := make([]indexPair, 0)
	for i, j := range nearestT {
		if j >= 0 && targetBestM[j] == i {
			out = append(out, indexPair{m: i, t: j})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].m == out[j].m {
			return out[i].t < out[j].t
		}
		return out[i].m < out[j].m
	})
	return out
}

// structuralDPPairs is the TM-align dynamic-programming correspondence step.
// It scores a pair by 1/(1+d^2/d0^2), uses free terminal gaps, and charges
// gapOpen only when the preceding move was diagonal (the US-align/NWDP_TM
// convention). This lets geometry shift a sequence alignment toward the
// structurally equivalent residues in divergent homologs.
func structuralDPPairs(mobile []Vec3, target []ResidueCA, d0, gapOpen float64) []indexPair {
	n, m := len(mobile), len(target)
	if n == 0 || m == 0 {
		return nil
	}
	d0sq := d0 * d0
	val := make([][]float64, n+1)
	diag := make([][]bool, n+1)
	for i := 0; i <= n; i++ {
		val[i] = make([]float64, m+1)
		diag[i] = make([]bool, m+1)
	}
	for i := 1; i <= n; i++ {
		for j := 1; j <= m; j++ {
			dx := mobile[i-1][0] - target[j-1].Coord[0]
			dy := mobile[i-1][1] - target[j-1].Coord[1]
			dz := mobile[i-1][2] - target[j-1].Coord[2]
			d2 := dx*dx + dy*dy + dz*dz
			d := val[i-1][j-1] + 1.0/(1.0+d2/d0sq)
			h := val[i-1][j]
			if diag[i-1][j] {
				h += gapOpen
			}
			v := val[i][j-1]
			if diag[i][j-1] {
				v += gapOpen
			}
			if d >= h && d >= v {
				diag[i][j] = true
				val[i][j] = d
			} else if v >= h {
				val[i][j] = v
			} else {
				val[i][j] = h
			}
		}
	}
	i, j := n, m
	rev := make([]indexPair, 0, minInt(n, m))
	for i > 0 && j > 0 {
		if diag[i][j] {
			rev = append(rev, indexPair{m: i - 1, t: j - 1})
			i--
			j--
			continue
		}
		h := val[i-1][j]
		if diag[i-1][j] {
			h += gapOpen
		}
		v := val[i][j-1]
		if diag[i][j-1] {
			v += gapOpen
		}
		if v >= h {
			j--
		} else {
			i--
		}
	}
	out := make([]indexPair, len(rev))
	for k := range rev {
		out[len(rev)-1-k] = rev[k]
	}
	return out
}

func refineStructural(mobile, target []ResidueCA, initialRes *AlignmentResult, d0, gapOpen float64) ([]indexPair, int, *AlignmentResult) {
	res := initialRes
	bestSum := -1.0
	var bestPairs []indexPair
	var bestRes *AlignmentResult
	iterations := 0
	for round := 0; round < 8; round++ {
		transformed := transformAll(mobile, res)
		dp := structuralDPPairs(transformed, target, d0, gapOpen)
		if len(dp) < 3 {
			break
		}
		iterations++
		fitPairs := make([]indexPair, 0, len(dp))
		cutoff := d0 + 1.0
		for _, p := range dp {
			if distance(transformed[p.m], target[p.t].Coord) <= cutoff {
				fitPairs = append(fitPairs, p)
			}
		}
		if len(fitPairs) < 3 {
			fitPairs = dp
		}
		mc, tc := pairCoords(mobile, target, fitPairs)
		newRes, err := KabschRMSD(mc, tc)
		if err != nil {
			break
		}
		newTransform := transformAll(mobile, newRes)
		sum := 0.0
		for _, p := range dp {
			d := distance(newTransform[p.m], target[p.t].Coord)
			sum += 1.0 / (1.0 + (d/d0)*(d/d0))
		}
		if sum > bestSum {
			bestSum = sum
			bestPairs = dp
			bestRes = newRes
		}
		if pairsEqual(fitPairs, dp) && round > 1 {
			res = newRes
			break
		}
		res = newRes
	}
	if bestRes == nil {
		return nil, iterations, nil
	}
	return bestPairs, iterations, bestRes
}

func pairsEqual(a, b []indexPair) bool {
	if len(a) != len(b) {
		return false
	}
	am := make(map[[2]int]bool, len(a))
	for _, p := range a {
		am[[2]int{p.m, p.t}] = true
	}
	for _, p := range b {
		if !am[[2]int{p.m, p.t}] {
			return false
		}
	}
	return true
}

func selectScoringPairs(mobile, target []ResidueCA, initial []indexPair, fit *AlignmentResult, cutoff float64) []indexPair {
	transformed := transformAll(mobile, fit)
	cutSq := cutoff * cutoff
	usedM, usedT := map[int]bool{}, map[int]bool{}
	out := make([]indexPair, 0, len(initial))
	// Prefer the established sequence/offset correspondence.
	for _, p := range initial {
		if usedM[p.m] || usedT[p.t] {
			continue
		}
		d := distance(transformed[p.m], target[p.t].Coord)
		if d*d <= cutSq {
			out = append(out, p)
			usedM[p.m], usedT[p.t] = true, true
		}
	}
	// Add any unambiguous close pair discovered during refinement.
	for i, p := range transformed {
		if usedM[i] {
			continue
		}
		bestJ, bestD := -1, cutSq
		for j, q := range target {
			if usedT[j] {
				continue
			}
			dx, dy, dz := p[0]-q.Coord[0], p[1]-q.Coord[1], p[2]-q.Coord[2]
			d := dx*dx + dy*dy + dz*dz
			if d < bestD {
				bestJ, bestD = j, d
			}
		}
		if bestJ >= 0 && bestD <= 4.5*4.5 {
			out = append(out, indexPair{m: i, t: bestJ})
			usedM[i], usedT[bestJ] = true, true
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].m < out[j].m })
	return out
}

func buildMetrics(mobile, target []ResidueCA, pairs []indexPair, transformed []Vec3, d0Mobile, d0Target float64) SuperposeMetrics {
	n := len(pairs)
	perRes := make([]float64, n)
	outPairs := make([]ResiduePair, n)
	c1, c2, c4, c8 := 0, 0, 0, 0
	sumSq := 0.0
	tmMobile, tmTarget := 0.0, 0.0
	for k, p := range pairs {
		d := distance(transformed[p.m], target[p.t].Coord)
		perRes[k] = math.Round(d*100) / 100
		sumSq += d * d
		tmMobile += 1.0 / (1.0 + (d/d0Mobile)*(d/d0Mobile))
		tmTarget += 1.0 / (1.0 + (d/d0Target)*(d/d0Target))
		if d <= 1.0 {
			c1++
		}
		if d <= 2.0 {
			c2++
		}
		if d <= 4.0 {
			c4++
		}
		if d <= 8.0 {
			c8++
		}
		outPairs[k] = ResiduePair{
			MobileIndex:  p.m,
			TargetIndex:  p.t,
			MobileResSeq: mobile[p.m].ResSeq,
			TargetResSeq: target[p.t].ResSeq,
			MobileChain:  mobile[p.m].ChainID,
			TargetChain:  target[p.t].ChainID,
			DistanceAng:  perRes[k],
		}
	}
	rmsd := math.Sqrt(sumSq / float64(n))
	tmByMobile := tmMobile / float64(len(mobile))
	tmByTarget := tmTarget / float64(len(target))
	tmMax, tmMin := tmByMobile, tmByTarget
	if tmMax < tmMin {
		tmMax, tmMin = tmMin, tmMax
	}
	minLen := len(mobile)
	if len(target) < minLen {
		minLen = len(target)
	}
	lddt, perResLddt := computeLDDT(mobile, target, pairs)
	return SuperposeMetrics{
		AlignedPairs:   n,
		Coverage:       math.Round(float64(n)/float64(minLen)*1000) / 1000,
		CoverageMobile: math.Round(float64(n)/float64(len(mobile))*1000) / 1000,
		CoverageTarget: math.Round(float64(n)/float64(len(target))*1000) / 1000,
		MobileLength:   len(mobile),
		TargetLength:   len(target),
		RMSDAng:        math.Round(rmsd*100) / 100,
		TMScore:        math.Round(tmByTarget*10000) / 10000,
		TMNormMax:      math.Round(tmMax*10000) / 10000,
		TMNormMin:      math.Round(tmMin*10000) / 10000,
		TMByMobile:     math.Round(tmByMobile*10000) / 10000,
		TMByTarget:     math.Round(tmByTarget*10000) / 10000,
		GDTTS:          math.Round((float64(c1+c2+c4+c8)/(4.0*float64(n)))*1000) / 1000,
		LDDT:           lddt,
		PerResDist:     perRes,
		PerResLDDT:     perResLddt,
		Pairs:          outPairs,
	}
}

// bestOffsetPairs searches every ordered overlap and returns the mapping with
// the smallest Kabsch RMSD. For a truncated identical chain the exact offset
// wins with zero RMSD and maximal overlap.
func bestOffsetPairs(mobile, target []ResidueCA) []indexPair {
	bestRMSD := math.Inf(1)
	var best []indexPair
	for offset := -(len(target) - 3); offset <= len(mobile)-3; offset++ {
		pairs := make([]indexPair, 0)
		for i := 0; i < len(mobile); i++ {
			j := i + offset
			if j >= 0 && j < len(target) {
				pairs = append(pairs, indexPair{m: i, t: j})
			}
		}
		if len(pairs) < 3 {
			continue
		}
		m, t := pairCoords(mobile, target, pairs)
		res, err := KabschRMSD(m, t)
		if err != nil {
			continue
		}
		// Prefer larger overlaps when RMSD is numerically indistinguishable.
		if res.RMSD < bestRMSD-1e-6 || (math.Abs(res.RMSD-bestRMSD) <= 1e-6 && len(pairs) > len(best)) {
			bestRMSD = res.RMSD
			best = pairs
		}
	}
	return best
}

type distanceSignature struct {
	dists []float64
}

func signatureFor(self int, all []ResidueCA) distanceSignature {
	r := all[self]
	ds := make([]float64, 0, len(all)-1)
	for j := range all {
		if j == self {
			continue
		}
		ds = append(ds, distance(r.Coord, all[j].Coord))
	}
	sort.Float64s(ds)
	k := 12
	if len(ds) < k {
		k = len(ds)
	}
	return distanceSignature{dists: ds[:k]}
}

// fingerprintPairs matches sorted nearest-neighbour distance signatures. It
// is intentionally conservative: only mutual best, low-error signatures are
// accepted, which is enough for identical coordinates after permutation.
func fingerprintPairs(mobile, target []ResidueCA) []indexPair {
	if len(mobile) < 6 || len(target) < 6 {
		return nil
	}
	ms := make([]distanceSignature, len(mobile))
	ts := make([]distanceSignature, len(target))
	for i := range mobile {
		ms[i] = signatureFor(i, mobile)
	}
	for j := range target {
		ts[j] = signatureFor(j, target)
	}
	type candidate struct {
		m, t int
		err  float64
	}
	var cands []candidate
	for i := range ms {
		for j := range ts {
			if len(ms[i].dists) == 0 || len(ms[i].dists) != len(ts[j].dists) {
				continue
			}
			sum := 0.0
			for k := range ms[i].dists {
				d := ms[i].dists[k] - ts[j].dists[k]
				sum += d * d
			}
			err := math.Sqrt(sum / float64(len(ms[i].dists)))
			if err <= 0.20 {
				cands = append(cands, candidate{m: i, t: j, err: err})
			}
		}
	}
	sort.Slice(cands, func(i, j int) bool { return cands[i].err < cands[j].err })
	usedM, usedT := map[int]bool{}, map[int]bool{}
	out := make([]indexPair, 0)
	for _, c := range cands {
		if usedM[c.m] || usedT[c.t] {
			continue
		}
		usedM[c.m], usedT[c.t] = true, true
		out = append(out, indexPair{m: c.m, t: c.t})
	}
	return out
}

// BLOSUM62 in NCBI order ARNDCQEGHILKMFPSTWYV.
const blosumOrder = "ARNDCQEGHILKMFPSTWYV"

var blosum62Rows = [20][20]int{
	{4, -1, -2, -2, 0, -1, -1, 0, -2, -1, -1, -1, -1, -2, -1, 1, 0, -3, -2, 0},
	{-1, 5, 0, -2, -3, 1, 0, -2, 0, -3, -2, 2, -1, -3, -2, -1, -1, -3, -2, -3},
	{-2, 0, 6, 1, -3, 0, 0, 0, 1, -3, -3, 0, -2, -3, -2, 1, 0, -4, -2, -3},
	{-2, -2, 1, 6, -3, 0, 2, -1, -1, -3, -4, -1, -3, -3, -1, 0, -1, -4, -3, -3},
	{0, -3, -3, -3, 9, -3, -4, -3, -3, -1, -1, -3, -1, -2, -3, -1, -1, -2, -2, -1},
	{-1, 1, 0, 0, -3, 5, 2, -2, 0, -3, -2, 1, 0, -3, -1, 0, -1, -2, -1, -2},
	{-1, 0, 0, 2, -4, 2, 5, -2, 0, -3, -3, 1, -2, -3, -1, 0, -1, -3, -2, -2},
	{0, -2, 0, -1, -3, -2, -2, 6, -2, -4, -4, -2, -3, -3, -2, 0, -2, -2, -3, -3},
	{-2, 0, 1, -1, -3, 0, 0, -2, 8, -3, -3, -1, -2, -1, -2, -1, -2, -2, 2, -3},
	{-1, -3, -3, -3, -1, -3, -3, -4, -3, 4, 2, -3, 1, 0, -3, -2, -1, -3, -1, 3},
	{-1, -2, -3, -4, -1, -2, -3, -4, -3, 2, 4, -2, 2, 0, -3, -2, -1, -2, -1, 1},
	{-1, 2, 0, -1, -3, 1, 1, -2, -1, -3, -2, 5, -1, -3, -1, 0, -1, -3, -2, -2},
	{-1, -1, -2, -3, -1, 0, -2, -3, -2, 1, 2, -1, 5, 0, -2, -1, -1, -1, -1, 1},
	{-2, -3, -3, -3, -2, -3, -3, -3, -1, 0, 0, -3, 0, 6, -4, -2, -2, 1, 3, -1},
	{-1, -2, -2, -1, -3, -1, -1, -2, -2, -3, -3, -1, -2, -4, 7, -1, -1, -4, -3, -2},
	{1, -1, 1, 0, -1, 0, 0, 0, -1, -2, -2, 0, -1, -2, -1, 4, 1, -3, -2, -2},
	{0, -1, 0, -1, -1, -1, -1, -2, -2, -1, -1, -1, -1, -2, -1, 1, 5, -2, -2, 0},
	{-3, -3, -4, -4, -2, -2, -3, -2, -2, -3, -2, -3, -1, 1, -4, -3, -2, 11, 2, -3},
	{-2, -2, -2, -3, -2, -1, -2, -3, 2, -1, -1, -2, -1, 3, -3, -2, -2, 2, 7, -1},
	{0, -3, -3, -3, -1, -2, -2, -3, -3, 3, 1, -2, 1, -1, -2, -2, 0, -3, -1, 4},
}

func blosum(a, b byte) int {
	i := strings.IndexByte(blosumOrder, a)
	j := strings.IndexByte(blosumOrder, b)
	if i < 0 || j < 0 {
		// Unknown residues neither reward nor penalise a match.
		return 0
	}
	return blosum62Rows[i][j]
}

const negInf = -1_000_000_000

// needlemanWunsch performs global alignment with affine gaps: gap open -11,
// gap extension -1. Returned pairs preserve sequence order.
func needlemanWunsch(a, b []byte) []indexPair {
	n, m := len(a), len(b)
	if n == 0 || m == 0 {
		return nil
	}
	M := make([][]int, n+1)
	X := make([][]int, n+1) // consume a, gap in b
	Y := make([][]int, n+1) // consume b, gap in a
	tm := make([][]byte, n+1)
	tx := make([][]byte, n+1)
	ty := make([][]byte, n+1)
	for i := 0; i <= n; i++ {
		M[i] = make([]int, m+1)
		X[i] = make([]int, m+1)
		Y[i] = make([]int, m+1)
		tm[i] = make([]byte, m+1)
		tx[i] = make([]byte, m+1)
		ty[i] = make([]byte, m+1)
		for j := 0; j <= m; j++ {
			M[i][j], X[i][j], Y[i][j] = negInf, negInf, negInf
		}
	}
	M[0][0] = 0
	for i := 1; i <= n; i++ {
		X[i][0] = -11 - (i - 1)
		tx[i][0] = 1
		if i == 1 {
			tx[i][0] = 0
		}
	}
	for j := 1; j <= m; j++ {
		Y[0][j] = -11 - (j - 1)
		ty[0][j] = 2
		if j == 1 {
			ty[0][j] = 0
		}
	}
	max3 := func(a, b, c int) (int, byte) {
		best, state := a, byte(0)
		if b > best {
			best, state = b, 1
		}
		if c > best {
			best, state = c, 2
		}
		return best, state
	}
	for i := 1; i <= n; i++ {
		for j := 1; j <= m; j++ {
			best, st := max3(M[i-1][j-1], X[i-1][j-1], Y[i-1][j-1])
			M[i][j] = best + blosum(a[i-1], b[j-1])
			tm[i][j] = st

			// Open a gap from M, or extend the same X gap.
			open := M[i-1][j] - 11
			extend := X[i-1][j] - 1
			if extend > open {
				X[i][j] = extend
				tx[i][j] = 1
			} else {
				X[i][j] = open
				tx[i][j] = 0
			}

			open = M[i][j-1] - 11
			extend = Y[i][j-1] - 1
			if extend > open {
				Y[i][j] = extend
				ty[i][j] = 2
			} else {
				Y[i][j] = open
				ty[i][j] = 0
			}
		}
	}
	state := byte(0)
	bestScore := M[n][m]
	if X[n][m] > bestScore {
		bestScore, state = X[n][m], 1
	}
	if Y[n][m] > bestScore {
		state = 2
	}
	i, j := n, m
	rev := make([]indexPair, 0, minInt(n, m))
	for i > 0 || j > 0 {
		switch state {
		case 0:
			if i == 0 || j == 0 {
				// Defensive: malformed trace; fall back to the gap state.
				if i > 0 {
					i--
				} else {
					j--
				}
				continue
			}
			rev = append(rev, indexPair{m: i - 1, t: j - 1})
			state = tm[i][j]
			i--
			j--
		case 1:
			prev := tx[i][j]
			i--
			state = prev
		case 2:
			prev := ty[i][j]
			j--
			state = prev
		default:
			i--
			j--
		}
	}
	out := make([]indexPair, len(rev))
	for k := range rev {
		out[len(rev)-1-k] = rev[k]
	}
	return out
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// computeLDDT computes superposition-free Cα-LDDT (inclusion radius R0 = 15 Å,
// thresholds 0.5 / 1.0 / 2.0 / 4.0 Å) across aligned residue pairs.
func computeLDDT(mobile, target []ResidueCA, pairs []indexPair) (float64, []float64) {
	n := len(pairs)
	if n == 0 {
		return 0, nil
	}
	perRes := make([]float64, n)
	sumScore := 0.0
	validRes := 0
	for i := 0; i < n; i++ {
		mi, ti := pairs[i].m, pairs[i].t
		pmi, pti := mobile[mi].Coord, target[ti].Coord
		neighbors := 0
		preserved := 0.0
		for j := 0; j < n; j++ {
			if i == j {
				continue
			}
			dt := distance(pti, target[pairs[j].t].Coord)
			if dt >= 15.0 {
				continue
			}
			dm := distance(pmi, mobile[pairs[j].m].Coord)
			diff := math.Abs(dm - dt)
			neighbors++
			if diff < 0.5 {
				preserved += 1.0
			} else if diff < 1.0 {
				preserved += 0.75
			} else if diff < 2.0 {
				preserved += 0.50
			} else if diff < 4.0 {
				preserved += 0.25
			}
		}
		if neighbors > 0 {
			sc := preserved / float64(neighbors)
			perRes[i] = math.Round(sc*10000) / 10000
			sumScore += sc
			validRes++
		}
	}
	if validRes == 0 {
		return 0, perRes
	}
	return math.Round((sumScore/float64(validRes))*10000) / 10000, perRes
}
