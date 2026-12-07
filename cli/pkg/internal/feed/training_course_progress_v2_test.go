package feed

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCanonicalTrainingUserID(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"4c5b19c1-b754-49a4-ac3e-a72d158a5a3d", "user_4c5b19c1b75449a4ac3ea72d158a5a3d"},
		{"4C5B19C1-B754-49A4-AC3E-A72D158A5A3D", "user_4c5b19c1b75449a4ac3ea72d158a5a3d"},
		{"4c5b19c1b75449a4ac3ea72d158a5a3d", "user_4c5b19c1b75449a4ac3ea72d158a5a3d"},
		{"{4c5b19c1-b754-49a4-ac3e-a72d158a5a3d}", "user_4c5b19c1b75449a4ac3ea72d158a5a3d"},
		{"(4c5b19c1-b754-49a4-ac3e-a72d158a5a3d)", "user_4c5b19c1b75449a4ac3ea72d158a5a3d"},
		{"user_4c5b19c1b75449a4ac3ea72d158a5a3d", "user_4c5b19c1b75449a4ac3ea72d158a5a3d"},
		{"USER_4C5B19C1B75449A4AC3EA72D158A5A3D", "user_4c5b19c1b75449a4ac3ea72d158a5a3d"},
		{" 4c5b19c1-b754-49a4-ac3e-a72d158a5a3d ", "user_4c5b19c1b75449a4ac3ea72d158a5a3d"},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			got, err := canonicalTrainingUserID(tt.in)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
			assert.Regexp(t, `^user_[0-9a-f]{32}$`, got)
		})
	}
}

func TestCanonicalTrainingUserID_rejects_invalid_ids(t *testing.T) {
	for _, in := range []string{
		"",
		"user_",
		"user_1",
		"4c5b19c1-b754-49a4-ac3e-a72d158a5a3",
		"4c5b19c1_b754_49a4_ac3e_a72d158a5a3d",
		"zc5b19c1-b754-49a4-ac3e-a72d158a5a3d",
		"{4c5b19c1-b754-49a4-ac3e-a72d158a5a3d)",
		"user_4c5b19c1-b754-49a4-ac3e-a72d158a5a3d0",
	} {
		t.Run(in, func(t *testing.T) {
			_, err := canonicalTrainingUserID(in)
			assert.Error(t, err)
		})
	}
}

func TestNormaliseTrainingTimestamp(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"", ""},
		{"2022-10-07T02:08:46.289Z", "2022-10-07T02:08:46.289Z"},
		{"2024-03-01T10:20:30Z", "2024-03-01T10:20:30.000Z"},
		{"2024-03-01T10:20:30.1Z", "2024-03-01T10:20:30.100Z"},
		{"2024-03-01T10:20:30.1239999Z", "2024-03-01T10:20:30.123Z"},
		{"2024-03-01T20:20:30.5+10:00", "2024-03-01T10:20:30.500Z"},
		{"2024-03-01T10:20:30+0000", "2024-03-01T10:20:30.000Z"},
		{"0001-01-01T00:00:00Z", ""},
		{"1970-01-01T00:00:00Z", ""},
		{"1970-01-01T00:00:00.000Z", ""},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			got, err := normaliseTrainingTimestamp(tt.in)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestNormaliseTrainingTimestamp_rejects_unparseable_values(t *testing.T) {
	for _, in := range []string{"yesterday", "2024-03-01", "2024-03-01T10:20:30", "01/03/2024 10:20:30"} {
		t.Run(in, func(t *testing.T) {
			_, err := normaliseTrainingTimestamp(in)
			assert.Error(t, err)
		})
	}
}

func TestTrainingCourse_UnmarshalJSON_accepts_both_casings(t *testing.T) {
	var resp trainingCoursesResponse
	err := json.Unmarshal([]byte(`{
		"total_count": 3,
		"items": [
			{"id": "c1", "externalId": "EXT-1", "title": "Camel"},
			{"id": "c2", "external_id": "EXT-2", "title": "Snake"},
			{"id": "c3", "title": "No external id"}
		]
	}`), &resp)
	require.NoError(t, err)

	assert.Equal(t, 3, resp.TotalCount)
	assert.Equal(t, []trainingCourse{
		{ID: "c1", ExternalID: "EXT-1", Title: "Camel"},
		{ID: "c2", ExternalID: "EXT-2", Title: "Snake"},
		{ID: "c3", Title: "No external id"},
	}, resp.Items)
}

func TestBuildTrainingCourseProgressRows_keeps_rows_without_metadata(t *testing.T) {
	progress := []*trainingCourseProgressV2{
		{CourseID: "c1", UserID: "user_1", OpenedAt: "2024-01-01T00:00:00.000Z", TotalLessons: 3, CompletedLessons: 1, ProgressPercent: 1.0 / 3, Score: 7},
		{CourseID: "c2", UserID: "user_2"},
		{CourseID: "c1", UserID: "user_3"},
	}
	users := map[string]trainingUser{"user_1": {Email: "a@example.com", Firstname: "Zoë", Lastname: `O'Brien, "Jim"`}}
	courses := map[string]trainingCourse{"c1": {ID: "c1", ExternalID: "EXT", Title: "Course"}}
	dueDates := map[string]string{"c1|user_1": "2024-02-01T00:00:00.000Z", "c1|user_3": ""}

	rows, report := buildTrainingCourseProgressRows(progress, users, courses, dueDates)

	require.Len(t, rows, 3)
	assert.Equal(t, &TrainingCourseProgress{
		OpenedAt:         "2024-01-01T00:00:00.000Z",
		TotalLessons:     3,
		CompletedLessons: 1,
		CourseID:         "c1",
		CourseExternalID: "EXT",
		CourseTitle:      "Course",
		UserEmail:        "a@example.com",
		UserFirstName:    "Zoë",
		UserLastName:     `O'Brien, "Jim"`,
		UserID:           "user_1",
		ProgressPercent:  1.0 / 3,
		Score:            7,
		DueAt:            "2024-02-01T00:00:00.000Z",
	}, rows[0])
	assert.Equal(t, &TrainingCourseProgress{CourseID: "c2", UserID: "user_2"}, rows[1])
	assert.Equal(t, &TrainingCourseProgress{CourseID: "c1", CourseExternalID: "EXT", CourseTitle: "Course", UserID: "user_3"}, rows[2])

	assert.Equal(t, map[string]struct{}{"user_2": {}, "user_3": {}}, report.missingUsers)
	assert.Equal(t, map[string]struct{}{"c2": {}}, report.missingCourses)
	assert.Equal(t, 1, report.missingEnrolments)

	err := report.err()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "2 users not found in the users feed (user_2, user_3)")
	assert.Contains(t, err.Error(), "1 courses not found (c2)")
	assert.Contains(t, err.Error(), "1 rows without an enrolment")
}

func TestBuildTrainingCourseProgressRows_deduplicates_primary_keys(t *testing.T) {
	progress := []*trainingCourseProgressV2{
		{CourseID: "c1", UserID: "user_1", Score: 1},
		{CourseID: "c1", UserID: "user_2", Score: 2},
		{CourseID: "c1", UserID: "user_1", Score: 3},
	}
	users := map[string]trainingUser{"user_1": {}, "user_2": {}}
	courses := map[string]trainingCourse{"c1": {ID: "c1"}}
	dueDates := map[string]string{"c1|user_1": "", "c1|user_2": ""}

	rows, report := buildTrainingCourseProgressRows(progress, users, courses, dueDates)

	require.Len(t, rows, 2)
	assert.Equal(t, "user_1", rows[0].UserID)
	assert.EqualValues(t, 3, rows[0].Score)
	assert.Equal(t, "user_2", rows[1].UserID)
	assert.Equal(t, 1, report.duplicateRows)
	assert.NoError(t, report.err())
}
