package datastream

import (
	"regexp"
	"testing"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/datastream"
	v4 "github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/datastream/v4"
	"github.com/akamai/terraform-provider-akamai/v12/internal/edgegrid"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/test"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/testutils"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestDataSourceDatasetFieldsRead(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		configPath             string
		expectedRequest        datastream.GetDatasetFieldsRequest
		getDatasetFieldsReturn *datastream.DataSets
		checkFuncs             []resource.TestCheckFunc
		withError              *regexp.Regexp
	}{

		"validate dataset fields response": {
			configPath: "testdata/TestDataSourceDatasetFieldsRead/list_dataset_fields_with_product.tf",
			expectedRequest: datastream.GetDatasetFieldsRequest{
				LogType:   datastream.LogTypeCDN,
				ProductID: "PROD_1",
			},
			getDatasetFieldsReturn: &datastream.DataSets{
				DataSetFields: []datastream.DataSetField{
					{
						DatasetFieldID:          1000,
						DatasetFieldName:        "datasetFieldName_1",
						DatasetFieldJsonKey:     "datasetFieldJsonKey_1",
						DatasetFieldGroup:       "datasetFieldGroup_1",
						DatasetFieldDescription: "datasetFieldDescription_1",
					},
					{
						DatasetFieldID:          1001,
						DatasetFieldName:        "datasetFieldName_2",
						DatasetFieldJsonKey:     "datasetFieldJsonKey_2",
						DatasetFieldGroup:       "datasetFieldGroup_2",
						DatasetFieldDescription: "datasetFieldDescription_2",
					},
					{
						DatasetFieldID:          1002,
						DatasetFieldName:        "datasetFieldName_3",
						DatasetFieldJsonKey:     "datasetFieldJsonKey_3",
						DatasetFieldGroup:       "datasetFieldGroup_3",
						DatasetFieldDescription: "datasetFieldDescription_3",
					},
				},
			},

			checkFuncs: []resource.TestCheckFunc{
				resource.TestCheckResourceAttr("data.akamai_datastream_dataset_fields.test", "dataset_fields.#", "3"),
				resource.TestCheckResourceAttr("data.akamai_datastream_dataset_fields.test", "dataset_fields.0.dataset_field_description", "datasetFieldDescription_1"),
				resource.TestCheckResourceAttr("data.akamai_datastream_dataset_fields.test", "dataset_fields.0.dataset_field_id", "1000"),
				resource.TestCheckResourceAttr("data.akamai_datastream_dataset_fields.test", "dataset_fields.0.dataset_field_json_key", "datasetFieldJsonKey_1"),
				resource.TestCheckResourceAttr("data.akamai_datastream_dataset_fields.test", "dataset_fields.0.dataset_field_name", "datasetFieldName_1"),
				resource.TestCheckResourceAttr("data.akamai_datastream_dataset_fields.test", "dataset_fields.0.dataset_field_group", "datasetFieldGroup_1"),

				resource.TestCheckResourceAttr("data.akamai_datastream_dataset_fields.test", "dataset_fields.1.dataset_field_description", "datasetFieldDescription_2"),
				resource.TestCheckResourceAttr("data.akamai_datastream_dataset_fields.test", "dataset_fields.1.dataset_field_id", "1001"),
				resource.TestCheckResourceAttr("data.akamai_datastream_dataset_fields.test", "dataset_fields.1.dataset_field_json_key", "datasetFieldJsonKey_2"),
				resource.TestCheckResourceAttr("data.akamai_datastream_dataset_fields.test", "dataset_fields.1.dataset_field_name", "datasetFieldName_2"),
				resource.TestCheckResourceAttr("data.akamai_datastream_dataset_fields.test", "dataset_fields.1.dataset_field_group", "datasetFieldGroup_2"),

				resource.TestCheckResourceAttr("data.akamai_datastream_dataset_fields.test", "dataset_fields.2.dataset_field_description", "datasetFieldDescription_3"),
				resource.TestCheckResourceAttr("data.akamai_datastream_dataset_fields.test", "dataset_fields.2.dataset_field_id", "1002"),
				resource.TestCheckResourceAttr("data.akamai_datastream_dataset_fields.test", "dataset_fields.2.dataset_field_json_key", "datasetFieldJsonKey_3"),
				resource.TestCheckResourceAttr("data.akamai_datastream_dataset_fields.test", "dataset_fields.2.dataset_field_name", "datasetFieldName_3"),
				resource.TestCheckResourceAttr("data.akamai_datastream_dataset_fields.test", "dataset_fields.2.dataset_field_group", "datasetFieldGroup_3"),
			},
		},
		"validate dataset fields response AnswerX": {
			configPath: "testdata/TestDataSourceDatasetFieldsRead/list_dataset_fields_answerx_without_product.tf",
			expectedRequest: datastream.GetDatasetFieldsRequest{
				LogType:   datastream.LogTypeAnswerX,
				ProductID: "",
			},
			getDatasetFieldsReturn: &datastream.DataSets{
				DataSetFields: []datastream.DataSetField{
					{
						DatasetFieldID:          1000,
						DatasetFieldName:        "datasetFieldName_1",
						DatasetFieldJsonKey:     "datasetFieldJsonKey_1",
						DatasetFieldGroup:       "datasetFieldGroup_1",
						DatasetFieldDescription: "datasetFieldDescription_1",
					},
					{
						DatasetFieldID:          1001,
						DatasetFieldName:        "datasetFieldName_2",
						DatasetFieldJsonKey:     "datasetFieldJsonKey_2",
						DatasetFieldGroup:       "datasetFieldGroup_2",
						DatasetFieldDescription: "datasetFieldDescription_2",
					},
				},
			},

			checkFuncs: []resource.TestCheckFunc{
				test.NewStateChecker("data.akamai_datastream_dataset_fields.test").
					CheckEqual("dataset_fields.#", "2").
					CheckEqual("dataset_fields.0.dataset_field_description", "datasetFieldDescription_1").
					CheckEqual("dataset_fields.0.dataset_field_id", "1000").
					CheckEqual("dataset_fields.0.dataset_field_json_key", "datasetFieldJsonKey_1").
					CheckEqual("dataset_fields.0.dataset_field_name", "datasetFieldName_1").
					CheckEqual("dataset_fields.0.dataset_field_group", "datasetFieldGroup_1").
					CheckEqual("dataset_fields.1.dataset_field_description", "datasetFieldDescription_2").
					CheckEqual("dataset_fields.1.dataset_field_id", "1001").
					CheckEqual("dataset_fields.1.dataset_field_json_key", "datasetFieldJsonKey_2").
					CheckEqual("dataset_fields.1.dataset_field_name", "datasetFieldName_2").
					CheckEqual("dataset_fields.1.dataset_field_group", "datasetFieldGroup_2").
					Build(),
			},
		},
		"no template EDGE_LOGS by default": {
			configPath: "testdata/TestDataSourceDatasetFieldsRead/list_dataset_fields_default_product.tf",
			expectedRequest: datastream.GetDatasetFieldsRequest{
				LogType:   datastream.LogTypeCDN,
				ProductID: "",
			},
			getDatasetFieldsReturn: &datastream.DataSets{
				DataSetFields: []datastream.DataSetField{},
			},
			checkFuncs: []resource.TestCheckFunc{},
		},
		"empty server response": {
			configPath: "testdata/TestDataSourceDatasetFieldsRead/list_dataset_fields_with_product.tf",
			expectedRequest: datastream.GetDatasetFieldsRequest{
				LogType:   datastream.LogTypeCDN,
				ProductID: "PROD_1",
			},
			getDatasetFieldsReturn: &datastream.DataSets{
				DataSetFields: []datastream.DataSetField{},
			},
			checkFuncs: []resource.TestCheckFunc{
				resource.TestCheckResourceAttr("data.akamai_datastream_dataset_fields.test", "dataset_fields.#", "0"),
			},
		},
		"validation error - invalid log type": {
			configPath: "testdata/TestDataSourceDatasetFieldsRead/list_dataset_fields_invalid_log_type.tf",
			withError:  regexp.MustCompile(`expected log_type to be one of`),
		},
		"validation error - product_id field not supported for non-CDN log type": {
			configPath: "testdata/TestDataSourceDatasetFieldsRead/list_dataset_fields_answerx_with_product.tf",
			withError:  regexp.MustCompile(`product_id field is not supported for log_type`),
		},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			client := edgegrid.NewTestClient()
			if test.withError == nil {
				client.DataStream.On("GetDatasetFields", testutils.MockContext, test.expectedRequest).Return(test.getDatasetFieldsReturn, nil).Times(3)
			}

			step := resource.TestStep{
				Config:      testutils.LoadFixtureString(t, test.configPath),
				ExpectError: test.withError,
			}
			if test.withError == nil {
				step.Check = resource.ComposeAggregateTestCheckFunc(test.checkFuncs...)
			}

			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, NewSubprovider()),
				Steps:                    []resource.TestStep{step},
			})
			client.DataStream.AssertExpectations(t)
		})
	}
}

// TestDataSourceDatasetFieldsReadV4 checks that the V4 list is the field catalog of the DataStream V4 API, which
// includes the environment profile type and the ARL file version fields, and rejects the log types that V4 doesn't serve.
func TestDataSourceDatasetFieldsReadV4(t *testing.T) {
	t.Parallel()

	t.Run("field catalog of the V4 API", func(t *testing.T) {
		t.Parallel()
		testClient := edgegrid.NewTestClient()
		testClient.DataStreamV4.On("ListFields", testutils.MockContext, v4.ListFieldsRequest{StreamType: v4.StreamTypeCDN, ProductID: "PROD_1"}).
			Return(&v4.ListFieldsResponse{Fields: []v4.Field{
				{ID: 2119, Name: new("Environment Profile Type"), JSONKey: new("environmentProfileType"), Group: new("Log information"), Description: new("The profile type of the environment.")},
				{ID: 2120, Name: new("ARL File Version"), JSONKey: new("arlFileVersion"), Group: new("Log information"), Type: new("WebSocket")},
			}}, nil).Times(3)

		resource.UnitTest(t, resource.TestCase{
			ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(testClient, newSubproviderWithConfig(testSubproviderConfig())),
			Steps: []resource.TestStep{{
				Config: testutils.LoadFixtureString(t, "testdata/TestDataSourceDatasetFieldsRead/list_dataset_fields_v4.tf"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.akamai_datastream_dataset_fields.test", "dataset_fields.#", "2"),
					resource.TestCheckResourceAttr("data.akamai_datastream_dataset_fields.test", "dataset_fields.0.dataset_field_id", "2119"),
					resource.TestCheckResourceAttr("data.akamai_datastream_dataset_fields.test", "dataset_fields.0.dataset_field_name", "Environment Profile Type"),
					resource.TestCheckResourceAttr("data.akamai_datastream_dataset_fields.test", "dataset_fields.0.dataset_field_json_key", "environmentProfileType"),
					resource.TestCheckResourceAttr("data.akamai_datastream_dataset_fields.test", "dataset_fields.0.dataset_field_group", "Log information"),
					resource.TestCheckResourceAttr("data.akamai_datastream_dataset_fields.test", "dataset_fields.0.dataset_field_description", "The profile type of the environment."),
					resource.TestCheckResourceAttr("data.akamai_datastream_dataset_fields.test", "dataset_fields.1.dataset_field_id", "2120"),
					resource.TestCheckResourceAttr("data.akamai_datastream_dataset_fields.test", "dataset_fields.1.dataset_field_json_key", "arlFileVersion"),
					resource.TestCheckResourceAttr("data.akamai_datastream_dataset_fields.test", "dataset_fields.1.dataset_field_description", ""),
					resource.TestCheckResourceAttr("data.akamai_datastream_dataset_fields.test", "dataset_fields.0.dataset_field_type", ""),
					resource.TestCheckResourceAttr("data.akamai_datastream_dataset_fields.test", "dataset_fields.1.dataset_field_type", "WebSocket"),
				),
			}},
		})

		testClient.DataStream.AssertExpectations(t)
		testClient.DataStreamV4.AssertExpectations(t)
	})

	t.Run("log type other than CDN is rejected", func(t *testing.T) {
		t.Parallel()
		testClient := edgegrid.NewTestClient()

		resource.UnitTest(t, resource.TestCase{
			ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(testClient, newSubproviderWithConfig(testSubproviderConfig())),
			Steps: []resource.TestStep{{
				Config:      testutils.LoadFixtureString(t, "testdata/TestDataSourceDatasetFieldsRead/list_dataset_fields_v4_answerx.tf"),
				ExpectError: regexp.MustCompile(regexp.QuoteMeta("log_type \"ANSWERX\" isn't supported with `delivery_manager_support = true`")),
			}},
		})

		testClient.DataStream.AssertExpectations(t)
		testClient.DataStreamV4.AssertExpectations(t)
	})

	t.Run("V4 API error", func(t *testing.T) {
		t.Parallel()
		testClient := edgegrid.NewTestClient()
		testClient.DataStreamV4.On("ListFields", testutils.MockContext, v4.ListFieldsRequest{StreamType: v4.StreamTypeCDN, ProductID: "PROD_1"}).
			Return((*v4.ListFieldsResponse)(nil), &v4.Error{Type: "service-unavailable", Status: 503, Title: "Service Unavailable"}).Once()

		resource.UnitTest(t, resource.TestCase{
			ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(testClient, newSubproviderWithConfig(testSubproviderConfig())),
			Steps: []resource.TestStep{{
				Config:      testutils.LoadFixtureString(t, "testdata/TestDataSourceDatasetFieldsRead/list_dataset_fields_v4.tf"),
				ExpectError: regexp.MustCompile(`Service Unavailable`),
			}},
		})

		testClient.DataStream.AssertExpectations(t)
		testClient.DataStreamV4.AssertExpectations(t)
	})
}
