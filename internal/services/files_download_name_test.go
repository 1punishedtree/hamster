package services

import "testing"

func TestResolveDownloadName(t *testing.T) {
	cases := []struct {
		name  string
		got   string
		paths []string
		want  string
	}{
		{"header name kept", "photo.jpg", []string{"/home/Photos/photo.jpg"}, "photo.jpg"},
		{"missing header uses original", "download", []string{"/home/Photos/照片.jpg"}, "照片.jpg"},
		{"no extension uses original", "photo", []string{"/home/Photos/photo.jpg"}, "photo.jpg"},
		{"original without extension keeps header", "readme", []string{"/home/Docs/readme"}, "readme"},
		{"multiple paths keep header (zip)", "download", []string{"/a/1.txt", "/a/2.txt"}, "download"},
		{"folder download keeps header zip name", "Photos.zip", []string{"/home/Photos"}, "Photos.zip"},
	}
	for _, tc := range cases {
		if got := resolveDownloadName(tc.got, tc.paths); got != tc.want {
			t.Errorf("%s: resolveDownloadName(%q, %v) = %q, want %q", tc.name, tc.got, tc.paths, got, tc.want)
		}
	}
}
