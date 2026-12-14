package qc

import (
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"
)

func transformATOMLines(raw string, keep func(atom string, resSeq int) bool, mutate func(atom string, resSeq int, x, y, z float64) (float64, float64, float64)) string {
	var out []string
	for _, line := range strings.Split(raw, "\n") {
		if !strings.HasPrefix(line, "ATOM  ") || len(line) < 54 {
			out = append(out, line)
			continue
		}
		resSeq, err := strconv.Atoi(strings.TrimSpace(line[22:26]))
		if err != nil {
			continue
		}
		atom := strings.TrimSpace(line[12:16])
		if !keep(atom, resSeq) {
			continue
		}
		x, _ := strconv.ParseFloat(strings.TrimSpace(line[30:38]), 64)
		y, _ := strconv.ParseFloat(strings.TrimSpace(line[38:46]), 64)
		z, _ := strconv.ParseFloat(strings.TrimSpace(line[46:54]), 64)
		x, y, z = mutate(atom, resSeq, x, y, z)
		line = line[:30] + fmt.Sprintf("%8.3f%8.3f%8.3f", x, y, z) + line[54:]
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}

func caCoordinateMap(raw string) map[int][3]float64 {
	out := map[int][3]float64{}
	for _, line := range strings.Split(raw, "\n") {
		if !strings.HasPrefix(line, "ATOM  ") || strings.TrimSpace(line[12:16]) != "CA" {
			continue
		}
		pos, _ := strconv.Atoi(strings.TrimSpace(line[22:26]))
		x, _ := strconv.ParseFloat(strings.TrimSpace(line[30:38]), 64)
		y, _ := strconv.ParseFloat(strings.TrimSpace(line[38:46]), 64)
		z, _ := strconv.ParseFloat(strings.TrimSpace(line[46:54]), 64)
		out[pos] = [3]float64{x, y, z}
	}
	return out
}

func TestBioAuditAdversarialSyntheticStructures(t *testing.T) {
	rawBytes, err := os.ReadFile("../apiserver/data/AF-Q1W5S8.pdb")
	if err != nil {
		t.Fatal(err)
	}
	raw := string(rawBytes)
	ca := caCoordinateMap(raw)
	normal := RunBioAudit(raw)
	if normal.ChiralityOutliers != 0 || normal.ChainBreaks != 0 || normal.AuthenticityScore != 100 {
		t.Fatalf("normal control failed: chirality=%d breaks=%d score=%.1f", normal.ChiralityOutliers, normal.ChainBreaks, normal.AuthenticityScore)
	}

	mirrored := RunBioAudit(transformATOMLines(raw, func(string, int) bool { return true }, func(_ string, _ int, x, y, z float64) (float64, float64, float64) {
		return -x, y, z
	}))
	if mirrored.ChiralityOutliers < 300 || mirrored.AuthenticityScore >= 70 {
		t.Fatalf("mirrored protein not rejected: chirality=%d score=%.1f", mirrored.ChiralityOutliers, mirrored.AuthenticityScore)
	}

	noise := RunBioAudit(transformATOMLines(raw, func(string, int) bool { return true }, func(_ string, resSeq int, x, y, z float64) (float64, float64, float64) {
		seed := float64(resSeq*37 + 11)
		return x + 18*math.Sin(seed*1.7), y + 18*math.Cos(seed*2.3), z + 18*math.Sin(seed*0.9)
	}))
	if noise.ChainBreaks+noise.PeptideBondOutliers < 10 || noise.AuthenticityScore >= 70 {
		t.Fatalf("noise structure not rejected: breaks=%d peptideOut=%d score=%.1f", noise.ChainBreaks, noise.PeptideBondOutliers, noise.AuthenticityScore)
	}

	gap := RunBioAudit(transformATOMLines(raw, func(_ string, resSeq int) bool { return resSeq < 150 || resSeq > 160 }, func(_ string, _ int, x, y, z float64) (float64, float64, float64) { return x, y, z }))
	if gap.ChainBreaks < 1 {
		t.Fatal("missing residue range should count as a chain break")
	}

	stretched := RunBioAudit(transformATOMLines(raw, func(string, int) bool { return true }, func(atom string, resSeq int, x, y, z float64) (float64, float64, float64) {
		if atom == "C" && resSeq == 110 {
			return x + 8.0, y, z
		}
		return x, y, z
	}))
	if stretched.PeptideBondOutliers < 1 {
		t.Fatal("stretched peptide bond was not flagged")
	}

	removedCB := RunBioAudit(transformATOMLines(raw, func(atom string, resSeq int) bool {
		return !(atom == "CB" && resSeq >= 120 && resSeq <= 130)
	}, func(_ string, _ int, x, y, z float64) (float64, float64, float64) { return x, y, z }))
	if removedCB.ChiralityChecked >= normal.ChiralityChecked {
		t.Fatal("removed CB atoms should reduce the number of chirality checks")
	}

	localD := RunBioAudit(transformATOMLines(raw, func(string, int) bool { return true }, func(atom string, resSeq int, x, y, z float64) (float64, float64, float64) {
		if atom == "CB" && resSeq >= 200 && resSeq <= 205 {
			c := ca[resSeq]
			return 2*c[0] - x, 2*c[1] - y, 2*c[2] - z
		}
		return x, y, z
	}))
	if localD.ChiralityOutliers < 6 {
		t.Fatalf("local D-amino-acid centers not detected: %d", localD.ChiralityOutliers)
	}

	t.Logf("adversarial: normal score=%.1f chirality=%d; mirror score=%.1f chirality=%d; noise score=%.1f breaks=%d peptideOut=%d; gap breaks=%d; stretched peptideOut=%d; removedCB checked=%d; localD chirality=%d",
		normal.AuthenticityScore, normal.ChiralityOutliers,
		mirrored.AuthenticityScore, mirrored.ChiralityOutliers,
		noise.AuthenticityScore, noise.ChainBreaks, noise.PeptideBondOutliers,
		gap.ChainBreaks, stretched.PeptideBondOutliers, removedCB.ChiralityChecked, localD.ChiralityOutliers)
}
