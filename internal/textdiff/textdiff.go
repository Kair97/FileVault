// Package textdiff produces a simple line-based unified diff using the
// classic longest-common-subsequence algorithm.
package textdiff

import (
	"strings"
	"unicode/utf8"
)

// Line is a single diff line. Op is "+", "-" or " " (context).
type Line struct {
	Op   string
	Text string
}

// IsBinary reports whether content looks non-textual (contains a NUL byte or
// is not valid UTF-8) and therefore should not be line-diffed.
func IsBinary(b []byte) bool {
	if len(b) == 0 {
		return false
	}
	for _, c := range b {
		if c == 0 {
			return true
		}
	}
	return !utf8.Valid(b)
}

// Diff compares two byte slices line by line. When either side is binary it
// returns binary=true and no lines.
func Diff(a, b []byte) (binary bool, lines []Line, added, removed int) {
	if IsBinary(a) || IsBinary(b) {
		return true, nil, 0, 0
	}
	as := splitLines(a)
	bs := splitLines(b)

	// LCS length table.
	n, m := len(as), len(bs)
	lcs := make([][]int, n+1)
	for i := range lcs {
		lcs[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if as[i] == bs[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else if lcs[i+1][j] >= lcs[i][j+1] {
				lcs[i][j] = lcs[i+1][j]
			} else {
				lcs[i][j] = lcs[i][j+1]
			}
		}
	}

	i, j := 0, 0
	for i < n && j < m {
		switch {
		case as[i] == bs[j]:
			lines = append(lines, Line{Op: " ", Text: as[i]})
			i, j = i+1, j+1
		case lcs[i+1][j] >= lcs[i][j+1]:
			lines = append(lines, Line{Op: "-", Text: as[i]})
			removed++
			i++
		default:
			lines = append(lines, Line{Op: "+", Text: bs[j]})
			added++
			j++
		}
	}
	for ; i < n; i++ {
		lines = append(lines, Line{Op: "-", Text: as[i]})
		removed++
	}
	for ; j < m; j++ {
		lines = append(lines, Line{Op: "+", Text: bs[j]})
		added++
	}
	return false, lines, added, removed
}

func splitLines(b []byte) []string {
	if len(b) == 0 {
		return nil
	}
	s := strings.ReplaceAll(string(b), "\r\n", "\n")
	s = strings.TrimSuffix(s, "\n")
	return strings.Split(s, "\n")
}
