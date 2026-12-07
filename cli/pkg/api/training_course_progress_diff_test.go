package api_test

import (
	"encoding/csv"
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestTrainingCourseProgressLiveDiff compares the training_course_progresses.csv written by the v1 exporter with the
// one written by the v2 exporter for the same organisation. Rows are matched on (course_id, user_id) only; no value
// is normalised. Run it with:
//
//	TRAINING_DIFF_OLD_CSV=old/training_course_progresses.csv TRAINING_DIFF_NEW_CSV=new/training_course_progresses.csv \
//	  go test ./pkg/api -run TestTrainingCourseProgressLiveDiff -v
func TestTrainingCourseProgressLiveDiff(t *testing.T) {
	oldPath, newPath := os.Getenv("TRAINING_DIFF_OLD_CSV"), os.Getenv("TRAINING_DIFF_NEW_CSV")
	if oldPath == "" || newPath == "" {
		t.Skip("set TRAINING_DIFF_OLD_CSV and TRAINING_DIFF_NEW_CSV to compare two exports")
	}

	oldHeader, oldRows := readTrainingCSV(t, oldPath)
	newHeader, newRows := readTrainingCSV(t, newPath)
	require.Equal(t, oldHeader, newHeader, "column names and order must not change")

	var diffs []string
	for key, oldRow := range oldRows {
		newRow, ok := newRows[key]
		if !ok {
			diffs = append(diffs, fmt.Sprintf("%s: missing from the new export", key))
			continue
		}
		for i, column := range oldHeader {
			if oldRow[i] != newRow[i] {
				diffs = append(diffs, fmt.Sprintf("%s: %s %q -> %q", key, column, oldRow[i], newRow[i]))
			}
		}
	}
	for key := range newRows {
		if _, ok := oldRows[key]; !ok {
			diffs = append(diffs, fmt.Sprintf("%s: only in the new export", key))
		}
	}

	sort.Strings(diffs)
	t.Logf("compared %d old rows with %d new rows", len(oldRows), len(newRows))
	require.Empty(t, diffs, "%d differences:\n%s", len(diffs), strings.Join(diffs, "\n"))
}

func readTrainingCSV(t *testing.T, path string) ([]string, map[string][]string) {
	t.Helper()
	file, err := os.Open(path)
	require.NoError(t, err)
	defer file.Close()

	records, err := csv.NewReader(file).ReadAll()
	require.NoError(t, err)
	require.NotEmpty(t, records, "%s has no header", path)

	header := records[0]
	courseIdx, userIdx := -1, -1
	for i, column := range header {
		switch column {
		case "course_id":
			courseIdx = i
		case "user_id":
			userIdx = i
		}
	}
	require.True(t, courseIdx >= 0 && userIdx >= 0, "%s has no primary key columns", path)

	rows := map[string][]string{}
	for _, record := range records[1:] {
		key := record[courseIdx] + "|" + record[userIdx]
		require.NotContains(t, rows, key, "%s has a duplicate primary key", path)
		rows[key] = record
	}
	return header, rows
}
