package workspace

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Project represents a single-level research workspace owned by an OIDC user (zero multi-tenant hierarchy).
type Project struct {
	ID          string `json:"id"`
	OwnerSub    string `json:"ownerSub"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Visibility  string `json:"visibility"` // "private" | "public"
	CreatedAt   string `json:"createdAt"`
}

type Item struct {
	ID        string `json:"id"`
	ProjectID string `json:"projectId"`
	Kind      string `json:"kind"` // structure | mutation | audit | snapshot
	Title     string `json:"title"`
	Summary   string `json:"summary"`
	Payload   string `json:"payload,omitempty"`
	CreatedBy string `json:"createdBy"`
	CreatedAt string `json:"createdAt"`
}

type stateFile struct {
	Projects map[string]*Project `json:"projects"`
	Items    map[string][]*Item  `json:"items"`
	Active   map[string]string   `json:"activeBySub"`
}

type Store struct {
	mu       sync.RWMutex
	filePath string
	state    stateFile
}

func NewStore(dataDir string) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, err
	}
	s := &Store{
		filePath: filepath.Join(dataDir, "ra3_projects.json"),
		state: stateFile{
			Projects: map[string]*Project{},
			Items:    map[string][]*Item{},
			Active:   map[string]string{},
		},
	}
	if raw, err := os.ReadFile(s.filePath); err == nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, &s.state); err != nil {
			return nil, fmt.Errorf("parse project state %s: %w", s.filePath, err)
		}
	} else if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	if s.state.Projects == nil {
		s.state.Projects = map[string]*Project{}
	}
	if s.state.Items == nil {
		s.state.Items = map[string][]*Item{}
	}
	if s.state.Active == nil {
		s.state.Active = map[string]string{}
	}
	s.seedDefaults()
	return s, s.saveLocked()
}

func (s *Store) seedDefaults() {
	if _, ok := s.state.Projects["proj_zmra3_core"]; !ok {
		now := time.Now().Format(time.RFC3339)
		s.state.Projects["proj_zmra3_core"] = &Project{
			ID:          "proj_zmra3_core",
			OwnerSub:    "local:researcher",
			Name:        "ZmRA3 结构与育种基准库",
			Description: "Q1W5S8 全长结构、5DXL 叠合、DMS 饱和突变与立体化学审计",
			Visibility:  "public",
			CreatedAt:   now,
		}
		s.state.Items["proj_zmra3_core"] = []*Item{
			{
				ID:        "it_seed_audit",
				ProjectID: "proj_zmra3_core",
				Kind:      "audit",
				Title:     "AF-Q1W5S8 立体化学与 HAD 基序审计",
				Summary:   "Ramachandran 三区、肽键几何与 HAD Motif I/III/IV 审计；数值见质控面板及其输入哈希",
				CreatedBy: "local:researcher",
				CreatedAt: now,
			},
			{
				ID:        "it_seed_dms",
				ProjectID: "proj_zmra3_core",
				Kind:      "mutation",
				Title:     "S68D / K351A / D110E / A335T 基准评估",
				Summary:   "N 端 IDR S68D 与 C 端 NLS K351A 解耦优选；A335T 为核心折叠禁区",
				CreatedBy: "local:researcher",
				CreatedAt: now,
			},
		}
	}
}

func (s *Store) saveLocked() error {
	raw, err := json.MarshalIndent(s.state, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.filePath + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.filePath)
}

func (s *Store) ListForUser(sub string) ([]Project, string) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []Project
	for _, p := range s.state.Projects {
		if p.Visibility == "public" || p.OwnerSub == sub {
			out = append(out, *p)
		}
	}
	active := s.state.Active[sub]
	if active == "" {
		active = "proj_zmra3_core"
	}
	return out, active
}

func (s *Store) CreateProject(ownerSub, name, desc, visibility string) (Project, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Project{}, errors.New("project name required")
	}
	if visibility != "public" {
		visibility = "private"
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	id := fmt.Sprintf("proj_%d", time.Now().UnixNano())
	p := &Project{
		ID:          id,
		OwnerSub:    ownerSub,
		Name:        name,
		Description: strings.TrimSpace(desc),
		Visibility:  visibility,
		CreatedAt:   time.Now().Format(time.RFC3339),
	}
	s.state.Projects[id] = p
	s.state.Active[ownerSub] = id
	return *p, s.saveLocked()
}

func (s *Store) SwitchProject(sub, projectID string) (Project, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.state.Projects[projectID]
	if !ok {
		return Project{}, errors.New("project not found")
	}
	if p.Visibility != "public" && p.OwnerSub != sub {
		return Project{}, errors.New("forbidden: private project belongs to another user")
	}
	s.state.Active[sub] = projectID
	return *p, s.saveLocked()
}

func (s *Store) ListItems(sub, projectID string) ([]Item, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	p, ok := s.state.Projects[projectID]
	if !ok {
		return nil, errors.New("project not found")
	}
	if p.Visibility != "public" && p.OwnerSub != sub {
		return nil, errors.New("forbidden")
	}
	var out []Item
	for _, it := range s.state.Items[projectID] {
		out = append(out, *it)
	}
	return out, nil
}

func (s *Store) AddItem(sub, projectID, kind, title, summary, payload string) (Item, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.state.Projects[projectID]
	if !ok {
		return Item{}, errors.New("project not found")
	}
	if p.Visibility != "public" && p.OwnerSub != sub {
		return Item{}, errors.New("forbidden")
	}
	it := &Item{
		ID:        fmt.Sprintf("it_%d", time.Now().UnixNano()),
		ProjectID: projectID,
		Kind:      kind,
		Title:     strings.TrimSpace(title),
		Summary:   strings.TrimSpace(summary),
		Payload:   payload,
		CreatedBy: sub,
		CreatedAt: time.Now().Format(time.RFC3339),
	}
	s.state.Items[projectID] = append([]*Item{it}, s.state.Items[projectID]...)
	return *it, s.saveLocked()
}
