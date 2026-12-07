package feed

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/SafetyCulture/mitti-exporter/pkg/httpapi"
	"github.com/SafetyCulture/mitti-exporter/pkg/internal/events"
)

const (
	trainingCourseProgressV2URL  = "/training/v2/feed/training-course-progress"
	trainingCoursesURL           = "/training/courses/v1"
	trainingCourseEnrollmentsURL = "/training/courses/v1/enrollments"
	trainingUsersFeedURL         = "/feed/users"

	trainingMetadataPageSize = 1000
	trainingCourseIDsPerCall = 50

	// trainingTimestampLayout is the layout the v1 course progress feed used for every timestamp column.
	trainingTimestampLayout = "2006-01-02T15:04:05.000Z0700"
)

var trainingTimestampInputLayouts = []string{
	time.RFC3339Nano,
	"2006-01-02T15:04:05.999999999-0700",
}

// canonicalTrainingUserID converts a Training user identifier (a bare UUID in any of the forms accepted by
// .NET's Guid.TryParse, or an already prefixed ID) to the exporter's user_<32 lowercase hex> form.
func canonicalTrainingUserID(id string) (string, error) {
	v := strings.TrimSpace(id)
	if len(v) >= 5 && strings.EqualFold(v[:5], "user_") {
		v = v[5:]
	} else if len(v) == 38 && ((v[0] == '{' && v[37] == '}') || (v[0] == '(' && v[37] == ')')) {
		v = v[1:37]
	}

	if len(v) == 36 {
		if v[8] != '-' || v[13] != '-' || v[18] != '-' || v[23] != '-' {
			return "", fmt.Errorf("invalid training user id %q", id)
		}
		v = v[0:8] + v[9:13] + v[14:18] + v[19:23] + v[24:36]
	}

	if len(v) != 32 {
		return "", fmt.Errorf("invalid training user id %q", id)
	}
	if _, err := hex.DecodeString(v); err != nil {
		return "", fmt.Errorf("invalid training user id %q", id)
	}
	return "user_" + strings.ToLower(v), nil
}

// normaliseTrainingTimestamp renders a Training timestamp exactly as the v1 course progress feed did:
// UTC with millisecond precision, and an empty string for unset, zero or Unix epoch values.
func normaliseTrainingTimestamp(value string) (string, error) {
	v := strings.TrimSpace(value)
	if v == "" {
		return "", nil
	}

	for _, layout := range trainingTimestampInputLayouts {
		t, err := time.Parse(layout, v)
		if err != nil {
			continue
		}
		if t.IsZero() || t.Equal(time.Unix(0, 0)) {
			return "", nil
		}
		return t.UTC().Format(trainingTimestampLayout), nil
	}
	return "", fmt.Errorf("invalid training timestamp %q", value)
}

func trainingProgressKey(courseID, userID string) string {
	return courseID + "|" + userID
}

// trainingCourseProgressV2 is a row of the v2 course progress feed. time_spent_seconds is intentionally not read.
type trainingCourseProgressV2 struct {
	OpenedAt         string  `json:"opened_at"`
	CompletedAt      string  `json:"completed_at"`
	TotalLessons     int32   `json:"total_lessons"`
	CompletedLessons int32   `json:"completed_lessons"`
	CourseID         string  `json:"course_id"`
	UserID           string  `json:"user_id"`
	ProgressPercent  float32 `json:"progress_percent"`
	Score            int32   `json:"score"`
}

type trainingCourseProgressV2Response struct {
	Metadata struct {
		NextPage      string `json:"next_page"`
		NextPageToken string `json:"next_page_token"`
	} `json:"metadata"`
	Data []*trainingCourseProgressV2 `json:"data"`
}

// fetchTrainingCourseProgressV2 drains the v2 course progress feed. Pages are requested with the original
// parameters plus next_page_token, so every page keeps the completion filter, and the walk only ends when the
// response has no next_page. Empty pages are valid while another page exists.
func fetchTrainingCourseProgressV2(
	ctx context.Context, apiClient *httpapi.Client, params GetFeedParams, onPage func(rows int),
) ([]*trainingCourseProgressV2, error) {
	var rows []*trainingCourseProgressV2
	params.NextPageToken = ""

	for {
		resp, err := httpapi.ExecuteGet[trainingCourseProgressV2Response](ctx, apiClient, trainingCourseProgressV2URL, &params)
		if err != nil {
			return nil, events.WrapEventError(err, "get course progress")
		}

		for _, row := range resp.Data {
			userID, err := canonicalTrainingUserID(row.UserID)
			if err != nil {
				return nil, trainingDataError(err, "map course progress")
			}
			row.UserID = userID

			if row.OpenedAt, err = normaliseTrainingTimestamp(row.OpenedAt); err != nil {
				return nil, trainingDataError(err, "map course progress opened_at")
			}
			if row.CompletedAt, err = normaliseTrainingTimestamp(row.CompletedAt); err != nil {
				return nil, trainingDataError(err, "map course progress completed_at")
			}
		}
		rows = append(rows, resp.Data...)
		onPage(len(resp.Data))

		if resp.Metadata.NextPage == "" {
			return rows, nil
		}
		token := resp.Metadata.NextPageToken
		if token == "" || token == params.NextPageToken {
			return nil, trainingDataError(
				fmt.Errorf("next_page %q has no new next_page_token", resp.Metadata.NextPage), "get course progress",
			)
		}
		params.NextPageToken = token
	}
}

type trainingUser struct {
	Email     string
	Firstname string
	Lastname  string
}

// fetchTrainingUsers reads the users feed, which also returns deactivated users, keyed by canonical user ID.
func fetchTrainingUsers(ctx context.Context, apiClient *httpapi.Client) (map[string]trainingUser, error) {
	users := map[string]trainingUser{}

	err := DrainFeed(ctx, apiClient, &GetFeedRequest{InitialURL: trainingUsersFeedURL}, func(resp *GetFeedResponse) error {
		var rows []struct {
			ID        string `json:"id"`
			Email     string `json:"email"`
			Firstname string `json:"firstname"`
			Lastname  string `json:"lastname"`
		}
		if err := json.Unmarshal(resp.Data, &rows); err != nil {
			return trainingDataError(err, "map users")
		}

		for _, row := range rows {
			userID, err := canonicalTrainingUserID(row.ID)
			if err != nil {
				return trainingDataError(err, "map users")
			}
			users[userID] = trainingUser{Email: row.Email, Firstname: row.Firstname, Lastname: row.Lastname}
		}
		return nil
	})
	if err != nil {
		return nil, events.WrapEventError(err, "get users")
	}
	return users, nil
}

type trainingCourse struct {
	ID         string
	ExternalID string
	Title      string
}

// UnmarshalJSON accepts both the camelCase names the courses API documents and the proto field names, so a
// casing difference cannot silently blank course_external_id.
func (c *trainingCourse) UnmarshalJSON(b []byte) error {
	var raw struct {
		ID              string `json:"id"`
		ExternalIDCamel string `json:"externalId"`
		ExternalIDSnake string `json:"external_id"`
		Title           string `json:"title"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}

	c.ID = raw.ID
	c.Title = raw.Title
	c.ExternalID = raw.ExternalIDCamel
	if c.ExternalID == "" {
		c.ExternalID = raw.ExternalIDSnake
	}
	return nil
}

type trainingCoursesResponse struct {
	Items      []trainingCourse
	TotalCount int
}

func (r *trainingCoursesResponse) UnmarshalJSON(b []byte) error {
	var raw struct {
		Items           []trainingCourse `json:"items"`
		TotalCountCamel int              `json:"totalCount"`
		TotalCountSnake int              `json:"total_count"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}

	r.Items = raw.Items
	r.TotalCount = raw.TotalCountCamel
	if r.TotalCount == 0 {
		r.TotalCount = raw.TotalCountSnake
	}
	return nil
}

type trainingCoursesParams struct {
	PageSize  int      `url:"pageSize,omitempty"`
	Page      int      `url:"page,omitempty"`
	CourseIDs []string `url:"courseIds,omitempty"`
}

// fetchTrainingCourses lists every course in bulk, then looks up the referenced courses the listing did not
// return (for example archived ones) by ID in batches. Courses that cannot be found are left out of the map.
func fetchTrainingCourses(ctx context.Context, apiClient *httpapi.Client, referenced map[string]struct{}) (map[string]trainingCourse, error) {
	courses := map[string]trainingCourse{}

	params := trainingCoursesParams{PageSize: trainingMetadataPageSize}
	for page := 1; ; page++ {
		params.Page = page
		resp, err := httpapi.ExecuteGet[trainingCoursesResponse](ctx, apiClient, trainingCoursesURL, &params)
		if err != nil {
			return nil, events.WrapEventError(err, "get courses")
		}

		added := 0
		for _, course := range resp.Items {
			if _, ok := courses[course.ID]; !ok {
				added++
			}
			courses[course.ID] = course
		}

		// added == 0 also stops the walk if the API ignores the page parameter.
		if len(resp.Items) == 0 || added == 0 || (resp.TotalCount > 0 && len(courses) >= resp.TotalCount) {
			break
		}
	}

	var missing []string
	for id := range referenced {
		if _, ok := courses[id]; !ok {
			missing = append(missing, id)
		}
	}
	sort.Strings(missing)

	for start := 0; start < len(missing); start += trainingCourseIDsPerCall {
		end := min(start+trainingCourseIDsPerCall, len(missing))
		params := trainingCoursesParams{PageSize: trainingMetadataPageSize, Page: 1, CourseIDs: missing[start:end]}
		resp, err := httpapi.ExecuteGet[trainingCoursesResponse](ctx, apiClient, trainingCoursesURL, &params)
		if err != nil {
			return nil, events.WrapEventError(err, "get courses by id")
		}
		for _, course := range resp.Items {
			courses[course.ID] = course
		}
	}

	return courses, nil
}

type trainingEnrollmentsResponse struct {
	Items []struct {
		CourseID string `json:"course_id"`
		UserID   string `json:"user_id"`
		DueAt    string `json:"due_at"`
	} `json:"items"`
	NextPageToken string `json:"next_page_token"`
}

type trainingEnrollmentsParams struct {
	PageSize  int    `url:"page_size,omitempty"`
	PageToken string `url:"page_token,omitempty"`
}

// fetchTrainingEnrollmentDueDates walks every enrolment and returns the normalised due_at of the enrolments that
// have a progress row, keyed by trainingProgressKey. Enrolments of learners without a progress row are dropped,
// so memory is bounded by the progress rows rather than by every assignment in the organisation.
func fetchTrainingEnrollmentDueDates(
	ctx context.Context, apiClient *httpapi.Client, progressKeys map[string]struct{},
) (map[string]string, error) {
	dueDates := map[string]string{}

	params := trainingEnrollmentsParams{PageSize: trainingMetadataPageSize}
	for {
		resp, err := httpapi.ExecuteGet[trainingEnrollmentsResponse](ctx, apiClient, trainingCourseEnrollmentsURL, &params)
		if err != nil {
			return nil, events.WrapEventError(err, "get course enrollments")
		}

		for _, item := range resp.Items {
			userID, err := canonicalTrainingUserID(item.UserID)
			if err != nil {
				return nil, trainingDataError(err, "map course enrollments")
			}
			key := trainingProgressKey(item.CourseID, userID)
			if _, ok := progressKeys[key]; !ok {
				continue
			}

			dueAt, err := normaliseTrainingTimestamp(item.DueAt)
			if err != nil {
				return nil, trainingDataError(err, "map course enrollments due_at")
			}
			dueDates[key] = dueAt
		}

		if resp.NextPageToken == "" {
			return dueDates, nil
		}
		if resp.NextPageToken == params.PageToken {
			return nil, trainingDataError(
				fmt.Errorf("repeated next_page_token %q", resp.NextPageToken), "get course enrollments",
			)
		}
		params.PageToken = resp.NextPageToken
	}
}

func trainingDataError(err error, msg string) error {
	return events.NewEventErrorWithMessage(err, events.ErrorSeverityError, events.ErrorSubSystemDataIntegrity, false, msg)
}
