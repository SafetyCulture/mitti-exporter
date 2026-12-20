package api_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/SafetyCulture/mitti-exporter/pkg/internal/feed"
	"github.com/stretchr/testify/assert"
	"gopkg.in/h2non/gock.v1"
)

func TestActionFeedExport_should_export_rows_to_sql_db(t *testing.T) {
	exporter, err := getInmemorySQLExporter("")
	assert.NoError(t, err)

	apiClient := GetTestClient()
	initMockFeedsSet1(apiClient.HTTPClient())

	actionsFeed := feed.ActionFeed{
		Limit: 100,
	}

	err = actionsFeed.Export(context.Background(), apiClient, exporter, "")
	assert.NoError(t, err)

	var rows []feed.Action
	resp := exporter.DB.Table("actions").Scan(&rows)
	assert.Nil(t, resp.Error)

	assert.Equal(t, 2, len(rows))
	assert.Equal(t, "123", rows[0].ID)
}

func TestActionFeed_Export_ShouldNotFailWhen403(t *testing.T) {
	exporter, err := getInmemorySQLExporter("")
	assert.NoError(t, err)

	apiClient := GetTestClient()
	gock.InterceptClient(apiClient.HTTPClient())
	gock.New("http://localhost:9999").
		Get("/feed/actions").
		Reply(403)

	actionsFeed := feed.ActionFeed{
		Limit: 100,
	}

	err = actionsFeed.Export(context.Background(), apiClient, exporter, "")
	assert.NoError(t, err)
}

func TestActionFeed_Export_should_update_asset_id_added_after_first_export(t *testing.T) {
	defer gock.Off()
	// drop the mocks that other tests left behind
	gock.Flush()

	exporter, err := getInmemorySQLExporter("")
	assert.NoError(t, err)

	apiClient := GetTestClient()
	gock.InterceptClient(apiClient.HTTPClient())

	actionsFeed := feed.ActionFeed{Limit: 100, Incremental: true}

	// the same action is exported twice: the asset is only added to it before the second export
	for _, assetID := range []string{"", "asset_id_123"} {
		gock.New("http://localhost:9999").
			Get("/feed/actions").
			Reply(200).
			BodyString(fmt.Sprintf(`{"metadata":{},"data":[{"id":"123","modified_at":"2020-11-12T00:00:00.000Z","asset_id":%q}]}`, assetID))

		assert.NoError(t, actionsFeed.Export(context.Background(), apiClient, exporter, ""))

		var rows []feed.Action
		assert.NoError(t, exporter.DB.Table("actions").Scan(&rows).Error)
		if assert.Len(t, rows, 1) {
			assert.Equal(t, assetID, rows[0].AssetID)
		}
	}
}
