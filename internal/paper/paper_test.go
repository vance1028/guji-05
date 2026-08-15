package paper_test

import (
	"errors"
	"testing"

	"guji/internal/errs"
	"guji/internal/model"
	"guji/internal/paper"
	"guji/internal/seed"
)

func TestLeafFollowsTheDynastyAndGrade(t *testing.T) {
	cases := []struct {
		dynasty   string
		grade     model.Grade
		fibre     string
		grams     int
		thickness int
	}{
		{"宋", model.GradeMedium, "麻", 14, 9},
		{"元", model.GradeLight, "麻", 12, 8},
		{"明", model.GradeHeavy, "皮", 16, 11},
		{"明", model.GradeLight, "皮", 12, 8},
		{"清", model.GradeMedium, "竹", 14, 9},
		{"唐", model.GradeHeavy, "竹", 16, 11},
	}
	for _, tc := range cases {
		t.Run(tc.dynasty+"-"+string(tc.grade), func(t *testing.T) {
			leaf := paper.Leaf(model.Volume{Dynasty: tc.dynasty, Grade: tc.grade})
			if leaf.Fibre != tc.fibre {
				t.Errorf("Fibre = %q, want %q", leaf.Fibre, tc.fibre)
			}
			if leaf.Grams != tc.grams {
				t.Errorf("Grams = %d, want %d", leaf.Grams, tc.grams)
			}
			if leaf.Thickness != tc.thickness {
				t.Errorf("Thickness = %d, want %d", leaf.Thickness, tc.thickness)
			}
		})
	}
}

func TestFits(t *testing.T) {
	leaf := paper.LeafOf{Fibre: "麻", Grams: 14, Thickness: 9}
	cases := []struct {
		name  string
		paper model.Paper
		want  bool
	}{
		{"lighter and thinner", model.Paper{Fibre: "麻", GramsPerSheet: 9, Thickness: 6}, true},
		{"exactly the same", model.Paper{Fibre: "麻", GramsPerSheet: 14, Thickness: 9}, true},
		{"one gram heavier", model.Paper{Fibre: "麻", GramsPerSheet: 15, Thickness: 9}, false},
		{"one step thicker", model.Paper{Fibre: "麻", GramsPerSheet: 14, Thickness: 10}, false},
		{"wrong fibre", model.Paper{Fibre: "皮", GramsPerSheet: 9, Thickness: 6}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := paper.Fits(tc.paper, leaf); got != tc.want {
				t.Fatalf("Fits = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestGap(t *testing.T) {
	leaf := paper.LeafOf{Fibre: "麻", Grams: 14, Thickness: 9}
	cases := []struct {
		paper model.Paper
		want  int
	}{
		{model.Paper{GramsPerSheet: 14, Thickness: 9}, 0},
		{model.Paper{GramsPerSheet: 12, Thickness: 8}, 3},
		{model.Paper{GramsPerSheet: 9, Thickness: 6}, 8},
	}
	for _, tc := range cases {
		if got := paper.Gap(tc.paper, leaf); got != tc.want {
			t.Errorf("Gap(%dg %d) = %d, want %d",
				tc.paper.GramsPerSheet, tc.paper.Thickness, got, tc.want)
		}
	}
}

func TestCandidatesAreOrderedByGap(t *testing.T) {
	leaf := paper.LeafOf{Fibre: "麻", Grams: 16, Thickness: 11}
	matches := paper.Candidates(seed.Papers(), leaf)
	want := []string{"P-MA-16", "P-MA-12", "P-MA-08"}
	if len(matches) != len(want) {
		t.Fatalf("Candidates returned %d match(es), want %d: %+v", len(matches), len(want), matches)
	}
	for i := range want {
		if matches[i].PaperCode != want[i] {
			t.Errorf("match %d = %q, want %q", i, matches[i].PaperCode, want[i])
		}
	}
	for i := 1; i < len(matches); i++ {
		if matches[i-1].Gap > matches[i].Gap {
			t.Fatalf("the matches are not ordered: %+v", matches)
		}
	}
}

func TestCandidatesOnlyOfferTheRightFibre(t *testing.T) {
	leaf := paper.LeafOf{Fibre: "皮", Grams: 14, Thickness: 9}
	for _, match := range paper.Candidates(seed.Papers(), leaf) {
		if match.Fibre != "皮" {
			t.Errorf("Candidates offered %s, which is %s", match.PaperCode, match.Fibre)
		}
	}
}

func TestCandidatesOfALeafNothingFits(t *testing.T) {
	// A very thin, very light leaf is beyond every paper on the shelf.
	leaf := paper.LeafOf{Fibre: "麻", Grams: 4, Thickness: 2}
	matches := paper.Candidates(seed.Papers(), leaf)
	if len(matches) != 0 {
		t.Fatalf("Candidates offered %d match(es) for a leaf nothing fits: %+v", len(matches), matches)
	}
	if matches == nil {
		t.Error("Candidates returned nil, want an empty list")
	}
}

func TestCandidatesOfAnUnknownFibre(t *testing.T) {
	matches := paper.Candidates(seed.Papers(), paper.LeafOf{Fibre: "绢", Grams: 20, Thickness: 15})
	if len(matches) != 0 {
		t.Fatalf("Candidates offered %+v", matches)
	}
}

func TestCandidatesOfAnEmptyShelf(t *testing.T) {
	matches := paper.Candidates(nil, paper.LeafOf{Fibre: "麻", Grams: 14, Thickness: 9})
	if len(matches) != 0 || matches == nil {
		t.Fatalf("Candidates = %+v", matches)
	}
}

func TestPickTakesTheClosestThatHasEnough(t *testing.T) {
	leaf := paper.LeafOf{Fibre: "麻", Grams: 16, Thickness: 11}
	match, err := paper.Pick(seed.Papers(), leaf, 100)
	if err != nil {
		t.Fatalf("Pick returned %v", err)
	}
	if match.PaperCode != "P-MA-16" {
		t.Fatalf("Pick took %q, want the closest P-MA-16", match.PaperCode)
	}

	// P-MA-16 only has 120 sheets, so a bigger job falls through to the next
	// closest paper that has enough.
	match, err = paper.Pick(seed.Papers(), leaf, 200)
	if err != nil {
		t.Fatalf("Pick returned %v", err)
	}
	if match.PaperCode != "P-MA-12" {
		t.Fatalf("Pick took %q, want P-MA-12", match.PaperCode)
	}
}

func TestPickRefusals(t *testing.T) {
	tooThin := paper.LeafOf{Fibre: "麻", Grams: 4, Thickness: 2}
	if _, err := paper.Pick(seed.Papers(), tooThin, 1); !errors.Is(err, errs.PaperMismatch) {
		t.Errorf("Pick of a leaf nothing fits returned %v", err)
	}

	bamboo := paper.LeafOf{Fibre: "竹", Grams: 16, Thickness: 11}
	// The bamboo shelves hold 220 and 16 sheets, so a job of 500 finds nothing.
	if _, err := paper.Pick(seed.Papers(), bamboo, 500); !errors.Is(err, errs.PaperShort) {
		t.Errorf("Pick of a job bigger than the shelf returned %v", err)
	}
}

func TestPickOfTheSeededVolumes(t *testing.T) {
	cases := map[string]string{
		"V-0001": "P-MA-12",
		"V-0002": "P-MA-12",
		"V-0003": "P-PI-14",
		"V-0005": "P-ZH-11",
	}
	byID := map[string]model.Volume{}
	for _, volume := range seed.Volumes() {
		byID[volume.ID] = volume
	}
	for id, want := range cases {
		volume, ok := byID[id]
		if !ok {
			t.Fatalf("the data set holds no %s", id)
		}
		leaf := paper.Leaf(volume)
		match, err := paper.Pick(seed.Papers(), leaf, 1)
		if err != nil {
			t.Errorf("Pick for %s returned %v", id, err)
			continue
		}
		if match.PaperCode != want {
			t.Errorf("Pick for %s took %q, want %q", id, match.PaperCode, want)
		}
	}
}
