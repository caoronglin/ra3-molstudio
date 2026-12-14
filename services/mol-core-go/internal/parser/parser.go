package parser

import (
	"bufio"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
)

// Atom 表示解析后的单个原子记录
type Atom struct {
	Serial   int     `json:"serial"`
	Name     string  `json:"name"`
	ResName  string  `json:"resName"`
	ChainID  string  `json:"chainId"`
	ResSeq   int     `json:"resSeq"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	Z        float64 `json:"z"`
	BFactor  float64 `json:"bfactor"` // AlphaFold 模型中为 pLDDT (0-100)
	Element  string  `json:"element"`
	IsHetAtm bool    `json:"isHetAtm"`
}

// Structure 表示面向前端 GPU 渲染的紧凑结构对象（含 SoA 坐标数组）
type Structure struct {
	ID           string     `json:"id"`
	Format       string     `json:"format"`
	AtomCount    int        `json:"atomCount"`
	ResidueCount int        `json:"residueCount"`
	LigandCount  int        `json:"ligandCount"`
	MeanPLDDT    float64    `json:"meanPlddt"`
	Center       [3]float64 `json:"center"`
	Radius       float64    `json:"radius"`
	Atoms        []Atom     `json:"atoms"`
	CoordsXYZ    []float32  `json:"coordsXyz"`
	BFactors     []float32  `json:"bfactors"`
}

// ParseAuto 根据内容特征自动分派 PDB / PDBQT 或 mmCIF 解析器
func ParseAuto(id string, r io.Reader) (*Structure, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	text := string(data)
	if strings.Contains(text, "_atom_site.") {
		return ParseMMCIF(id, strings.NewReader(text))
	}
	return ParsePDB(id, strings.NewReader(text))
}

// ParsePDB 解析标准 PDB 与 AutoDock PDBQT 文件
func ParsePDB(id string, r io.Reader) (*Structure, error) {
	sc := bufio.NewScanner(r)
	buf := make([]byte, 0, 64*1024)
	sc.Buffer(buf, 4*1024*1024)

	var atoms []Atom
	for sc.Scan() {
		line := sc.Text()
		if len(line) < 54 {
			continue
		}
		rec := strings.TrimSpace(line[0:6])
		if rec != "ATOM" && rec != "HETATM" {
			continue
		}
		serial, _ := strconv.Atoi(strings.TrimSpace(line[6:11]))
		name := strings.TrimSpace(line[12:16])
		resName := strings.TrimSpace(line[17:20])
		chain := strings.TrimSpace(line[21:22])
		if chain == "" {
			chain = "A"
		}
		resSeq, _ := strconv.Atoi(strings.TrimSpace(line[22:26]))
		x, errX := strconv.ParseFloat(strings.TrimSpace(line[30:38]), 64)
		y, errY := strconv.ParseFloat(strings.TrimSpace(line[38:46]), 64)
		z, errZ := strconv.ParseFloat(strings.TrimSpace(line[46:54]), 64)
		if errX != nil || errY != nil || errZ != nil {
			continue
		}
		bf := 0.0
		if len(line) >= 66 {
			bf, _ = strconv.ParseFloat(strings.TrimSpace(line[60:66]), 64)
		}
		elem := ""
		if len(line) >= 78 {
			elem = strings.TrimSpace(line[76:78])
		}
		if elem == "" && len(name) > 0 {
			elem = strings.TrimLeft(name, "0123456789")
			if len(elem) > 1 {
				elem = elem[:1]
			}
		}
		atoms = append(atoms, Atom{
			Serial:   serial,
			Name:     name,
			ResName:  resName,
			ChainID:  chain,
			ResSeq:   resSeq,
			X:        x,
			Y:        y,
			Z:        z,
			BFactor:  bf,
			Element:  strings.ToUpper(elem),
			IsHetAtm: rec == "HETATM",
		})
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if len(atoms) == 0 {
		return nil, fmt.Errorf("no valid ATOM/HETATM records found in PDB input")
	}
	return buildStructure(id, "PDB", atoms), nil
}

// ParseMMCIF 解析标准 mmCIF (_atom_site 循环)
func ParseMMCIF(id string, r io.Reader) (*Structure, error) {
	sc := bufio.NewScanner(r)
	buf := make([]byte, 0, 64*1024)
	sc.Buffer(buf, 4*1024*1024)

	colIdx := make(map[string]int)
	inAtomLoop := false
	colCount := 0
	var atoms []Atom

	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			if inAtomLoop && len(atoms) > 0 {
				inAtomLoop = false
			}
			continue
		}
		if line == "loop_" {
			inAtomLoop = false
			colIdx = make(map[string]int)
			colCount = 0
			continue
		}
		if strings.HasPrefix(line, "_atom_site.") {
			inAtomLoop = true
			colIdx[line] = colCount
			colCount++
			continue
		}
		if inAtomLoop {
			if strings.HasPrefix(line, "_") {
				inAtomLoop = false
				continue
			}
			fields := strings.Fields(line)
			if len(fields) < colCount {
				continue
			}
			get := func(k string) string {
				if idx, ok := colIdx[k]; ok && idx < len(fields) {
					return fields[idx]
				}
				return ""
			}
			group := get("_atom_site.group_PDB")
			if group != "ATOM" && group != "HETATM" {
				continue
			}
			serial, _ := strconv.Atoi(get("_atom_site.id"))
			x, errX := strconv.ParseFloat(get("_atom_site.Cartn_x"), 64)
			y, errY := strconv.ParseFloat(get("_atom_site.Cartn_y"), 64)
			z, errZ := strconv.ParseFloat(get("_atom_site.Cartn_z"), 64)
			if errX != nil || errY != nil || errZ != nil {
				continue
			}
			bf, _ := strconv.ParseFloat(get("_atom_site.B_iso_or_equiv"), 64)
			resSeq, _ := strconv.Atoi(get("_atom_site.auth_seq_id"))
			if resSeq == 0 {
				resSeq, _ = strconv.Atoi(get("_atom_site.label_seq_id"))
			}
			chain := get("_atom_site.auth_asym_id")
			if chain == "" {
				chain = get("_atom_site.label_asym_id")
			}
			if chain == "" {
				chain = "A"
			}
			atoms = append(atoms, Atom{
				Serial:   serial,
				Name:     get("_atom_site.label_atom_id"),
				ResName:  get("_atom_site.label_comp_id"),
				ChainID:  chain,
				ResSeq:   resSeq,
				X:        x,
				Y:        y,
				Z:        z,
				BFactor:  bf,
				Element:  strings.ToUpper(get("_atom_site.type_symbol")),
				IsHetAtm: group == "HETATM",
			})
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if len(atoms) == 0 {
		return nil, fmt.Errorf("no valid _atom_site records found in mmCIF input")
	}
	return buildStructure(id, "mmCIF", atoms), nil
}

func buildStructure(id, format string, atoms []Atom) *Structure {
	coords := make([]float32, 0, len(atoms)*3)
	bfactors := make([]float32, 0, len(atoms))
	resSet := make(map[string]struct{})
	ligSet := make(map[string]struct{})

	var cx, cy, cz, bfSum float64
	caCount := 0
	for _, a := range atoms {
		coords = append(coords, float32(a.X), float32(a.Y), float32(a.Z))
		bfactors = append(bfactors, float32(a.BFactor))
		cx += a.X
		cy += a.Y
		cz += a.Z
		key := fmt.Sprintf("%s:%d:%s", a.ChainID, a.ResSeq, a.ResName)
		if a.IsHetAtm && a.ResName != "HOH" {
			ligSet[key] = struct{}{}
		} else if !a.IsHetAtm {
			resSet[key] = struct{}{}
			if a.Name == "CA" {
				bfSum += a.BFactor
				caCount++
			}
		}
	}
	n := float64(len(atoms))
	cx, cy, cz = cx/n, cy/n, cz/n
	maxR := 0.0
	for _, a := range atoms {
		d := math.Sqrt((a.X-cx)*(a.X-cx) + (a.Y-cy)*(a.Y-cy) + (a.Z-cz)*(a.Z-cz))
		if d > maxR {
			maxR = d
		}
	}
	meanBF := 0.0
	if caCount > 0 {
		meanBF = math.Round((bfSum/float64(caCount))*100) / 100
	}
	return &Structure{
		ID:           id,
		Format:       format,
		AtomCount:    len(atoms),
		ResidueCount: len(resSet),
		LigandCount:  len(ligSet),
		MeanPLDDT:    meanBF,
		Center:       [3]float64{math.Round(cx*1000) / 1000, math.Round(cy*1000) / 1000, math.Round(cz*1000) / 1000},
		Radius:       math.Round(maxR*1000) / 1000,
		Atoms:        atoms,
		CoordsXYZ:    coords,
		BFactors:     bfactors,
	}
}
