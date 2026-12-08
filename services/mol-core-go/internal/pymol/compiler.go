package pymol

import (
	"fmt"
	"strings"
)

// Action 前端 3D 场景图可执行的标准化指令（兼容 PyMOL & UCSF ChimeraX 双语法）
type Action struct {
	Op        string            `json:"op"`
	Selection string            `json:"selection,omitempty"`
	Params    map[string]string `json:"params,omitempty"`
}

// SceneExportRequest 用于将前端交互状态反编译为桌面端 PyMOL (.pml) 或 UCSF ChimeraX (.cxc) 可复现脚本
type SceneExportRequest struct {
	StructureID string            `json:"structureId"`
	BgColor     string            `json:"bgColor"`
	Lighting    string            `json:"lighting,omitempty"`    // simple | soft | full | flat (ChimeraX)
	Silhouettes bool              `json:"silhouettes,omitempty"` // ChimeraX graphics silhouettes
	ShowCartoon bool              `json:"showCartoon"`
	ShowHBonds  bool              `json:"showHBonds,omitempty"`
	Highlights  map[string]string `json:"highlights"` // selection -> color
	LigandName  string            `json:"ligandName,omitempty"`
}

// Compile 将单行或多行 PyMOL / UCSF ChimeraX 命令编译为统一场景动作流
func Compile(script string) ([]Action, error) {
	var actions []Action
	for idx, raw := range strings.Split(script, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		for _, stmt := range strings.Split(line, ";") {
			stmt = strings.TrimSpace(stmt)
			if stmt == "" {
				continue
			}
			fields := strings.Fields(stmt)
			cmd := strings.ToLower(fields[0])
			switch cmd {
			case "fetch", "open":
				if len(fields) < 2 {
					return nil, fmt.Errorf("line %d: %s requires PDB or UniProt ID", idx+1, cmd)
				}
				id := strings.TrimSuffix(fields[1], ",")
				src := "PDB"
				if strings.Contains(strings.ToLower(stmt), "afdb") || len(id) >= 6 {
					src = "AFDB"
				}
				actions = append(actions, Action{Op: "FETCH", Params: map[string]string{"id": id, "source": src}})
			case "select", "sel":
				if len(fields) < 2 {
					return nil, fmt.Errorf("line %d: %s requires selection expression", idx+1, cmd)
				}
				if cmd == "sel" && len(fields) == 2 {
					actions = append(actions, Action{Op: "SELECT", Selection: fields[1], Params: map[string]string{"name": "sel"}})
					continue
				}
				if len(fields) < 3 {
					return nil, fmt.Errorf("line %d: select requires name and expression", idx+1)
				}
				name := strings.TrimSuffix(fields[1], ",")
				expr := strings.TrimSpace(strings.TrimPrefix(strings.Join(fields[2:], " "), ","))
				actions = append(actions, Action{Op: "SELECT", Selection: expr, Params: map[string]string{"name": name}})
			case "color":
				if len(fields) < 2 {
					return nil, fmt.Errorf("line %d: color requires a color name", idx+1)
				}
				col := strings.TrimSuffix(fields[1], ",")
				sel := "all"
				if len(fields) >= 3 {
					sel = strings.TrimSpace(strings.TrimPrefix(strings.Join(fields[2:], " "), ","))
				}
				actions = append(actions, Action{Op: "SET_COLOR", Selection: sel, Params: map[string]string{"color": col}})
			case "show", "hide":
				if len(fields) < 2 {
					return nil, fmt.Errorf("line %d: %s requires representation", idx+1, cmd)
				}
				rep := strings.TrimSuffix(fields[1], ",")
				sel := "all"
				if len(fields) >= 3 {
					sel = strings.TrimSpace(strings.TrimPrefix(strings.Join(fields[2:], " "), ","))
				}
				op := "SHOW_REP"
				if cmd == "hide" {
					op = "HIDE_REP"
				}
				actions = append(actions, Action{Op: op, Selection: sel, Params: map[string]string{"style": rep}})
			case "align", "matchmaker", "mmaker":
				actions = append(actions, Action{Op: "KABSCH_ALIGN", Selection: strings.Join(fields[1:], " ")})
			case "zoom", "view":
				sel := "all"
				if len(fields) >= 2 {
					sel = strings.Join(fields[1:], " ")
				}
				actions = append(actions, Action{Op: "CAMERA_ZOOM", Selection: sel})
			case "bg_color":
				col := "white"
				if len(fields) >= 2 {
					col = fields[1]
				}
				actions = append(actions, Action{Op: "SET_BG", Params: map[string]string{"color": col}})
			case "lighting":
				preset := "soft"
				if len(fields) >= 2 {
					preset = strings.ToLower(fields[1])
				}
				actions = append(actions, Action{Op: "SET_LIGHTING", Params: map[string]string{"preset": preset}})
			case "graphics":
				if len(fields) >= 3 && strings.ToLower(fields[1]) == "silhouettes" {
					actions = append(actions, Action{Op: "SET_SILHOUETTES", Params: map[string]string{"enabled": strings.ToLower(fields[2])}})
				} else {
					actions = append(actions, Action{Op: "RAW_PASSTHROUGH", Params: map[string]string{"raw": stmt}})
				}
			case "set":
				if len(fields) >= 3 && strings.EqualFold(fields[1], "bgColor") {
					actions = append(actions, Action{Op: "SET_BG", Params: map[string]string{"color": fields[2]}})
				} else if len(fields) >= 3 && strings.EqualFold(fields[1], "silhouettes") {
					actions = append(actions, Action{Op: "SET_SILHOUETTES", Params: map[string]string{"enabled": strings.ToLower(fields[2])}})
				} else {
					actions = append(actions, Action{Op: "RAW_PASSTHROUGH", Params: map[string]string{"raw": stmt}})
				}
			case "hbonds":
				actions = append(actions, Action{Op: "TOGGLE_HBONDS", Params: map[string]string{"mode": "polar"}})
			case "ray", "save":
				actions = append(actions, Action{Op: "TRIGGER_RAY_PREVIEW"})
			default:
				actions = append(actions, Action{Op: "RAW_PASSTHROUGH", Params: map[string]string{"raw": stmt}})
			}
		}
	}
	return actions, nil
}

// ExportPML 将前端场景状态导出为桌面端 PyMOL 2.5+ 可直接运行的复现脚本
func ExportPML(req SceneExportRequest) string {
	var b strings.Builder
	bg := req.BgColor
	if bg == "" {
		bg = "white"
	}
	b.WriteString("# Auto-generated by MolStudio v12 (PyMOL 2.5+ Script)\n")
	b.WriteString("reinitialize\n")
	b.WriteString(fmt.Sprintf("bg_color %s\n", bg))
	if req.StructureID != "" {
		b.WriteString(fmt.Sprintf("fetch %s\n", req.StructureID))
	}
	if req.ShowCartoon {
		b.WriteString("hide everything\nshow cartoon, polymer\n")
	}
	for sel, col := range req.Highlights {
		b.WriteString(fmt.Sprintf("color %s, %s\n", col, sel))
		b.WriteString(fmt.Sprintf("show sticks, %s\n", sel))
	}
	if req.LigandName != "" {
		b.WriteString(fmt.Sprintf("select ligand, resn %s\nshow sticks, ligand\ncolor yellow, ligand\n", req.LigandName))
		b.WriteString("distance hbonds, ligand, polymer, mode=2, cutoff=3.5\n")
	}
	b.WriteString("set ray_shadows, 0\nset antialias, 2\nzoom all, 4\n")
	return b.String()
}

// ExportCXC 将前端场景状态导出为 UCSF ChimeraX 1.8+ 可直接运行的 .cxc 复现脚本
func ExportCXC(req SceneExportRequest) string {
	var b strings.Builder
	bg := req.BgColor
	if bg == "" {
		bg = "white"
	}
	lighting := req.Lighting
	if lighting == "" {
		lighting = "soft"
	}
	b.WriteString("# Auto-generated by MolStudio v12 (UCSF ChimeraX .cxc Script)\n")
	b.WriteString(fmt.Sprintf("set bgColor %s\n", bg))
	if req.StructureID != "" {
		b.WriteString(fmt.Sprintf("open %s\n", req.StructureID))
	}
	if req.ShowCartoon {
		b.WriteString("hide atoms\nshow cartoons\n")
	}
	b.WriteString(fmt.Sprintf("lighting %s\n", lighting))
	if req.Silhouettes {
		b.WriteString("graphics silhouettes true width 2.0\n")
	} else {
		b.WriteString("graphics silhouettes false\n")
	}
	for sel, col := range req.Highlights {
		b.WriteString(fmt.Sprintf("color %s %s\n", sel, col))
		b.WriteString(fmt.Sprintf("show %s atoms\n", sel))
	}
	if req.ShowHBonds || req.LigandName != "" {
		b.WriteString("hbonds reveal true color #faad14 dashes 6\n")
	}
	b.WriteString("view\n")
	return b.String()
}
