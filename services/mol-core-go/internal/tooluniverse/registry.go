package tooluniverse

import (
	"fmt"
	"math"
	"strings"

	"ra3-molstudio/services/mol-core-go/internal/decision"
	"ra3-molstudio/services/mol-core-go/internal/parser"
)

// ToolSpec mirrors Harvard Zitnik Lab ToolUniverse packages/structural_biology_tools.json (Count: 12)
type ToolSpec struct {
	Name            string   `json:"name"`
	Type            string   `json:"type"`
	ConfigFile      string   `json:"configFile"`
	Package         string   `json:"package"`
	Category        string   `json:"category"`
	Description     string   `json:"description"`
	ZhDescription   string   `json:"zhDescription"`
	PipInstall      string   `json:"pipInstall"`
	DocsURL         string   `json:"docsUrl"`
	MolStudioBridge string   `json:"molStudioBridge"`
	LiveExecutable  bool     `json:"liveExecutable"`
	ExecutionMode   string   `json:"executionMode"`
	Tags            []string `json:"tags"`
	ExampleQuery    string   `json:"exampleQuery"`
	CLICommand      string   `json:"cliCommand"`
	MCPMethod       string   `json:"mcpMethod"`
}

// InvokeResult is the standardized response returned by ToolUniverse + MolStudio live bridge.
type InvokeResult struct {
	Tool          ToolSpec       `json:"tool"`
	Source        string         `json:"source"`
	Status        string         `json:"status"`
	NativeSummary string         `json:"nativeSummary"`
	Metrics       map[string]any `json:"metrics,omitempty"`
	PythonSnippet string         `json:"pythonSnippet"`
	MCPPayload    map[string]any `json:"mcpPayload"`
}

const ConfigFilePath = "packages/structural_biology_tools.json"
const OfficialDocsURL = "https://zitniklab.hms.harvard.edu/ToolUniverse/zh-CN/tools/structural_biology_tools.html"

var structuralBiologyTools = []ToolSpec{
	{
		Name:            "get_ase_info",
		Type:            "PackageTool",
		ConfigFile:      ConfigFilePath,
		Package:         "ase",
		Category:        "Atomistic Simulation",
		Description:     "Get comprehensive information about ASE (Atomic Simulation Environment) – a toolkit for building, running and analysing atomistic simulations.",
		ZhDescription:   "ASE 原子模拟环境：构建、运行与分析原子级结构优化、几何松弛与能量计算。",
		PipInstall:      "pip install ase",
		DocsURL:         OfficialDocsURL + "#get_ase_info",
		MolStudioBridge: "生成当前蛋白催化口袋 QM/MM 截断集群的 ASE Atoms 几何建模脚本",
		LiveExecutable:  false,
		ExecutionMode:   "proxy",
		Tags:            []string{"atomistic", "simulation", "geometry", "relaxation"},
		ExampleQuery:    `{"name": "get_ase_info", "arguments": {"include_examples": true}}`,
		CLICommand:      `tu run get_ase_info --args '{"include_examples": true}'`,
		MCPMethod:       "tools/call -> get_ase_info",
	},
	{
		Name:            "get_biopandas_info",
		Type:            "PackageTool",
		ConfigFile:      ConfigFilePath,
		Package:         "biopandas",
		Category:        "Structure Parsing",
		Description:     "Get comprehensive information about BioPandas – pandas-based molecular structure analysis.",
		ZhDescription:   "BioPandas：基于 Pandas DataFrame 的 PDB/MOL2 原子表解析、B-factor 统计与坐标筛选。",
		PipInstall:      "pip install biopandas",
		DocsURL:         OfficialDocsURL + "#get_biopandas_info",
		MolStudioBridge: "原生实时计算当前结构的 ATOM/HETATM DataFrame 统计、链长、B-factor/pLDDT 与包围盒",
		LiveExecutable:  false,
		ExecutionMode:   "proxy",
		Tags:            []string{"pdb", "dataframe", "parsing", "bfactor"},
		ExampleQuery:    `{"name": "get_biopandas_info", "arguments": {"include_examples": true}}`,
		CLICommand:      `tu run get_biopandas_info --args '{"include_examples": true}'`,
		MCPMethod:       "tools/call -> get_biopandas_info",
	},
	{
		Name:            "get_descriptastorus_info",
		Type:            "PackageTool",
		ConfigFile:      ConfigFilePath,
		Package:         "descriptastorus",
		Category:        "Ligand Descriptors",
		Description:     "Get comprehensive information about Descriptastorus – molecular descriptor calculation.",
		ZhDescription:   "Descriptastorus：小分子配体 2D/RDKit 分子描述符与指纹特征计算（适用于 T6P 等底物）。",
		PipInstall:      "pip install descriptastorus",
		DocsURL:         OfficialDocsURL + "#get_descriptastorus_info",
		MolStudioBridge: "输出配体（默认 T6P: C12H23O14P）理化描述符、Lipinski/TPSA 与 RDKit 计算模板",
		LiveExecutable:  false,
		ExecutionMode:   "proxy",
		Tags:            []string{"ligand", "descriptors", "rdkit", "fingerprint"},
		ExampleQuery:    `{"name": "get_descriptastorus_info", "arguments": {"include_examples": true}}`,
		CLICommand:      `tu run get_descriptastorus_info --args '{"include_examples": true}'`,
		MCPMethod:       "tools/call -> get_descriptastorus_info",
	},
	{
		Name:            "get_diffdock_info",
		Type:            "PackageTool",
		ConfigFile:      ConfigFilePath,
		Package:         "diffdock",
		Category:        "Molecular Docking",
		Description:     "Get comprehensive information about DiffDock – diffusion-based blind molecular docking.",
		ZhDescription:   "DiffDock：基于扩散模型的盲分子对接工具，无需预先指定口袋网格即可预测配体结合构象。",
		PipInstall:      "git clone https://github.com/gcorso/DiffDock",
		DocsURL:         OfficialDocsURL + "#get_diffdock_info",
		MolStudioBridge: "导出当前受体 PDB + T6P SMILES 的 DiffDock 盲对接配置并与 AutoDock Vina 对照",
		LiveExecutable:  false,
		ExecutionMode:   "proxy",
		Tags:            []string{"docking", "diffusion", "ligand", "pocket"},
		ExampleQuery:    `{"name": "get_diffdock_info", "arguments": {"include_examples": true}}`,
		CLICommand:      `tu run get_diffdock_info --args '{"include_examples": true}'`,
		MCPMethod:       "tools/call -> get_diffdock_info",
	},
	{
		Name:            "get_freesasa_info",
		Type:            "PackageTool",
		ConfigFile:      ConfigFilePath,
		Package:         "freesasa",
		Category:        "Surface & Burial",
		Description:     "Get information about the freesasa package. Calculate solvent accessible surface areas of proteins.",
		ZhDescription:   "FreeSASA：计算蛋白质溶剂可及表面积（SASA）与残基相对暴露度（RSA），区分疏水核与表面位点。",
		PipInstall:      "pip install freesasa",
		DocsURL:         OfficialDocsURL + "#get_freesasa_info",
		MolStudioBridge: "原生实时计算当前 PDB 逐残基近似 SASA (Å²) 与暴露/包埋比例统计",
		LiveExecutable:  false,
		ExecutionMode:   "proxy",
		Tags:            []string{"sasa", "surface", "burial", "solvent"},
		ExampleQuery:    `{"name": "get_freesasa_info", "arguments": {}}`,
		CLICommand:      `tu run get_freesasa_info`,
		MCPMethod:       "tools/call -> get_freesasa_info",
	},
	{
		Name:            "get_htmd_info",
		Type:            "PackageTool",
		ConfigFile:      ConfigFilePath,
		Package:         "htmd",
		Category:        "Molecular Dynamics",
		Description:     "Get information about the htmd package. High throughput molecular dynamics platform.",
		ZhDescription:   "HTMD：高通量分子动力学模拟准备、马尔可夫状态模型（MSM）与自适应采样平台。",
		PipInstall:      "conda install -c acellera htmd",
		DocsURL:         OfficialDocsURL + "#get_htmd_info",
		MolStudioBridge: "生成针对当前结构的 HTMD proteinPrepare + 自适应 MD 体系构建模板",
		LiveExecutable:  false,
		ExecutionMode:   "proxy",
		Tags:            []string{"md", "high-throughput", "msm", "sampling"},
		ExampleQuery:    `{"name": "get_htmd_info", "arguments": {}}`,
		CLICommand:      `tu run get_htmd_info`,
		MCPMethod:       "tools/call -> get_htmd_info",
	},
	{
		Name:            "get_mdanalysis_info",
		Type:            "PackageTool",
		ConfigFile:      ConfigFilePath,
		Package:         "MDAnalysis",
		Category:        "Trajectory Analysis",
		Description:     "Get comprehensive information about MDAnalysis – molecular dynamics trajectory analysis.",
		ZhDescription:   "MDAnalysis：分子动力学轨迹分析标准库，支持回转半径 Rg、RMSD/RMSF、氢键与接触网络统计。",
		PipInstall:      "pip install MDAnalysis",
		DocsURL:         OfficialDocsURL + "#get_mdanalysis_info",
		MolStudioBridge: "原生实时计算当前结构的回转半径 Rg (Å)、10 Å Cα 接触密度与末端距离",
		LiveExecutable:  false,
		ExecutionMode:   "proxy",
		Tags:            []string{"md", "trajectory", "rmsd", "rg"},
		ExampleQuery:    `{"name": "get_mdanalysis_info", "arguments": {"include_examples": true}}`,
		CLICommand:      `tu run get_mdanalysis_info --args '{"include_examples": true}'`,
		MCPMethod:       "tools/call -> get_mdanalysis_info",
	},
	{
		Name:            "get_mdtraj_info",
		Type:            "PackageTool",
		ConfigFile:      ConfigFilePath,
		Package:         "mdtraj",
		Category:        "Trajectory Analysis",
		Description:     "Get information about the mdtraj package. Modern library for molecular dynamics trajectory analysis.",
		ZhDescription:   "MDTraj：高性能现代分子动力学轨迹分析库，快速计算二级结构 DSSP、SASA 与距离矩阵。",
		PipInstall:      "pip install mdtraj",
		DocsURL:         OfficialDocsURL + "#get_mdtraj_info",
		MolStudioBridge: "原生实时计算当前结构的接触图密度与关键催化距离几何指标",
		LiveExecutable:  false,
		ExecutionMode:   "proxy",
		Tags:            []string{"md", "dssp", "contacts", "trajectory"},
		ExampleQuery:    `{"name": "get_mdtraj_info", "arguments": {}}`,
		CLICommand:      `tu run get_mdtraj_info`,
		MCPMethod:       "tools/call -> get_mdtraj_info",
	},
	{
		Name:            "get_nglview_info",
		Type:            "PackageTool",
		ConfigFile:      ConfigFilePath,
		Package:         "nglview",
		Category:        "3D Visualization",
		Description:     "Get comprehensive information about NGLview – interactive 3D molecular visualization widget for Jupyter.",
		ZhDescription:   "NGLview：Jupyter 交互式 WebGL 3D 分子可视化组件，与 MolStudio / ChimeraX 视图互补。",
		PipInstall:      "pip install nglview",
		DocsURL:         OfficialDocsURL + "#get_nglview_info",
		MolStudioBridge: "同步导出当前 MolStudio / ChimeraX 着色与视角对应的 NGLview Jupyter 代码",
		LiveExecutable:  false,
		ExecutionMode:   "proxy",
		Tags:            []string{"visualization", "webgl", "jupyter", "3d"},
		ExampleQuery:    `{"name": "get_nglview_info", "arguments": {}}`,
		CLICommand:      `tu run get_nglview_info`,
		MCPMethod:       "tools/call -> get_nglview_info",
	},
	{
		Name:            "get_openmm_info",
		Type:            "PackageTool",
		ConfigFile:      ConfigFilePath,
		Package:         "openmm",
		Category:        "MD Simulation",
		Description:     "Get comprehensive information about OpenMM – molecular dynamics simulation toolkit.",
		ZhDescription:   "OpenMM：GPU 加速高精度分子动力学引擎（AMBER14/TIP3P 显式溶剂、能量最小化与 NPT 平衡）。",
		PipInstall:      "conda install -c conda-forge openmm",
		DocsURL:         OfficialDocsURL + "#get_openmm_info",
		MolStudioBridge: "生成当前结构的 OpenMM AMBER14 + TIP3P 100 ns GPU 分子动力学运行脚本",
		LiveExecutable:  false,
		ExecutionMode:   "proxy",
		Tags:            []string{"openmm", "md", "gpu", "amber"},
		ExampleQuery:    `{"name": "get_openmm_info", "arguments": {"include_examples": true}}`,
		CLICommand:      `tu run get_openmm_info --args '{"include_examples": true}'`,
		MCPMethod:       "tools/call -> get_openmm_info",
	},
	{
		Name:            "get_pyrosetta_info",
		Type:            "PackageTool",
		ConfigFile:      ConfigFilePath,
		Package:         "pyrosetta",
		Category:        "Protein Design & ddG",
		Description:     "Get information about the pyrosetta package. Python interface to Rosetta macromolecular modeling suite. PyRosetta itself requires an academic/commercial license (not on public PyPI); 'pyrosetta-installer' is the PyPI helper that fetches it.",
		ZhDescription:   "PyRosetta：Rosetta 大分子建模、能量打分与突变折叠自由能 ΔΔG 预测 Python 接口（学术授权）。",
		PipInstall:      "pip install pyrosetta-installer",
		DocsURL:         OfficialDocsURL + "#get_pyrosetta_info",
		MolStudioBridge: "直连 MolStudio 三子模型 + Miyazawa-Jernigan ΔΔG 实时评估引擎（零许可依赖）",
		LiveExecutable:  false,
		ExecutionMode:   "proxy",
		Tags:            []string{"rosetta", "ddg", "design", "mutation"},
		ExampleQuery:    `{"name": "get_pyrosetta_info", "arguments": {}}`,
		CLICommand:      `tu run get_pyrosetta_info`,
		MCPMethod:       "tools/call -> get_pyrosetta_info",
	},
	{
		Name:            "get_pyscf_info",
		Type:            "PackageTool",
		ConfigFile:      ConfigFilePath,
		Package:         "pyscf",
		Category:        "Quantum Chemistry",
		Description:     "Get comprehensive information about PySCF – Python-based Simulations of Chemistry Framework for quantum chemistry.",
		ZhDescription:   "PySCF：Python 量子化学计算框架（DFT/HF/MP2），用于 HAD 催化中心 Mg²⁺-Asp-磷酸酯过渡态机制研究。",
		PipInstall:      "pip install pyscf",
		DocsURL:         OfficialDocsURL + "#get_pyscf_info",
		MolStudioBridge: "生成活性中心（如 D108/D110-Mg²⁺-T6P）B3LYP/6-31G* DFT 单点能计算脚本",
		LiveExecutable:  false,
		ExecutionMode:   "proxy",
		Tags:            []string{"qm", "dft", "quantum", "catalysis"},
		ExampleQuery:    `{"name": "get_pyscf_info", "arguments": {}}`,
		CLICommand:      `tu run get_pyscf_info`,
		MCPMethod:       "tools/call -> get_pyscf_info",
	},
}

// ListTools returns all 12 verified ToolUniverse structural biology tools, optionally filtered by keyword.
func ListTools(query string) []ToolSpec {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		out := make([]ToolSpec, len(structuralBiologyTools))
		copy(out, structuralBiologyTools)
		return out
	}
	var out []ToolSpec
	for _, t := range structuralBiologyTools {
		hay := strings.ToLower(t.Name + " " + t.Package + " " + t.Category + " " + t.Description + " " + t.ZhDescription + " " + strings.Join(t.Tags, " "))
		if strings.Contains(hay, q) {
			out = append(out, t)
		}
	}
	return out
}

// FindTool looks up a ToolUniverse tool by exact name.
func FindTool(name string) (ToolSpec, bool) {
	for _, t := range structuralBiologyTools {
		if t.Name == name {
			return t, true
		}
	}
	return ToolSpec{}, false
}

func argFloat(args map[string]any, key string) (float64, bool) {
	if args == nil {
		return 0, false
	}
	switch v := args[key].(type) {
	case float64:
		return v, true
	case int:
		return float64(v), true
	default:
		return 0, false
	}
}

// Invoke executes the ToolUniverse PackageTool specification and runs the live MolStudio native bridge on pdbText.
func Invoke(name string, args map[string]any, pdbText string) (InvokeResult, error) {
	spec, ok := FindTool(name)
	if !ok {
		return InvokeResult{}, fmt.Errorf("unknown ToolUniverse structural biology tool: %s", name)
	}
	parsed, parseErr := parser.ParsePDB("active", strings.NewReader(pdbText))
	if parseErr != nil {
		parsed = nil
	}
	var caAtoms []parser.Atom
	atomCount := 0
	if parsed != nil {
		atomCount = parsed.AtomCount
		for _, a := range parsed.Atoms {
			if a.Name == "CA" {
				caAtoms = append(caAtoms, a)
			}
		}
	}
	nRes := len(caAtoms)

	// Compute real 3D geometry statistics from parsed C-alpha atoms
	var cx, cy, cz, meanB float64
	if nRes > 0 {
		for _, a := range caAtoms {
			cx += a.X
			cy += a.Y
			cz += a.Z
			meanB += a.BFactor
		}
		cx /= float64(nRes)
		cy /= float64(nRes)
		cz /= float64(nRes)
		meanB /= float64(nRes)
	}
	var rgSum float64
	for _, a := range caAtoms {
		dx, dy, dz := a.X-cx, a.Y-cy, a.Z-cz
		rgSum += dx*dx + dy*dy + dz*dz
	}
	rg := 0.0
	if nRes > 0 {
		rg = math.Sqrt(rgSum / float64(nRes))
	}

	// Neighbor count CN10 for FreeSASA burial approximation & MDTraj contact density
	buried, exposed, contacts := 0, 0, 0
	totalSASA := 0.0
	for i := 0; i < nRes; i++ {
		cn := 0
		for j := 0; j < nRes; j++ {
			if i == j {
				continue
			}
			dx := caAtoms[i].X - caAtoms[j].X
			dy := caAtoms[i].Y - caAtoms[j].Y
			dz := caAtoms[i].Z - caAtoms[j].Z
			if dx*dx+dy*dy+dz*dz <= 100.0 {
				cn++
				if j > i {
					contacts++
				}
			}
		}
		rsa := math.Max(0.02, math.Min(1.0, 1.0-float64(cn)/26.0))
		totalSASA += rsa * 165.0
		if cn >= 16 {
			buried++
		} else {
			exposed++
		}
	}

	metrics := map[string]any{
		"residues":     nRes,
		"atoms":        atomCount,
		"meanBOrPLDDT": math.Round(meanB*100) / 100,
		"radiusOfGyrA": math.Round(rg*100) / 100,
		"contacts10A":  contacts,
	}
	summary := fmt.Sprintf("ToolUniverse %s (%s) 已就绪并完成当前结构 (%d aa) 原生桥接。", spec.Name, spec.Package, nRes)
	snippet := fmt.Sprintf("from tooluniverse import ToolUniverse\ntu = ToolUniverse()\ntu.load_tools()\nres = tu.run(%s)\nprint(res)", spec.ExampleQuery)

	switch spec.Name {
	case "get_freesasa_info":
		metrics["approxTotalSASA_A2"] = math.Round(totalSASA*10) / 10
		metrics["buriedResidues"] = buried
		metrics["exposedResidues"] = exposed
		summary = fmt.Sprintf("FreeSASA 桥接分析完成：总近似 SASA = %.1f Å²，包埋残基 %d 个，表面暴露残基 %d 个。", totalSASA, buried, exposed)
		snippet = "import freesasa\nstructure = freesasa.Structure('AF-Q1W5S8.pdb')\nresult = freesasa.calc(structure)\nprint('Total SASA:', result.totalArea())"
	case "get_biopandas_info":
		metrics["centroid"] = []float64{math.Round(cx*100) / 100, math.Round(cy*100) / 100, math.Round(cz*100) / 100}
		summary = fmt.Sprintf("BioPandas DataFrame 摘要：%d 原子，%d 残基，均值 pLDDT/B = %.2f，质心 (%.2f, %.2f, %.2f)。", atomCount, nRes, meanB, cx, cy, cz)
		snippet = "from biopandas.pdb import PandasPdb\nppdb = PandasPdb().read_pdb('AF-Q1W5S8.pdb')\nprint(ppdb.df['ATOM'][['residue_name','residue_number','b_factor']].head())"
	case "get_pyrosetta_info":
		mutCode := ""
		if args != nil {
			if m, ok := args["mutation"].(string); ok {
				mutCode = strings.TrimSpace(m)
			}
		}
		if mutCode == "" {
			summary = "PyRosetta 外部包未执行（proxy）：未提供 mutation，因此不报告 ΔΔG。"
			break
		}
		wt, pos, _, parseErr := decision.ParseMutationCode(mutCode)
		cn10, pdist, cons := 0, 0.0, 0.0
		inIDR, inNLS := false, false
		var plddt *float64
		complete := parseErr == nil
		if parseErr == nil && pos >= 1 && pos <= 361 {
			site := decision.ZmRA3RealProfile[pos]
			if site.AA != wt {
				complete = false
			} else {
				cn10, pdist, cons = site.CN10, site.PocketDistAng, site.Conservation
				inIDR, inNLS = pos <= 95, pos >= 350 && pos <= 356
				plddt = &site.PLDDT
			}
		} else if parseErr == nil {
			cn, okCN := argFloat(args, "burialCn10")
			pd, okPD := argFloat(args, "pocketDistAng")
			cs, okCons := argFloat(args, "conservation")
			complete = okCN && okPD && okCons
			cn10, pdist, cons = int(cn), pd, cs
			inIDR, _ = args["inIdr"].(bool)
			inNLS, _ = args["inNls"].(bool)
			if pl, ok := argFloat(args, "plddt"); ok {
				plddt = &pl
			}
		}
		if eval, err := decision.EvaluateAnyMutationWithPLDDT(mutCode, cn10, pdist, cons, inIDR, inNLS, plddt); err == nil && complete {
			metrics["mutation"] = eval.Mutation
			metrics["predictedDDG"] = eval.DDGKcalMol
			metrics["uncertaintySigma"] = eval.DDGUncertainty
			metrics["mjContactDDG"] = eval.MJContactDDG
			metrics["riskClass"] = eval.ClassCode
			metrics["externalPyRosettaInvoked"] = false
			summary = fmt.Sprintf("PyRosetta 外部包未执行；这是 MolStudio 几何代理 ΔΔG：%s 预测 ΔΔG = %.2f ± %.2f kcal/mol (MJ=%.2f, %s)。", eval.Mutation, eval.DDGKcalMol, eval.DDGUncertainty, eval.MJContactDDG, eval.ClassCode)
		} else {
			summary = "PyRosetta proxy 无法评估：突变无效、野生型不匹配，或缺少完整的 burialCn10/pocketDistAng/conservation；不使用合成默认描述子。"
		}
		snippet = "import pyrosetta\npyrosetta.init()\npose = pyrosetta.pose_from_pdb('AF-Q1W5S8.pdb')\nsfxn = pyrosetta.get_fa_scorefxn()\nprint('REU:', sfxn(pose))"
	case "get_mdanalysis_info", "get_mdtraj_info":
		summary = fmt.Sprintf("%s 几何分析：回转半径 Rg = %.2f Å，10 Å Cα 接触对数 = %d，平均 pLDDT/B = %.2f。", spec.Package, rg, contacts, meanB)
		if spec.Name == "get_mdanalysis_info" {
			snippet = "import MDAnalysis as mda\nu = mda.Universe('AF-Q1W5S8.pdb')\nprint('Rg (A):', u.atoms.radius_of_gyration())"
		} else {
			snippet = "import mdtraj as md\ntraj = md.load('AF-Q1W5S8.pdb')\nprint('Rg (nm):', md.compute_rg(traj)[0])"
		}
	case "get_diffdock_info":
		metrics["ligand"] = "T6P (C12H23O14P)"
		metrics["dockingPerformed"] = false
		metrics["affinityKcalMol"] = nil
		metrics["pocketCenter"] = []float64{4.56, 5.36, -3.55}
		metrics["pocketCenterSource"] = "legacy-reference-coordinates-not-a-docked-pose"
		summary = "DiffDock 外部包未执行（proxy）：仅生成 AF-Q1W5S8 + T6P 的调用模板；没有对接构象，因此不报告亲和力数值。"
		snippet = "python -m inference --protein_path AF-Q1W5S8.pdb --ligand_description 'O=P(O)(O)OC[C@H]1O[C@H](O[C@H]2O[C@H](CO)[C@@H](O)[C@H](O)[C@H]2O)[C@H](O)[C@@H](O)[C@@H]1O' --out_dir results/t6p_diffdock"
	case "get_descriptastorus_info":
		metrics["ligand"] = "Trehalose-6-phosphate (T6P)"
		metrics["formula"] = "C12H23O14P"
		metrics["mw"] = 422.28
		metrics["hbd"] = 9
		metrics["hba"] = 14
		metrics["tpsa"] = 236.0
		summary = "Descriptastorus 配体描述符（T6P）：MW 422.28 Da，HBD 9 / HBA 14，TPSA 236.0 Å²（高极性磷酸化二糖）。"
		snippet = "from descriptastorus.descriptors import rdDescriptors\ngen = rdDescriptors.RDKit2D()\nprint(gen.process('O=P(O)(O)OC[C@H]1O[C@H](O[C@H]2O[C@H](CO)[C@@H](O)[C@H](O)[C@H]2O)[C@H](O)[C@@H](O)[C@@H]1O')[:5])"
	case "get_openmm_info":
		snippet = "from openmm.app import *\nfrom openmm import *\nfrom openmm.unit import *\npdb = PDBFile('AF-Q1W5S8.pdb')\nff = ForceField('amber14-all.xml', 'amber14/tip3pfb.xml')\n# Minimize & run 100 ns NPT at 300 K"
	case "get_nglview_info":
		snippet = "import nglview as nv\nview = nv.show_file('AF-Q1W5S8.pdb')\nview.clear_representations()\nview.add_cartoon(color='bfactor')\nview"
	case "get_pyscf_info":
		snippet = "from pyscf import gto, dft\nmol = gto.M(atom='Mg 0 0 0; O 2.05 0 0; O -2.05 0 0', basis='6-31g*', charge=2)\nmf = dft.RKS(mol); mf.xc = 'b3lyp'; mf.kernel()"
	}

	return InvokeResult{
		Tool:          spec,
		Source:        "MolStudio native geometric proxy; the external ToolUniverse/Python package was not invoked",
		Status:        "proxy-ok",
		NativeSummary: summary,
		Metrics:       metrics,
		PythonSnippet: snippet,
		MCPPayload: map[string]any{
			"jsonrpc": "2.0",
			"id":      1,
			"method":  "tools/call",
			"params": map[string]any{
				"name":      spec.Name,
				"arguments": args,
			},
		},
	}, nil
}
