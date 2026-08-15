// Package paper picks the infill paper for a volume.
//
// The infill paper has to be a little lighter and a little thinner than the leaf
// it patches, and it has to be the same fibre. Among the papers that fit, the
// desk takes the closest one; when nothing fits it says so rather than guessing.
package paper

import (
	"sort"

	"guji/internal/errs"
	"guji/internal/model"
)

// LeafOf is the leaf the desk measures a volume against.
type LeafOf struct {
	// Fibre is what the leaf is made of.
	Fibre string `json:"fibre"`
	// Grams is the weight of one leaf.
	Grams int `json:"grams"`
	// Thickness is the thickness in hundredths of a millimetre.
	Thickness int `json:"thickness"`
}

// Leaf returns the leaf the desk measures a volume against.
//
// 演示环境里没有真的测厚仪，所以按册页数与破损等级折算出一张叶子的克重与厚度。
func Leaf(volume model.Volume) LeafOf {
	fibre := "竹"
	switch volume.Dynasty {
	case "宋", "元":
		fibre = "麻"
	case "明":
		fibre = "皮"
	}
	grams := 12
	thickness := 8
	switch volume.Grade {
	case model.GradeMedium:
		grams, thickness = 14, 9
	case model.GradeHeavy:
		grams, thickness = 16, 11
	}
	return LeafOf{Fibre: fibre, Grams: grams, Thickness: thickness}
}

// Fits reports whether one paper may patch one leaf.
func Fits(paper model.Paper, leaf LeafOf) bool {
	if paper.Fibre != leaf.Fibre {
		return false
	}
	if paper.GramsPerSheet > leaf.Grams {
		return false
	}
	return paper.Thickness <= leaf.Thickness
}

// Gap returns how far one paper is from the leaf it would patch; a smaller gap
// is a better match.
func Gap(paper model.Paper, leaf LeafOf) int {
	return (leaf.Grams - paper.GramsPerSheet) + (leaf.Thickness - paper.Thickness)
}

// Match is one paper that could patch a leaf.
type Match struct {
	PaperCode string `json:"paper_code"`
	Name      string `json:"name"`
	Fibre     string `json:"fibre"`
	Grams     int    `json:"grams_per_sheet"`
	Thickness int    `json:"thickness"`
	// Sheets is how many sheets are on the shelf.
	Sheets int `json:"sheets"`
	// Gap is how far this paper is from the leaf.
	Gap int `json:"gap"`
}

// Candidates returns every paper that could patch a leaf, the closest first.
//
// The answer is always a list, even when nothing fits: an empty list of matches
// is a real answer the desk wants to see, and it has to render as an empty list
// rather than as nothing at all.
func Candidates(papers []model.Paper, leaf LeafOf) []Match {
	out := make([]Match, 0, len(papers))
	for _, paper := range papers {
		if !Fits(paper, leaf) {
			continue
		}
		out = append(out, Match{
			PaperCode: paper.Code,
			Name:      paper.Name,
			Fibre:     paper.Fibre,
			Grams:     paper.GramsPerSheet,
			Thickness: paper.Thickness,
			Sheets:    paper.Sheets,
			Gap:       Gap(paper, leaf),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Gap != out[j].Gap {
			return out[i].Gap < out[j].Gap
		}
		return out[i].PaperCode < out[j].PaperCode
	})
	return out
}

// Pick takes the closest paper that fits a leaf and has enough sheets.
func Pick(papers []model.Paper, leaf LeafOf, sheets int) (Match, error) {
	candidates := Candidates(papers, leaf)
	if len(candidates) == 0 {
		return Match{}, errs.New(errs.CodePaperMismatch,
			"no paper of fibre %s is light enough for a leaf of %d grams", leaf.Fibre, leaf.Grams)
	}
	for _, candidate := range candidates {
		if candidate.Sheets >= sheets {
			return candidate, nil
		}
	}
	return Match{}, errs.New(errs.CodePaperShort,
		"no paper of fibre %s has %d sheet(s) on the shelf", leaf.Fibre, sheets)
}
