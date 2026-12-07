package feed

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/SafetyCulture/mitti-exporter/pkg/httpapi"
	"github.com/SafetyCulture/mitti-exporter/pkg/internal/events"
	"github.com/SafetyCulture/mitti-exporter/pkg/internal/util"
	"github.com/SafetyCulture/mitti-exporter/pkg/logger"
)

// TrainingCourseProgress represents a row for the feed
type TrainingCourseProgress struct {
	OpenedAt         string  `json:"opened_at" csv:"opened_at"`
	CompletedAt      string  `json:"completed_at" csv:"completed_at"`
	TotalLessons     int32   `json:"total_lessons" csv:"total_lessons"`
	CompletedLessons int32   `json:"completed_lessons" csv:"completed_lessons"`
	CourseID         string  `json:"course_id" csv:"course_id" gorm:"primarykey;column:course_id;size:64"`
	CourseExternalID string  `json:"course_external_id" csv:"course_external_id" gorm:"size:256"`
	CourseTitle      string  `json:"course_title" csv:"course_title"`
	UserEmail        string  `json:"user_email" csv:"user_email" gorm:"size:256"`
	UserFirstName    string  `json:"user_first_name" csv:"user_first_name"`
	UserLastName     string  `json:"user_last_name" csv:"user_last_name"`
	UserID           string  `json:"user_id" csv:"user_id" gorm:"primarykey;column:user_id;size:37"`
	UserExternalID   string  `json:"user_external_id" csv:"user_external_id"`
	ProgressPercent  float32 `json:"progress_percent" csv:"progress_percent"`
	Score            int32   `json:"score" csv:"score"`
	DueAt            string  `json:"due_at" csv:"due_at"`
}

// TrainingCourseProgressFeed is a representation of the feed
type TrainingCourseProgressFeed struct {
	Incremental      bool
	Limit            int
	CompletionStatus string
}

// Name is the name of the feed
func (f *TrainingCourseProgressFeed) Name() string {
	return "training_course_progresses"
}

// HasRemainingInformation returns true if the feed returns remaining items information
func (f *TrainingCourseProgressFeed) HasRemainingInformation() bool {
	return false
}

// Model returns the model of the feed row
func (f *TrainingCourseProgressFeed) Model() interface{} {
	return TrainingCourseProgress{}
}

// RowsModel returns the model of feed rows
func (f *TrainingCourseProgressFeed) RowsModel() interface{} {
	return &[]*TrainingCourseProgress{}
}

// PrimaryKey returns the primary key(s)
func (f *TrainingCourseProgressFeed) PrimaryKey() []string {
	return []string{"course_id", "user_id"}
}

func (f *TrainingCourseProgressFeed) Columns() []string {
	return []string{
		"opened_at",
		"completed_at",
		"total_lessons",
		"completed_lessons",
		"course_id",
		"course_external_id",
		"course_title",
		"user_email",
		"user_first_name",
		"user_last_name",
		"user_id",
		"user_external_id",
		"progress_percent",
		"score",
		"due_at",
	}
}

// Order returns the ordering when retrieving an export
func (f *TrainingCourseProgressFeed) Order() string {
	return "opened_at"
}

func (f *TrainingCourseProgressFeed) CreateSchema(exporter Exporter) error {
	return exporter.CreateSchema(f, &[]*TrainingCourseProgress{})
}

// Export reads the v2 course progress feed and rebuilds the v1 row shape from the bulk users, courses and
// enrolments endpoints. Every source is read before any row is written, so a failed lookup fails the feed
// instead of writing rows with blank metadata. Rows without matching metadata are kept and reported.
func (f *TrainingCourseProgressFeed) Export(ctx context.Context, apiClient *httpapi.Client, exporter Exporter, orgID string) error {
	l := logger.GetLogger().With("feed", f.Name(), "org_id", orgID)
	status := GetExporterStatus()

	if err := exporter.InitFeed(f, &InitFeedOptions{
		// Delete data if incremental refresh is disabled so there is no duplicates
		Truncate: !f.Incremental,
	}); err != nil {
		return events.WrapEventError(err, "init feed")
	}

	wrap := func(err error) error {
		return events.WrapEventError(err, fmt.Sprintf("feed %q", f.Name()))
	}

	params := GetFeedParams{Limit: f.Limit, CompletionStatus: f.CompletionStatus}
	progress, err := fetchTrainingCourseProgressV2(ctx, apiClient, params, func(rows int) {
		// note: this feed api doesn't return remaining items
		status.IncrementStatus(f.Name(), int64(rows), apiClient.Duration.Milliseconds())
		l.With(
			"downloaded", status.ReadCounter(f.Name()),
			"duration_ms", apiClient.Duration.Milliseconds(),
		).Info("course progress batch downloaded")
	})
	if err != nil {
		return wrap(err)
	}

	progressKeys := make(map[string]struct{}, len(progress))
	courseIDs := map[string]struct{}{}
	for _, row := range progress {
		progressKeys[trainingProgressKey(row.CourseID, row.UserID)] = struct{}{}
		courseIDs[row.CourseID] = struct{}{}
	}

	users, err := fetchTrainingUsers(ctx, apiClient)
	if err != nil {
		return wrap(err)
	}
	courses, err := fetchTrainingCourses(ctx, apiClient, courseIDs)
	if err != nil {
		return wrap(err)
	}
	dueDates, err := fetchTrainingEnrollmentDueDates(ctx, apiClient, progressKeys)
	if err != nil {
		return wrap(err)
	}

	rows, report := buildTrainingCourseProgressRows(progress, users, courses, dueDates)

	// Calculate the size of the batch we can insert into the DB at once. Column count + buffer to account for primary keys
	batchSize := exporter.ParameterLimit() / (len(f.Columns()) + 4)
	err = util.SplitSliceInBatch(batchSize, rows, func(batch []*TrainingCourseProgress) error {
		if err := exporter.WriteRows(f, batch); err != nil {
			return events.WrapEventError(err, "write rows")
		}
		return nil
	})
	if err != nil {
		return wrap(err)
	}

	l.With(
		"rows", len(rows),
		"duplicate_rows", report.duplicateRows,
		"export_duration_ms", exporter.GetDuration().Milliseconds(),
	).Info("export batch complete")

	if err := exporter.FinaliseExport(f, &[]*TrainingCourseProgress{}); err != nil {
		return err
	}

	if mismatchErr := report.err(); mismatchErr != nil {
		return wrap(mismatchErr)
	}
	return nil
}

// trainingEnrichmentReport records progress rows that were kept although part of their metadata was not found.
type trainingEnrichmentReport struct {
	duplicateRows     int
	missingUsers      map[string]struct{}
	missingCourses    map[string]struct{}
	missingEnrolments int
}

func (r *trainingEnrichmentReport) err() error {
	var problems []string
	if len(r.missingUsers) != 0 {
		problems = append(problems, fmt.Sprintf("%d users not found in the users feed %s", len(r.missingUsers), sampleIDs(r.missingUsers)))
	}
	if len(r.missingCourses) != 0 {
		problems = append(problems, fmt.Sprintf("%d courses not found %s", len(r.missingCourses), sampleIDs(r.missingCourses)))
	}
	if r.missingEnrolments != 0 {
		problems = append(problems, fmt.Sprintf("%d rows without an enrolment, due_at left empty", r.missingEnrolments))
	}
	if len(problems) == 0 {
		return nil
	}

	return events.NewEventError(
		fmt.Errorf("course progress rows kept with incomplete metadata: %s", strings.Join(problems, "; ")),
		events.ErrorSeverityWarning, events.ErrorSubSystemDataIntegrity, false,
	)
}

func sampleIDs(ids map[string]struct{}) string {
	sorted := make([]string, 0, len(ids))
	for id := range ids {
		sorted = append(sorted, id)
	}
	sort.Strings(sorted)
	if len(sorted) > 5 {
		sorted = append(sorted[:5], "...")
	}
	return "(" + strings.Join(sorted, ", ") + ")"
}

// buildTrainingCourseProgressRows joins the v2 progress rows with their metadata into the v1 row shape. It never
// drops a row for missing metadata. A primary key returned twice keeps its last row, as the upsert would.
func buildTrainingCourseProgressRows(
	progress []*trainingCourseProgressV2,
	users map[string]trainingUser,
	courses map[string]trainingCourse,
	dueDates map[string]string,
) ([]*TrainingCourseProgress, *trainingEnrichmentReport) {
	report := &trainingEnrichmentReport{missingUsers: map[string]struct{}{}, missingCourses: map[string]struct{}{}}
	rows := make([]*TrainingCourseProgress, 0, len(progress))
	index := make(map[string]int, len(progress))

	for _, p := range progress {
		row := &TrainingCourseProgress{
			OpenedAt:         p.OpenedAt,
			CompletedAt:      p.CompletedAt,
			TotalLessons:     p.TotalLessons,
			CompletedLessons: p.CompletedLessons,
			CourseID:         p.CourseID,
			UserID:           p.UserID,
			ProgressPercent:  p.ProgressPercent,
			Score:            p.Score,
			// Training v2 has no source for the legacy EdApp user external ID.
			UserExternalID: "",
		}

		if course, ok := courses[p.CourseID]; ok {
			row.CourseExternalID = course.ExternalID
			row.CourseTitle = course.Title
		} else {
			report.missingCourses[p.CourseID] = struct{}{}
		}

		if user, ok := users[p.UserID]; ok {
			row.UserEmail = user.Email
			row.UserFirstName = user.Firstname
			row.UserLastName = user.Lastname
		} else {
			report.missingUsers[p.UserID] = struct{}{}
		}

		key := trainingProgressKey(p.CourseID, p.UserID)
		row.DueAt = dueDates[key]

		if i, ok := index[key]; ok {
			report.duplicateRows++
			rows[i] = row
			continue
		}
		index[key] = len(rows)
		rows = append(rows, row)
	}

	for _, row := range rows {
		if _, ok := dueDates[trainingProgressKey(row.CourseID, row.UserID)]; !ok {
			report.missingEnrolments++
		}
	}

	return rows, report
}
