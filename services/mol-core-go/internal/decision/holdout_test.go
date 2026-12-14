package decision

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"sort"
	"testing"
)

const holdoutRelativePath = "../../../../datasets/zmra3_holdout_v1.json"

type holdoutProvenance struct {
	DOI     string `json:"doi"`
	PMID    string `json:"pmid"`
	Support string `json:"support"`
}

type holdoutRecord struct {
	Mutation          string            `json:"mutation"`
	Position          int               `json:"position"`
	WildType          string            `json:"wildType"`
	Mutant            string            `json:"mutant"`
	ExpectedClass     string            `json:"expectedClass"`
	BinaryLabel       string            `json:"binaryLabel"`
	SeverityTier      int               `json:"severityTier"`
	CaseType          string            `json:"caseType"`
	EvidenceSummary   string            `json:"evidenceSummary"`
	LabelDeterminer   string            `json:"labelDeterminer"`
	LabelDate         string            `json:"labelDate"`
	LabelsFixedBefore bool              `json:"labelsFixedBeforeModelScores"`
	Provenance        holdoutProvenance `json:"provenance"`
}

type holdoutFile struct {
	Dataset                string          `json:"dataset"`
	Split                  string          `json:"split"`
	N                      int             `json:"n"`
	Count                  int             `json:"count"`
	ReferenceSequence      string          `json:"referenceSequence"`
	LabelsFixedBeforeModel bool            `json:"labelsFixedBeforeModelScores"`
	ModelScoresGeneratedAt *string         `json:"modelScoresGeneratedAt"`
	Records                []holdoutRecord `json:"records"`
}

type classMetrics struct {
	Class     string  `json:"class"`
	Support   int     `json:"support"`
	TP        int     `json:"tp"`
	FP        int     `json:"fp"`
	FN        int     `json:"fn"`
	Precision float64 `json:"precision"`
	Recall    float64 `json:"recall"`
	F1        float64 `json:"f1"`
}

type binaryReport struct {
	Positive         string         `json:"positive"`
	Negative         string         `json:"negative"`
	TP               int            `json:"tp"`
	FP               int            `json:"fp"`
	TN               int            `json:"tn"`
	FN               int            `json:"fn"`
	Accuracy         float64        `json:"accuracy"`
	AccuracyWilson95 WilsonInterval `json:"accuracyWilson95"`
	MacroF1          float64        `json:"macroF1"`
	PositiveF1       float64        `json:"positiveF1"`
	NegativeF1       float64        `json:"negativeF1"`
	PerClass         []classMetrics `json:"perClass"`
	Confusion        map[string]int `json:"confusion"`
}

type WilsonInterval struct {
	Low  float64 `json:"low"`
	High float64 `json:"high"`
	N    int     `json:"n"`
}

type baselineReport struct {
	Name   string       `json:"name"`
	Rule   string       `json:"rule"`
	Binary binaryReport `json:"binary"`
}

type holdoutEvidence struct {
	SchemaVersion        string              `json:"schemaVersion"`
	Dataset              string              `json:"dataset"`
	Split                string              `json:"split"`
	DatasetSHA256        string              `json:"datasetSha256"`
	N                    int                 `json:"n"`
	LabelsFixedBefore    bool                `json:"labelsFixedBeforeModelScores"`
	FourClassLabels      []string            `json:"fourClassLabels"`
	Confusion4x4         [][]int             `json:"confusion4x4"`
	FourClassMetrics     []classMetrics      `json:"fourClassMetrics"`
	FourClassAccuracy    float64             `json:"fourClassAccuracy"`
	FourClassMacroF1     float64             `json:"fourClassMacroF1"`
	FourClassWilson95    WilsonInterval      `json:"fourClassAccuracyWilson95"`
	Binary               binaryReport        `json:"binary"`
	Baselines            []baselineReport    `json:"baselines"`
	ESM2SpearmanSeverity float64             `json:"esm2SpearmanSeverity,omitempty"`
	Predictions          []holdoutPrediction `json:"predictions"`
	Interpretation       string              `json:"interpretation"`
}

type holdoutPrediction struct {
	Mutation        string  `json:"mutation"`
	ESM2Score       float64 `json:"esm2Score,omitempty"`
	ExpectedClass   string  `json:"expectedClass"`
	PredictedClass  string  `json:"predictedClass"`
	ExpectedBinary  string  `json:"expectedBinary"`
	PredictedBinary string  `json:"predictedBinary"`
	FoldRisk        float64 `json:"foldDestabRisk"`
	CatProb         float64 `json:"catalyticDisruptProb"`
	BLOSUM62        int     `json:"blosum62"`
	GranthamDist    float64 `json:"granthamDist"`
	CaseType        string  `json:"caseType"`
	CorrectClass    bool    `json:"correctClass"`
	CorrectBinary   bool    `json:"correctBinary"`
}

func wilsonInterval(correct, n int) WilsonInterval {
	if n == 0 {
		return WilsonInterval{N: 0}
	}
	const z = 1.959963984540054
	p := float64(correct) / float64(n)
	z2 := z * z
	den := 1 + z2/float64(n)
	center := (p + z2/(2*float64(n))) / den
	half := z * math.Sqrt(p*(1-p)/float64(n)+z2/(4*float64(n)*float64(n))) / den
	low := math.Max(0, center-half)
	high := math.Min(1, center+half)
	return WilsonInterval{Low: round4(low), High: round4(high), N: n}
}

func round4(v float64) float64 { return math.Round(v*10000) / 10000 }

func prf(tp, fp, fn int) (float64, float64, float64) {
	p, r, f1 := 0.0, 0.0, 0.0
	if tp+fp > 0 {
		p = float64(tp) / float64(tp+fp)
	}
	if tp+fn > 0 {
		r = float64(tp) / float64(tp+fn)
	}
	if p+r > 0 {
		f1 = 2 * p * r / (p + r)
	}
	return round4(p), round4(r), round4(f1)
}

func binaryMetrics(expected, predicted []string) binaryReport {
	rep := binaryReport{Positive: "disruptive", Negative: "neutral", Confusion: map[string]int{}}
	correct := 0
	for i := range expected {
		e, p := expected[i], predicted[i]
		key := "expected_" + e + "__predicted_" + p
		rep.Confusion[key]++
		switch {
		case e == "disruptive" && p == "disruptive":
			rep.TP++
		case e == "neutral" && p == "disruptive":
			rep.FP++
		case e == "neutral" && p == "neutral":
			rep.TN++
		case e == "disruptive" && p == "neutral":
			rep.FN++
		}
		if e == p {
			correct++
		}
	}
	n := len(expected)
	rep.Accuracy = round4(float64(correct) / float64(n))
	rep.AccuracyWilson95 = wilsonInterval(correct, n)
	pP, rP, fP := prf(rep.TP, rep.FP, rep.FN)
	pN, rN, fN := prf(rep.TN, rep.FN, rep.FP)
	rep.PositiveF1, rep.NegativeF1 = fP, fN
	rep.MacroF1 = round4((fP + fN) / 2)
	rep.PerClass = []classMetrics{
		{Class: "disruptive", Support: rep.TP + rep.FN, TP: rep.TP, FP: rep.FP, FN: rep.FN, Precision: pP, Recall: rP, F1: fP},
		{Class: "neutral", Support: rep.TN + rep.FP, TP: rep.TN, FP: rep.FN, FN: rep.FP, Precision: pN, Recall: rN, F1: fN},
	}
	return rep
}

func classFromBinaryLabel(label string) string {
	if label == "disruptive" {
		return "disruptive"
	}
	return "neutral"
}

func predictedBinaryFromClass(class string) string {
	switch class {
	case "Core_Destabilizing", "Catalytic_Uncoupled":
		return "disruptive"
	default:
		return "neutral"
	}
}

func TestHoldoutDatasetAndReport(t *testing.T) {
	raw, err := os.ReadFile(holdoutRelativePath)
	if err != nil {
		t.Fatalf("read holdout dataset: %v", err)
	}
	var ds holdoutFile
	if err := json.Unmarshal(raw, &ds); err != nil {
		t.Fatalf("parse holdout dataset: %v", err)
	}
	if ds.Split != "holdout" || ds.N < 20 || len(ds.Records) < 20 {
		t.Fatalf("holdout must have split=holdout and n>=20, got split=%q n=%d records=%d", ds.Split, ds.N, len(ds.Records))
	}
	if !ds.LabelsFixedBeforeModel || ds.ModelScoresGeneratedAt != nil {
		t.Fatalf("holdout labels must be fixed before model scores and modelScoresGeneratedAt must start null")
	}
	seq := ZmRA3Sequence
	if ds.ReferenceSequence != "" && ds.ReferenceSequence != seq {
		t.Fatalf("holdout reference sequence does not match generated Q1W5S8 sequence")
	}
	devMutations := map[string]bool{}
	for _, name := range []string{"../../../../datasets/zmra3_mutation_benchmark_dev22.json", "../../../../datasets/zmra3_mutation_benchmark_dev30.json"} {
		devRaw, err := os.ReadFile(name)
		if err != nil {
			t.Fatalf("read dev dataset %s: %v", name, err)
		}
		var dev struct {
			Records []struct {
				Mutation string `json:"mutation"`
			} `json:"records"`
		}
		if err := json.Unmarshal(devRaw, &dev); err != nil {
			t.Fatalf("parse dev dataset: %v", err)
		}
		for _, r := range dev.Records {
			devMutations[r.Mutation] = true
		}
	}
	seen := map[string]bool{}
	conflictOrNeutral := 0
	for _, r := range ds.Records {
		if r.Mutation == "" || r.Position < 1 || r.Position > 361 {
			t.Fatalf("invalid holdout mutation/position: %+v", r)
		}
		if r.WildType == "" || seq[r.Position-1] != r.WildType[0] {
			t.Fatalf("%s wild-type mismatch: sequence has %c", r.Mutation, seq[r.Position-1])
		}
		if r.Provenance.DOI == "" || r.Provenance.PMID == "" || r.Provenance.Support == "" {
			t.Fatalf("%s missing DOI/PMID/evidence summary", r.Mutation)
		}
		if r.LabelDeterminer == "" || r.LabelDate == "" || !r.LabelsFixedBefore {
			t.Fatalf("%s missing label provenance/date/blinding flag", r.Mutation)
		}
		if devMutations[r.Mutation] {
			t.Fatalf("holdout mutation %s also appears in a dev set (leakage)", r.Mutation)
		}
		if seen[r.Mutation] {
			t.Fatalf("duplicate holdout mutation %s", r.Mutation)
		}
		seen[r.Mutation] = true
		if r.CaseType == "conflict_or_neutral" || r.BinaryLabel == "neutral" {
			conflictOrNeutral++
		}
	}
	if conflictOrNeutral < 3 {
		t.Fatalf("need at least 3 explicit conflict/neutral cases, got %d", conflictOrNeutral)
	}

	labels := []string{"Core_Destabilizing", "Catalytic_Uncoupled", "Decoupled_Editing_Target", "Moderate_or_Neutral"}
	idx := map[string]int{}
	for i, c := range labels {
		idx[c] = i
	}
	matrix := make([][]int, 4)
	for i := range matrix {
		matrix[i] = make([]int, 4)
	}
	tp, fp, fn := make(map[string]int), make(map[string]int), make(map[string]int)
	esmRaw, err := os.ReadFile("../../../../datasets/zmra3_holdout_esm2_scores.json")
	if err != nil {
		t.Fatalf("read committed ESM-2 external-predictor scores (no network at test time): %v", err)
	}
	var esmFile struct {
		Model               string             `json:"model"`
		ScoreDefinition     string             `json:"scoreDefinition"`
		DisruptiveThreshold float64            `json:"disruptiveThreshold"`
		Scores              map[string]float64 `json:"scores"`
	}
	if err := json.Unmarshal(esmRaw, &esmFile); err != nil {
		t.Fatalf("parse ESM-2 scores: %v", err)
	}
	esmPred := make([]string, len(ds.Records))
	esmScores := make([]float64, len(ds.Records))
	severityForSpearman := make([]float64, len(ds.Records))
	expectedBinary := make([]string, 0, len(ds.Records))
	predBinary := make([]string, 0, len(ds.Records))
	predictions := make([]holdoutPrediction, 0, len(ds.Records))
	correctClass := 0
	for _, r := range ds.Records {
		out, err := EvaluateZmRA3Mutation(r.Mutation)
		if err != nil {
			t.Fatalf("evaluate %s: %v", r.Mutation, err)
		}
		if _, ok := idx[r.ExpectedClass]; !ok {
			t.Fatalf("%s has unknown expectedClass %q", r.Mutation, r.ExpectedClass)
		}
		matrix[idx[r.ExpectedClass]][idx[out.ClassCode]]++
		if out.ClassCode == r.ExpectedClass {
			correctClass++
			tp[r.ExpectedClass]++
		} else {
			fp[out.ClassCode]++
			fn[r.ExpectedClass]++
		}
		esmScore, ok := esmFile.Scores[r.Mutation]
		if !ok {
			t.Fatalf("missing ESM-2 score for %s", r.Mutation)
		}
		esmScores[len(predictions)] = esmScore
		severityForSpearman[len(predictions)] = float64(r.SeverityTier)
		if esmScore < esmFile.DisruptiveThreshold {
			esmPred[len(predictions)] = "disruptive"
		} else {
			esmPred[len(predictions)] = "neutral"
		}
		eb := r.BinaryLabel
		pb := predictedBinaryFromClass(out.ClassCode)
		expectedBinary = append(expectedBinary, eb)
		predBinary = append(predBinary, pb)
		predictions = append(predictions, holdoutPrediction{
			Mutation: r.Mutation, ExpectedClass: r.ExpectedClass, PredictedClass: out.ClassCode,
			ExpectedBinary: eb, PredictedBinary: pb, FoldRisk: out.FoldDestabRisk,
			CatProb: out.CatalyticDisruptProb, BLOSUM62: out.BLOSUM62, ESM2Score: esmScore,
			GranthamDist: out.GranthamDist, CaseType: r.CaseType,
			CorrectClass: out.ClassCode == r.ExpectedClass, CorrectBinary: eb == pb,
		})
	}
	classMetricsList := make([]classMetrics, 0, 4)
	macro := 0.0
	for _, c := range labels {
		p, rec, f1 := prf(tp[c], fp[c], fn[c])
		support := 0
		for _, r := range ds.Records {
			if r.ExpectedClass == c {
				support++
			}
		}
		classMetricsList = append(classMetricsList, classMetrics{Class: c, Support: support, TP: tp[c], FP: fp[c], FN: fn[c], Precision: p, Recall: rec, F1: f1})
		macro += f1
	}
	macro /= float64(len(labels))
	bin := binaryMetrics(expectedBinary, predBinary)

	// Baseline 1: always predict the majority binary label.
	counts := map[string]int{}
	for _, e := range expectedBinary {
		counts[e]++
	}
	majority := "neutral"
	if counts["disruptive"] >= counts["neutral"] {
		majority = "disruptive"
	}
	majPred := make([]string, len(expectedBinary))
	for i := range majPred {
		majPred[i] = majority
	}
	// Baseline 2: fixed BLOSUM62 threshold, predeclared as <= -1.
	blosumPred := make([]string, len(ds.Records))
	granthamPred := make([]string, len(ds.Records))
	for i, r := range ds.Records {
		b := BLOSUM62Score(r.WildType[0], r.Mutant[0])
		if b <= -1 {
			blosumPred[i] = "disruptive"
		} else {
			blosumPred[i] = "neutral"
		}
		g := GranthamDistance(r.WildType[0], r.Mutant[0])
		if g >= 100.0 {
			granthamPred[i] = "disruptive"
		} else {
			granthamPred[i] = "neutral"
		}
		_ = i
	}
	baselines := []baselineReport{
		{Name: "majority-class", Rule: "always " + majority + " (training-free prevalence baseline)", Binary: binaryMetrics(expectedBinary, majPred)},
		{Name: "blosum62-threshold", Rule: "disruptive iff BLOSUM62(wt,mut) <= -1; threshold fixed before holdout evaluation", Binary: binaryMetrics(expectedBinary, blosumPred)},
		{Name: "grantham-threshold", Rule: "external Grantham (1974) physicochemical distance; disruptive iff distance >= 100 (radical substitution)", Binary: binaryMetrics(expectedBinary, granthamPred)},
		{Name: "esm2-masked-marginal", Rule: esmFile.Model + " zero-shot masked-marginal logP(mut)-logP(wt); disruptive iff score < 0, fixed before holdout evaluation; fixture only, no network", Binary: binaryMetrics(expectedBinary, esmPred)},
	}

	sum := sha256.Sum256(raw)
	evidence := holdoutEvidence{
		Dataset: ds.Dataset, Split: ds.Split, DatasetSHA256: hex.EncodeToString(sum[:]), N: len(ds.Records),
		LabelsFixedBefore: ds.LabelsFixedBeforeModel, FourClassLabels: labels, Confusion4x4: matrix,
		FourClassMetrics: classMetricsList, FourClassAccuracy: round4(float64(correctClass) / float64(len(ds.Records))),
		FourClassMacroF1: round4(macro), FourClassWilson95: wilsonInterval(correctClass, len(ds.Records)),
		Binary: bin, Baselines: baselines, Predictions: predictions,
		ESM2SpearmanSeverity: round4(spearmanRho(esmScores, severityForSpearman)),
		Interpretation:       "Holdout results are reported without an accuracy gate. Labels are literature/motif inferred, not direct ZmRA3 assays for most records; neutral refers to the folded catalytic core, not organismal phenotype.",
	}
	if err := os.MkdirAll("../../../../evidence", 0o755); err != nil {
		t.Fatalf("create evidence dir: %v", err)
	}
	outRaw, _ := json.MarshalIndent(evidence, "", "  ")
	if err := os.WriteFile(filepath.Join("../../../../evidence", "benchmark_holdout.json"), append(outRaw, '\n'), 0o644); err != nil {
		t.Fatalf("write holdout evidence: %v", err)
	}

	t.Logf("ESM-2 external predictor: %s; Spearman(score,severityTier)=%.3f", esmFile.Model, evidence.ESM2SpearmanSeverity)
	t.Logf("HOLDOUT n=%d 4-class acc=%.1f%% Wilson95=[%.1f%%,%.1f%%] macroF1=%.3f", len(ds.Records), evidence.FourClassAccuracy*100, evidence.FourClassWilson95.Low*100, evidence.FourClassWilson95.High*100, macro)
	t.Logf("HOLDOUT binary acc=%.1f%% Wilson95=[%.1f%%,%.1f%%] macroF1=%.3f TP=%d FP=%d TN=%d FN=%d", bin.Accuracy*100, bin.AccuracyWilson95.Low*100, bin.AccuracyWilson95.High*100, bin.MacroF1, bin.TP, bin.FP, bin.TN, bin.FN)
	for _, b := range baselines {
		t.Logf("BASELINE %-20s acc=%.1f%% macroF1=%.3f TP=%d FP=%d TN=%d FN=%d", b.Name, b.Binary.Accuracy*100, b.Binary.MacroF1, b.Binary.TP, b.Binary.FP, b.Binary.TN, b.Binary.FN)
	}
	for _, c := range classMetricsList {
		t.Logf("CLASS %-26s support=%d TP=%d FP=%d FN=%d P=%.3f R=%.3f F1=%.3f", c.Class, c.Support, c.TP, c.FP, c.FN, c.Precision, c.Recall, c.F1)
	}
	// Keep predictions sorted for stable evidence output.
	sort.Slice(predictions, func(i, j int) bool { return predictions[i].Mutation < predictions[j].Mutation })
	evidence.Predictions = predictions
	outRaw, _ = json.MarshalIndent(evidence, "", "  ")
	if err := os.WriteFile(filepath.Join("../../../../evidence", "benchmark_holdout.json"), append(outRaw, '\n'), 0o644); err != nil {
		t.Fatalf("rewrite sorted holdout evidence: %v", err)
	}
}
