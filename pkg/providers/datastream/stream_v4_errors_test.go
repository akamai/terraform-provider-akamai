package datastream

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/datastream"
	v4 "github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/datastream/v4"
	"github.com/akamai/terraform-provider-akamai/v12/internal/edgegrid"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/testutils"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newV4ErrorTestClient returns the V4 adapter with V3 and V4 mocks that fail the test when a call is unexpected.
func newV4ErrorTestClient() (*v4StreamClient, *datastream.Mock, *v4.Mock) {
	testClient := edgegrid.NewTestClient()
	v3Client := testClient.DataStream
	v4Client := testClient.DataStreamV4
	return &v4StreamClient{DS: v3Client, v4: v4Client}, v3Client, v4Client
}

func s3ConnectorForErrorTests() *datastream.S3Connector {
	return &datastream.S3Connector{Bucket: "bucket", Region: "region", AccessKey: "access", SecretAccessKey: "secret"}
}

func TestV4StreamClientActivationErrors(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		call     func(*v4.Mock, *v4StreamClient) error
		expected error
	}{
		"activation rejected": {
			call: func(m *v4.Mock, c *v4StreamClient) error {
				m.On("ActivateStream", testutils.MockContext, v4.ActivateStreamRequest{StreamID: 123}).
					Return(&v4.Error{Type: "forbidden", Status: 403, Title: "Forbidden"}).Once()
				_, err := c.ActivateStream(context.Background(), datastream.ActivateStreamRequest{StreamID: 123, LogType: datastream.LogTypeCDN})
				return err
			},
			expected: v4.ErrForbidden,
		},
		"deactivation of a missing stream": {
			call: func(m *v4.Mock, c *v4StreamClient) error {
				m.On("DeactivateStream", testutils.MockContext, v4.DeactivateStreamRequest{StreamID: 123}).
					Return(fmt.Errorf("%w: %w", v4.ErrNotFound, &v4.Error{Type: "resource-not-found", Status: 404, Title: "Not Found"})).Once()
				_, err := c.DeactivateStream(context.Background(), datastream.DeactivateStreamRequest{StreamID: 123, LogType: datastream.LogTypeCDN})
				return err
			},
			expected: v4.ErrNotFound,
		},
		"activation accepted but the status read fails": {
			call: func(m *v4.Mock, c *v4StreamClient) error {
				m.On("ActivateStream", testutils.MockContext, v4.ActivateStreamRequest{StreamID: 123}).Return(nil).Once()
				m.On("GetStream", testutils.MockContext, v4.GetStreamRequest{StreamID: 123}).
					Return((*v4.GetStreamResponse)(nil), &v4.Error{Type: "service-unavailable", Status: 503, Title: "Service Unavailable"}).Once()
				if _, err := c.ActivateStream(context.Background(), datastream.ActivateStreamRequest{StreamID: 123, LogType: datastream.LogTypeCDN}); err != nil {
					return fmt.Errorf("the command must succeed: %v", err)
				}
				_, err := readStreamStatus(context.Background(), c, datastream.GetStreamRequest{StreamID: 123, LogType: datastream.LogTypeCDN})
				return err
			},
			expected: v4.ErrServiceUnavailable,
		},
		"deactivation accepted but the status read fails": {
			call: func(m *v4.Mock, c *v4StreamClient) error {
				m.On("DeactivateStream", testutils.MockContext, v4.DeactivateStreamRequest{StreamID: 123}).Return(nil).Once()
				m.On("GetStream", testutils.MockContext, v4.GetStreamRequest{StreamID: 123}).
					Return((*v4.GetStreamResponse)(nil), fmt.Errorf("%w: %w", v4.ErrNotFound, &v4.Error{Type: "resource-not-found", Status: 404, Title: "Not Found"})).Once()
				if _, err := c.DeactivateStream(context.Background(), datastream.DeactivateStreamRequest{StreamID: 123, LogType: datastream.LogTypeCDN}); err != nil {
					return fmt.Errorf("the command must succeed: %v", err)
				}
				_, err := readStreamStatus(context.Background(), c, datastream.GetStreamRequest{StreamID: 123, LogType: datastream.LogTypeCDN})
				return err
			},
			expected: v4.ErrNotFound,
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			client, v3Client, v4Client := newV4ErrorTestClient()

			err := test.call(v4Client, client)

			require.Error(t, err)
			assert.True(t, errors.Is(err, test.expected), "expected %v, got %v", test.expected, err)
			v4Client.AssertExpectations(t)
			v3Client.AssertExpectations(t)
		})
	}
}

func TestV4StreamClientUpdateErrors(t *testing.T) {
	t.Parallel()

	updateRequest := func(connector datastream.AbstractConnector, logType datastream.LogType) datastream.UpdateStreamRequest {
		return datastream.UpdateStreamRequest{
			StreamID: 123,
			LogType:  logType,
			StreamConfiguration: datastream.StreamConfiguration{
				StreamName:  "stream",
				Destination: connector,
			},
		}
	}

	t.Run("a log type without V4 support is rejected before any request", func(t *testing.T) {
		t.Parallel()
		client, v3Client, v4Client := newV4ErrorTestClient()

		_, err := client.UpdateStream(context.Background(), updateRequest(s3ConnectorForErrorTests(), datastream.LogType("UNSUPPORTED")))

		require.Error(t, err)
		assert.Contains(t, err.Error(), "isn't supported with `delivery_manager_support = true`")
		v4Client.AssertExpectations(t)
		v3Client.AssertExpectations(t)
	})

	t.Run("reading the stream for its compression fails", func(t *testing.T) {
		t.Parallel()
		client, v3Client, v4Client := newV4ErrorTestClient()
		v4Client.On("GetStream", testutils.MockContext, v4.GetStreamRequest{StreamID: 123}).
			Return((*v4.GetStreamResponse)(nil), fmt.Errorf("%w: %w", v4.ErrNotFound, &v4.Error{Type: "resource-not-found", Status: 404, Title: "Not Found"})).Once()

		_, err := client.UpdateStream(context.Background(), updateRequest(s3ConnectorForErrorTests(), datastream.LogTypeCDN))

		require.Error(t, err)
		assert.True(t, errors.Is(err, v4.ErrNotFound))
		v4Client.AssertNotCalled(t, "ReplaceStream")
		v4Client.AssertExpectations(t)
		v3Client.AssertExpectations(t)
	})

	t.Run("an empty read response is an error and nothing is replaced", func(t *testing.T) {
		t.Parallel()
		client, v3Client, v4Client := newV4ErrorTestClient()
		v4Client.On("GetStream", testutils.MockContext, v4.GetStreamRequest{StreamID: 123}).
			Return((*v4.GetStreamResponse)(nil), nil).Once()

		_, err := client.UpdateStream(context.Background(), updateRequest(s3ConnectorForErrorTests(), datastream.LogTypeCDN))

		require.Error(t, err)
		assert.Contains(t, err.Error(), "returned no response")
		v4Client.AssertNotCalled(t, "ReplaceStream")
		v4Client.AssertExpectations(t)
		v3Client.AssertExpectations(t)
	})

	t.Run("the API rejects the replacement", func(t *testing.T) {
		t.Parallel()
		client, v3Client, v4Client := newV4ErrorTestClient()
		v4Client.On("GetStream", testutils.MockContext, v4.GetStreamRequest{StreamID: 123}).
			Return(&v4.GetStreamResponse{ID: 123, Name: "stream"}, nil).Once()
		v4Client.On("ReplaceStream", testutils.MockContext, v4.ReplaceStreamRequest{
			StreamID: 123,
			Body: v4.ReplaceStreamBody{
				StreamType:         v4.StreamTypeCDN,
				Name:               "stream",
				NotificationEmails: []string{},
				Destination:        mustV3Destination(&datastream.S3Connector{Bucket: "bucket", Region: "region", AccessKey: "access", SecretAccessKey: "secret"}),
				Delivery:           &v4.DeliveryConfiguration{UploadFilePrefix: stringPtr(""), UploadFileSuffix: stringPtr("")},
				CollectMidgress:    boolPtr(false),
			},
		}).Return((*v4.ReplaceStreamResponse)(nil), &v4.Error{Type: "bad-request", Status: 400, Title: "Bad Request"}).Once()

		_, err := client.UpdateStream(context.Background(), updateRequest(s3ConnectorForErrorTests(), datastream.LogTypeCDN))

		require.Error(t, err)
		assert.True(t, errors.Is(err, v4.ErrBadRequest))
		v4Client.AssertExpectations(t)
		v3Client.AssertExpectations(t)
	})
}

func TestV4StreamClientCreateDatasetFieldErrors(t *testing.T) {
	t.Parallel()

	createRequest := func() datastream.CreateStreamRequest {
		return datastream.CreateStreamRequest{
			LogType: datastream.LogTypeCDN,
			StreamConfiguration: datastream.StreamConfiguration{
				StreamName:    "stream",
				Destination:   s3ConnectorForErrorTests(),
				DatasetFields: []datastream.DatasetFieldID{{DatasetFieldID: 1002}},
			},
		}
	}

	t.Run("the field catalog can't be read", func(t *testing.T) {
		t.Parallel()
		client, v3Client, v4Client := newV4ErrorTestClient()
		v4Client.On("ListFields", testutils.MockContext, v4.ListFieldsRequest{StreamType: v4.StreamTypeCDN}).
			Return((*v4.ListFieldsResponse)(nil), &v4.Error{Type: "service-unavailable", Status: 503, Title: "Service Unavailable"}).Once()

		_, err := client.CreateStream(context.Background(), createRequest())

		require.Error(t, err)
		assert.True(t, errors.Is(err, v4.ErrServiceUnavailable))
		v4Client.AssertNotCalled(t, "CreateStream")
		v4Client.AssertExpectations(t)
		v3Client.AssertExpectations(t)
	})

	t.Run("a field missing from the catalog is rejected before the stream is created", func(t *testing.T) {
		t.Parallel()
		client, v3Client, v4Client := newV4ErrorTestClient()
		v4Client.On("ListFields", testutils.MockContext, v4.ListFieldsRequest{StreamType: v4.StreamTypeCDN}).
			Return(&v4.ListFieldsResponse{Fields: []v4.Field{{ID: 1005, Group: stringPtr("Request")}}}, nil).Once()

		_, err := client.CreateStream(context.Background(), createRequest())

		require.Error(t, err)
		assert.Contains(t, err.Error(), "data set field 1002 isn't available")
		v4Client.AssertNotCalled(t, "CreateStream")
		v4Client.AssertExpectations(t)
		v3Client.AssertExpectations(t)
	})

	t.Run("a field without a group in the catalog is reported as such", func(t *testing.T) {
		t.Parallel()
		client, v3Client, v4Client := newV4ErrorTestClient()
		v4Client.On("ListFields", testutils.MockContext, v4.ListFieldsRequest{StreamType: v4.StreamTypeCDN}).
			Return(&v4.ListFieldsResponse{Fields: []v4.Field{{ID: 1002}}}, nil).Once()

		_, err := client.CreateStream(context.Background(), createRequest())

		require.Error(t, err)
		assert.Contains(t, err.Error(), "data set field 1002 has no group in the catalog")
		assert.NotContains(t, err.Error(), "isn't available")
		v4Client.AssertNotCalled(t, "CreateStream")
		v4Client.AssertExpectations(t)
		v3Client.AssertExpectations(t)
	})

	t.Run("the ID of a created stream is kept when its response can't be converted", func(t *testing.T) {
		t.Parallel()
		client, v3Client, v4Client := newV4ErrorTestClient()
		v4Client.On("ListFields", testutils.MockContext, v4.ListFieldsRequest{StreamType: v4.StreamTypeCDN}).
			Return(&v4.ListFieldsResponse{Fields: []v4.Field{{ID: 1002, Group: stringPtr("Request")}}}, nil).Once()
		v4Client.On("CreateStream", testutils.MockContext, v4.CreateStreamRequest{Body: v4.CreateStreamBody{
			StreamType:      v4.StreamTypeCDN,
			Name:            "stream",
			Fields:          map[string][]int64{"Request": {1002}},
			Destination:     mustV3Destination(s3ConnectorForErrorTests()),
			Delivery:        &v4.DeliveryConfiguration{UploadFilePrefix: stringPtr(""), UploadFileSuffix: stringPtr("")},
			CollectMidgress: boolPtr(false),
		}}).
			Return(&v4.CreateStreamResponse{ID: 777, StreamType: "unexpected"}, nil).Once()

		created, err := client.CreateStream(context.Background(), createRequest())

		require.Error(t, err)
		require.NotNil(t, created, "the caller needs the ID to record the stream")
		assert.Equal(t, int64(777), created.StreamID)
		v4Client.AssertExpectations(t)
		v3Client.AssertExpectations(t)
	})
}

func TestV4StreamToDetailedStreamVersionRejectsObjectsWithoutID(t *testing.T) {
	t.Parallel()

	_, err := v4StreamToDetailedStreamVersion(v4.Stream{
		ID: 9, StreamType: "cdn",
		Objects: []v4.StreamObjectDetails{{PropertyID: new(int64(1))}, {Name: new("unknown")}},
	})
	require.Error(t, err)
	assert.ErrorContains(t, err, "stream 9 has an object with neither a property ID nor an environment ID")
}

// TestV4StreamStatusIgnoresUnconvertibleResponse checks that the status of a stream can be read when the rest of its
// response can't be converted, so that the stream can still be deactivated and deleted.
func TestV4StreamStatusIgnoresUnconvertibleResponse(t *testing.T) {
	t.Parallel()

	v3Client := &datastream.Mock{}
	v4Client := &v4.Mock{}
	client := &v4StreamClient{DS: v3Client, v4: v4Client}
	response := &v4.GetStreamResponse{ID: 123, Name: "stream", StreamType: "unsupported", Status: stringPtr("active")}
	// one read for GetStream and one for readStreamStatus.
	v4Client.On("GetStream", testutils.MockContext, v4.GetStreamRequest{StreamID: 123}).Return(response, nil).Twice()

	_, err := client.GetStream(context.Background(), datastream.GetStreamRequest{StreamID: 123, LogType: datastream.LogTypeCDN})
	require.Error(t, err, "the response can't be converted")

	status, err := readStreamStatus(context.Background(), client, datastream.GetStreamRequest{StreamID: 123, LogType: datastream.LogTypeCDN})
	require.NoError(t, err)
	assert.Equal(t, datastream.StreamStatusActivated, status)
	v4Client.AssertExpectations(t)
	v3Client.AssertExpectations(t)
}

func TestReadStreamStatus(t *testing.T) {
	t.Parallel()

	req := datastream.GetStreamRequest{StreamID: 123, LogType: datastream.LogTypeCDN}

	t.Run("a V3 client reads the status from the stream", func(t *testing.T) {
		t.Parallel()
		v3Client := &datastream.Mock{}
		v3Client.On("GetStream", testutils.MockContext, req).
			Return(&datastream.DetailedStreamVersion{StreamStatus: datastream.StreamStatusDeactivating}, nil).Once()
		status, err := readStreamStatus(context.Background(), v3Client, req)
		require.NoError(t, err)
		assert.Equal(t, datastream.StreamStatusDeactivating, status)
		v3Client.AssertExpectations(t)
	})

	t.Run("API errors are returned", func(t *testing.T) {
		t.Parallel()
		apiErr := errors.New("api error")
		v4Client := &v4.Mock{}
		v4Client.On("GetStream", testutils.MockContext, v4.GetStreamRequest{StreamID: 123}).Return(nil, apiErr).Once()
		_, err := readStreamStatus(context.Background(), &v4StreamClient{DS: &datastream.Mock{}, v4: v4Client}, req)
		require.ErrorIs(t, err, apiErr)
		v4Client.AssertExpectations(t)
	})

	t.Run("a response without a status is an error", func(t *testing.T) {
		t.Parallel()
		v4Client := &v4.Mock{}
		v4Client.On("GetStream", testutils.MockContext, v4.GetStreamRequest{StreamID: 123}).
			Return(&v4.GetStreamResponse{ID: 123}, nil).Once()
		_, err := readStreamStatus(context.Background(), &v4StreamClient{DS: &datastream.Mock{}, v4: v4Client}, req)
		require.ErrorContains(t, err, "the API returned no status for stream 123")
		v4Client.AssertExpectations(t)
	})
}

// TestV4StreamWithSavedDestinationIsRejected checks that a stream with a saved destination is neither imported nor
// refreshed, because converting it would drop the saved destination's ID and an update would then replace it with an
// inline copy.
func TestV4StreamWithSavedDestinationIsRejected(t *testing.T) {
	t.Parallel()
	savedID := "saved-destination"
	for name, details := range map[string]*v4.StreamDestinationDetails{
		"ID only": {ID: &savedID},
		"ID with details": {ID: &savedID, Details: map[string]any{
			"destinationType": "S3", "displayName": "destination", "bucket": "bucket", "region": "region",
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			stream := v4.Stream{ID: 123, StreamType: "cdn", Status: stringPtr("inactive"), Destination: details,
				Objects: []v4.StreamObjectDetails{{PropertyID: int64Ptr(1)}}}

			_, err := v4StreamToDetailedStreamVersion(stream)
			require.ErrorContains(t, err, `uses the saved destination "saved-destination"`)

			v4Client := &v4.Mock{}
			v4Client.On("GetStream", testutils.MockContext, v4.GetStreamRequest{StreamID: 123}).
				Return((*v4.GetStreamResponse)(&stream), nil).Once()
			client := &v4StreamClient{DS: &datastream.Mock{}, v4: v4Client}
			_, err = client.GetStream(context.Background(), datastream.GetStreamRequest{StreamID: 123, LogType: datastream.LogTypeCDN})
			require.ErrorContains(t, err, "saved destination")

			// the status can still be read, so the stream can be deactivated and deleted.
			v4Client.On("GetStream", testutils.MockContext, v4.GetStreamRequest{StreamID: 123}).
				Return((*v4.GetStreamResponse)(&stream), nil).Once()
			status, err := client.StreamStatus(context.Background(), datastream.GetStreamRequest{StreamID: 123, LogType: datastream.LogTypeCDN})
			require.NoError(t, err)
			assert.Equal(t, datastream.StreamStatusInactive, status)
			v4Client.AssertExpectations(t)
		})
	}
}

// TestV4UpdateStreamKeepsSavedDestination checks that an update, even one that skips the refresh, doesn't replace a
// saved destination with an inline copy: the stream is read first and the replacement isn't sent.
func TestV4UpdateStreamKeepsSavedDestination(t *testing.T) {
	t.Parallel()
	savedID := "saved-destination"
	v4Client := &v4.Mock{}
	v4Client.On("ListFields", testutils.MockContext, v4.ListFieldsRequest{StreamType: v4.StreamTypeCDN}).
		Return(&v4.ListFieldsResponse{Fields: []v4.Field{{ID: 1000, Group: stringPtr("general")}}}, nil).Maybe()
	v4Client.On("GetStream", testutils.MockContext, v4.GetStreamRequest{StreamID: 123}).
		Return(&v4.GetStreamResponse{ID: 123, StreamType: "cdn", Destination: &v4.StreamDestinationDetails{ID: &savedID}}, nil).Once()
	client := &v4StreamClient{DS: &datastream.Mock{}, v4: v4Client}

	_, err := client.UpdateStream(context.Background(), datastream.UpdateStreamRequest{
		StreamID: 123, LogType: datastream.LogTypeCDN,
		StreamConfiguration: datastream.StreamConfiguration{
			StreamName:    "renamed",
			DatasetFields: []datastream.DatasetFieldID{{DatasetFieldID: 1000}},
			Properties:    []datastream.PropertyID{{PropertyID: 1}},
			Destination:   &datastream.S3CompatibleConnector{Endpoint: "https://s3.example.test", Bucket: "bucket", Region: "region", AccessKey: "access", SecretAccessKey: "secret"},
		},
	})
	require.ErrorContains(t, err, `uses the saved destination "saved-destination"`)
	// ReplaceStream has no mock, so a replacement would have failed the test with a panic.
	v4Client.AssertNotCalled(t, "ReplaceStream")
	v4Client.AssertExpectations(t)
}
