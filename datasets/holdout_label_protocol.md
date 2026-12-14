# ZmRA3 external holdout label protocol v1

Dataset: `datasets/zmra3_holdout_v1.json`  
Reference: UniProt **Q1W5S8**, 361 aa, initiator Met = position 1  
Label date: **2026-12-13**  
Label determiner: **machine-assisted literature curation (Claude); not independently reviewed by a human**

No decision-model scores were generated or consulted for mutation selection or label assignment. All records have `labelsFixedBeforeModelScores=true` and `modelScoresGeneratedAt=null`.

## 1. What the binary label means

The primary binary endpoint is **molecular fold-and-catalytic-integrity disruption**:

- `disruptive`: expected severe core destabilization, substantial catalytic impairment, or a specifically marked low-confidence moderate catalytic impairment.
- `neutral`: expected preservation of the folded catalytic core, or a provisionally non-severe/uncertain conservative substitution.

This is **not** an organismal phenotype endpoint. In particular, `neutral` does not mean normal branching, yield, nuclear localization, regulation, or fitness. A regulatory-surface, IDR, or NLS edit can be neutral for folding and catalysis while changing moonlighting or developmental functions.

The distinction is required by Claeys et al. (2019): catalytically inactive ZmRA3 D110E complemented the `ra3` branching phenotype, and TPP activity across `tpp4` alleles did not correlate simply with branching. Record-level `organismalEvidence` and `secondaryEndpoints` preserve these caveats where relevant.

## 2. Four-class definitions and counts

| Class | n | Interpretation |
|---|---:|---|
| `Core_Destabilizing` | 7 | Predicted buried hydrophobic-core/packing disruption, usually tier 3. |
| `Catalytic_Uncoupled` | 8 | Motif or active-site-proximal perturbation expected to reduce catalysis while retaining the overall fold, usually tier 2. “Uncoupled” refers to possible developmental complementation, not biochemical neutrality. |
| `Decoupled_Editing_Target` | 7 | IDR, candidate NLS, or regulatory-surface edit expected to preserve the catalytic core while potentially altering regulation, localization, or interactions. |
| `Moderate_or_Neutral` | 8 | Conservative, exposed, or motif-adjacent variant with moderate or uncertain effects; its binary label is assigned individually. |

Binary counts: **19 disruptive / 11 neutral**.  
Severity counts: tier 0 = 2, tier 1 = 9, tier 2 = 12, tier 3 = 7.

Severity tiers describe expected molecular perturbation:

- **0:** negligible expected fold/catalytic perturbation.
- **1:** mild local, regulatory, or uncertain non-severe perturbation.
- **2:** plausible moderate catalytic or pocket perturbation.
- **3:** expected severe hydrophobic-core/folding perturbation.

Severity is ordinal evidence, not a deterministic binary threshold. For example, K278R and D304E are tier-2 `Moderate_or_Neutral` records with `binaryLabel=disruptive`. P141S and P175S are `Decoupled_Editing_Target` records that are also `disruptive`: the TPP4 evidence shows substantial partial activity loss (approximately 35% and 25% of wild type, respectively) plus a developmental phenotype, but not catalytic nullity or a direct ZmRA3 phenotype. The five IDR/NLS `Decoupled_Editing_Target` records remain provisionally neutral for fold/catalytic integrity.

## 3. Evidence hierarchy

1. **Direct ZmRA3 experimental evidence:** used only when the exact variant or a explicitly identified different variant is discussed as context. No holdout record claims an exact direct ZmRA3 assay.
2. **Paralog experimental evidence plus sequence alignment:** S167N, P141S, and P175S correspond to TPP4 `tpp4-2`, `tpp4-4`, and `tpp4-3`, respectively, and the RA3 `AGSHG`, `HFPTA`, and `QGPAA` segments contain the same positions in the Claeys alignment. Activity and phenotypes belong to TPP4, not ZmRA3.
3. **Conserved HAD motif inference:** D108/D110/T112 (Motif I), S146 (Motif II), K278 (Motif III), and D304/D308 (Motif IV). These labels are mechanistic inferences, not direct mutant assays.
4. **Structure inference:** AlphaFold DB `AF-Q1W5S8-F1-v6` burial, predicted surface exposure, and proximity to catalytic regions. These are predictions, not measured stabilities or experimental ZmRA3 structures. RCSB **5DXL** was used as a homologous TPP structural reference, not as a ZmRA3 structure.
5. **Sequence/regulatory inference:** the N-terminal IDR and C-terminal `RKLANKK` basic cluster. Claeys et al. showed RA3 nuclear/cytoplasmic speckles but did not experimentally validate this particular NLS. Likewise, an S-P sequence match is not evidence that S68 is phosphorylated in planta.

`caseType` values are used as follows:

- `literature_supported`: exact paralog allele with experimental literature and an alignment argument.
- `motif_inferred`: catalytic, structural-core, IDR, or NLS inference without direct ZmRA3 variant evidence.
- `conflict_or_neutral`: a conservative or uncertain variant that tests an overly simple rule.
- `conservative_control`: charge- or chemistry-preserving surface/buried control.

## 4. Explicit conflicts and uncertainty

Six records carry a `conflict` object:

- `P141S`, `P175S`: conserved Pro residues in the plant TPP alignment, but the corresponding TPP4 substitutions retained approximately 35% and 25% of wild-type TPP activity, respectively. Conservation therefore does not imply catalytic death, although developmental function was affected in TPP4.
- `T112S`, `S146T`: conserved Motif I/II hydroxyl-bearing residues, but Ser/Thr substitution preserves the hydroxyl and may preserve partial function.
- `G303A`: conserved Motif IV Gly, but Ala adds only a methyl group and may preserve backbone geometry; this contrasts deliberately with dev `G303V`.
- `I204L`: predicted buried hydrophobic residue, but Leu preserves hydrophobic beta branching and contrasts with `I204D`; burial alone does not imply disruption for every substitution.

These are retained rather than relabeled to fit a conservation-only heuristic. Low-confidence records are also retained. For evaluation, report:

1. metrics on all 30 records; and
2. a predeclared sensitivity analysis excluding records with `labelConfidence=low` or `labelStatus` containing `uncertain`, `speculative`, or `inferred-control`.

The higher-confidence subset is small and should not replace the primary all-record result. Holdout labels must not be iteratively revised after inspecting model scores; any post-score revision requires a new dataset version.

## 5. Leakage control

Development sets inspected:

- `datasets/zmra3_mutation_benchmark_v9.json` (22 records)
- `datasets/zmra3_mutation_benchmark_v11.json` (30 records)

There are **zero exact mutation-string overlaps** with either development set. The holdout contains 26 distinct positions:

- **18 positions** absent from both development sets.
- **8 positions** shared with development sets but carrying novel substitutions: 68, 108, 110, 112, 146, 278, 303, 304.

Position-level leakage remains possible, especially for allelic series at D108, D110, T112, S146, K278, D304, and G303. `leakageControl` in the JSON lists all mutations and positions so this can be assessed separately from exact mutation overlap.

## 6. Numbering caveat for Klein et al. ra3-rzl4

Klein et al. (2022) report `ra3-rzl4` as **Ala337Thr** in their author numbering. In Q1W5S8, residue 337 is Tyr, while the conserved `TAASY` segment contains Ala334 and Ala335. The transcript/isoform offset was not fully resolved during this curation. Therefore this holdout does **not** reuse `A335T` and does not assert an exact conversion between Ala337 and a Q1W5S8 position. The mapping of the published allele to Q1W5S8 should be checked against the specific RA3 isoform before using it as a direct benchmark label.

## 7. Citations

Every record-level `provenance` object contains both a DOI and PMID for its primary citation.

- Claeys H, Vi SL, Xu X, et al. 2019. Control of meristem determinacy by trehalose 6-phosphate phosphatases is uncoupled from enzymatic activity. *Nature Plants* 5:352–357. **DOI:** 10.1038/s41477-019-0394-z. **PMID:** 30936436. **PMCID:** PMC7444751. Supplementary Fig. 1 supplies the TPP4 allele positions and alignment.
- Klein H, Gallagher J, Demesa-Arevalo E, et al. 2022. Recruitment of an ancient branching program to suppress carpel development in maize flowers. *PNAS* 119:e2115871119. **DOI:** 10.1073/pnas.2115871119. **PMID:** 34996873. **PMCID:** PMC8764674.
- Miao Y, Tenor JL, Toffaletti DL, et al. 2016. Structures of trehalose-6-phosphate phosphatase from pathogenic fungi reveal the mechanisms of substrate recognition and catalysis. *PNAS* 113:7148–7153. **DOI:** 10.1073/pnas.1601774113. **PMID:** 27307435. **PMCID:** PMC4932955. **PDB:** 5DXL.
- Burroughs AM, Allen KN, Dunaway-Mariano D, Aravind L. 2006. Evolutionary genomics of the HAD superfamily: understanding the structural adaptations and catalytic diversity in a superfamily of phosphoesterases and allied enzymes. *Journal of Molecular Biology* 361:1003–1034. **DOI:** 10.1016/j.jmb.2006.06.049. **PMID:** 16889794.
- Satoh-Nagasawa N, Nagasawa N, Malcomber S, Sakai H, Jackson D. 2006. A trehalose metabolic enzyme controls inflorescence architecture in maize. *Nature* 441:227–230. **DOI:** 10.1038/nature04725. **PMID:** 16688177.
- Ubersax JA, Ferrell JE Jr. 2007. Mechanisms of specificity in protein phosphorylation. *Nature Reviews Molecular Cell Biology* 8:530–541. **DOI:** 10.1038/nrm2203. **PMID:** 17585314.
- Jumper J, Evans R, Pritzel A, et al. 2021. Highly accurate protein structure prediction with AlphaFold. *Nature* 596:583–589. **DOI:** 10.1038/s41586-021-03819-2. **PMID:** 34265844. **PMCID:** PMC8371605.
- Varadi M, Anyango S, Deshpande M, et al. 2022. AlphaFold Protein Structure Database: massively expanding the structural coverage of protein-sequence space with high-accuracy models. *Nucleic Acids Research* 50:D439–D444. **DOI:** 10.1093/nar/gkab1061. **PMID:** 34791371.

Database accessions used for sequence/structure verification: UniProt **Q1W5S8**; AlphaFold DB **AF-Q1W5S8-F1-v6**; RCSB **5DXL**.
