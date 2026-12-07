//go:build sql
// +build sql

package api_test

import (
	"context"
	"testing"

	"github.com/SafetyCulture/mitti-exporter/pkg/internal/events"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/h2non/gock.v1"
)

// The row model is unchanged by the v2 migration, so CreateSchema builds the same table the previous exporter did.
func TestIntegrationDbTrainingCourseProgressFeed_should_refresh_rows_without_schema_changes(t *testing.T) {
	defer gock.Off()

	exporter, err := getTestingSQLExporter()
	require.NoError(t, err)

	f := trainingCourseProgressFeed(t, 2)
	require.NoError(t, f.CreateSchema(exporter))
	require.NoError(t, exporter.DB.Exec(
		"INSERT INTO training_course_progresses (course_id, user_id, course_title) VALUES ('stale', ?, 'Removed since')", trainingU1,
	).Error)

	type column struct {
		Name, Type string
		Length     int64
		Nullable   bool
		PrimaryKey bool
	}
	columns := func() []column {
		types, err := exporter.DB.Migrator().ColumnTypes(trainingTable)
		require.NoError(t, err)
		var out []column
		for _, ct := range types {
			c := column{Name: ct.Name(), Type: ct.DatabaseTypeName()}
			c.Length, _ = ct.Length()
			c.Nullable, _ = ct.Nullable()
			c.PrimaryKey, _ = ct.PrimaryKey()
			out = append(out, c)
		}
		return out
	}
	before := columns()

	apiClient := GetTestClient()
	gock.InterceptClient(apiClient.HTTPClient())

	for range 2 {
		mockTrainingEdgeCases()
		require.NoError(t, f.CreateSchema(exporter))
		err := f.Export(context.Background(), apiClient, exporter, "role_123")
		require.False(t, events.IsBlockingError(err), "unexpected error: %v", err)

		assert.Equal(t, trainingEdgeCaseRows, readTrainingRows(t, exporter))
	}

	assert.Equal(t, before, columns())
}
