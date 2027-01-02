package library

import "testing"

func TestParseMovie(t *testing.T) {
	for release, want := range map[string]string{
		"2036.Nexus.Dawn.2017.1080p.BluRay.x264-FLAME[N1C]":                                             "2036 Nexus Dawn (2017)",
		"2048.Nowhere.to.Run.2017.1080p.BluRay.x264-FLAME[N1C]":                                         "2048 Nowhere to Run (2017)",
		"Blade Runner 2049 2017 UHD  BluRay 2160p HDR10+ DV HEVC TrueHD Atmos 7.1 x265-E":               "Blade Runner 2049 (2017)",
		"Blade.Runner.1982.The.Final.Cut.UHD.BluRay.2160p.TrueHD.Atmos.7.1.DV.HEVC.HYBRiD.REMUX-FraMeS": "Blade Runner (1982)",
		"Blade.Runner.Black.Out.2022.2017.1080p.BluRay.x264-FLAME[N1C]":                                 "Blade Runner Black Out 2022 (2017)",
		"Blade.Runner.2049.1080p.BluRay":                                                                "Blade Runner 2049",
		"1917.2019.1080p.BluRay":                                                                        "1917 (2019)",
		"1917":                                                                                          "1917",
		"[Group] Some Film (1999) [1080p]":                                                              "Some Film (1999)",
		"Heat":                                                                                          "Heat",
	} {
		if got := parseMovie(release, 2027).String(); got != want {
			t.Errorf("parseMovie(%q) = %q, want %q", release, got, want)
		}
	}
}

func TestParseEpisode(t *testing.T) {
	tests := []struct {
		file, folder string
		show         string
		season       int
		number       string
	}{
		{"Harry.Potter.S01E01.2160p.HMAX.WEB-DL.DDP5.1.H265-TBK", "", "Harry Potter", 1, "E01"},
		{"Blade.Runner.2099.S01E08.2160p.AMZN.WEB-DL", "x", "Blade Runner 2099", 1, "E08"},
		{"Show.2023.S02E03E04.1080p", "", "Show (2023)", 2, "E03E04"},
		{"show_name s00e01", "", "show name", 0, "E01"},
		{"S01E02", "The.Show.S01.1080p", "The Show", 1, "E02"},
	}
	for _, tt := range tests {
		got, ok := parseEpisode(tt.file, tt.folder, 2027)
		if !ok || got.Show.String() != tt.show || got.Season != tt.season ||
			got.Number != tt.number {
			t.Errorf("parseEpisode(%q) = %+v, %v", tt.file, got, ok)
		}
	}
	for _, file := range []string{"Blade.Runner.2049.2017.2160p", "S01E01", "Apollo.13.1995"} {
		if got, ok := parseEpisode(file, "", 2027); ok {
			t.Errorf("parseEpisode(%q) = %+v, want no episode", file, got)
		}
	}
}
