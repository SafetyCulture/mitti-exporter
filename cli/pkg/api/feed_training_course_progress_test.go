package api_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/SafetyCulture/mitti-exporter/pkg/httpapi"
	"github.com/SafetyCulture/mitti-exporter/pkg/internal/events"
	"github.com/SafetyCulture/mitti-exporter/pkg/internal/feed"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/h2non/gock.v1"
)

const trainingTable = "training_course_progresses"

// trainingV1DDL is the table the exporter created before the v2 migration, captured from SQLite.
const trainingV1DDL = "CREATE TABLE `training_course_progresses` (`opened_at` text,`completed_at` text,`total_lessons` integer,`completed_lessons` integer,`course_id` text,`course_external_id` text,`course_title` text,`user_email` text,`user_first_name` text,`user_last_name` text,`user_id` text,`user_external_id` text,`progress_percent` real,`score` integer,`due_at` text,PRIMARY KEY (`course_id`,`user_id`))"

const (
	trainingU1 = "user_11111111111141118111111111111111"
	trainingU2 = "user_abcdef01234546789abcdef012345678"
	trainingU3 = "user_33333333333343338333333333333333"
)

func trainingCourseProgressFeed(t *testing.T, limit int) feed.Feed {
	t.Helper()
	for _, f := range feed.NewExporterApp(nil, nil, &feed.ExporterFeedCfg{ExportCourseProgressLimit: limit}).GetFeeds() {
		if f.Name() == trainingTable {
			return f
		}
	}
	t.Fatal("training course progress feed is not registered")
	return nil
}

func readTrainingRows(t *testing.T, exporter *feed.SQLExporter) []feed.TrainingCourseProgress {
	t.Helper()
	var rows []feed.TrainingCourseProgress
	require.NoError(t, exporter.DB.Table(trainingTable).Order("course_id, user_id").Find(&rows).Error)
	return rows
}

func sortTrainingRows(rows []feed.TrainingCourseProgress) {
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].CourseID != rows[j].CourseID {
			return rows[i].CourseID < rows[j].CourseID
		}
		return rows[i].UserID < rows[j].UserID
	})
}

// TestTrainingCourseProgressFeed_should_match_v1_rows compares the rows of the v1 feed fixture with the rows
// rebuilt from the v2 sources for the same learners, sorted only by the primary key.
func TestTrainingCourseProgressFeed_should_match_v1_rows(t *testing.T) {
	defer gock.Off()

	raw, err := os.ReadFile("mocks/set_1/feed_training_course_progress_1.json")
	require.NoError(t, err)
	var v1 struct {
		Data []feed.TrainingCourseProgress `json:"data"`
	}
	require.NoError(t, json.Unmarshal(raw, &v1))
	expected := v1.Data
	sortTrainingRows(expected)

	apiClient := GetTestClient()
	gock.InterceptClient(apiClient.HTTPClient())
	initMockTrainingCourseProgressV2()

	exporter, err := getInmemorySQLExporter("")
	require.NoError(t, err)
	require.NoError(t, trainingCourseProgressFeed(t, 100).Export(context.Background(), apiClient, exporter, "role_123"))

	assert.Equal(t, expected, readTrainingRows(t, exporter))
	assert.True(t, gock.IsDone(), "every v2 source should be read")
}

func mockTrainingEdgeCases() {
	gock.New("http://localhost:9999").
		Get("^/training/v2/feed/training-course-progress$").
		MatchParam("next_page_token", "^t1$").MatchParam("completion_status", "COMPLETION_STATUS_COMPLETED").MatchParam("limit", "^2$").
		Reply(200).
		BodyString(`{"metadata":{"next_page":"/training/v2/feed/training-course-progress?next_page_token=t2","next_page_token":"t2"},"data":[]}`)

	gock.New("http://localhost:9999").
		Get("^/training/v2/feed/training-course-progress$").
		MatchParam("next_page_token", "^t2$").MatchParam("completion_status", "COMPLETION_STATUS_COMPLETED").MatchParam("limit", "^2$").
		Reply(200).
		BodyString(`{"metadata":{"next_page":"/training/v2/feed/training-course-progress?next_page_token=t3","next_page_token":"t3"},"data":[
			{"opened_at":"2024-01-04T00:00:00Z","completed_at":"2024-01-04T00:00:00Z","course_id":"c3","user_id":"ABCDEF01-2345-4678-9ABC-DEF012345678"},
			{"opened_at":"2024-01-05T00:00:00Z","completed_at":"2024-01-06T00:00:00Z","total_lessons":2,"completed_lessons":2,"course_id":"c4","user_id":"abcdef01-2345-4678-9abc-def012345678","progress_percent":1,"score":100}
		]}`)

	gock.New("http://localhost:9999").
		Get("^/training/v2/feed/training-course-progress$").
		MatchParam("next_page_token", "^t3$").MatchParam("completion_status", "COMPLETION_STATUS_COMPLETED").MatchParam("limit", "^2$").
		Reply(200).
		BodyString(`{"metadata":{"next_page":null,"next_page_token":null},"data":[
			{"opened_at":"2024-01-07T00:00:00Z","completed_at":"2024-01-08T00:00:00Z","total_lessons":1,"completed_lessons":1,"course_id":"c5","user_id":"33333333-3333-4333-8333-333333333333","progress_percent":1}
		]}`)

	gock.New("http://localhost:9999").
		Get("^/training/v2/feed/training-course-progress$").
		MatchParam("completion_status", "COMPLETION_STATUS_COMPLETED").MatchParam("limit", "^2$").
		Reply(200).
		BodyString(`{"metadata":{"next_page":"/training/v2/feed/training-course-progress?next_page_token=t1","next_page_token":"t1"},"data":[
			{"opened_at":"2024-01-01T09:00:00.123Z","completed_at":"2024-01-02T09:00:00Z","total_lessons":3,"completed_lessons":1,"course_id":"c1","user_id":"11111111-1111-4111-8111-111111111111","progress_percent":0.33333334,"time_spent_seconds":42},
			{"opened_at":"2024-01-01T20:00:00+10:00","completed_at":"2024-01-03T10:00:00.5Z","total_lessons":3,"completed_lessons":2,"course_id":"c2","user_id":"11111111111141118111111111111111","progress_percent":0.6666667,"score":95}
		]}`)

	gock.New("http://localhost:9999").
		Get("^/feed/users$").
		Reply(200).
		BodyString(`{"metadata":{"next_page":null,"remaining_records":0},"data":[
			{"id":"user_11111111111141118111111111111111","email":"zoe+test@example.com","firstname":"Zoë","lastname":"O'Brien, \"Jim\"","active":true},
			{"id":"user_abcdef01234546789abcdef012345678","email":"de@example.com","firstname":"Dé","lastname":"Activated","active":false}
		]}`)

	gock.New("http://localhost:9999").
		Get("^/training/courses/v1$").
		MatchParam("courseIds", "^c4$").
		Reply(200).
		BodyString(`{"totalCount":1,"items":[{"id":"c4","externalId":"ARCH-4","title":"Archived","status":"Archived"}]}`)

	gock.New("http://localhost:9999").
		Get("^/training/courses/v1$").
		MatchParam("page", "^1$").MatchParam("pageSize", "^1000$").
		Reply(200).
		BodyString(`{"totalCount":3,"items":[
			{"id":"c1","externalId":"EXT-SHARED","title":"Safety, \"Basics\" — Ünïcode ✓"},
			{"id":"c2","title":"Multi\nline"},
			{"id":"c3","external_id":"EXT-SHARED","title":"Snake"}
		]}`)

	gock.New("http://localhost:9999").
		Get("^/training/courses/v1/enrollments$").
		MatchParam("page_token", "^e1$").
		Reply(200).
		BodyString(`{"items":[
			{"course_id":"c3","user_id":"ABCDEF01-2345-4678-9ABC-DEF012345678"},
			{"course_id":"c4","user_id":"abcdef01-2345-4678-9abc-def012345678","due_at":"2024-05-05T05:05:05+10:00"}
		],"next_page_token":""}`)

	gock.New("http://localhost:9999").
		Get("^/training/courses/v1/enrollments$").
		MatchParam("page_size", "^1000$").
		Reply(200).
		BodyString(`{"items":[
			{"course_id":"c1","user_id":"11111111-1111-4111-8111-111111111111","start_at":"2024-01-01T00:00:00Z","due_at":"2024-03-01T10:20:30Z"},
			{"course_id":"c2","user_id":"11111111-1111-4111-8111-111111111111","due_at":"2024-03-01T10:20:30.123456Z","completion_expiry_at":"2025-01-01T00:00:00Z"},
			{"course_id":"c9","user_id":"11111111-1111-4111-8111-111111111111","due_at":"2024-09-09T00:00:00Z"}
		],"next_page_token":"e1"}`)
}

var trainingEdgeCaseRows = []feed.TrainingCourseProgress{
	{
		OpenedAt: "2024-01-01T09:00:00.123Z", CompletedAt: "2024-01-02T09:00:00.000Z", TotalLessons: 3, CompletedLessons: 1,
		CourseID: "c1", CourseExternalID: "EXT-SHARED", CourseTitle: `Safety, "Basics" — Ünïcode ✓`,
		UserEmail: "zoe+test@example.com", UserFirstName: "Zoë", UserLastName: `O'Brien, "Jim"`, UserID: trainingU1,
		ProgressPercent: 0.33333334, DueAt: "2024-03-01T10:20:30.000Z",
	},
	{
		OpenedAt: "2024-01-01T10:00:00.000Z", CompletedAt: "2024-01-03T10:00:00.500Z", TotalLessons: 3, CompletedLessons: 2,
		CourseID: "c2", CourseTitle: "Multi\nline",
		UserEmail: "zoe+test@example.com", UserFirstName: "Zoë", UserLastName: `O'Brien, "Jim"`, UserID: trainingU1,
		ProgressPercent: 0.6666667, Score: 95, DueAt: "2024-03-01T10:20:30.123Z",
	},
	{
		OpenedAt: "2024-01-04T00:00:00.000Z", CompletedAt: "2024-01-04T00:00:00.000Z",
		CourseID: "c3", CourseExternalID: "EXT-SHARED", CourseTitle: "Snake",
		UserEmail: "de@example.com", UserFirstName: "Dé", UserLastName: "Activated", UserID: trainingU2,
	},
	{
		OpenedAt: "2024-01-05T00:00:00.000Z", CompletedAt: "2024-01-06T00:00:00.000Z", TotalLessons: 2, CompletedLessons: 2,
		CourseID: "c4", CourseExternalID: "ARCH-4", CourseTitle: "Archived",
		UserEmail: "de@example.com", UserFirstName: "Dé", UserLastName: "Activated", UserID: trainingU2,
		ProgressPercent: 1, Score: 100, DueAt: "2024-05-04T19:05:05.000Z",
	},
	{
		OpenedAt: "2024-01-07T00:00:00.000Z", CompletedAt: "2024-01-08T00:00:00.000Z", TotalLessons: 1, CompletedLessons: 1,
		CourseID: "c5", UserID: trainingU3, ProgressPercent: 1,
	},
}

func TestTrainingCourseProgressFeed_should_rebuild_rows_from_v2_sources(t *testing.T) {
	defer gock.Off()

	apiClient := GetTestClient()
	gock.InterceptClient(apiClient.HTTPClient())
	mockTrainingEdgeCases()

	exporter, err := getInmemorySQLExporter("")
	require.NoError(t, err)

	err = trainingCourseProgressFeed(t, 2).Export(context.Background(), apiClient, exporter, "role_123")

	require.Error(t, err)
	assert.False(t, events.IsBlockingError(err), "missing metadata is reported, not fatal")
	ee, ok := err.(*events.EventError)
	require.True(t, ok)
	assert.True(t, ee.IsWarn())
	assert.Contains(t, err.Error(), "1 users not found in the users feed ("+trainingU3+")")
	assert.Contains(t, err.Error(), "1 courses not found (c5)")
	assert.Contains(t, err.Error(), "1 rows without an enrolment")

	assert.Equal(t, trainingEdgeCaseRows, readTrainingRows(t, exporter))
	assert.True(t, gock.IsDone(), "every page and lookup should be requested")
}

func TestTrainingCourseProgressFeed_should_write_csv_values_unchanged(t *testing.T) {
	defer gock.Off()

	apiClient := GetTestClient()
	gock.InterceptClient(apiClient.HTTPClient())
	mockTrainingEdgeCases()

	exporter, err := getTemporaryCSVExporter()
	require.NoError(t, err)

	f := trainingCourseProgressFeed(t, 2)
	require.NoError(t, f.CreateSchema(exporter))
	err = f.Export(context.Background(), apiClient, exporter, "role_123")
	require.False(t, events.IsBlockingError(err), "unexpected error: %v", err)

	content, err := os.ReadFile(filepath.Join(exporter.ExportPath, trainingTable+".csv"))
	require.NoError(t, err)

	assert.Equal(t, strings.Join([]string{
		"opened_at,completed_at,total_lessons,completed_lessons,course_id,course_external_id,course_title,user_email,user_first_name,user_last_name,user_id,user_external_id,progress_percent,score,due_at",
		`2024-01-01T09:00:00.123Z,2024-01-02T09:00:00.000Z,3,1,c1,EXT-SHARED,"Safety, ""Basics"" — Ünïcode ✓",zoe+test@example.com,Zoë,"O'Brien, ""Jim""",` + trainingU1 + `,,0.33333334,0,2024-03-01T10:20:30.000Z`,
		`2024-01-01T10:00:00.000Z,2024-01-03T10:00:00.500Z,3,2,c2,,"Multi` + "\n" + `line",zoe+test@example.com,Zoë,"O'Brien, ""Jim""",` + trainingU1 + `,,0.6666667,95,2024-03-01T10:20:30.123Z`,
		`2024-01-04T00:00:00.000Z,2024-01-04T00:00:00.000Z,0,0,c3,EXT-SHARED,Snake,de@example.com,Dé,Activated,` + trainingU2 + `,,0,0,`,
		`2024-01-05T00:00:00.000Z,2024-01-06T00:00:00.000Z,2,2,c4,ARCH-4,Archived,de@example.com,Dé,Activated,` + trainingU2 + `,,1,100,2024-05-04T19:05:05.000Z`,
		`2024-01-07T00:00:00.000Z,2024-01-08T00:00:00.000Z,1,1,c5,,,,,,` + trainingU3 + `,,1,0,`,
	}, "\n"), strings.TrimSpace(string(content)))
}

func TestTrainingCourseProgressFeed_should_be_stable_across_runs(t *testing.T) {
	defer gock.Off()

	apiClient := GetTestClient()
	gock.InterceptClient(apiClient.HTTPClient())

	exporter, err := getInmemorySQLExporter("")
	require.NoError(t, err)

	f := trainingCourseProgressFeed(t, 2)
	var runs [][]feed.TrainingCourseProgress
	for range 2 {
		mockTrainingEdgeCases()
		err := f.Export(context.Background(), apiClient, exporter, "role_123")
		require.False(t, events.IsBlockingError(err), "unexpected error: %v", err)
		runs = append(runs, readTrainingRows(t, exporter))
	}

	assert.Equal(t, runs[0], runs[1])
	keys := map[string]bool{}
	for _, row := range runs[1] {
		key := row.CourseID + "|" + row.UserID
		assert.False(t, keys[key], "duplicate primary key %s", key)
		keys[key] = true
	}
}

func TestTrainingCourseProgressFeed_should_keep_the_v1_schema_of_an_existing_database(t *testing.T) {
	defer gock.Off()

	exporter, err := getInmemorySQLExporter("")
	require.NoError(t, err)
	require.NoError(t, exporter.DB.Exec(trainingV1DDL).Error)
	require.NoError(t, exporter.DB.Exec(
		"INSERT INTO training_course_progresses (course_id, user_id, course_title) VALUES ('stale', ?, 'Removed since')", trainingU1,
	).Error)

	type column struct {
		Cid       int
		Name      string
		Type      string
		NotNull   int `gorm:"column:notnull"`
		DfltValue *string
		Pk        int
	}
	schema := func() ([]column, []string) {
		var columns []column
		require.NoError(t, exporter.DB.Raw("PRAGMA table_info(training_course_progresses)").Scan(&columns).Error)
		var ddl []string
		require.NoError(t, exporter.DB.Raw("SELECT COALESCE(sql, name) FROM sqlite_master WHERE tbl_name = 'training_course_progresses' ORDER BY name").Scan(&ddl).Error)
		return columns, ddl
	}
	columnsBefore, ddlBefore := schema()

	apiClient := GetTestClient()
	gock.InterceptClient(apiClient.HTTPClient())
	mockTrainingEdgeCases()

	f := trainingCourseProgressFeed(t, 2)
	require.NoError(t, f.CreateSchema(exporter))
	err = f.Export(context.Background(), apiClient, exporter, "role_123")
	require.False(t, events.IsBlockingError(err), "unexpected error: %v", err)

	columnsAfter, ddlAfter := schema()
	assert.Equal(t, columnsBefore, columnsAfter)
	assert.Equal(t, ddlBefore, ddlAfter)
	assert.Equal(t, trainingEdgeCaseRows, readTrainingRows(t, exporter), "the full snapshot replaces the old rows")
}

func TestTrainingCourseProgressFeed_should_fail_when_a_source_fails(t *testing.T) {
	sources := []struct {
		name    string
		path    string
		message string
	}{
		{"progress", "^/training/v2/feed/training-course-progress$", "get course progress"},
		{"users", "^/feed/users$", "get users"},
		{"courses", "^/training/courses/v1$", "get courses"},
		{"enrolments", "^/training/courses/v1/enrollments$", "get course enrollments"},
	}
	statuses := []int{http.StatusInternalServerError, http.StatusBadGateway, http.StatusTooManyRequests, http.StatusForbidden, http.StatusNotFound}

	for _, source := range sources {
		for _, status := range statuses {
			t.Run(fmt.Sprintf("%s_%d", source.name, status), func(t *testing.T) {
				defer gock.Off()

				apiClient := GetTestClient()
				gock.InterceptClient(apiClient.HTTPClient())
				gock.New("http://localhost:9999").Get(source.path).Persist().Reply(status).BodyString(`{"code":13}`)
				mockTrainingEdgeCases()

				exporter, err := getInmemorySQLExporter("")
				require.NoError(t, err)

				err = trainingCourseProgressFeed(t, 2).Export(context.Background(), apiClient, exporter, "role_123")

				require.Error(t, err)
				assert.True(t, events.IsBlockingError(err), "a failed source must fail the export: %v", err)
				assert.Contains(t, err.Error(), source.message)
				assert.Empty(t, readTrainingRows(t, exporter), "no rows may be written with blank metadata")
			})
		}
	}
}

func TestTrainingCourseProgressFeed_should_fail_on_invalid_source_data(t *testing.T) {
	tests := []struct {
		name    string
		path    string
		body    string
		message string
	}{
		{
			"next page without token", "^/training/v2/feed/training-course-progress$",
			`{"metadata":{"next_page":"/training/v2/feed/training-course-progress?x=1"},"data":[]}`, "has no new next_page_token",
		},
		{
			"repeated progress token", "^/training/v2/feed/training-course-progress$",
			`{"metadata":{"next_page":"/next","next_page_token":""},"data":[]}`, "has no new next_page_token",
		},
		{
			"invalid progress user id", "^/training/v2/feed/training-course-progress$",
			`{"metadata":{},"data":[{"course_id":"c1","user_id":"not-a-uuid"}]}`, `invalid training user id "not-a-uuid"`,
		},
		{
			"invalid progress timestamp", "^/training/v2/feed/training-course-progress$",
			`{"metadata":{},"data":[{"course_id":"c1","user_id":"11111111-1111-4111-8111-111111111111","completed_at":"yesterday"}]}`,
			`invalid training timestamp "yesterday"`,
		},
		{
			"invalid enrolment user id", "^/training/courses/v1/enrollments$",
			`{"items":[{"course_id":"c1","user_id":"x"}]}`, `invalid training user id "x"`,
		},
		{
			"repeated enrolment token", "^/training/courses/v1/enrollments$",
			`{"items":[],"next_page_token":"e1"}`, `repeated next_page_token "e1"`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			defer gock.Off()

			apiClient := GetTestClient()
			gock.InterceptClient(apiClient.HTTPClient())
			gock.New("http://localhost:9999").Get(tt.path).Persist().Reply(200).BodyString(tt.body)
			mockTrainingEdgeCases()

			exporter, err := getInmemorySQLExporter("")
			require.NoError(t, err)

			err = trainingCourseProgressFeed(t, 2).Export(context.Background(), apiClient, exporter, "role_123")

			require.Error(t, err)
			assert.True(t, events.IsBlockingError(err))
			assert.Contains(t, err.Error(), tt.message)
			assert.Empty(t, readTrainingRows(t, exporter))
		})
	}
}

// TestTrainingCourseProgressFeed_should_scale_metadata_calls_with_metadata exports 1,000 progress pages and checks
// that the metadata endpoints are read in bulk, independently of the number of progress rows.
func TestTrainingCourseProgressFeed_should_scale_metadata_calls_with_metadata(t *testing.T) {
	const pages, rowsPerPage = 1000, 3

	var mu sync.Mutex
	calls := map[string]int{}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		calls[r.URL.Path]++
		mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		q := r.URL.Query()
		switch r.URL.Path {
		case "/training/v2/feed/training-course-progress":
			page := 0
			if token := q.Get("next_page_token"); token != "" {
				_, _ = fmt.Sscanf(token, "p%d", &page)
			}
			var data []string
			for i := range rowsPerPage {
				n := page*rowsPerPage + i
				data = append(data, fmt.Sprintf(`{"course_id":"c%d","user_id":"%08x-0000-4000-8000-000000000000","progress_percent":1}`, n%7, n%500))
			}
			meta := `{}`
			if page+1 < pages {
				meta = fmt.Sprintf(`{"next_page":"/next","next_page_token":"p%d"}`, page+1)
			}
			_, _ = fmt.Fprintf(w, `{"metadata":%s,"data":[%s]}`, meta, strings.Join(data, ","))
		case "/feed/users":
			var data []string
			for i := range 500 {
				data = append(data, fmt.Sprintf(`{"id":"user_%08x000040008000000000000000","email":"u%d@example.com"}`, i, i))
			}
			_, _ = fmt.Fprintf(w, `{"metadata":{"next_page":null},"data":[%s]}`, strings.Join(data, ","))
		case "/training/courses/v1":
			var items []string
			for i := range 7 {
				items = append(items, fmt.Sprintf(`{"id":"c%d","title":"Course %d"}`, i, i))
			}
			_, _ = fmt.Fprintf(w, `{"totalCount":7,"items":[%s]}`, strings.Join(items, ","))
		case "/training/courses/v1/enrollments":
			_, _ = fmt.Fprint(w, `{"items":[]}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	apiClient := httpapi.NewClient(&httpapi.ClientCfg{Addr: srv.URL, AuthorizationHeader: "abc123", IntegrationID: "test", IntegrationVersion: "dev"})
	apiClient.RetryWaitMin = time.Millisecond
	apiClient.RetryWaitMax = time.Millisecond

	exporter, err := getInmemorySQLExporter("")
	require.NoError(t, err)

	err = trainingCourseProgressFeed(t, 1000).Export(context.Background(), apiClient, exporter, "role_123")
	require.Error(t, err, "rows without enrolments are reported")
	assert.False(t, events.IsBlockingError(err))

	var count int64
	require.NoError(t, exporter.DB.Table(trainingTable).Count(&count).Error)
	assert.EqualValues(t, pages*rowsPerPage, count)

	assert.Equal(t, map[string]int{
		"/training/v2/feed/training-course-progress": pages,
		"/feed/users":                      1,
		"/training/courses/v1":             1,
		"/training/courses/v1/enrollments": 1,
	}, calls)
}

// The two tests below describe v1 values the v2 sources cannot reproduce yet. They are release blockers for a
// non-breaking migration and must not be changed to expect blank values.

func TestTrainingCourseProgressFeed_release_blocker_legacy_user_external_id(t *testing.T) {
	t.Skip("RELEASE BLOCKER: Training v2 has no source for the legacy EdApp user_external_id. " +
		"Either Training adds one, or confirms that no exporter customer has a non-empty value.")

	defer gock.Off()

	apiClient := GetTestClient()
	gock.InterceptClient(apiClient.HTTPClient())
	mockTrainingEdgeCases()

	exporter, err := getInmemorySQLExporter("")
	require.NoError(t, err)
	_ = trainingCourseProgressFeed(t, 2).Export(context.Background(), apiClient, exporter, "role_123")

	rows := readTrainingRows(t, exporter)
	require.NotEmpty(t, rows)
	assert.Equal(t, "EDAPP-LEGACY-1", rows[0].UserExternalID, "v1 returned the legacy external ID for this learner")
}

func TestTrainingCourseProgressFeed_release_blocker_due_at_after_access_revoked(t *testing.T) {
	t.Skip("RELEASE BLOCKER: the enrolments endpoint only returns learners who still have course access, so the " +
		"due_at v1 returned for a completed learner whose access was revoked cannot be reproduced.")

	defer gock.Off()

	apiClient := GetTestClient()
	gock.InterceptClient(apiClient.HTTPClient())
	mockTrainingEdgeCases()

	exporter, err := getInmemorySQLExporter("")
	require.NoError(t, err)
	_ = trainingCourseProgressFeed(t, 2).Export(context.Background(), apiClient, exporter, "role_123")

	rows := readTrainingRows(t, exporter)
	require.Len(t, rows, len(trainingEdgeCaseRows))
	assert.Equal(t, "2024-01-31T00:00:00.000Z", rows[4].DueAt, "v1 returned the due date recorded at completion")
}
