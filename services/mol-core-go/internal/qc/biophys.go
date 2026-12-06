package qc

import (
	"math"
	"strings"
)

type SeqProps struct {
	Length        int     `json:"length"`
	MolecularWtDa float64 `json:"molecularWtDa"`
	TheoreticalPI float64 `json:"theoreticalPi"`
	GRAVY         float64 `json:"gravy"`
	PositiveCount int     `json:"positiveCount"`
	NegativeCount int     `json:"negativeCount"`
}

var mwMap = map[byte]float64{
	'A': 89.09, 'R': 174.20, 'N': 132.12, 'D': 133.10, 'C': 121.16,
	'Q': 146.15, 'E': 147.13, 'G': 75.07, 'H': 155.16, 'I': 131.17,
	'L': 131.17, 'K': 146.19, 'M': 149.21, 'F': 165.19, 'P': 115.13,
	'S': 105.09, 'T': 119.12, 'W': 204.23, 'Y': 181.19, 'V': 117.15,
}
var hydroMap = map[byte]float64{
	'A': 1.8, 'R': -4.5, 'N': -3.5, 'D': -3.5, 'C': 2.5, 'Q': -3.5, 'E': -3.5, 'G': -0.4,
	'H': -3.2, 'I': 4.5, 'L': 3.8, 'K': -3.9, 'M': 1.9, 'F': 2.8, 'P': -1.6, 'S': -0.8,
	'T': -0.7, 'W': -0.9, 'Y': -1.3, 'V': 4.2,
}

func ComputeSequenceProps(seq string) SeqProps {
	s := strings.ToUpper(strings.TrimSpace(seq))
	var n, pos, neg int
	var mw, hSum float64
	for i := 0; i < len(s); i++ {
		c := s[i]
		if v, ok := mwMap[c]; ok {
			n++
			mw += v
			hSum += hydroMap[c]
			if c == 'K' || c == 'R' {
				pos++
			} else if c == 'D' || c == 'E' {
				neg++
			}
		}
	}
	if n == 0 {
		return SeqProps{}
	}
	mw -= float64(n-1) * 18.015
	pi := 7.0 + float64(pos-neg)/math.Max(10.0, float64(n))*14.0
	return SeqProps{
		Length:        n,
		MolecularWtDa: math.Round(mw*100) / 100,
		TheoreticalPI: math.Round(pi*100) / 100,
		GRAVY:         math.Round((hSum/float64(n))*1000) / 1000,
		PositiveCount: pos,
		NegativeCount: neg,
	}
}

type CA struct {
	ResSeq  int     `json:"resSeq"`
	X, Y, Z float64
}

type ContactSummary struct {
	Residues       int     `json:"residues"`
	Contacts8A     int     `json:"contacts8A"`
	Contacts12A    int     `json:"contacts12A"`
	ContactDensity float64 `json:"contactDensity"`
}

func ComputeContactSummary(atoms []CA) ContactSummary {
	n := len(atoms)
	if n == 0 {
		return ContactSummary{}
	}
	c8, c12 := 0, 0
	for i := 0; i < n; i++ {
		for j := i + 1; j < n; j++ {
			dx, dy, dz := atoms[i].X-atoms[j].X, atoms[i].Y-atoms[j].Y, atoms[i].Z-atoms[j].Z
			d2 := dx*dx + dy*dy + dz*dz
			if d2 <= 64.0 {
				c8++
			}
			if d2 <= 144.0 {
				c12++
			}
		}
	}
	return ContactSummary{
		Residues:       n,
		Contacts8A:     c8,
		Contacts12A:    c12,
		ContactDensity: math.Round((float64(c8)/float64(n))*100) / 100,
	}
}
