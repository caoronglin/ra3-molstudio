package decision

import (
	"encoding/json"
	"math"
	"os"
	"sort"
	"testing"
)

type benchmarkFile struct {
	Dataset string `json:"dataset"`
	Count   int    `json:"count"`
	Records []struct {
		Mutation      string  `json:"mutation"`
		ExpectedClass string  `json:"expectedClass"`
		SeverityTier  int     `json:"severityTier"`
		CN10          int     `json:"cn10"`
		PocketDistAng float64 `json:"pocketDistAng"`
		Conservation  float64 `json:"conservation"`
	} `json:"records"`
}

func spearmanRho(x, y []float64) float64 {
	rank := func(vals []float64) []float64 {
		n := len(vals)
		idx := make([]int, n)
		for i := range idx {
			idx[i] = i
		}
		sort.Slice(idx, func(i, j int) bool { return vals[idx[i]] < vals[idx[j]] })
		r := make([]float64, n)
		for i := 0; i < n; {
			j := i
			for j+1 < n && vals[idx[j+1]] == vals[idx[i]] {
				j++
			}
			avg := float64(i+j)/2.0 + 1.0
			for k := i; k <= j; k++ {
				r[idx[k]] = avg
			}
			i = j + 1
		}
		return r
	}
	rx, ry := rank(x), rank(y)
	n := float64(len(x))
	var mx, my float64
	for i := range rx {
		mx += rx[i]
		my += ry[i]
	}
	mx /= n
	my /= n
	var num, dx2, dy2 float64
	for i := range rx {
		a, b := rx[i]-mx, ry[i]-my
		num += a * b
		dx2 += a * a
		dy2 += b * b
	}
	if dx2 == 0 || dy2 == 0 {
		return 0
	}
	return num / math.Sqrt(dx2*dy2)
}

func TestDecisionModelDev22BenchmarkDataset(t *testing.T) {
	raw, err := os.ReadFile("../../../../datasets/zmra3_mutation_benchmark_dev22.json")
	if err != nil {
		t.Fatalf("read benchmark dataset failed: %v", err)
	}
	var bf benchmarkFile
	if err := json.Unmarshal(raw, &bf); err != nil {
		t.Fatalf("parse benchmark json failed: %v", err)
	}
	if len(bf.Records) < 20 {
		t.Fatalf("expected >= 20 benchmark records, got %d", len(bf.Records))
	}

	classes := []string{"Core_Destabilizing", "Catalytic_Uncoupled", "Decoupled_Editing_Target", "Moderate_or_Neutral"}
	tp := map[string]int{}
	fp := map[string]int{}
	fn := map[string]int{}
	correct := 0
	var predRisks, trueSev []float64

	for _, rec := range bf.Records {
		out, err := EvaluateZmRA3Mutation(rec.Mutation)
		if err != nil {
			t.Fatalf("EvaluateZmRA3Mutation(%s) failed: %v", rec.Mutation, err)
		}
		predRisks = append(predRisks, out.FoldDestabRisk)
		trueSev = append(trueSev, float64(rec.SeverityTier))
		if out.ClassCode == rec.ExpectedClass {
			correct++
			tp[rec.ExpectedClass]++
		} else {
			fp[out.ClassCode]++
			fn[rec.ExpectedClass]++
			t.Logf("MISMATCH %s: got=%s expected=%s (foldRisk=%.1f catProb=%.1f ddg=%.2f B62=%d G=%.1f)",
				rec.Mutation, out.ClassCode, rec.ExpectedClass, out.FoldDestabRisk, out.CatalyticDisruptProb, out.DDGKcalMol, out.BLOSUM62, out.GranthamDist)
		}
	}

	acc := float64(correct) / float64(len(bf.Records))
	macroF1 := 0.0
	for _, c := range classes {
		p := 0.0
		if tp[c]+fp[c] > 0 {
			p = float64(tp[c]) / float64(tp[c]+fp[c])
		}
		r := 0.0
		if tp[c]+fn[c] > 0 {
			r = float64(tp[c]) / float64(tp[c]+fn[c])
		}
		f1 := 0.0
		if p+r > 0 {
			f1 = 2 * p * r / (p + r)
		}
		macroF1 += f1
		t.Logf("Class %-26s: TP=%d FP=%d FN=%d F1=%.3f", c, tp[c], fp[c], fn[c], f1)
	}
	macroF1 /= float64(len(classes))
	rho := spearmanRho(predRisks, trueSev)
	t.Logf("DEV-ONLY TRAIN-FIT BENCHMARK SUMMARY (n=%d, not for holdout conclusions): Accuracy=%.1f%% Macro-F1=%.3f Spearman-rho=%.3f", len(bf.Records), acc*100, macroF1, rho)

	if acc < 0.85 {
		t.Fatalf("benchmark accuracy %.1f%% below 85%% gate", acc*100)
	}
	if macroF1 < 0.85 {
		t.Fatalf("benchmark Macro-F1 %.3f below 0.85 gate", macroF1)
	}
}

func TestDecisionModelDev30BenchmarkDataset(t *testing.T) {
	raw, err := os.ReadFile("../../../../datasets/zmra3_mutation_benchmark_dev30.json")
	if err != nil {
		t.Fatalf("read dev30 benchmark dataset failed: %v", err)
	}
	var bf benchmarkFile
	if err := json.Unmarshal(raw, &bf); err != nil {
		t.Fatalf("parse dev30 benchmark json failed: %v", err)
	}
	if len(bf.Records) != 30 {
		t.Fatalf("expected 30 dev30 benchmark records, got %d", len(bf.Records))
	}
	classes := []string{"Core_Destabilizing", "Catalytic_Uncoupled", "Decoupled_Editing_Target", "Moderate_or_Neutral"}
	tp, fp, fn := map[string]int{}, map[string]int{}, map[string]int{}
	correct := 0
	var predRisks, trueSev, ddgList, mjList []float64
	for _, rec := range bf.Records {
		out, err := EvaluateZmRA3Mutation(rec.Mutation)
		if err != nil {
			t.Fatalf("EvaluateZmRA3Mutation(%s) failed: %v", rec.Mutation, err)
		}
		if out.DDGUncertainty <= 0 || out.ConsensusAgreement < 35 {
			t.Fatalf("invalid dev30 uncertainty/consensus on %s", rec.Mutation)
		}
		predRisks = append(predRisks, out.FoldDestabRisk)
		trueSev = append(trueSev, float64(rec.SeverityTier))
		ddgList = append(ddgList, out.DDGKcalMol)
		mjList = append(mjList, out.MJContactDDG)
		if out.ClassCode == rec.ExpectedClass {
			correct++
			tp[rec.ExpectedClass]++
		} else {
			fp[out.ClassCode]++
			fn[rec.ExpectedClass]++
			t.Logf("DEV30 MISMATCH %s: got=%s expected=%s", rec.Mutation, out.ClassCode, rec.ExpectedClass)
		}
	}
	acc := float64(correct) / float64(len(bf.Records))
	macroF1 := 0.0
	for _, c := range classes {
		p, r, f1 := 0.0, 0.0, 0.0
		if tp[c]+fp[c] > 0 {
			p = float64(tp[c]) / float64(tp[c]+fp[c])
		}
		if tp[c]+fn[c] > 0 {
			r = float64(tp[c]) / float64(tp[c]+fn[c])
		}
		if p+r > 0 {
			f1 = 2 * p * r / (p + r)
		}
		macroF1 += f1
		t.Logf("DEV30 Class %-25s: TP=%d FP=%d FN=%d F1=%.3f", c, tp[c], fp[c], fn[c], f1)
	}
	macroF1 /= float64(len(classes))
	rho := spearmanRho(predRisks, trueSev)
	mjRho := spearmanRho(ddgList, mjList)
	t.Logf("DEV30 TRAIN-FIT BENCHMARK SUMMARY (n=30): Accuracy=%.1f%% Macro-F1=%.3f Spearman-rho=%.3f MJ-CrossCheck-rho=%.3f", acc*100, macroF1, rho, mjRho)
	if acc < 0.93 || macroF1 < 0.90 || rho < 0.85 {
		t.Fatalf("dev30 benchmark below threshold: acc=%.3f f1=%.3f rho=%.3f", acc, macroF1, rho)
	}
}
