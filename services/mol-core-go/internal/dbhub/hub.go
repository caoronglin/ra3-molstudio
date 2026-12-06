package dbhub

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type DBEndpoint struct {
	Key         string `json:"key"`
	Name        string `json:"name"`
	Category    string `json:"category"`
	Method      string `json:"method"`
	URLTemplate string `json:"urlTemplate"`
}

// Registry lists all 8 integrated structural biology & bioinformatics databases.
func Registry() []DBEndpoint {
	return []DBEndpoint{
		{Key: "uniprot", Name: "UniProtKB", Category: "Sequence & Annotation", Method: "GET", URLTemplate: "https://rest.uniprot.org/uniprotkb/{id}.json"},
		{Key: "afdb", Name: "AlphaFold DB", Category: "Predicted 3D Structure", Method: "GET", URLTemplate: "https://alphafold.ebi.ac.uk/api/prediction/{id}"},
		{Key: "pdb", Name: "RCSB PDB", Category: "Experimental 3D Structure", Method: "GET", URLTemplate: "https://data.rcsb.org/rest/v1/core/entry/{id}"},
		{Key: "interpro", Name: "InterPro / Pfam", Category: "Domains & Families", Method: "GET", URLTemplate: "https://www.ebi.ac.uk/interpro/api/entry/interpro/protein/uniprot/{id}/"},
		{Key: "string", Name: "STRING v12", Category: "PPI Network", Method: "GET", URLTemplate: "https://string-db.org/api/json/interaction_partners?identifiers={id}&limit=8"},
		{Key: "pubchem", Name: "PubChem", Category: "Ligands & Chemistry", Method: "GET", URLTemplate: "https://pubchem.ncbi.nlm.nih.gov/rest/pug/compound/name/{id}/property/MolecularFormula,MolecularWeight,CanonicalSMILES,XLogP/JSON"},
		{Key: "esmfold", Name: "ESM Atlas / ESMFold", Category: "De Novo Folding", Method: "POST", URLTemplate: "https://api.esmatlas.com/foldSequence/v1/pdb/"},
		{Key: "kegg", Name: "KEGG", Category: "Metabolic Pathways", Method: "GET", URLTemplate: "https://rest.kegg.jp/find/genes/{id}"},
	}
}

// BuildTargetURL resolves the exact upstream REST endpoint for any of the 8 databases.
func BuildTargetURL(dbKey, query string) (method string, targetURL string, err error) {
	k := strings.ToLower(strings.TrimSpace(dbKey))
	q := strings.TrimSpace(query)
	if q == "" {
		return "", "", fmt.Errorf("empty query")
	}
	esc := url.PathEscape(q)
	switch k {
	case "uniprot":
		return http.MethodGet, "https://rest.uniprot.org/uniprotkb/" + strings.ToUpper(esc) + ".json", nil
	case "afdb":
		return http.MethodGet, "https://alphafold.ebi.ac.uk/api/prediction/" + strings.ToUpper(esc), nil
	case "pdb":
		return http.MethodGet, "https://data.rcsb.org/rest/v1/core/entry/" + strings.ToUpper(esc), nil
	case "interpro":
		return http.MethodGet, "https://www.ebi.ac.uk/interpro/api/entry/interpro/protein/uniprot/" + strings.ToUpper(esc) + "/", nil
	case "string":
		return http.MethodGet, "https://string-db.org/api/json/interaction_partners?identifiers=" + url.QueryEscape(q) + "&limit=8", nil
	case "pubchem":
		return http.MethodGet, "https://pubchem.ncbi.nlm.nih.gov/rest/pug/compound/name/" + esc + "/property/MolecularFormula,MolecularWeight,CanonicalSMILES,XLogP/JSON", nil
	case "esmfold":
		return http.MethodPost, "https://api.esmatlas.com/foldSequence/v1/pdb/", nil
	case "kegg":
		return http.MethodGet, "https://rest.kegg.jp/find/genes/" + esc, nil
	default:
		return "", "", fmt.Errorf("unsupported database: %s", dbKey)
	}
}

// QueryUpstream proxies a request to the chosen bioinformatics database with safe timeouts and User-Agent.
func QueryUpstream(dbKey, query string) (int, string, []byte, error) {
	method, target, err := BuildTargetURL(dbKey, query)
	if err != nil {
		return http.StatusBadRequest, "application/json", nil, err
	}
	var body io.Reader
	if method == http.MethodPost {
		body = strings.NewReader(strings.TrimSpace(query))
	}
	req, err := http.NewRequest(method, target, body)
	if err != nil {
		return http.StatusInternalServerError, "application/json", nil, err
	}
	req.Header.Set("User-Agent", "RA3-MolStudio/4.1 (StructuralBiologyWorkbench)")
	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return http.StatusBadGateway, "application/json", nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	if err != nil {
		return http.StatusBadGateway, "application/json", nil, err
	}
	ct := resp.Header.Get("Content-Type")
	if ct == "" {
		ct = "application/json; charset=utf-8"
	}
	return resp.StatusCode, ct, data, nil
}
