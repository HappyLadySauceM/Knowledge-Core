package main

import "testing"

func TestResolveVersion(t *testing.T) {
	tests := []struct {
		name        string
		source      string
		tags        []string
		tagsAtHead  []string
		wantVersion string
		wantErr     bool
	}{
		{
			name:        "first candidate",
			source:      "v0.1.0",
			wantVersion: "v0.1.0-rc.1",
		},
		{
			name:        "increments matching candidate tags",
			source:      "v0.1.0",
			tags:        []string{"v0.1.0-rc.1", "v0.1.0-rc.3", "v0.2.0-rc.9"},
			wantVersion: "v0.1.0-rc.4",
		},
		{
			name:        "ignores unrelated tags",
			source:      "v0.1.0",
			tags:        []string{"v0.2.0-rc.9", "v0.1.1", "unrelated"},
			wantVersion: "v0.1.0-rc.1",
		},
		{
			name:        "reuses candidate tag at head",
			source:      "v0.1.0",
			tags:        []string{"v0.1.0-rc.1", "v0.1.0-rc.2"},
			tagsAtHead:  []string{"v0.1.0-rc.2"},
			wantVersion: "v0.1.0-rc.2",
		},
		{
			name:        "stable tag at head takes precedence",
			source:      "v0.1.0",
			tags:        []string{"v0.1.0-rc.1", "v0.1.0"},
			tagsAtHead:  []string{"v0.1.0-rc.1", "v0.1.0"},
			wantVersion: "v0.1.0",
		},
		{
			name:        "rejects non-base source version",
			source:      "dev",
			wantVersion: "",
			wantErr:     true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := resolveVersion(test.source, test.tags, test.tagsAtHead)
			if (err != nil) != test.wantErr {
				t.Fatalf("resolveVersion() error = %v, wantErr %v", err, test.wantErr)
			}
			if got != test.wantVersion {
				t.Fatalf("resolveVersion() = %q, want %q", got, test.wantVersion)
			}
		})
	}
}

func TestResolveVersionRejectsRCSequenceOverflow(t *testing.T) {
	_, err := resolveVersion("v0.1.0", []string{"v0.1.0-rc.18446744073709551615"}, nil)
	if err == nil {
		t.Fatal("resolveVersion() error = nil, want RC sequence overflow error")
	}
}
