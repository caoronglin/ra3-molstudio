package msa

import (
	"math"
	"strings"
)

type ColumnScore struct {
	Position     int     `json:"position"`
	Consensus    string  `json:"consensus"`
	Conservation float64 `json:"conservation"`
	GapFraction  float64 `json:"gapFraction"`
}

type MSAResult struct {
	NumSequences int           `json:"numSequences"`
	AlignmentLen int           `json:"alignmentLen"`
	MeanCons     float64       `json:"meanConservation"`
	Columns      []ColumnScore `json:"columns"`
}

// ParseFASTA parses aligned FASTA sequences.
func ParseFASTA(text string) []string {
	var seqs []string
	var cur strings.Builder
	for _, line := range strings.Split(text, "\n") {
		l := strings.TrimSpace(line)
		if l == "" {
			continue
		}
		if strings.HasPrefix(l, ">") {
			if cur.Len() > 0 {
				seqs = append(seqs, strings.ToUpper(cur.String()))
				cur.Reset()
			}
		} else {
			cur.WriteString(l)
		}
	}
	if cur.Len() > 0 {
		seqs = append(seqs, strings.ToUpper(cur.String()))
	}
	return seqs
}

// ComputeConservation calculates normalized Shannon entropy conservation C_i = 1 - H_i / ln(20).
func ComputeConservation(fastaText string) MSAResult {
	seqs := ParseFASTA(fastaText)
	if len(seqs) == 0 {
		return MSAResult{}
	}
	maxLen := len(seqs[0])
	for _, s := range seqs {
		if len(s) < maxLen {
			maxLen = len(s)
		}
	}
	log20 := math.Log(20.0)
	cols := make([]ColumnScore, 0, maxLen)
	sumC := 0.0
	for col := 0; col < maxLen; col++ {
		counts := map[byte]int{}
		nonGap := 0
		for _, s := range seqs {
			c := s[col]
			if c == '-' || c == '.' || c == 'X' {
				continue
			}
			counts[c]++
			nonGap++
		}
		gapFrac := 1.0 - float64(nonGap)/float64(len(seqs))
		if nonGap == 0 {
			cols = append(cols, ColumnScore{Position: col + 1, Consensus: "-", Conservation: 0, GapFraction: 1})
			continue
		}
		var bestAA byte = '-'
		bestCnt := 0
		h := 0.0
		for aa, cnt := range counts {
			if cnt > bestCnt {
				bestCnt = cnt
				bestAA = aa
			}
			p := float64(cnt) / float64(nonGap)
			h -= p * math.Log(p)
		}
		cons := math.Max(0, math.Min(1, 1.0-h/log20)) * (1.0 - gapFrac*0.5)
		cons = math.Round(cons*1000) / 1000
		sumC += cons
		cols = append(cols, ColumnScore{
			Position:     col + 1,
			Consensus:    string(bestAA),
			Conservation: cons,
			GapFraction:  math.Round(gapFrac*1000) / 1000,
		})
	}
	return MSAResult{
		NumSequences: len(seqs),
		AlignmentLen: maxLen,
		MeanCons:     math.Round((sumC/float64(maxLen))*1000) / 1000,
		Columns:      cols,
	}
}
