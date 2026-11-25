# RELEASE NOTES

## X.X.X (X X, X)

#### BREAKING CHANGES:














































































#### FEATURES/ENHANCEMENTS:

* mTLS Keystore:
  * Extended `akamai_mtlskeystore_client_certificate_third_party` resource to block deletion of a certificate version 
    that is associated with Delivery Manager environments, in addition to the existing Property Manager association check.
  * Extended `akamai_mtlskeystore_client_certificate_akamai` resource delete operation to block deletion when a certificate 
    version is associated with Delivery Manager environments or Property Manager properties.
  * Added computed `associations_count` and `properties_count` to the `akamai_mtlskeystore_client_certificates` data source,
    providing each client certificate's usage counts.
  * Added the optional `include_associations` argument to the `akamai_mtlskeystore_client_certificate` data source 
    to return Property Manager properties and Delivery Manager environments for each certificate version through `associations`, 
    including `environment_display_name` and `workspace_display_name`.




* Cloud Access
    * Added `akamai_cloudaccess_key_version_associations` data source that returns usage associations for a specific access key version, including both Property Manager properties and Delivery Manager environments.
    * Updated the delete flow for the `akamai_cloudaccess_key` resource to check associations across both Property Manager properties and Delivery Manager environments before allowing version deletion.











* EAA (Beta)
  * The following data sources have been added:
    * `akamai_eaa_app_categories` to list the EAA application categories available on your contract.
    * `akamai_eaa_applications` to list the EAA applications available under a contract.
    * `akamai_eaa_connectors` to list the EAA connectors available under a contract.
    * `akamai_eaa_idps` lists identity providers with their associated directories and directory groups.
    * `akamai_eaa_pops` to list the EAA points of presence available to your account.
    * `akamai_eaa_tls_cipher_suites` to list the TLS cipher suites configured on an EAA application.
  * The following resources have been added:
    * `akamai_eaa_application` to manage EAA applications.
    * `akamai_eaa_ca_certificate` to manage EAA CA certificates.
    * `akamai_eaa_connector` to manage EAA connectors.
    * `akamai_eaa_custom_app_certificate` to manage EAA custom app certificate




























* DataStream
  * (Beta) Added the `delivery_manager_support` argument to the `akamai_datastream` resource and to the `akamai_datastreams` and `akamai_datastream_dataset_fields` data sources:
    * With `delivery_manager_support = true`, a `CDN` stream can monitor Delivery Manager environments through the new `environments` argument, alone or together with properties, and can use the newest data set fields.
    * The `properties` argument is no longer required when `environments` is set.
    * Added the `websocket_dataset_fields` argument, which selects the WebSocket data set fields separately from the general fields in `dataset_fields`. A field ID that general and WebSocket logs share can be listed in both. After import, include the WebSocket fields in the configuration to retain them on updates.
    * Added the `dataset_field_type` attribute, `General` or `WebSocket`, to the fields of the `akamai_datastream_dataset_fields` data source. It is set only with `delivery_manager_support = true`; without it, the attribute is always empty, so don't filter the fields by it.
    * A stream can monitor at most 1,000 properties and environments combined.
    * The `akamai_datastreams` data source lists the properties and environments of every stream, and `akamai_datastream_dataset_fields` lists the newest fields.
    * Adding or changing the argument on an existing stream doesn't modify the stream.
    * Only the `CDN` log type supports it, so the provider returns an error for other log types.
    * The streams are account-wide, so `contract_id` and `group_id` are not allowed with it.
    * To import a stream with the mode enabled, add `,with_delivery_manager_support` to the import ID.
    * The provider detects a stream whose Delivery Manager environments were added outside Terraform: when a refresh, a plan, or a plain-ID import finds them, it reads the whole stream with the DataStream V4 API and records the environments and `delivery_manager_support = true` in the state. For a stream already in the state, it also warns that the stream requires Delivery Manager support, and the plan shows the drift. Streams without environments keep using the V3 API, without an extra request.
  * Added support for the `EDGEWORKERS`, `EDNS` and `GTM` log types in the `akamai_datastream` resource, in the `akamai_datastreams` and `akamai_datastream_activation_history` data sources, and, for `EDNS` and `GTM`, in the `akamai_datastream_dataset_fields` data source:
    * `EDNS` streams take the Edge DNS zone names in the new `zones` argument.
    * `GTM` streams take the GTM property names in the new `gtm_properties` argument.
    * `EDGEWORKERS` streams require `contract_id` and `group_id`, and don't accept `dataset_fields`, `properties`, or `app_sec_configs`.
    * The `akamai_datastreams` data source requires `group_id` for the `EDGEWORKERS` log type, because the API lists `EDGEWORKERS` streams only for a group.
  * Added the `latency_profile` argument to the `akamai_datastream` resource. It selects the latency profile of a `CDN` stream, `FASTER_LATENCY` or `COMPLETENESS`, with or without `delivery_manager_support`:
    * The API accepts it only from accounts in the latency profile program.
    * Only the `CDN` log type supports it; the other log types reject it while planning and are otherwise unchanged.
    * It's sent only on create, so changing it replaces the stream. Existing configurations and states need no change.
  * Changed the provider to drop a stream that was deleted outside Terraform from the state with a warning.
  * Added validation of `delivery_configuration.format` while planning: it must be `JSON` or `STRUCTURED`.












* Edgeworkers
  * Added `akamai_edgeworkers_environments` data source to list environments where an EdgeWorker is attached.
  * Added `akamai_edgeworkers_environment_edgeworker_locations` data source to list ruleset locations where an EdgeWorker is configured within a specific environment version.



















* Cloud Certificates (Beta)
  * Surfaced additional backend validation warnings (e.g. an expired certificate on `akamai_cloudcertificates_lineage` refresh, a staging activation skipped during promotion, a partial `MULTIPLE_STACK` activation, or lineage fields updated from an uploaded certificate) as Terraform diagnostics in the `akamai_cloudcertificates_lineage`/`akamai_cloudcertificates_activation`/`akamai_cloudcertificates_upload` resources and the `akamai_cloudcertificates_lineage` data source.









* DNS
  * Improved validation of `DNSKEY` records in the `akamai_dns_record` resource: `algorithm` now accepts values from `0` to `255`; invalid `flags` produce a clearer error; `protocol` must be between `0` and `255`; and a warning is displayed when a `protocol` other than `3` is configured.









* Image and Video Manager
  * Added support for Delivery Usability - added the read-only `environments` attribute in the `akamai_imaging_policy_set` resource.























* DNS
  * Added plan-level validation for `DS` records in the `akamai_dns_record` resource: `keytag` must be between `0` and `65535`, and `algorithm` and `digest_type` must be between `0` and `255`. Explicit zero values are now accepted.










































* Global
  * Migrated Terraform to version `1.16.7`.


























* General
  * Updated various dependencies. 




















#### BUG FIXES:

* Client Lists
  * Fixed persistent diffs and unnecessary version changes in `akamai_clientlist_list` when equivalent `items.expiration_date` timestamps used different formats, such as `Z` and `+00:00`.
  * Fixed a `Provider produced inconsistent final plan` error in `akamai_clientlist_activation` when `comments`, `notification_recipients`, or `siebel_ticket_id` changed and `version` was unknown during planning, but resolved to its existing value during apply ([I#799](https://github.com/akamai/terraform-provider-akamai/issues/799)).
  * Added a plan-time validation for `akamai_clientlist_list.items.expiration_date`. Non-empty values must be ISO 8601 timestamps with seconds, a time zone, and at most millisecond precision.


* DataStream
  * Fixed the `akamai_datastream` resource rejecting `TAB` in `delivery_configuration.field_delimiter` with the `StreamConfiguration.DeliveryConfiguration.Delimiter: must be a valid value` error. The `STRUCTURED` format now accepts `SPACE` and `TAB`, with or without Delivery Manager support; other values and the `JSON` format behave as before ([I#768](https://github.com/akamai/terraform-provider-akamai/issues/768)).
  * Fixed the validation of the `endpoint` argument of `trafficpeak_connector` in the `akamai_datastream` resource. It rejected endpoints with other query parameters than `table` and `token`, or with the parameters in another order, such as `https://<host>/ingest/event?table=<tablename>&transform=<transform>&token=<token>`, which the API accepts. The endpoint still needs the `table` and `token` parameters.












* DNS
  * Fixed an unexpected diff in the `akamai_dns_record` resource caused by invalid handling of DS digest field.














* Cloud Certificates (Beta)
  * Fixed the `akamai_cloudcertificates_lineage` resource's plan-time name-conflict check incorrectly blocking a terraform plan/apply with a Lineage Name Conflict error whenever a RequiresReplace attribute (e.g. subject, key_specs, sans) changed alongside an explicit, unchanged lineage_name ([I#807](https://github.com/akamai/terraform-provider-akamai/issues/807)).























* DNS
  * Fixed silent data corruption in the `akamai_dns_record` resource for `HINFO` (`hardware`, `software`) and `RP` (`mailbox`, `txt`) records when a field value contained whitespace. For `HINFO`, such values are now quoted, and for `RP`, whitespace is escaped with a backslash, when sent to the API.





























* EdgeWorkers
  * Fixed activation and deactivation polling in the `akamai_edgeworkers_activation` resource to continue waiting for `COMPLETE` when the API returned `DEPLOYED`, instead of reporting an activation or deactivation failure ([I#804](https://github.com/akamai/terraform-provider-akamai/issues/804)).


















#### DEPRECATIONS:

* Cloud Access
  * Deprecated the `akamai_cloudaccess_key_properties` data source. Use `akamai_cloudaccess_key_version_associations` instead.




## 12.0.0 (Nov 4, 2026)

#### BREAKING CHANGES:

* CPS
  * Removed the deprecated `network_configuration.clone_dns_names` field from the `akamai_cps_dv_enrollment` and `akamai_cps_third_party_enrollment` resources and from the `akamai_cps_enrollment` and the `akamai_cps_enrollments` data sources. Use the `network_configuration.enable_for_all_sans` field instead.

* Cloudlets
  * Removed the `akaRuleId` and the `location` fields from the `match_rules` attribute of the `akamai_cloudlets_policy` resource, since it's not possible to reliably reflect these server-generated values in the resource's state without causing an unexpected `terraform plan` diff. Use the `akamai_cloudlets_policy` or `akamai_cloudlets_shared_policy` data source to read them ([I#659](https://github.com/akamai/terraform-provider-akamai/issues/659)).

* GTM
  * Changed the `type`, `ttl`, and the `rdata` attributes in the `static_rr_set` block of the `akamai_gtm_property` resource from optional to required.

* IAM
  * Fixed the `akamai_iam_user` resource so that removing `secondary_email` from the configuration now correctly clears a previously set value on update, instead of silently leaving it unchanged ([I#699](https://github.com/akamai/terraform-provider-akamai/issues/699)).
  * Corrected `secondary_email` to no longer accept an empty string in configuration.

* PAPI
  * Changed the `options` attribute in the `akamai_edge_hostnames` and the `akamai_edge_hostname` data sources from a list to a string.

#### FEATURES/ENHANCEMENTS:

* Appsec
  * Added the `akamai_appsec_behavioral_ddos_profile` resource to manage Behavioral DDoS (BDE) protection profiles within a security configuration.
  * Added the `akamai_appsec_behavioral_ddos_action` resource to manage the action assigned to a BDE profile within a security policy.
  * Added the `akamai_appsec_behavioral_ddos_profile` data source to retrieve details about a specific BDE profile.
  * Added the `akamai_appsec_behavioral_ddos_profiles` data source to list all BDE profiles for a security configuration.
  * Added the `akamai_appsec_behavioral_ddos_action` data source to retrieve the action for a specific BDE profile within a security policy.
  * Added the `akamai_appsec_behavioral_ddos_actions` data source to list all BDE profile actions for a security policy.
  * Changed the following resources to store JSON attributes in state in a normalized form (sorted keys, no extra whitespace) at read time:
    * `akamai_appsec_advanced_settings_attack_payload_logging`
    * `akamai_appsec_advanced_settings_logging`
    * `akamai_appsec_advanced_settings_pragma_header`
    * `akamai_appsec_attack_group`
    * `akamai_appsec_custom_deny`
    * `akamai_appsec_eval_group`
    * `akamai_appsec_eval_penalty_box_conditions`
    * `akamai_appsec_eval_rule`
    * `akamai_appsec_malware_policy`
    * `akamai_appsec_malware_policy_actions`
    * `akamai_appsec_match_target`
    * `akamai_appsec_match_target_sequence`
    * `akamai_appsec_penalty_box_conditions`
    * `akamai_appsec_rate_policy`
    * `akamai_appsec_reputation_profile`
    * `akamai_appsec_rule`
  * Added a caching layer for the `akamai_appsec_rate_policy`, `akamai_appsec_match_target`, and the `akamai_appsec_reputation_profile` resources to reduce API calls.
  * Improved the `akamai_appsec_activations` polling to use progressive backoff instead of a fixed interval, reducing unnecessary API calls.

* Appsec (Beta)
  * Added a new resource `akamai_appsec_script_behavior_rule` - manages Client-Side Protection script behavior rules for a security policy.
  * Added new data sources:
    * `akamai_appsec_script_behavior_rule` - retrieves a single script behavior rule for a security policy.
    * `akamai_appsec_script_behavior_rules` - retrieves all script behavior rules for a security policy.
    * `akamai_appsec_clientside_protection_configuration` - retrieves the CPC configuration for a security policy.
  * Added a new resource:
    * `akamai_appsec_clientside_protection_configuration` - manages Client-side Protection & Compliance (CPC) configuration for a security policy.

* Cloud Certificates (Beta)
  * Added the `akamai_cloudcertificates_renew` action to renew a certificate lineage by creating a new head generation with fresh CSRs for every algorithm.
  * Added the `akamai_cloudcertificates_rollback` action to roll a certificate lineage's production generation back to its previous production generation.
  * Added the `akamai_cloudcertificates_replace_staging` action to replace a certificate lineage's staging generation with its current or previous production generation.
  * Added the `akamai_cloudcertificates_delete_generation` action to permanently delete a single certificate generation from a lineage.
  * Changed paginated data-source behavior to return an error when the API returns a repeated cursor, preventing incomplete results or continued requests with repeated cursors. This affects the `akamai_cloudcertificates_activations`, `akamai_cloudcertificates_activity`, `akamai_cloudcertificates_bindings`, and `akamai_cloudcertificates_lineages` data sources.
  * Replaced the `error_types` string attribute with an `errors` list of `message`/`type` objects on the `akamai_cloudcertificates_activation` resource and the `akamai_cloudcertificates_activation_status` and `akamai_cloudcertificates_activations` data sources.
  * Removed the `total_hostname_count` and `in_progress_hostname_count` attributes from the `akamai_cloudcertificates_activation` resource and the `akamai_cloudcertificates_activation_status` and `akamai_cloudcertificates_activations` data sources, as they are no longer provided by the API.
  * Added the `CONTIGUOUS_US` and `RESERVED_GLOBAL` values for the `geo_class` attribute on the `akamai_cloudcertificates_lineage` resource. Both require `secure_network` to be `ENHANCED_TLS`; this is now enforced at plan time.

* PAPI
  * Added support for the `delivery_policy` attribute and map details in the `akamai_edge_hostnames` and the `akamai_edge_hostname` data sources when `options` is set to `mapDetails`.
  * Added support for the new rule format [`v2026-09-30`](https://techdocs.akamai.com/terraform/docs/rule-format-changes#v2026-09-30). Compared to the previous rule format, the `downloadNotification` behavior is no longer supported.
  * Increased the default timeout of the `akamai_edge_hostname` resource from 45 minutes to 3 hours and removed the 15-retry limit when waiting for edge hostname propagation.

#### BUG FIXES:

* General
  * Marked credential, secret, token, password, and private-key schema attributes as sensitive to prevent Terraform from displaying them in plan and apply output. Affected resources and data sources: `akamai_dns_zone`, `akamai_gtm_property`, `akamai_gtm_domain`, `akamai_iam_api_clients`, `akamai_cloudwrapper_configuration`, `akamai_property_hostnames`, and `akamai_property_rules_builder`. Thanks for reporting this issue, @kta1kri .

* Appsec
  * Fixed the `akamai_appsec_advanced_settings_url_evasion_defense` resource failing with the `Provider produced inconsistent result after apply` error when `bypass_lists` or `rules` were not configured, or when `rules` were added to an existing resource.
  * Added validation to the `akamai_appsec_advanced_settings_url_evasion_defense` resource that rejects an empty `rules` list. Omit `rules` instead.
  * Fixed the `akamai_appsec_advanced_settings_url_evasion_defense` resource failing with `Provider produced inconsistent result after apply` when `rules` were reordered or inserted, as the computed `name` and `description` of a rule were taken from the rule previously at the same position instead of the same `rule_id`.
  * Fixed type mismatch for `config_id` and `version` across all appsec resources by updating internal handling to use `int64`, aligning with EG library type changes.
  * Fixed spurious plan drift for the `akamai_appsec_rate_policy` resource where Terraform detected a change on every plan even when the configuration had not changed. This occurred because the API returns server-assigned fields (`id`, `configId`, `configVersion`) that customers do not write in their HCL config. These fields are now correctly ignored during plan comparison.

* CPS
  * Fixed an issue in the `akamai_cps_dv_enrollment` and `akamai_cps_third_party_enrollment` resources where deletion got stuck until timeout when warnings required acknowledgement. Optional `acknowledge_deletion_warnings` attribute was introduced. It acknowledges deletion warnings when set to `true`. Default is `false`. ([I#759](https://github.com/akamai/terraform-provider-akamai/issues/759)).
  * Fixed an issue where `dns_names` was not set correctly in the `akamai_cps_dv_enrollment` and the `akamai_cps_third_party_enrollment` resources when `enable_for_all_sans` was set to `true`.

* Cloud Certificates (Beta)
  * Fixed the `akamai_cloudcertificates_lineage` resource's plan-time name-conflict check to detect matching names on subsequent pages of API results.
  * Fixed incomplete results from the `akamai_cloudcertificates_activity`, `akamai_cloudcertificates_bindings`, and the `akamai_cloudcertificates_lineages` data sources by following valid pagination cursors after empty pages.

* PAPI
  * Fixed the `akamai_property_activation` resource getting stuck retrying a deactivation indefinitely when the property version had already been deactivated outside Terraform, causing repeated 422 errors and apply timeouts ([I#793](https://github.com/akamai/terraform-provider-akamai/issues/793)).

## 11.1.0 (Sep 30, 2026)

#### FEATURES/ENHANCEMENTS:

* General
  * Migrated to Go `1.26`.
  * Adopted toolchain Go `1.26.8`.
  * Updated various dependencies.
  * Dropped support for `windows/arm` in favour of `windows/arm64` as a result of dropping `windows/arm` in Golang 1.26.

* Appsec
  * Unified configuration version cache in `akamai_appsec_activations` to prevent stale version errors after activation or deactivation.
  * Improved performance by sharing a single cached `GetConfiguration` response between `getActiveConfigVersions` and `getLatestConfigVersion`, 
    eliminating redundant API calls when both are invoked within the same Terraform operation.

* Cloudlets
  * Added the `akaRuleId` field to the `match_rules` JSON of the `akamai_cloudlets_policy` resource (for shared policies) and the `akamai_cloudlets_shared_policy` data source.

* Cloud Certificates (Beta)
  * Replaced the legacy certificate API with the current certificate API. As a result, the `akamai_cloudcertificates_certificate` 
    and `akamai_cloudcertificates_upload_signed_certificate` resources, as well as the `akamai_cloudcertificates_certificate`, `akamai_cloudcertificates_certificates`, 
    and `akamai_cloudcertificates_hostname_bindings` data sources, have been removed.
  * Deprecated the `ccm_certificates` attribute from the `akamai_property` resource's `hostnames` block in favor of the new `ccm_cert_id` attribute 
    for binding a single Cloud Certificates certificate lineage.
  * Added the `akamai_cloudcertificates_activation` resource to promote a certificate lineage's head generation to the STAGING and/or PRODUCTION networks.
  * Added the `akamai_cloudcertificates_lineage` resource to manage the lifecycle of a certificate lineage.
  * Added the `akamai_cloudcertificates_upload` resource to upload signed certificates to a certificate lineage generation.
  * Added the `akamai_cloudcertificates_activation_status` data source to retrieve the status of a certificate lineage activation request.
  * Added the `akamai_cloudcertificates_activations` data source to retrieve the activation history for a certificate lineage with optional result limiting.
  * Added the `akamai_cloudcertificates_activity` data source to retrieve certificate lineage activity history with optional result limiting.
  * Added the `akamai_cloudcertificates_archived_generations` data source to retrieve archived and abandoned certificate generations, ordered oldest first.
  * Added the `akamai_cloudcertificates_bindings` data source to retrieve the hostnames bound to a certificate lineage, with optional filtering by network and sorting.
  * Added the `akamai_cloudcertificates_generation` data source to retrieve a single certificate generation of a certificate lineage.
  * Added the `akamai_cloudcertificates_lineage` data source to retrieve the lineage of a certificate.
  * Added the `akamai_cloudcertificates_lineages` data source to retrieve and filter certificate lineages.

* PAPI
  * Added the `ccm_cert_id`, `ccm_cert_link`, and `ccm_cert_statuses` attributes to the `akamai_property_hostnames` data source 
    to support hostnames bound to a single Cloud Certificates certificate lineage via `ccmCertId`.
  * Added the `ccm_cert_id`, `ccm_cert_link`, and `ccm_cert_statuses` attributes to the `akamai_property` resource's `hostnames` block, 
    allowing a hostname to be bound to a single Cloud Certificates certificate lineage via `ccm_cert_id` as an alternative to `ccm_certificates`.
  * Removed the `zero_trust` behavior from the `v2026-06-09` and `v2026-07-21` rule formats.

#### BUG FIXES:

* Appsec
  * Fixed an issue in the `akamai_appsec_rapid_rules` resource where `terraform plan` reported a spurious in-place update because the `id` attribute was marked as known after apply.

* CPS
  * Fixed the `akamai_cps_dv_validation` and `akamai_cps_upload_certificate` resources to wait until CPS enrollment changes reach an actionable state 
    before handling domain validation, post-verification warnings, and change-management acknowledgements, preventing premature processing.

* DNS
  * Fixed an issue in the `akamai_dns_record` resource where TXT targets longer than 255 characters were rejected with ambiguous error ([I#786](https://github.com/akamai/terraform-provider-akamai/issues/786)).
  * Added validation to reject a trailing dot in `target` for `AKAMAICDN` records in the `akamai_dns_record` resource, preventing an ambiguous API error ([I#664](https://github.com/akamai/terraform-provider-akamai/issues/664)).

* PAPI
  * Fixed validation rules for some fields to be in sync with Property Manager. Validation now uses valid variable-length values ([I#778](https://github.com/akamai/terraform-provider-akamai/issues/778)).

## 11.0.0 (Sep 9, 2026)

#### BREAKING CHANGES:

* ClientLists
  * Marked the `version` attribute in the `akamai_clientlist_activation` resource's schema as `Required` instead of `Computed` ([I#743](https://github.com/akamai/terraform-provider-akamai/issues/743)).

* CPS
  * Updated `akamai_cps_dv_enrollment` and `akamai_cps_third_party_enrollment` resources:
    * Fields `enable_for_all_sans`, `clone_dns_names`, and `dns_names` cannot be provided when `sni_only` is `false`.
    * For SNI-only enrollments, changed the default value of `network_configuration.clone_dns_names` from `false` to `true`.
      Existing SNI-only configurations that explicitly set `clone_dns_names = false` must now also specify `dns_names`.
      New SNI-only configurations should use `enable_for_all_sans = false` with `dns_names` to select specific names.

* GTM
  * Changed the default value of the `dynamic_ttl` attribute in the `akamai_gtm_property` resource from `300` to `60`, aligning it with the API specification ([I#784](https://github.com/akamai/terraform-provider-akamai/issues/784)).

* PAPI
  * Updated the `akamai_cp_code` data source to fetch a single CP code directly when using the new `cp_code_id` attribute, instead of filtering from the full list.
  * Renamed the `name` attribute to `cp_code_name` in the `akamai_cp_code` data source.
  * Added the `cp_code_id` attribute to the `akamai_cp_code` data source as a replacement for passing a CP code ID via the `name` field.
  * Replaced `ErrLookingUpCPCode` error with `ErrLookingUpCPCodeByName` and `ErrLookingUpCPCodeByID` errors for CP code lookup failures by `cp_code_name` and `cp_code_id` in the `akamai_cp_code` data source. 

#### FEATURES/ENHANCEMENTS:

* General
  * Updated various dependencies.

* Appsec
  * Added new resources (Beta):
    * `akamai_appsec_advanced_settings_url_evasion_defense` - allows managing URL Evasion Defense settings.
    * `akamai_appsec_waf_ai_rules` - either manages the AI rule status for a security policy or the action for a specified AI rule.
  * Added new data sources (Beta):
    * `akamai_appsec_advanced_settings_url_evasion_defense` - retrieves URL Evasion Defense settings.
    * `akamai_appsec_waf_ai_rules` - retrieves the AI rule status and available AI rules for a security policy.

* Botman
  * Added new data sources:
    * `akamai_botman_bot_analytics_settings` - retrieves bot analytics settings.
    * `akamai_botman_bot_analytics_settings_values` - lists bot analytics settings values.
  * Added new resource:
    * `akamai_botman_bot_analytics_settings` - updates and creates analytics settings.

* CPS
  * Added the `akamai_cps_force_certificate_renewal` action that allows to force early renewal of CPS certificates. Requires Terraform 1.14 or newer ([I#749](https://github.com/akamai/terraform-provider-akamai/issues/749)).
  * Updated `akamai_cps_dv_enrollment` and `akamai_cps_third_party_enrollment` resources:
    * Added `network_configuration.enable_for_all_sans` and `network_configuration.dns_names` as replacement for `network_configuration.clone_dns_names`.
    * Field `network_configuration` changed from set to list, changing the way the diff is presented.
  * Updated `akamai_cps_enrollment` and `akamai_cps_enrollments` data sources:
    * Added `network_configuration.enable_for_all_sans` and `network_configuration.dns_names`.

* DataStream
  * Added support for `ANSWERX` as `log_type` in the `akamai_datastream` resource and in the `akamai_datastreams`, `akamai_datastream_activation_history`, and `akamai_datastream_dataset_fields` data sources.
  * Added the `service_ids` attribute to the `akamai_datastream` resource and the `akamai_datastreams` data source to manage `AnswerX` service IDs.
  * Added the `akamai_datastream_answerx_service_ids` data source to list available `AnswerX` service IDs for a contract.
  * Added the `log_type` argument to the `akamai_datastream_dataset_fields` data source with support for `CDN` and `ANSWERX`.

* DNS
  * Added the `multi_provider_dnssec` block to the `akamai_dns_zone` resource to support multi-signer DNSSEC configuration. The block contains `enabled` (bool) and `webhook` (string) fields.
  * Added validation requiring `sign_and_serve` to be `true` when `multi_provider_dnssec.enabled` is `true`, matching the Edge DNS API prerequisite for multi-signer DNSSEC.

* PAPI
  * Added support for the new rule format [`v2026-07-21`](https://techdocs.akamai.com/terraform/docs/rule-format-changes#v2026-07-21).
  * Added the `authorization` attribute to the `cert_status` block in the `akamai_property_hostnames` data source and the `akamai_property` resource's `hostnames` block. This attribute exposes domain validation methods available for certificates, including DNS01 and HTTP01 challenge details with their validation status and expiration information.

#### BUG FIXES:

* Appsec
  * Fixed an issue in the `akamai_appsec_url_protection_action` resource where `terraform plan` unnecessarily cloned the security configuration version.

* CPS
  * Fixed the processing of pre-verification warnings in `akamai_cps_dv_enrollment` and `akamai_cps_third_party_enrollment` resources that could result in recoverable errors: a 404 during fetching or a 409 during acknowledgement of pre-verification warnings ([I#765](https://github.com/akamai/terraform-provider-akamai/issues/765)).

* EdgeKV
  * Fixed an issue in the `akamai_edgekv` resource where namespace deletion could fail with an `EKV_9000` error.

* IAM
  * Fixed an issue in the `akamai_iam_api_client` resource where an error was displayed for groups not yet evaluated during plan ([I#780](https://github.com/akamai/terraform-provider-akamai/issues/780)).

* PAPI
  * Fixed an issue in the `akamai_property` resource where configs using the `version_notes` field could show a persistent diff of variables ([I#769](https://github.com/akamai/terraform-provider-akamai/issues/769)).
  * Fixed an issue in the `akamai_property` and `akamai_property_include` resources where modifying rules, if variables were present, could result in additional diff around variables.

#### DEPRECATIONS:

* CPS
  * Deprecated `network_configuration.clone_dns_names` field in `akamai_cps_dv_enrollment` and `akamai_cps_third_party_enrollment` resources
    and `akamai_cps_enrollment` and `akamai_cps_enrollments` data sources.

## 10.4.0 (Jul 29, 2026)

#### FEATURES/ENHANCEMENTS:

* General
  * Updated various dependencies.

* Cloud Certificates (Beta)
  * Added the `geo_class` attribute to the following resources and data sources:
    * `akamai_cloudcertificates_certificate` resource
    * `akamai_cloudcertificates_certificate` data source
    * `akamai_cloudcertificates_certificates` data source

* DataStream
  * Made `contract_id` and `group_id` optional and computed on the `akamai_datastream` resource for CDN log type. Either or both could be omitted when creating or updating CDN streams. Non-CDN log types still require `contract_id` and `group_id`.
  * Fixed an issue where reordering the `properties` list on the `akamai_datastream` resource caused an unnecessary stream update, even though the set of monitored properties was unchanged.

#### BUG FIXES:

* Appsec
  * Fixed an issue in the `akamai_appsec_configuration` resource where `terraform plan` and `terraform apply` were showing spurious diff for `group_id` and `contract_id` after a `terraform import`.
  * Fixed an issue in the `akamai_appsec_activations` resource where `plan` and `apply` were showing spurious diff for `note` after terraform import, caused by the platform appending hostname migration history to the note server-side.
  * Fixed an issue in the `akamai_appsec_custom_rule` resource where `terraform plan` and `terraform apply` were showing spurious diff after `terraform import` or resource create.

* DNS
  * Fixed an issue in the `akamai_dns_record` resource where updates to records with multi-value targets were not handled correctly ([I#767](https://github.com/akamai/terraform-provider-akamai/issues/767)).
  * Fixed an issue in the `akamai_dns_record` resource where updates to CAA records could cause unnecessary diffs due to normalization of the data.

* Edgeworkers
  * Clarified the description of the `local_bundle` field in the `akamai_edgeworker` resource regarding behavior when no value is provided ([I#740](https://github.com/akamai/terraform-provider-akamai/issues/740)).

* GTM
  * Fixed an issue in the `akamai_gtm_domain` data source where an empty `load_servers` list caused a value conversion error.

* PAPI
  * Fixed an issue where importing a property which Enhanced-TLS edge hostname has a missing `certificateID` field (e.g. in Secure by Default flow) would fail processing.

## 10.3.0 (Jul 1, 2026)

#### FEATURES/ENHANCEMENTS:

* General
  * Updated various dependencies.
  * Migrated Terraform to version `1.15.5`.

* ClientLists
  * Added support for the `REQUEST_HEADER_NAME_VALUE` client lists type.

* Cloud Access
  * Added support for the new authentication method `G2O` (Akamai Signature Header Authentication) in the `akamai_cloudaccess_key` resource.

* DataStream
  * Added data source `akamai_datastream_appsec_configs` to list all AppSec configurations.
  * Added support for SIEM/AppSec streams by adding a `log_type` field to the `akamai_datastream` resource. Supported values are `APPSEC` and `CDN`.
  * Added `app_sec_configs` for associating SIEM/AppSec streams with AppSec configurations.
  * Added validation for log-type-specific fields. `CDN` streams require `properties` and `dataset_fields`; `APPSEC` streams require `app_sec_configs`.
  * Added log-type-aware read and import behavior so existing streams can be imported and managed with the `akamai_datastream` resource.
  * Preserved backward compatibility for existing CDN stream configurations by defaulting omitted `log_type` values to `CDN`.

* EdgeKV
  * Improved namespace deletion in the `akamai_edgekv` resource to use the asynchronous EdgeKV API delete flow.
  * Added a customizable `delete` timeout to the `akamai_edgekv` resource (default: 20 minutes).

* PAPI
  * Changed the `enabled` option name to `enable` in the `optimize_text_streaming` behavior in the `v2026-01-09` and the `v2026-02-16` rule formats. This is not a breaking change, as the `optimizeTextStreaming` was not publicly available prior to the Property Manager Catalog 26.3.
  * Added a new optional param to the import id of the `akamai_edge_hostname` resource. It allows to specify the certificate of the imported hostname and save it in the state ([I#338](https://github.com/akamai/terraform-provider-akamai/issues/338)).
  * Added support for the new rule format [`v2026-05-05`](https://techdocs.akamai.com/terraform/docs/rule-format-changes#v2026-05-05). 
  * Added support for the new rule format [`v2026-06-09`](https://techdocs.akamai.com/terraform/docs/rule-format-changes#v2026-06-09).

#### BUG FIXES:

* Appsec
  * Fixed issue in the `akamai_appsec_rapid_rules` resource where `plan` and `apply` were showing diff due to a change in the rule ordering.
  * Fixed `security_policy_id` immutability enforcement by replacing `modifiers.PreventStringUpdate()` with `modifiers.PreventStringUpdateIfKnown("security_policy_id")` in the `akamai_appsec_waf_ruleset` resource, which correctly prevents updates to the field only after it has been set to a known value, avoiding false errors during planning when the value is not yet known ([I#755](https://github.com/akamai/terraform-provider-akamai/issues/755)).
  * Changed the `intelligent_load_shedding` field type from `*intelligentLoadSheddingModel` to `types.Object` in the `akamai_appsec_url_protection_policy` resource, enabling the Terraform Plugin Framework to correctly handle unknown values during plan ([I#760](https://github.com/akamai/terraform-provider-akamai/issues/760)).
  * Updated `intelligent_load_shedding.custom_criteria` field in the `akamai_appsec_url_protection_policy` resource, to ensure the state correctly remains null when the field is not configured, preventing unintended drift and errors during plan when the API returns an empty list for this field.
  * Changed the size and uniqueness validators of `hostname_paths` and `paths` attributes in the `akamai_appsec_url_protection_policy` resource, to not allow empty paths lists in `hostname_paths` and to ensure that all paths are unique, preventing API errors during apply when empty or duplicate paths are provided.

* Cloud Access
  * Fixed issue in the `akamai_cloudaccess_key` resource that using variables to pass credentials could break the processing ([I#750](https://github.com/akamai/terraform-provider-akamai/issues/750)).

* DNS
  * Fixed problem when removing quotation marks in TXT records does not count as infrastructure change 
    ([I#665](https://github.com/akamai/terraform-provider-akamai/issues/665)) and ([PR#684](https://github.com/akamai/terraform-provider-akamai/pull/684)).
  * Fixed typo in the NormalizeTarget error message ([PR#722](https://github.com/akamai/terraform-provider-akamai/pull/722)).

* IAM
  * Fixed a value conversion error in the `akamai_iam_api_client` resource that occurred when `api_access.apis` elements were unknown at plan ([I#744](https://github.com/akamai/terraform-provider-akamai/issues/744)).

* mTLS Truststore
  * Fixed an issue in the `akamai_mtlstruststore_ca_set_activation` resource where the `created_date` attribute was incorrectly preserved from a previous activation when activating a new version ([I#729](https://github.com/akamai/terraform-provider-akamai/issues/729)).

* PAPI
  * Recreate edge hostname automatically when the associated certificate changes in the `akamai_edge_hostname` resource ([I#338](https://github.com/akamai/terraform-provider-akamai/issues/338)).

## 10.2.0 (May 13, 2026)

#### FEATURES/ENHANCEMENTS:

* General
  * Removed examples from the `/examples` directory in favor of use-case driven templates. See [Terraform templates](https://github.com/akamai/terraform-templates) for more information.
  * Updated various dependencies.

* Appsec
  * Added support for a new action, `deny_custom_{custom_deny_id}`, in the `penalty_box_action` field. This applies to the `akamai_appsec_eval_penalty_box` and `akamai_appsec_penalty_box` resources.
  * Added the `apply_account_protection_controls` field to the `akamai_appsec_security_policy_protections` data source to allow displaying account protection controls when fetching the security policy protections.

* Appsec (Beta)
  * Excluded `none` attack groups and rules when importing the `akamai_appsec_waf_ruleset` resource.

* Edgeworkers
  * Added support for the `auto_pin` attribute (set to `true` by default) in the `akamai_edgeworkers_activation` resource ([I#734](https://github.com/akamai/terraform-provider-akamai/issues/734)).
  * Extended the import ID for the `akamai_edgeworkers_activation` resource to optionally accept `auto_pin` as a third colon-separated argument `edgeworker_id:network[:auto_pin]`.
  
* mTLS Truststore
  * Added the `ca_set_statuses` attribute to the `akamai_mtlstruststore_ca_sets` data source that enables filtering CA sets by status (`NOT_DELETED`, `DELETING`, `DELETED`).
  * Updated the description in the `akamai_mtlstruststore_ca_set_activities` data source with the following activity types: `REMOVE_CA_SET`, `REMOVE_CA_SET_VERSION`, and `DELETE_CA_SET_VERSION`.
  * Added the `removal_date` attribute to the `akamai_mtlstruststore_ca_sets` data source.
  * Added the `removal_date`, `version_removal_date`, `status`, and `version_status` attributes to the `akamai_mtlstruststore_ca_set` data source.
  * Added the `removal_date`, `status`, and `ca_set_version_statuses` attributes to the `akamai_mtlstruststore_ca_set_versions` data source. The `ca_set_version_statuses` attribute enables filtering CA set versions by status, either `NOT_DELETED` or `DELETED`.

* PAPI
  * Added new data sources:
    * `akamai_edge_hostname` - fetches specific edge hostname details by its ID.
    * `akamai_edge_hostnames` - lists all edge hostnames available under a contract.

* Reporting Groups (Beta)
  * Added a new resource:
    * `akamai_reportinggroups_group` - allows managing reporting group for properties.
  * Added new data sources:
    * `akamai_reportinggroups_cp_code` - retrieves details of a CP code.
    * `akamai_reportinggroups_cp_codes` - lists detailed information about CP codes available within your account and contract.
    * `akamai_reportinggroups_group` - retrieves details of a reporting group.
    * `akamai_reportinggroups_groups` - lists detailed information about reporting groups available for your account and contract.

#### BUG FIXES:

* Appsec
  * (Beta) Marked all the protection controls attributes in the `akamai_appsec_security_policy_protections` resource's schema as `Required` instead of `Optional` to address problem with unintended disabling of protections in the security policy.

* Datastream
  * Fixed an idempotency issue in the `akamai_datastream` resource where the `sampling_percentage` attribute was causing unnecessary diffs. The attribute is now marked as `Computed` to properly handle server-side defaults.

## 10.1.0 (Apr 1, 2026)

#### FEATURES/ENHANCEMENTS:

* General
    * Migrated to Go `1.25`.
    * Updated various dependencies.

* Appsec (Beta)
  * Added the `akamai_appsec_url_protection_policy` data source to read details of a URL protection policy for a security configuration.
  * Added the `akamai_appsec_url_protection_policies` data source to list URL protection policies for a security configuration.
  * Added the `akamai_appsec_url_protection_policies_actions` and `akamai_appsec_url_protection_policy_actions` data sources to support URL protection policy actions.
  * Added the `akamai_appsec_url_protection_policy` resource to support URL protection policies.
  * Added the `akamai_appsec_url_protection_action` resource to manage actions for URL protection policies.
  * Added the `apply_url_protection_controls` field to the `akamai_appsec_security_policy_protections` data source.
  * Added the `akamai_appsec_security_policy_protections` resource to manage all or any subset of protection flags for a security policy.
  * Added the `akamai_appsec_waf_ruleset` data source.
  * Added the `akamai_appsec_waf_ruleset` resource to manage rules and attack groups.

* Cloud Access
  * Added support for a new authentication method `VP_QUEUE_IT` in the `akamai_cloudaccess_key` resource.
  * Removed the possibility to specify `additional_cdn` and made the `cloud_access_key_id` argument optional for the `AVM_CLOUDINARY` authentication method in the `akamai_cloudaccess_key` resource.

* Cloud Certificates (Beta)
  * Added support for the `P-384` key size in the ECDSA certificates.
  * Added support for the `STANDARD_TLS` secure network type in the `akamai_cloudcertificates_certificate` resource. The `secure_network` attribute now accepts both `ENHANCED_TLS` and `STANDARD_TLS` values.
  * Added `renew_before_expiration_days`, `renew_pending`, and `auto_renew` attributes to the `akamai_cloudcertificates_certificate` resource to support automatic certificate renewal.
    When `renew_before_expiration_days` is set and the certificate is within the renewal threshold, `renew_pending` becomes `true`. Setting `auto_renew` to `true` triggers automatic resource replacement when renewal is pending.
  * Enhanced `base_name` updates to use the same renewal chain logic as creation, ensuring unique certificate names when previous instances exist.

* GTM
  * Added support for the `state_change_notification_webhook` attribute object in the `akamai_gtm_property` resource.

* PAPI
  * Added support for a new field `https_service_binding` in the `akamai_edge_hostname` resource to enable HTTPS service binding per edge hostname.
  * Added support for the new rule format [`v2026-02-16`](https://techdocs.akamai.com/terraform/docs/rule-format-changes#v2026-02-16).

#### BUG FIXES:

* Appsec
  * Reverted the previous removal of the `output_text` attribute from all resources and data sources ([I#738](https://github.com/akamai/terraform-provider-akamai/issues/738)).

* ClientLists
  * Reverted the previous removal of the `output_text` attribute from `akamai_clientlist_list` and `akamai_clientlist_lists` data sources ([I#738](https://github.com/akamai/terraform-provider-akamai/issues/738)).

* Cloud Certificates (Beta)
  * Fixed a misleading error when importing `akamai_cloudcertificates_upload_signed_certificate` without specifying `acknowledge_warnings` in the import ID while the Terraform config has `acknowledge_warnings = true`.
    The resource now returns a clear error explaining that the flag is toggled on an already-uploaded certificate and prompts the user to verify the import ID format: `certificateID[,acknowledge_warnings]`.

* Network Lists
  * Reverted the previous removal of the `output_text` attribute from the `akamai_networklist_network_lists` data source ([I#738](https://github.com/akamai/terraform-provider-akamai/issues/738)).

## 10.0.0 (Feb 25, 2026)

#### BREAKING CHANGES:

* AppSec
  * Removed the `output_text` attribute from all resources and data sources.

* ClientLists
  * Marked the `version` attribute in the `akamai_clientlist_activation` resource's schema as `Computed` instead of `Required`.
  * Removed the `output_text` attribute from `akamai_clientlist_list` and `akamai_clientlist_lists` data sources.

* Network Lists
  * Removed the `output_text` attribute from the `akamai_networklist_network_lists` data source.

* PAPI
  * Removed the `secret_key` and `api_key` attributes from the `visitor_prioritization_queue_it` behavior for these rule formats: `v2025-05-30`, `v2025-07-07`, `v2025-09-09`, and `v2025-10-16`. These attributes aren't available anymore when defining rules in JSON format or when using the `akamai_property_rules_builder` data source with the corresponding rule format blocks.

#### FEATURES/ENHANCEMENTS:

* General
  * Updated various dependencies.

* Cloud Certificates (Beta)
  * Added support for replacing certificates with a non-empty `base_name` using the `terraform apply -replace akamai_cloudcertificates_certificate.<certificate name>` command.
  * As of this release, it is strongly recommended to define the `akamai_cloudcertificates_certificate` resource with the `lifecycle` block set to `create_before_destroy = true` to ensure the correct order of operations during certificate renewal.

* CPS
  * Added the `pre_verification_warnings` and `post_verification_warnings` attributes to the `akamai_cps_enrollment` data source. If present, these contain details about warnings for the given enrollment ([I#644](https://github.com/akamai/terraform-provider-akamai/issues/644)).

* IAM
  * Added support for retrieving the IAM role by `role_name` in the `akamai_iam_role` data source ([I#690](https://github.com/akamai/terraform-provider-akamai/issues/690)).

* PAPI
  * Added support for the new rule format [`v2026-01-09`](https://techdocs.akamai.com/terraform/docs/rule-format-changes#v2026-01-09).
  * Introduced support for the `api_key_cam_guid`, `additional_headers_mode`, and `additional_headers_list` attributes in the `visitor_prioritization_queue_it` behavior for these rule formats: `v2025-05-30`, `v2025-07-07`, `v2025-09-09`, and `v2025-10-16`. These attributes are available when defining rules in JSON format or when using the `akamai_property_rules_builder` data source with the corresponding rule format blocks.

#### BUG FIXES:

* DNS
  * Allowed setting the `ttl` field to `0` in the `akamai_dns_record` resource ([I#682](https://github.com/akamai/terraform-provider-akamai/issues/682)).

* GTM
  * Added support for recreating the `akamai_gtm_domain` resource when the `name` field is modified ([I#626](https://github.com/akamai/terraform-provider-akamai/issues/626)).
  * Added support for recreating the `akamai_gtm_property`, `akamai_gtm_resource`, `akamai_gtm_geomap`, `akamai_gtm_datacenter`,`akamai_gtm_cidrmap`, and `akamai_gtm_asmap` resources when the `domain` field is modified.

* PAPI
  * Added verification that the product exists in the contract before creating a CP code in the `akamai_cp_code` resource ([I#706](https://github.com/akamai/terraform-provider-akamai/issues/706)).

* PAPI Domain Ownership Validation (Beta)
  * Fixed a bug where validation timeouts caused a misleading warning to appear even when no domains were validated in the `akamai_property_domainownership_validation` resource. Warnings are now limited to partial success cases and list the validated domains.
  * Relaxed validation for the `akamai_property_domainownership_validation` resource to allow `SYSTEM` and `MANUAL` validation methods for domains that have already been validated ([I#732](https://github.com/akamai/terraform-provider-akamai/issues/732)).
  * Fixed a bug that allowed using a different validation method for domains that were already validated with another validation method.

## 9.3.0 (Jan 21, 2026)

#### FEATURES/ENHANCEMENTS:

* General
  * Migrated to Go `1.24`.
  * Migrated Terraform to version 1.13.5.
  * Updated various dependencies.

* ClientLists
  * Added support for the `DOMAIN` client list type.

* Cloud Access
  * Added support for the new authentication method, Akamai Video Manager Cloudinary (`AVM_CLOUDINARY`), in the `akamai_cloudaccess_key` resource.

* DataStream
  * Added new attributes to the `akamai_datastream` resource:
    * `sampling_percentage` (optional) — specifies the percentage of data (1–100) that the stream sends to the destination. A value of `1` means only 1% of the data is sent. If not specified, the stream sends 100% of the data by default.
    * `integration_type` (computed, read-only) — displays the integration mode returned by the API, such as `PM_DEPENDENT`, `HYBRID`, or `DS_MANAGED`, at the property and stream levels. This attribute value is automatically populated only when present in the API response. If the API response doesn't include an integration type, this value won't be set in the Terraform state.
  * Added a new computed attribute `integration_type` to the `akamai_datastreams` data source.

* PAPI
  * Added the `akamai_property_account_hostnames` data source, which allows listing all hostnames for the account. Available filters include:
    * `contract_id`
    * `group_id`
    * `hostname`
    * `cname_to`
    * `network`
  * Added the `akamai_property_hostname_audit_history` data source, which allows fetching a detailed record of all modifications made to a property hostname.
  * Added basic format validation for the `edge_hostname_id` and `property_id` attributes in the `akamai_property_hostname_bucket` resource, ensuring values match the expected ID patterns, optional `ehn_` or `prp_` prefix followed by digits.
  * Added new fields `mtls` and `tls_configuration` to the `akamai_property` resource, which are optional for CCM hostnames.
  * Added support for the Cloud Certificate Manager (CCM) data in the `akamai_property_hostnames` data source. The following attributes are now available on each object in the `hostnames` list:
    * `ccm_certificates`
    * `ccm_cert_status`
    * `mtls`
    * `tls_configuration`

* PAPI Domain Ownership Validation (Beta)
  * Added a new resource, `akamai_property_domainownership_late_validation`, which enables late domain ownership validation for properties whose hostnames have not yet been validated.
  * Added the `domain_ownership_verification` attribute to the `akamai_property_hostnames` data source, containing the domain validation details.
  * Changed the `validation_method` field in the `akamai_property_domainownership_validation` resource from `Optional` to `Required`.

#### BUG FIXES:

* AppSec
  * Fixed state handling in the `akamai_appsec_custom_deny` resource when `GetCustomDeny` returns `404 Not Found` for the latest configuration version, the resource is removed from the state so Terraform can recreate it on the next apply.
  * Added validation to the `akamai_appsec_rule` resource to prevent `rule_action` from being set to "none" when a non-empty `condition_exception` is provided.
  * Fixed a state issue in the `akamai_appsec_activations` resource on failed activation.

* Cloudlets
  * Removed the `akaRuleId` and `location` fields from the `match_rules` JSON payload to avoid API validation errors when updating Akamai Cloudlets policies ([I#688](https://github.com/akamai/terraform-provider-akamai/issues/688)).

* CPS
  * Allowed update of the `exclude_sans` field in the `akamai_cps_third_party_enrollment` resource.

* GTM
  * Fixed an issue in the `akamai_gtm_property` resource where failed property creation now marks the resource as tainted, ensuring it can be recreated during the next `terraform apply` ([I#613](https://github.com/akamai/terraform-provider-akamai/issues/613)).

* PAPI
  * Relaxed too strict validation of edge hostname domain prefixes in the `akamai_edge_hostname` resource, allowing now to start the domain prefix with a digit ([I#668](https://github.com/akamai/terraform-provider-akamai/issues/668)).
  * Fixed a bug where the Terraform provider crashed when using `edge_hostname_id` without the `ehn_` prefix in the `akamai_property_hostname_bucket` resource.

## 9.2.0 (Nov 13, 2025)

#### FEATURES/ENHANCEMENTS:

* AppSec
  * Updated the `akamai_appsec_activations` resource to support moving hostnames between security configurations during activation.

* [IMPORTANT] Cloud Certificates (Beta)
  * Added new resources:
    * `akamai_cloudcertificates_certificate` - manages the lifecycle of a cloud certificate.
    * `akamai_cloudcertificates_upload_signed_certificate` - uploads a PEM-encoded signed certificate and optionally a trust chain for a cloud certificate.
  * Added new data sources:
    * `akamai_cloudcertificates_certificate` - reads a cloud certificate.
    * `akamai_cloudcertificates_certificates` - lists cloud certificates.
    * `akamai_cloudcertificates_hostname_bindings` - lists hostname bindings for available cloud certificates.
  * Added support for the `Akamai-RateLimit-Next` header when the status is `429 Too Many Requests`.

* DataStream
  * Added support for the `S3-Compatible`, `TrafficPeak`, and `Dynatrace` destinations.
  * Migrated the DataStream API from `V2` to `V3` for `CDN` log types. Other log types available in the `V3` API (`eDNS`, `GTM`, and `Edgeworkers`) are not yet supported.

* Edgeworkers
  * Added the possibility to fetch an `EdgeWorker` by name ([I#679](https://github.com/akamai/terraform-provider-akamai/issues/679)).

* [IMPORTANT] PAPI Domain Ownership Validation (Beta)
  * Added new resources:
    * `akamai_property_domainownership_domains` - adds and deletes ownership claims for given domains.
    * `akamai_property_domainownership_validation` - validates or invalidates domains.
  * Added new data sources:
    * `akamai_property_domainownership_domain` - reads details of a given domain.
    * `akamai_property_domainownership_domains` - reads details for all the domains.
    * `akamai_property_domainownership_search_domains` - searches for domains details.

* PAPI
  * Added support for the new rule format `v2025-10-16`. The list of changes can be found [here](https://techdocs.akamai.com/terraform/docs/rule-format-changes#v2025-10-16).
  * Added support for hostnames bound to CCM certificates (`cert_provisioning_type` = `CCM`) in the `akamai_property` resource.

#### BUG FIXES:

* AppSec
  * Added logic in the `akamai_appsec_activations` resource to skip creating or updating the activation resource if the version is already active or is pending activation.

* IAM
  * Fixed handling of unknown values in the `akamai_iam_api_client` resource causing "Value Conversion Error" when set conditionally ([I#678](https://github.com/akamai/terraform-provider-akamai/issues/678)).

* PAPI
  * Fixed a bug where the Terraform provider crashed when trying to update a property activation with an empty contact ([I#707](https://github.com/akamai/terraform-provider-akamai/issues/707)).

## 9.1.0 (Oct 15, 2025)

#### FEATURES/ENHANCEMENTS:

* General
  * Updated transitive dependency `github.com/go-jose/go-jose/v4 to v4.1.2` to address a reported security vulnerability.

* Appsec
  * Added a new data source:
    * `data_akamai_appsec_custom_rules_usage`
  * Improved the functionality of the `akamai_appsec_custom_rule` by preventing the deletion of a custom rule that is active or in use by security policies.

* Botman
  * Improved the functionality of the `akamai_bot_category_action` and `akamai_botman_bot_detection_action` resources to handle a scenario when a resource is deleted in the backend but still exists in the state file.

* Cloud Access
  * Added support for the new authentication method, Akamai Object Storage (`AOS4_HMAC_SHA256`), in the `akamai_cloudaccess_key` resource.

* mTLS Keystore (Beta):
  * Added support for the `preferred_ca` in the `akamai_mtlskeystore_client_certificate_akamai` resource.
  * Added support for the manual rotation of client certificates in the `akamai_mtlskeystore_client_certificate_akamai` resource.

* mTLS Truststore (Beta):
  * Added the new optional `association_type` parameter to the `akamai_mtlstruststore_ca_set_associations` datasource. It allows filtering associations by type.
   Possible values are `enrollments` or `properties`. If not specified, both types of associations are returned.
  * Added a warning when deleting a CA set activation if the version is already deleted.
  * Enhanced validation rules for specific fields across data sources and resources:
    * The `name` field allows only letters, numbers, hyphens, percents, dots, and underscores, and must be between 3 and 64 characters long. It applies to the `akamai_mtlstruststore_ca_set` resource and these data sources:
      * `akamai_mtlstruststore_ca_set_activities`
      * `akamai_mtlstruststore_ca_set_associations`
      * `akamai_mtlstruststore_ca_set_certificates`
      * `akamai_mtlstruststore_ca_set_versions`
      * `akamai_mtlstruststore_ca_set`
      * `akamai_mtlstruststore_ca_sets`
    * The `ca_set_name` field allows only letters, numbers, hyphens, percents, dots, and underscores, and must be between 3 and 64 characters long. It applies to the `akamai_mtlstruststore_ca_set_activation` and `akamai_mtlstruststore_ca_set_activations` data sources.
    * The `name_prefix` field, when specified in the `akamai_mtlstruststore_ca_sets` data source, allows only letters, numbers, hyphens, percents, dots, and underscores, and can be between 1 and 64 characters long.
    * The `description` and `version_description` fields, when specified in the `akamai_mtlstruststore_ca_set` resource, must be between 1 and 255 characters long.
    * Additional validations for the fields in the `akamai_mtlstruststore_ca_set_activations` data source:
      * The `network` field allows only `STAGING` or `PRODUCTION`.
      * The `status` field allows only `IN_PROGRESS`, `COMPLETE`, or `FAILED`.
      * The `type` field allows only `ACTIVATE`, `DEACTIVATE`, or `DELETE`.
 * Fixed validation in the `akamai_mtlstruststore_ca_set` resource to not create more than 100 versions.

* PAPI
  * Added support for the new rule format [`v2025-09-09`](https://techdocs.akamai.com/terraform/docs/rule-format-changes#v2025-09-09).
  * Increased the default `timeout_for_activation` in the `akamai_property_hostname_bucket` resource from 50 minutes to 120 minutes.

#### BUG FIXES:

* Appsec
  * Fixed a bug where updating `notification_emails` along with other activation fields caused a `notification_emails not found` error in the `akamai_appsec_activations` resource.
  * Fixed a bug where the Terraform provider doesn't create a new config version but tries to update it ([I#653](https://github.com/akamai/terraform-provider-akamai/issues/653)).
  * Modified the `akamai_appsec_ip_geo` resource to fix empty lists in the `ip_controls`, `geo_controls`, and `asn_controls` fields ([I#697](https://github.com/akamai/terraform-provider-akamai/issues/697)).

## 9.0.1 (Sep 08, 2025)

#### BUG FIXES:

* General
  * Updated various dependencies to resolve an issue with retrieving the configuration schema from the Terraform provider ([I#694](https://github.com/akamai/terraform-provider-akamai/issues/694)).

## 9.0.0 (Sep 04, 2025)

#### BREAKING CHANGES:

* Appsec
  * Made the following changes in the `akamai_appsec_ip_geo` data source and resource:
    * Replaced the `ip_network_lists` field with the `ip_controls` object containing `action` and `ip_network_lists`.
      The `action` blocks requests from a specified IP with a `deny` or `custom_deny` action in `block` mode. If no `action` is specified, it defaults to `deny`.
    * Replaced the `geo_network_lists` field with the `geo_controls` object containing `action` and `geo_network_lists`.
      The `action` blocks requests from a specified Geo with a `deny` or `custom_deny` action in `block` mode. If no `action` is specified, it defaults to `deny`.
    * Replaced the `asn_network_lists` field with the `asn_controls` object containing `action` and `asn_network_lists`.
      The `action` blocks requests from a specified ASN with a `deny` or `custom_deny` action in `block` mode. If no `action` is specified, it defaults to `deny`.

* DNS
  * Updated the `akamai_dns_record_set` data source and fixed an issue with the swapped `host` and `name` attributes.

#### FEATURES/ENHANCEMENTS:

* [IMPORTANT] Account Protection (Beta):
  * Added new data sources:
    * `akamai_apr_protected_operations`
    * `akamai_apr_general_settings`
    * `akamai_apr_user_risk_response_strategy`
    * `akamai_apr_user_allow_list`
  * Added new resources:
    * `akamai_apr_protected_operations`
    * `akamai_apr_general_settings`
    * `akamai_apr_user_risk_response_strategy`
    * `akamai_apr_user_allow_list`

* [IMPORTANT] API Definitions (Beta):
  * Added new resources:
    * `akamai_apidefinitions_api` - creates, reads, updates, deletes, and imports API configuration.
    * `akamai_apidefinitions_activation` - activates and imports API activation configuration.
    * `akamai_apidefinitions_resource_operations` - creates, reads, updates, deletes, and imports API resource operations.
  * Added new data sources:
    * `akamai_apidefinitions_api` - reads API configuration.
    * `akamai_apidefinitions_resource_operations` - reads API resource operations configuration.
    * `akamai_apidefinitions_openapi` - maps an OpenAPI/Swagger file to API configuration.

* Appsec
  * Added new data sources:
    * `data_akamai_appsec_advanced_settings_ase_penalty_box`
    * `data_akamai_appsec_advanced_settings_ja4_fingerprint`
  * Added new resources:
    * `resource_akamai_appsec_advanced_settings_ase_penalty_box`
    * `resource_akamai_appsec_advanced_settings_ja4_fingerprint`
  * Added a new field `include_ja4_fingerprint_to_siem` to the `resource_akamai_appsec_siem_settings`.
  * Added support for challenge actions in the `resource_akamai_appsec_rate_policy_action` resource.
  * Made the following changes in the `akamai_appsec_ip_geo` data source and resource:
    * Added the `block_action` field to block requests with a 'deny' or 'custom_deny' action in IP/GEO except from the `allowedLists` in 'allow' mode. If no action is specified, it defaults to 'deny'.
    *  Changed the `Type` to `TypeSet` to allow only distinct values for `exception_ip_network_lists`.
  * Added the `include_expiry_details` attribute to the `akamai_appsec_rapid_rules` data source to fetch expiration information for rapid rules. If a rapid rules has an expiry date set, it fills out the `expired` and `expire_in_days` attributes with appropriate values.

* ClientLists
  * Added support for `USER` type client lists in the `data_akamai_clientlist_lists` data source and `resource_akamai_clientlists_list` resource.
  * Added a new data source `data_akamai_clientlist_list` – gets specific client list details.
  * Increased timeout for the `resource_akamai_clientlists_list_activation` resource to 30 minutes.

* CPS
  * Increased default timeout for `akamai_cps_third_party_enrollment` and `akamai_cps_dv_enrollment` resources from 20 minutes to 1 hour to avoid erroring out during deletion. It is not recommended to use timeout values lower than 1 hour.

* mTLS Keystore (Beta):
  * Added the `created_by` and `created_date` fields to the `akamai_mtlskeystore_client_certificate_third_party` resource.

* [IMPORTANT] mTLS Truststore (Beta):
  * Added new resources:
    * `akamai_mtlstruststore_ca_set` - manages lifecycle of a CA set and its version.
    * `akamai_mtlstruststore_ca_set_activation` - manages lifecycle of a CA set version activation.
  * Added new data sources:
    * `akamai_mtlstruststore_ca_set` - reads a CA set.
    * `akamai_mtlstruststore_ca_set_activation` - reads an activation for a CA set.
    * `akamai_mtlstruststore_ca_set_activations` - reads CA set activations.
    * `akamai_mtlstruststore_ca_set_activities` - lists CA set activities.
    * `akamai_mtlstruststore_ca_set_associations` - reads a list of properties and enrollments using a CA set.
    * `akamai_mtlstruststore_ca_set_certificates` - retrieves the list of CA set certificates for a specified version, or for the latest version if none is provided.
    * `akamai_mtlstruststore_ca_set_versions` - lists CA set versions.
    * `akamai_mtlstruststore_ca_sets` - reads CA sets.

#### BUG FIXES:

* Appsec
  * Fixed an issue in the `resource_akamai_appsec_rapid_rules` resource attribute related to not accepting values from variables.
  * Fixed an issue in the `resource_akamai_appsec_rapid_rules` resource where modifications did not create a new version of the security configuration if the current configuration was read-only.

* Datastream
  * Fixed handling of the `2051` data field in `resource_akamai_datastream` when `collect_midgress` is set to `true` ([I#671](https://github.com/akamai/terraform-provider-akamai/issues/671)).
  * Fixed a discrepancy of computed fields (`stream_version`, `latest_version`, `modified_by`, `modified_date`) when updating them in the output after apply.

* PAPI
  * Fixed an issue in the `akamai_edge_hostname` resource where the resource was successfully created in the backend,
  but the Terraform Provider returned errors such as "inconsistent result after apply" or "unable to find an edgehostname" ([I#658](https://github.com/akamai/terraform-provider-akamai/issues/658)) and ([I#681](https://github.com/akamai/terraform-provider-akamai/issues/681)).

## 8.1.0 (Aug 06, 2025)

#### FEATURES/ENHANCEMENTS:

* General
  * Updated various dependencies.

* ClientLists
  * Added deactivation per network on destroy to `resource_akamai_clientlists_list_activation`.
  * Migrated from terraform-plugin-sdk to terraform-plugin-framework for `data_akamai_clientlist_lists.go`.

* GTM
  * Added new optional parameters to the `akamai_gtm_domain` resource's import ID. It allows specifying the imported domain's contract and group and save them in the state ([I#631](https://github.com/akamai/terraform-provider-akamai/issues/631)).

* mTLS Keystore (Beta):
    * Added new data sources:
        * `akamai_mtlskeystore_account_ca_certificates` - lists CA certificates under the account.
        * `akamai_mtlskeystore_client_certificate` - reads client certificate with its versions.
        * `akamai_mtlskeystore_client_certificates` - lists client certificates under the account.
    * Added new resources:
        * `akamai_mtlskeystore_client_certificate_akamai` - manages the Akamai flow for client certificates.
        * `akamai_mtlskeystore_client_certificate_third_party` - manages third-party client certificates.
        * `akamai_mtlskeystore_client_certificate_upload` - uploads a signed third-party certificate version.

* PAPI
  * Added support for the new rule format `v2025-05-30`. The list of changes can be found [here](https://techdocs.akamai.com/terraform/docs/rule-format-changes#v2025-05-30).
  * Added support for the new rule format `v2025-07-07`. The list of changes can be found [here](https://techdocs.akamai.com/terraform/docs/rule-format-changes#v2025-07-07).

## 8.0.0 (May 28, 2025)

#### BREAKING CHANGES:

* Appsec
  * Renamed the `clientIdentifier` field to `clientIdentifiers` and changed its type from a string to a list of strings in the `rate_policy` attribute of the `akamai_appsec_rate_policy` resource.

* DNS
  * Added support for full deletion of the `akamai_dns_zone` resource ([I#517](https://github.com/akamai/terraform-provider-akamai/issues/517)).

* EdgeKV
  * Added removal of the corresponding namespace in the `akamai_edgekv` resource.
    It can be removed only if there are no items in it. Otherwise, an error is returned.

* PAPI
  * Modified the `akamai_edge_hostname` resource - replaced the no-op destroy operation with fully developed delete ([I#504](https://github.com/akamai/terraform-provider-akamai/issues/504)).

#### FEATURES/ENHANCEMENTS:

* General
  * Updated various dependencies.

* Appsec
  * Suppressed the `PenaltyBoxDuration` field change if a value wasn't set in config for the `akamai_appsec_rate_policy` resource. Defaults to `TEN_MINUTES`.

* Cloudlets
  * Added warnings to the `akamai_cloudlets_application_load_balancer` and `akamai_cloudlets_application_load_balancer_activation` resources informing that deleting these resources only removes them from the state file ([I#610](https://github.com/akamai/terraform-provider-akamai/issues/610)).
  * Added an error message when creating the `akamai_cloudlets_application_load_balancer` resource for origins that already exist on the server, advising to import this resource ([I#610](https://github.com/akamai/terraform-provider-akamai/issues/610)).
  * Added an option to provide a policy name instead of a policy ID in the `akamai_cloudlets_policy` data source. ([I#619](https://github.com/akamai/terraform-provider-akamai/issues/619)).

* GTM
  * Enabled deleting the `akamai_gtm_domain` resource, allowing users to submit requests to remove GTM domains ([I#602](https://github.com/akamai/terraform-provider-akamai/issues/602)).

* IAM
  * Added new data sources:
    * `akamai_iam_api_clients` – lists all API clients.
    * `akamai_iam_api_client` – gets an API client.
  * Added a new resource:
    * `akamai_iam_api_client` - manages API clients ([I#380](https://github.com/akamai/terraform-provider-akamai/issues/380)) (Beta).

* PAPI
  * Added support for the additional `RDN` compliant fields in `subject_rdns` under `custom_certificate_authorities` in the rule formats ([I#618](https://github.com/akamai/terraform-provider-akamai/issues/618)).
  * Increased the `akamai_edge_hostname` resource's default timeout to `45` minutes.
  * Added support for the whole resource drift in the `akamai_edge_hostname` resource.
  * Added support for the new rule format `v2025-04-29`. The list of changes can be found [here](https://techdocs.akamai.com/terraform/docs/rule-format-changes#v2025-04-29).
  * Added support for the new rule format `v2025-03-24`. The list of changes can be found [here](https://techdocs.akamai.com/terraform/docs/rule-format-changes#v2025-03-24).
  * Changed the `akamai_property_activation` resource that modifying the `contact` field without changing the `version`, `network` or `property_id` field no longer shows diff ([I#624](https://github.com/akamai/terraform-provider-akamai/issues/624)).
  * Changed the `akamai_property_include_activation` resource that modifying the `notify_emails` field without changing the `version` field no longer shows diff.
  * Changed validation of edgehostnames domain prefixes in the `resource_akamai_edge_hostname` resource to create context ([I#636](https://github.com/akamai/terraform-provider-akamai/issues/636)).

#### BUG FIXES:

* Appsec
  * Fixed trimming a prefix in the `group_id` field (if present) in the `akamai_appsec_configuration` resource to support a numeric value ([I#551](https://github.com/akamai/terraform-provider-akamai/issues/551)).

* Cloudlets
  * Improved the behavior of an inactive `cloudlets_policy` resource so that changing its description no longer triggers the creation of a new version.
    Changes to the `description` attribute are now suppressed if the policy is active ([I#617](https://github.com/akamai/terraform-provider-akamai/issues/617)).

* PAPI
  * Fixed an issue in the `akamai_property_activation` resource that in some cases modification of only the `note` field triggered a diff.

## 7.1.0 (Apr 3, 2025)

#### FEATURES/ENHANCEMENTS:

* Migrated to Go `1.23.6`, adopted a semver-compliant Go directive and updated the Go version used for builds.

* PAPI
  * Added support for the property's hostname bucket feature:
    * Added the `use_hostname_bucket` attribute to the `akamai_property` and `akamai_property_bootstrap` resources
      which allows adding or removing property hostnames without incrementing property versions.
    * Added the `akamai_property_hostname_bucket` resource to manage hostnames assigned to the property's bucket.
    * Added the `akamai_property_hostname_activation` data source to retrieve information about a specific property hostname activation.
    * Added the `akamai_property_hostname_activations` data source to retrieve property hostname activations.
    * Added the `akamai_property_hostnames_diff` data source to retrieve the diff between staging and production active hostnames.
    * Added the `property_type` schema field to the `akamai_property` and `akamai_properties` data sources.
    * Added the `hostname_bucket` field to the `akamai_property_hostnames` data source to hold information related to hostnames for the hostname bucket property.
    * Added the `filter_pending_default_certs` attribute to the `akamai_property_hostnames` data source, enabling filtering of
      hostnames from the property's hostname bucket to include only `DEFAULT` cert types with a `PENDING` state on the staging or production network.
  * Added the `akamai_cp_codes` data source ([I#604](https://github.com/akamai/terraform-provider-akamai/issues/604)).
  * Added support for the new rule format `v2025-02-18`. List of changes can be found [here](https://techdocs.akamai.com/terraform/docs/rule-format-changes#v2025-02-18).
  * Added populating the `product_id` when importing the `akamai_edge_hostname` resource if available and not provided in the import key.
  * Added the `follow_links` boolean attribute to the `akamai_property_rules_template` data source.
    It allows the directory with rule snippets or any of its subdirectories to be a symlink.
  * Added name format validations and a size limit for the domain prefix.

#### BUG FIXES:

* CPS
  * Added default values for the following fields in the `akamai_cps_dv_enrollment` and `akamai_cps_third_party_enrollment` resources to fix a constant diff ([I#607](https://github.com/akamai/terraform-provider-akamai/issues/607)):
    * `clone_dns_names`. Default is `false`.
    * `must_have_ciphers`. Default is `ak-akamai-2020q1`.
    * `ocsp_stapling`. Default is `on`.
    * `preferred_ciphers`. Default is `ak-akamai-2020q1`.
    * `quic_enabled`. Default is `false`.

* GTM
  * Fixed a bug in `resource_akamai_gtm_property` where removing the last `liveness_test` block during an update incorrectly resulted in "no infra changes"([I#603](https://github.com/akamai/terraform-provider-akamai/issues/603)).
  * Fixed a bug in `resource_akamai_gtm_property` where updating a property of the `static` type without a `traffic_target` block didn't work correctly.

* PAPI
  *  Fixed filtering by name for the `akamai_cp_code` data source ([I#604](https://github.com/akamai/terraform-provider-akamai/issues/604)).

## 7.0.0 (Feb 5, 2025)

#### BREAKING CHANGES:

* APPSEC
  * Removed deprecated data sources:
    * `akamai_appsec_selected_hostnames`
    * `akamai_appsec_wap_selected_hostnames`
  * Removed deprecated resources:
    * `akamai_appsec_selected_hostnames`
    * `akamai_appsec_wap_selected_hostnames`

* BOTMAN
  * Removed the deprecated `akamai_botman_challenge_interception_rules` data source and resource.

* Cloudlets
  * Removed the `id` attributes from the following data sources:
    * `data_akamai_cloudlets_policy_activation`
    * `data_akamai_cloudlets_shared_policy`

* Cloud Wrapper
  * Removed the `id` attributes from the following data sources:
    * `data_akamai_cloudwrapper_capacities`
    * `data_akamai_cloudwrapper_configurations`
    * `data_akamai_cloudwrapper_location`
    * `data_akamai_cloudwrapper_locations`
    * `data_akamai_cloudwrapper_properties`

* CPS
  * Removed the deprecated `unacknowledged_warnings` attribute from the `akamai_cps_upload_certificate` resource.

* DNS
  * Removed the deprecated `active` attribute from the `akamai_dns_record` resource.

* Edgeworkers
  * Removed the deprecated `initial_data` attribute from the `akamai_edgekv` resource.

* GTM
  * Removed the `static_ttl` attribute from the `akamai_gtm_property` resource.
  * Removed the `name` attribute from the `static_rr_set` attribute in the `akamai_gtm_property` resource.
  * Removed the `id` attributes from the following data sources:
    * `data_akamai_gtm_asmap`
    * `data_akamai_gtm_cidrmap`
    * `data_akamai_gtm_domains`
    * `data_akamai_gtm_geomap`
    * `data_akamai_gtm_geomaps`
    * `data_akamai_gtm_resources`

* Logging
  * Changed the logger from `apex` to a new interface.
    * By default, `slog` with a custom handler is used.
  * The log output structure has changed slightly.
    * The time format has been adjusted, the logger will use a 24-hour clock with milliseconds instead of the 12-hour clock used previously.

* PAPI
  * Removed the `product_id` and `rule_format` attributes from the `akamai_properties` data source.
  * Removed the `enabled` field from the `gov_cloud` behaviour defined inside the `rules_v2024_10_21` in the `akamai_property_rules_builder` datasource.

#### FEATURES/ENHANCEMENTS:

* General
  * Migrated to Go `1.22`.
  * Modified build scripts to use Go `1.22.9` ([I#578](https://github.com/akamai/terraform-provider-akamai/issues/578)).
  * Improved code by resolving issues reported by the linter.
  * Updated vulnerable dependencies.

* APPSEC
  * Added a new data source:
    * `data_akamai_appsec_rapid_rules` - reads the rapid rules accessible for a security policy.
  * Added a new resource:
    * `resource_akamai_appsec_rapid_rules` - manages rapid rules assigned to a security policy.

* CPS
  * Added CPS configuration examples ([I#467](https://github.com/akamai/terraform-provider-akamai/issues/467)).

* PAPI
  * Added support for the new rule format `v2025-01-13`. The list of changes can be found [here](https://techdocs.akamai.com/terraform/docs/rule-format-changes#v2025-01-13).
  * Added the `gov_cloud_title` field to the `gov_cloud` behaviour defined inside the `rules_v2024_10_21` of the `akamai_property_rules_builder` datasource.
  * Added support for moving a PAPI property between groups (the `akamai_property` and `akamai_property_bootstrap` resources)
    by updating the `group_id` field. Currently, properties that have never been activated are not supported.
  * Added the `asset_id` schema field to the `akamai_property_bootstrap` resource.
  * Added validation to raise an error when updating the `contact` and `auto_acknowledge_rule_warnings` fields on active property versions in the `akamai_property_activation` resource.

#### BUG FIXES:

* Cloud Access
  * Populated the `access_key_uid` in the `akamai_cloudaccess_key` resource from the state file if a value is known at a plan level for an update operation.

* GTM
  * Fixed an issue in the `akamai_gtm_property` resource that an update operation could send incorrect values to the server.
    * Also, fixed incorrect logging in the same case.
  * Unified error messages.
  * Added drift handling for resources deleted outside of Terraform ([I#577](https://github.com/akamai/terraform-provider-akamai/issues/577)):
    * `akamai_gtm_asmap`
    * `akamai_gtm_cidrmap`
    * `akamai_gtm_datacenter`
    * `akamai_gtm_domain`
    * `akamai_gtm_geomap`
    * `akamai_gtm_resource`

* PAPI
  * Fixed an improper resolution of the `include_id` attribute in the `include_activation` resource when referencing to the `include` resource and replacing both resources.
  * Relaxed validation rules for the `transition_key` and `key` fields in the `segmented_content_protection` and `verify_token_authorization` behaviors to accept a key of any size.
  * Fixed improper diff in the `akamai_property` resource when no value was given in the child for the `criteria_must_satisfy` field, which the API sets to `all` by default.

## 6.6.1 (Dec 20, 2024)

#### FEATURES/ENHANCEMENTS:

* Global
  * Updated various dependencies.

## 6.6.0 (Nov 21, 2024)

#### FEATURES/ENHANCEMENTS:

* Appsec
  * Fixed a problem with the missing `security_policy_id` during update if a resource was imported previously.
  * Added the `akamai_appsec_aap_selected_hostnames` resource and data source.
  * Modified the `enable_botman_siem` field from `Required` to the `Optional` parameter in the`akamai_appsec_siem_settings` resource.

* Cloud Access
  * Added functionality to import the `akamai_cloudaccess_key` resource for specified group and contract IDs.
  * Marked the `cloud_secret_access_key` field as a sensitive value in the `akamai_cloudaccess_key` resource ([I#580](https://github.com/akamai/terraform-provider-akamai/issues/580)).

* CPS
  * Refreshed a list of warnings returned by the `akamai_cps_warnings` data source.

* DNS
  * Added the new `outbound_zone_transfer` field to the `akamai_dns_zone` resource.

* Edgeworkers
  * Stopped sending an EdgeKV initialization request in the `akamai_edgekv` resource when EdgeKV is already initialized ([I#589](https://github.com/akamai/terraform-provider-akamai/issues/589)).

* PAPI
  * Added support for the new rule format `v2024-10-21`.


#### BUG FIXES:

* Appsec
  * Fixed a plug-in crash if the `exceptions` block is passed as empty in the `akamai_appsec_siem_settings` resource.

* Cloud Access
  * Resolved issues with drift detection after deleting a key version in the `akamai_cloudaccess_key` resource ([I#579](https://github.com/akamai/terraform-provider-akamai/issues/579)).
  * Fixed cases where ProcessingType = "FAILED" was received in a response from the `akamai_cloudaccess_key` resource. This was causing unnecessary pooling until the timeout.

* GTM
  * Added checks to verify the existence of specific objects on the server when creating these resources:
    * `akamai_gtm_asmap`
    * `akamai_gtm_cidrmap`
    * `akamai_gtm_domain`
    * `akamai_gtm_geomap`
    * `akamai_gtm_property`
    * `akamai_gtm_resource`

* PAPI
  * Fixed an idempotency issue in property activation when `rule_errors` is empty.
  * Fixed an issue when timeout in the `akamai_property_activation` resource would terminate with the `Provider produced inconsistent result after apply` error.
    * Changed a timeout message from a warning to an error in the `akamai_property_activation` and `akamai_property_include_activation` resources.
  * Fixed an import of the `akamai_property_include` resource to properly populate the include's `product_id` field ([I#575](https://github.com/akamai/terraform-provider-akamai/issues/575)).

#### DEPRECATIONS

* Appsec
  * Deprecated the `akamai_appsec_wap_selected_hostnames` data source and resource. Use the `akamai_appsec_aap_selected_hostnames` data source and resource instead.

## 6.5.0 (Oct 10, 2024)

#### FEATURES/ENHANCEMENTS:

* Global
  * Migrated Terraform to version 1.9.5.
  * Updated SDK v2 and framework libraries.

* Appsec
  * Added the `exceptions` block to the `akamai_appsec_siem_settings` resource with these nested fields:
    * `api_request_constraints`
    * `apr_protection`
    * `bot_management`
    * `client_rep`
    * `custom_rules`
    * `ip_geo`
    * `malware_protection`
    * `rate`
    * `url_protection`
    * `slow_post`
    * `waf`

* GTM
  * Added the retry logic to the `akamai_gtm_property` resource to handle errors caused by the prolonged creation time, leading to Property Validation Failure with the "no datacenter is assigned to map target (all others)" error from the API.

* IAM
  * Added new data sources:
    * `akamai_iam_accessible_groups` - reads the groups and subgroups accessible for a given user.
    * `akamai_iam_account_switch_keys` - reads the account switch keys.
    * `akamai_iam_allowed_apis` - reads the list of APIs available to a given user.
    * `akamai_iam_authorized_users` - reads the list of authorized API client users.
    * `akamai_iam_blocked_properties` - reads blocked properties for a certain user in a group.
    * `akamai_iam_cidr_block` - reads details of a specified CIDR block.
    * `akamai_iam_cidr_blocks` - lists all CIDR blocks available to you on your allowlist.
    * `akamai_iam_group` - reads details about a given group and any of its subgroups.
    * `akamai_iam_password_policy` - reads the password policy parameters.
    * `akamai_iam_property_users` - lists users for a given property or include.
    * `akamai_iam_role` - reads details of a specified role.
    * `akamai_iam_user` - reads details of a specific user account.
    * `akamai_iam_users` - lists all users with access to your account.
    * `akamai_iam_users_affected_by_moving_group` - lists the users affected by moving a group.
  * Added new resources:
    * `akamai_iam_cidr_block` - manages CIDR block assigned to the allowlist.
    * `akamai_iam_ip_allowlist` - enables or disable your account's allowlist.
  * Added new attributes to the `resource_akamai_iam_user` resource.
     * `user_notifications` to support user notifications.
     * `enable_mfa` to support authentication of type "MFA".
     * `password` to allow users to set a password when creating and updating a user.
  * Made the `enable_tfa` attribute optional in the `resource_akamai_iam_user` resource.
  * Added the `asset_id` schema field (an IAM identifier of a property or include) to:
    * The `akamai_property` resource and data source,
    * The `akamai_property_include` resource and data source.
  * Improved date handling to use `time.Time` instead of `string`.

* PAPI
  * Added a new optional param to the import id of the `akamai_edge_hostname` resource.
    It allows to specify the product ID of the imported hostname and save it in the state.

#### BUG FIXES:

* PAPI
  * Added support for status code `429 Too Many Requests` containing `X-RateLimit-Next` header.
    When `X-RateLimit-Next` is present, the wait time before retry is calculated as the time
    difference between this header and the `Date` header.
  * Fixed an issue with the `akamai_property_activation` resource where updating it with an active or previously active property version for a configuration without a state file didn’t trigger a new property activation.

#### DEPRECATIONS:

* PAPI
  * Deprecated fields `product_id` and `rule_format` from `akamai_properties` datasource. Please use `akamai_property` to fetch this data.

## 6.4.0 (Sep 04, 2024)

#### FEATURES/ENHANCEMENTS:

* Global
  * Updated SDK v2 and framework libraries as a result of updating `terraform-plugin-testing`.

* Appsec
  * Added the `request_body_inspection_limit_override` field to the `akamai_appsec_advanced_settings_request_body` resource.

* CPS
  * Added `acknowledge_post_verification_warnings` to the `akamai_cps_dv_validation` resource to allow for acknowledgement of post-verification warnings

* PAPI
  * Added support for new rule format `v2024-08-13`

#### BUG FIXES:

* Appsec
  * Fixed import of `akamai_appsec_match_target` for newly created security configuration or any security configuration not synced in the terraform state ([I#546](https://github.com/akamai/terraform-provider-akamai/issues/546))
  * Fixed `akamai_appsec_configuration` data source to return a single security configuration in the output_text instead of the entire list of security configurations

* Cloudlets
  * Corrected format of the retry time when logging in `akamai_cloudlets_application_load_balancer_activation` and `akamai_cloudlets_policy_activation` resources

* Network Lists
  * Fixed issue where activation was not triggered after network list change in `resource_akamai_networklist_activations` resource ([I#518](https://github.com/akamai/terraform-provider-akamai/issues/518))

* PAPI
  * Fixed issue with provider producing an inconsistent final plan with Cloudlet policy ([I#567](https://github.com/akamai/terraform-provider-akamai/issues/567)).
    It happened in cases when content of the rule depends on some other resource

## 6.3.0 (July 16, 2024)

#### FEATURES/ENHANCEMENTS:

* Migrated Go version to `1.21.12` for builds.
* Appsec
  * Added field `host_names` to the `akamai_appsec_configuration` data source

* BOTMAN
  * Added new resource:
    * `akamai_botman_content_protection_javascript_injection_rule` - read and update
    * `akamai_botman_content_protection_rule` - read and update
    * `akamai_botman_content_protection_rule_sequence` - read and update
  * Added new data source:
    * `akamai_botman_content_protection_javascript_injection_rule` - read
    * `akamai_botman_content_protection_rule` - read
    * `akamai_botman_content_protection_rule_sequence` - read

* Client Lists
  * Extended list of fields for which `akamai_clientlist_activation` diff is suppressed with `notification_recipients` and `siebel_ticket_id`. Diff suppressed when activation is not required.

* Cloud Access
  * Added datasource:
    * `akamai_cloudaccess_key` - read details for key by name
    * `akamai_cloudaccess_keys` - read list of access key for current user account
    * `akamai_cloudaccess_key_versions` - read details for key versions by key name
    * `akamai_cloudaccess_key_properties` - read list of active properties for given access key
  * Added resource:
    * `akamai_cloudaccess_key` - create, read, update, delete, import

* DNS
  * Added data source:
    * `akamai_zone_dnssec_status` - reads the DNSSEC status of a single zone in Edge DNS ([I#509](https://github.com/akamai/terraform-provider-akamai/issues/509))

* GTM
  * Added more details for `gtm_property` resource in case of error being returned from the API

* PAPI
  * Added support for new rule format `v2024-05-31`
  * Added new optional field `ttl` to `akamai_edge_hostname` resource.
    When it is used, creation or update takes longer as resource has to synchronize its state with HAPI.

#### BUG FIXES:

* Appsec
  * A new config version will be created if the latest config version is active in either Staging or Production, and protected and/or evaluated hostnames are updated using `akamai_appsec_wap_selected_hostnames` ([#I540](https://github.com/akamai/terraform-provider-akamai/issues/540))
  * Fixed issue where terraform provider plugin crashes due to empty string input for list `geo_network_lists`, `ip_network_lists`, `exception_ip_network_lists` and `asn_network_lists` in `akamai_appsec_ip_geo` resource

* DNS
  * Improved validation of IPv6 addresses in `akamai_dns_record` resource for records of type `AAAA` ([I#550](https://github.com/akamai/terraform-provider-akamai/issues/550))
  * Fixed issue in `akamai_dns_record` resource that could cause incorrect targets planned to be modified or reordering targets send to server for `TXT` record type ([I#499](https://github.com/akamai/terraform-provider-akamai/issues/499), [I#541](https://github.com/akamai/terraform-provider-akamai/issues/541), [I#559](https://github.com/akamai/terraform-provider-akamai/issues/559))
  * Fixed issue in `akamai_dns_recordset` datasource that for `TXT` record type, returned targets were needlessly reordered ([I#559](https://github.com/akamai/terraform-provider-akamai/issues/559))

* PAPI
  * Removed caching from `akamai_contracts` data source
  * Fixed issue in `akamai_edge_hostname` resource when update is performed straight after create
  * Fixed issue in data_akamai_property_rules_template that having root template in the same directory as .terraform dir would cause error.
    Now, datasource will not search for templates inside .terraform directory ([I#557](https://github.com/akamai/terraform-provider-akamai/issues/557))
  * Fixed an issue that caused the `compliance_record` in imported `akamai_property_activation` and `akamai_property_include_activation` to be empty and could not be updated.
    * Added the ability to update `compliance_record` in `akamai_property_activation` and `akamai_property_include_activation` via terraform apply (the update will not trigger new activation if version/network/property was not changed)
  * Fixed issue that having `akamai_property` and `akamai_property_activation` (or `akamai_property_include` and `akamai_property_include_activation`) resources linked using `staging_version` or `production_version`
    and modifying rules and note could sometimes result in `Provider produced inconsistent final plan` error ([I#549](https://github.com/akamai/terraform-provider-akamai/issues/549)).

## 6.2.0 (May 28, 2024)

#### FEATURES/ENHANCEMENTS:

* Global
  * Added validation for retryable logic values.
    * `retry_max` or `AKAMAI_RETRY_MAX` - Cannot be higher than 50
    * `retry_wait_min` or `AKAMAI_RETRY_WAIT_MIN` - Cannot be longer than 24h
    * `retry_wait_max` or `AKAMAI_RETRY_WAIT_MAX` - Cannot be longer than 24h
  * Migrated Terraform to version 1.7.5
  * Updated SDKv2 and framework libraries

* Appsec
  * Suppressed rate policy diff when `counterType` field absence is the only change for `akamai_appsec_rate_policy` resource
  * Suppressed activations diff when `notification_emails` field is the only change for `akamai_appsec_activations` resource

* BOTMAN
  * Added resource:
    * `akamai_botman_custom_bot_category_item_sequence` - read and update

* Cloudlets
  * Added import for `akamai_cloudlets_application_load_balancer_activation` resource

* GTM
  * Added data sources:
    * `akamai_gtm_geomap` - reads information for a specific GTM Geographic map
    * `akamai_gtm_geomaps` - reads information for GTM Geographic maps under a given domain

* IAM
 * Fixed issue of generating an incorrect large difference in `granted_roles` update ([I#525](https://github.com/akamai/terraform-provider-akamai/issues/525))

* Network Lists
  * Suppressed activations diff when `notification_emails` field is the only change for `akamai_networklist_activations` resource

* PAPI
  * Added retry logic for `akamai_property_include_activation`
  * Added import of the `certificate` for `akamai_edge_hostname` resource ([I#338](https://github.com/akamai/terraform-provider-akamai/issues/338))
  * NOTE: Certificate modification is not allowed.

#### BUG FIXES:

* Appsec
  * Resolved a drift issue with the `akamai_appsec_advanced_settings_attack_payload_logging` resource
  * Fixed an issue where resource `akamai_appsec_activations` continues in a loop after API throws an error. ([#I528](https://github.com/akamai/terraform-provider-akamai/issues/528))

* CPS
  * Fixed issue where modifications to SAN list in `akamai_cps_third_party_enrollment` of the `akamai_cps_upload_certificate` resource results in to inconsistency terraform plan error.

* DNS
  * Fixed issue in `akamai_dns_record` that modifying `priority` and/or `priority_increment` for `MX` record type was causing an error
* GTM
  * Fixed issue with order of `liveness_test` in `akamai_gtm_property` ([PR#404](https://github.com/akamai/terraform-provider-akamai/pull/404))

#### DEPRECATIONS:

* CPS
  * Deprecated field `unacknowledged_warnings` of `akamai_cps_upload_certificate` resource.

## 6.1.0 (Apr 23, 2024)

#### FEATURES/ENHANCEMENTS:

* DNS
  * Added second mode to `akamai_dns_record` resource where it is possible to provide individual values for priority, weight and port to **every** `SRV` target.
    In such case it is not allowed to provide values for resource level fields `priority`, `weight` and `port`.
    It is not allowed to mix targets with and without those fields.
    ([I#370](https://github.com/akamai/terraform-provider-akamai/issues/370))

* Image and Video Manager
  * Added support for `SmartCrop` transformation in `akamai_imaging_policy_image` datasource

#### BUG FIXES:

* CPS
  * Fixed issue with terraform producing inconsistent final plan for `akamai_cps_upload_certificate` resource on SAN list modification in `akamai_cps_third_party_enrollment` resource.

## 6.0.0 (Mar 26, 2024)

#### BREAKING CHANGES:

* General
  * Migrated to terraform protocol version 6, hence minimal required terraform version is 1.0

* PAPI
    * Added validation to raise an error if the creation of the `akamai_edge_hostname` resource is attempted with an existing edge hostname.
    * Added validation to raise an error during the update of `akamai_edge_hostname` resource for the immutable fields: 'product_id' and 'certificate'.

#### FEATURES/ENHANCEMENTS:

* Global
  * Requests limit value is configurable via field `request_limit` or environment variable `AKAMAI_REQUEST_LIMIT`
  * Added retryable logic for all GET requests to the API.
    This behavior can be disabled using `retry_disabled` field from `akamai` provider configuration or via environment variable `AKAMAI_RETRY_DISABLED`.
    It can be fine-tuned using following fields or environment variables:
    * `retry_max` or `AKAMAI_RETRY_MAX` - The maximum number retires of API requests, default is 10
    * `retry_wait_min` or `AKAMAI_RETRY_WAIT_MIN` - The minimum wait time in seconds between API requests retries, default is 1 sec
    * `retry_wait_max` or `AKAMAI_RETRY_WAIT_MAX` - The maximum wait time in minutes between API requests retries, default is 30 sec
  * Migrated to go 1.21
  * Bumped various dependencies

* Appsec
  * Added resource:
    * `akamai_appsec_penalty_box_conditions` - read and update
    * `akamai_appsec_eval_penalty_box_conditions` - read and update
  * Added new data source:
    * `akamai_appsec_penalty_box_conditions` - read
    * `akamai_appsec_eval_penalty_box_conditions` - read

* CPS
  * Added fields: `org_id`, `assigned_slots`, `staging_slots` and `production_slots` to `data_akamai_cps_enrollment` and `data_akamai_cps_enrollments` data sources

* Edgeworkers
  * Improved error handling in `akamai_edgeworkers_activation` and `resource_akamai_edgeworker` resources
  * Improved error handling in `akamai_edgeworker_activation` datasource

* GTM
  * Added fields:
    * `precedence` inside `traffic_target` in `akamai_gtm_property` resource and `akamai_gtm_domain` data source
    * `sign_and_serve` and `sign_and_serve_algorithm` in `akamai_gtm_domain` data source and resource
    * `http_method`, `http_request_body`, `alternate_ca_certificates` and `pre_2023_security_posture` inside `liveness_test` in `akamai_gtm_property` resource and `akamai_gtm_domain` data source
  * Added support for `ranked-failover` properties in `akamai_gtm_property` resource
  * Enhanced error handling in `akamai_gtm_asmap`, `akamai_gtm_domain`, `akamai_gtm_geomap`, `akamai_gtm_property` and `akamai_gtm_resource` resources

* IMAGING
  * In the event of an API failure during a policy update, reverting to the previous state ([I#491](https://github.com/akamai/terraform-provider-akamai/issues/491), [I#493](https://github.com/akamai/terraform-provider-akamai/issues/493))
  * When performing the read operation, if `activate_on_production` is true, fetch the policy state from the production network; otherwise, obtain it from the staging environment.

* PAPI
  * Added attributes to akamai_property datasource:
    * `contract_id`, `group_id`, `latest_version`, `note`, `production_version`, `product_id`, `property_id`, `rule_format`, `staging_version`
  * `data_akamai_property_rules_builder` is now supporting `v2024-02-12` [rule format](https://techdocs.akamai.com/terraform/reference/rule-format-changes#v2024-02-12)

#### BUG FIXES:

* Appsec
  * Fixed ukraine_geo_control_action drift issue ([I#484](https://github.com/akamai/terraform-provider-akamai/issues/484))

* Cloudlets
    * Allowed empty value for match rules `json` attribute for data sources:
        * `akamai_cloudlets_api_prioritization_match_rule`
        * `akamai_cloudlets_application_load_balancer_match_rule`
        * `akamai_cloudlets_audience_segmentation_match_rule`
        * `akamai_cloudlets_edge_redirector_match_rule`
        * `akamai_cloudlets_forward_rewrite_match_rule`
        * `akamai_cloudlets_phased_release_match_rule`
        * `akamai_cloudlets_request_control_match_rule`
        * `akamai_cloudlets_visitor_prioritization_match_rule`

* CPS
  * Changed below fields from required to optional in `akamai_cps_dv_enrollment` and `akamai_cps_third_party_enrollment`
    for `admin_contact` and `tech_contact` attributes:
    * `organization`
    * `address_line_one`
    * `city`
    * `region`
    * `postal_code`
    * `country_code`

* PAPI
  * Fixed case when `origin_certs_to_honor` field from `origin` behavior mandates presence of empty `custom_certificate_authorities` and/or `custom_certificates` options inside `origin` behavior for `akamai_property_rules_builder` datasource ([I#515](https://github.com/akamai/terraform-provider-akamai/issues/515))

#### DEPRECATIONS

* Appsec
  * `akamai_appsec_selected_hostnames` data source and resource are deprecated with a scheduled end-of-life in v7.0.0 of our provider. Use the `akamai_appsec_configuration` instead.

## 5.6.0 (Feb 19, 2024)

#### FEATURES/ENHANCEMENTS:

* Appsec
  * Added retries in the `akamai_appsec_activations` resource ([I#471](https://github.com/akamai/terraform-provider-akamai/issues/471))
  * Added reactivation support for `akamai_appsec_activations` if the config was deactivated manually ([I#441](https://github.com/akamai/terraform-provider-akamai/issues/441) and [I#442](https://github.com/akamai/terraform-provider-akamai/issues/442))

* Cloudlets
  * Added support for Shared Cloudlets Policies. To use it, provide `is_shared` field in `akamai_cloudlets_policy` resource as `true`. ([I#276](https://github.com/akamai/terraform-provider-akamai/issues/276))
  * Added validation to prevent changing immutable `cloudlet_code` field in `akamai_cloudlets_policy` resource
  * Added support for importing policies without any version
  * Added new data source:
    * `akamai_cloudlets_policy_activation` - read
    * `akamai_cloudlets_shared_policy` - read
  * Changes for `akamai_cloudlets_policy_activation` resource
    * Added support for shared (V3) policies
    * Added import for `akamai_cloudlets_policy_activation`
    * Field `associated_properties` was changed to optional but is still required for non-shared policies
    * Added `is_shared` computed field to indicate if processing policy is shared

* DNS
  * Enhanced handling of `akamai_dns_zone` resource when no `group` is provided:
    * When there is only one group present, the processing should continue with a descriptive warning
    * When there are more than one group present, the processing will fail with descriptive error asking to provide group in the configuration

* Edgeworkers
  * Added `note` attribute to `resource_akamai_edgeworkers_activation` resource

* GTM
  * Added data sources:
    * `akamai_gtm_asmap` - reads information for a specific GTM asmap
    * `akamai_gtm_resources` - reads information for a specific GTM resources under given domain
    * `akamai_gtm_resource` - reads information for a specific GTM resource
    * `akamai_gtm_domain` - reads information for a specific GTM domain
    * `akamai_gtm_domains` - reads list of GTM domains under a given contract
    * `akamai_gtm_cidrmap` - reads information for a specific GTM cidrmap

* IVM
  * Extended `akamai_imaging_policy_image` with new fields:
    * `serve_stale_duration` available under `policy`
    * `allow_pristine_on_downsize` and `prefer_modern_formats` available under `policy.output`

* Network Lists
  * Added retries in the `akamai_networklist_activations` resource ([I#471](https://github.com/akamai/terraform-provider-akamai/issues/471))

* PAPI
  * Added new resource:
    * `akamai_property_bootstrap` - create, read, update and delete property without specifying rules or edgehostnames. To be used with `akamai_property` resource and its new field `property_id` ([I#466](https://github.com/akamai/terraform-provider-akamai/issues/466))
  * Added `version_notes`, `rule_warnings` and `property_id` attributes to `akamai_property` resource ([I#494](https://github.com/akamai/terraform-provider-akamai/issues/494))
  * Added support for new rule format v2024-01-09 in `data_akamai_property_rules_builder`
  * Improved errors for `akamai_contract` and `akamai_group` datasources when there are multiple groups or contracts
  * Added `name` validation for `akamai_property_include` resource

* Updated various dependencies

#### BUG FIXES:

* Appsec
  * Fixed provider plugin crash in `appsec_attack_group` and `appsec_eval_group` after executing terraform plan ([I#480](https://github.com/akamai/terraform-provider-akamai/issues/480))
  * Fixed drift for struct and list reordering in `akamai_appsec_match_target`

* Cloudlets
  * Fixed handling of version drift for cloudlets policies ([I#478](https://github.com/akamai/terraform-provider-akamai/issues/478))

* CPS
  * Changed `organizational_unit` inside `csr` attribute for `akamai_cps_third_party_enrollment` and `akamai_cps_dv_enrollment`
    resources from required to optional. ([PR#513](https://github.com/akamai/terraform-provider-akamai/pull/513))
  * Changed `state` inside `csr` attribute for `akamai_cps_third_party_enrollment` and `akamai_cps_dv_enrollment` resources from required to optional.

* GTM
  * Fixed 'Inconsistent Final Plan' error for `akamai_gtm_property` resource
  * The diff when reordering `traffic_target` in `akamai_gtm_property` resource at the same time as changing any attribute value inside `traffic_target` will be extensive
  * Added `ForceNew` to the `name` attribute for `akamai_gtm_property` resource as it is not possible to rename it using API

## 5.5.0 (Dec 07, 2023)

#### FEATURES/ENHANCEMENTS:

* Appsec
  * Updated resource:
    * `akamai_appsec_ip_geo` - added `asn_network_lists` attribute to support blocking by ASN client lists
  * Updated data source:
    * `akamai_appsec_ip_geo` - added `asn_network_lists` attribute to list ASN client lists

* BOTMAN
  * Added resource:
    * `akamai_botman_custom_code` - read and update
  * Added data source:
    * `akamai_botman_custom_code` - read
  * Cached api calls for `akamai_botman_akamai_bot_category`, `akamai_botman_akamai_defined_bot` and `akamai_botman_bot_detection` data sources to improve performance.

* Cloudlets
  * Added `origin_description` field to `akamai_cloudlets_application_load_balancer` resource

* PAPI
  * Behavior `restrict_object_caching` is public ([I#314](https://github.com/akamai/terraform-provider-akamai/issues/314) and [#277](https://github.com/akamai/terraform-provider-akamai/issues/277))
  * Added version support for `akamai_property_hostnames` data source ([I#413](https://github.com/akamai/terraform-provider-akamai/issues/413))
  * `data_akamai_property_rules_builder` is now supporting `v2023-10-30` rule format
  * Improved error handling and added retries in `akamai_property_activation` resource
  * Relaxed validation used for includes used in `akamai_property_rules_template`. Files cannot be empty but do not necessary have to be valid json files.

#### BUG FIXES:

* DNS
  * Fixed handling of txt records which are longer than 255 bytes ([I#430](https://github.com/akamai/terraform-provider-akamai/issues/430))

* Image and Video Manager
  * Added suppression when providing `ctr_` prefix in `akamai_imaging_policy_set` ([I#491](https://github.com/akamai/terraform-provider-akamai/issues/491))

## 5.4.0 (Oct 31, 2023)

#### FEATURES/ENHANCEMENTS:

* Appsec
  * Suppressed trigger of new activation for `note` field change in `akamai_appsec_activations` resource.

* Client Lists
  * Added support for state import for `akamai_clientlist_list` and `akamai_clientlist_activation` resources

* Cloudlets
  * Added `matches_alway` field to `akamai_cloudlets_edge_redirector_match_rule` data source
  * Added configurable timeout for following resources as `timeouts.default` field
    * `akamai_cloudlets_application_load_balancer_activation`
    * `akamai_cloudlets_policy_activation`
    * `akamai_cloudlets_policy`

* CPS
  * Added configurable timeout for following resources as `timeouts.default` field ([I#440](https://github.com/akamai/terraform-provider-akamai/issues/440))
    * `akamai_cps_dv_enrollment`
    * `akamai_cps_dv_validation`
    * `akamai_cps_third_party_enrollment`
    * `akamai_cps_upload_certificate`

* Edgeworkers
  * Added configurable timeout for following resources as `timeouts.default` field
    * `akamai_edgekv_group_items`
    * `akamai_edgeworker`
  * Added configurable timeout for `akamai_edgeworkers_activation` resource as `timeouts.default` and `timeouts.delete` fields

* IAM
  * Phone number is no longer required for IAM user in `akamai_iam_user` resource.

* Network Lists
  * Suppressed trigger of new activation for `note` field change in `akamai_networklist_activations` resource.

* PAPI
  * Added configurable timeout for following resources as `timeouts.default` field ([I#440](https://github.com/akamai/terraform-provider-akamai/issues/440))
    * `akamai_property_activation`
    * `akamai_property_include_activation`
    * `akamai_edge_hostname`
  * Added configurable timeout for `akamai_cp_code` resource as `timeouts.update` field
  * Changed `version` field in `akamai_property_activation` data source to optional. Now when `version` is not provided,
    datasource automatically finds the active one for given network.
  * Allowed empty values for some fields
    in `akamai_property_builder` ([I#481](https://github.com/akamai/terraform-provider-akamai/issues/481))
  * Added support for new rule format `v2023-09-20`

#### BUG FIXES:

* GTM
  * Fixed problem with wrong datacenters updated in `akamai_gtm_property`.

* IAM
  * Fixed Terraform proposing modifications to user settings when using international phone numbers in `akamai_iam_user`
    resource.
    * NOTE:
      * For international phone numbers there might be a diff during plan. Please apply suggested change to store the
        correct number.
      * Invalid phone numbers will block the plan.

* PAPI
  * Made `status_update_email` attribute optional in `akamai_edge_hostname` resource

## 5.3.0 (Sep 26, 2023)

#### FEATURES/ENHANCEMENTS:

* CPS
  * Added `pending_changes` computed field to `akamai_cps_enrollment` data source ([#PR468](https://github.com/akamai/terraform-provider-akamai/pull/468))

* Cloud Wrapper
  * Added support for `comments` argument modification in `akamai_cloudwrapper_configuration` resource

* Network Lists
  * Added `sync_point` value in `akamai_networklist_network_lists` data source

#### BUG FIXES:

* GTM
  * Added better drift handling in `akamai_gtm_property` - when property is removed without terraform knowledge, resource doesn't just error on refresh but suggests recreation.

* Network Lists
  * Fixed `akamai_networklist_network_list` import resulting in null `contract_id` and `group_id`.

* PAPI
  * Added errors to `data_property_akamai_contract` and `data_property_akamai_group` data sources, when fetching groups returns multiple inconclusive results
  * Fixed drift issue in `akamai_edge_hostname` resource [(#457)](https://github.com/akamai/terraform-provider-akamai/issues/457)
  * Added missing fields to `akamai_property_builder` for `origin` and `siteShield` behaviors ([#465](https://github.com/akamai/terraform-provider-akamai/issues/465))
  * Improved `akamai_property_rules_builder` empty list transformation ([#438](https://github.com/akamai/terraform-provider-akamai/issues/438))

## 5.2.0 (Aug 29, 2023)

#### FEATURES/ENHANCEMENTS:

* [IMPORTANT] Cloud Wrapper
  * Added resources:
    * `akamai_cloudwrapper_activation` - activate cloud wrapper configuration, import cloud wrapper configuration activation
    * `akamai_cloudwrapper_configuration` - create, read and update cloud wrapper configuration
  * Added data sources:
    * `akamai_cloudwrapper_capacities` - reads capacities available for the provided contract IDs
    * `akamai_cloudwrapper_configuration` - reads configuration associated with config ID
    * `akamai_cloudwrapper_configurations` - reads all the configurations
    * `akamai_cloudwrapper_location` - reads location for given location name and traffic type
    * `akamai_cloudwrapper_locations` - reads all locations
    * `akamai_cloudwrapper_properties` - reads properties associated with contract IDs with Cloud Wrapper entitlement

* [IMPORTANT] Client Lists
  * Added resources:
    * `akamai_clientlist_list` - create, update and delete Client Lists
    * `akamai_clientlist_activation` - activate a client list
  * Added data source:
    * `akamai_clientlist_lists` - reads Client Lists
      *  Support filter by `name` and/or `types`

* BOTMAN
  * Added resource:
    * `akamai_botman_custom_client_sequence` - read and update custom client sequence
  * Added data source:
    * `akamai_botman_custom_client_sequence` - reads custom client sequence

* PAPI
  * `logStreamName` field from `datastream` behavior has changed from string to array of strings for rule format `v2023-05-30`

## 5.1.0 (Aug 01, 2023)

#### BUG FIXES:

* PAPI
  * Dropped too strict early snippet validation ([#436](https://github.com/akamai/terraform-provider-akamai/issues/436))
  * Fixed issue that `akamai_property` or `akamai_property_include` would sometimes show strange `null -> null` diff
    in `rules` (or dropping `null` in newer Terraform versions) even if no update actually is needed. If there is
    anything else changing in the rule tree, the `null -> null` will be also visible in the diff. That may be fixed in
    later time.
  * Fixed issue that `akamai_property_rules_builder` data source did not support PM variables for fields with validation
    based on regular expressions

#### FEATURES/ENHANCEMENTS:

* Appsec
  * Added resource:
    * `akamai_appsec_security_policy_default_protections`

* BOTMAN
  * Added resource:
    * `akamai_botman_challenge_injection_rules` - read and update
  * Added data sources:
    * `akamai_botman_challenge_injection_rules` - read

* PAPI
  * Added verification to ensure that `akamai_property_rules_builder` data source
    has consistent frozen rule format between parent and it's child.
    Additionally `akamai_property_rules_builder.json` is returning artificial field `_ruleFormat_`.
  * Suppressed trigger of new activation for `note` field change in `akamai_property_activation` and `akamai_property_include_activation` resources.

#### DEPRECATIONS

* Appsec
  * deprecated following resources; use `akamai_appsec_security_policy_default_protections` resource instead:
    * `akamai_appsec_api_constraint_protection`
    * `akamai_appsec_ip_geo_protection`
    * `akamai_appsec_malware_protection`
    * `akamai_appsec_rate_protection`
    * `akamai_appsec_reputation_protection`
    * `akamai_appsec_slowpost_protection`

* BOTMAN
  * deprecated `akamai_botman_challenge_interception_rules` data source and resource; use `akamai_botman_challenge_injection_rules` instead.

## 5.0.1 (Jul 12, 2023)

#### BUG FIXES:

* Reinstated support for configuring provider with environmental variables ([#407](https://github.com/akamai/terraform-provider-akamai/issues/407), [#444](https://github.com/akamai/terraform-provider-akamai/issues/444))
* Fixed `signature does not match` error when using `config` block for authentication ([#444](https://github.com/akamai/terraform-provider-akamai/issues/444), [#446](https://github.com/akamai/terraform-provider-akamai/issues/446))

## 5.0.0 (Jul 5, 2023)

#### BREAKING CHANGES:

* DataStream
  * Changed the following data sources in DataStream 2 V2 API:
    * `akamai_datastream_activation_history` - changed schema and corresponding implementations.
    * `akamai_datastream_dataset_fields` - changed parameter, schema and corresponding implementations.
    * `akamai_datastreams` - changed parameter, schema and corresponding implementations.
  * Changed the following resources in DataStream 2 V2 API:
    * `akamai_datastreams` - changed in schema payload, response attributes and corresponding implementations.
  * Updated attribute names in `datastream.connectors`.
  * Updated methods in `datastream.stream` for the above changes.

* PAPI
  * Changed default value of `auto_acknowledge_rule_warnings` to `false` in `akamai_property_activation` resource

* Removed undocumented support for configuring provider with environment variables (`AKAMAI_ACCESS_TOKEN`, `AKAMAI_CLIENT_TOKEN`, `AKAMAI_HOST`, `AKAMAI_CLIENT_SECRET`, `AKAMAI_MAX_BODY`, and their `AKAMAI_{section}_xxx` equivalents).
  As an alternative users should now use provider's [config](https://techdocs.akamai.com/terraform/docs/gs-authentication#use-inline-credentials) block with [TF_VAR_](https://developer.hashicorp.com/terraform/language/values/variables#environment-variables) envs when wanting to provide configuration through enviroment variables.

##### Removed deprecated schema fields

* Appsec
  * `notes` and `activate` fields in `akamai_appsec_activations` resource
  * `appsec_section` and `appsec` fields in provider schema

* CPS
  * `enable_multi_stacked_certificates` field in `akamai_cps_dv_enrollment` resource

* DNS
  * `dns_section` and `dns` fields in provider schema

* GTM
  * `gtm_section` and `gtm` fields in provider schema

* IAM
  * `is_locked` field in `akamai_iam_user` resource

* Network Lists
  * `activate` field in `akamai_networklist_activations` resource
  * `networklist_section` and `network` fields in provider schema

* PAPI
  * `contract` and `group` fields in `akamai_cp_code` data source
  * `group` field in `akamai_contract` data source
  * `name` and `contract` fields in `akamai_group` data source
  * `contract`, `group` and `product` fields in `akamai_cp_code` resource
  * `contract`, `group` and `product` fields in `akamai_edge_hostname` resource
  * `property` and `rule_warnings` fields in `akamai_property_activation` resource
  * `contract`, `group` and `product` fields in `akamai_property` resource
  * `papi_section`, `property_section` and `property` fields in provider schema

##### Removed deprecated resource

* PAPI
  * `akamai_property_variables`

#### FEATURES/ENHANCEMENTS:

* Provider tested and now supports Terraform 1.4.6
* Migrated `akamai_property_include` data source from SDKv2 to Framework.

* PAPI
  * Added import to `akamai_property_activation` resource
  * Extended `akamai_property_rules_builder` data source: added support for rules frozen format `v2023-01-05` and `v2023-05-30`

* Appsec
  * Updated Geo control to include Action for Ukraine.
  * Added `akamai_appsec_advanced_settings_pii_learning` data source and resource for managing the PII learning advanced setting.

#### DEPRECATIONS

* Deprecated `active` field in `akamai_dns_record` resource

#### BUG FIXES:

* CPS
  * Fixed bug in `akamai_cps_dv_enrollment` resource when MTLS settings are provided ([#339](https://github.com/akamai/terraform-provider-akamai/issues/339))
  * Fixed `sans` field causing perpetual in-place update in `akamai_cps_third_party_enrollment` ([#415](https://github.com/akamai/terraform-provider-akamai/issues/415))

* GTM
  * Made `test_object` inside `liveness_test` required only for `test_object_protocol` values: `HTTP`, `HTTPS` or `FTP` ([I#408](https://github.com/akamai/terraform-provider-akamai/issues/408))

* Cloudlets
  * Added wait for propagation of policy activation deletions, before removing the policy in `akamai_cloudlets_policy` ([I#420](https://github.com/akamai/terraform-provider-akamai/issues/420))

* PAPI
  * Removed hostname validation on `akamai_property` resource ([I#422](https://github.com/akamai/terraform-provider-akamai/issues/422))


## 4.1.0 (Jun 1, 2023)

#### FEATURES/ENHANCEMENTS:

* GTM
  * New data sources:
    * `akamai_gtm_datacenter` - get datacenter information
    * `akamai_gtm_datacenters` - get datacenters information

## 4.0.0 (May 30, 2023)

#### BREAKING CHANGES:

* Appsec
  * Update malware policy `ContentTypes` to include `EncodedContentAttributes`.
  * Malware policy's `ContentTypes` is reported as part of an individual policy but is no longer included in the bulk report of all policies.

* PAPI
  * Remove `cpc_` prefix in `akamai_cp_code` resource and data source IDs

#### FEATURES/ENHANCEMENTS:

* Migrate to Terraform 1.3.7 version

* Akamai
  * Reword returned error when reading edgerc configuration encounters problems ([I#411](https://github.com/akamai/terraform-provider-akamai/issues/411))

* EdgeWorkers
  * Deactivate EdgeWorker versions upon EdgeWorker deletion([I#331](https://github.com/akamai/terraform-provider-akamai/issues/331))

* PAPI
  * Remove enforce `property-snippets` directory check ([I#378](https://github.com/akamai/terraform-provider-akamai/issues/378))
  * Improved variable evaluation logic in `akamai_property_rules_template` data source ([I#324](https://github.com/akamai/terraform-provider-akamai/issues/324), [I#385](https://github.com/akamai/terraform-provider-akamai/issues/385), [I#386](https://github.com/akamai/terraform-provider-akamai/issues/386))
    * Include path can now be provided using data source `variables`
    * `variables` can now reference each other and be used to build other `variables` e.g. `${env.abc} = "${env.prefix} cba"`
    * Variables existence is now verified early across all snippets inside the snippets directory - if variable is used in a snippet which is not included in final template and the variable is not defined, the processing will fail (previously variables were verified only when the snippet was loaded into final result)
  * (Internal usage only) Improved `compliance_record` attribute's syntax for `akamai_property_activation` and `akamai_property_include_activation`

#### BUG FIXES:

* Appsec
  * Fixed issue that in some cases allowed `terraform plan` to create a new config version as a side-effect of reading the current config.

* DNS
  * Fixed TXT record characters escaping issue in akamai_dns_record resource ([I#137](https://github.com/akamai/terraform-provider-akamai/issues/137))
  * Fixed issue when `target` in `akamai_dns_record` resource was not known during plan, the plan failed ([I#410](https://github.com/akamai/terraform-provider-akamai/issues/410))

* Cloudlets
  * Fixed bug related to regex validation for handling property delay in `akamai_cloudlets_policy_activation`
  * Fixed sporadic issue with `akamai_cloudlets_policy_activation` due to network delay

* PAPI
  * Fixed reading float values in `akamai_property_rules_builder`
  * Add validation for hostnames `cname_from` field in `akamai_property` resource
  * Assign only active property activation version in `akamai_property_activation` resource on read

## 3.6.0 (April 27, 2023)

#### FEATURES/ENHANCEMENTS:

* EdgeKV
  * Added resource:
    * `akamai_edgekv_group_items` - create, read, update, delete and import
  * Added data sources:
    * `akamai_edgekv_group_items` - reads group items associated with namespace and network
    * `akamai_edgekv_groups` - reads groups associated with namespace and network
  * Deprecated field `initial_data` under `akamai_edgekv` resource

#### BUG FIXES:

* Cloudlets
  * In some cases `akamai_cloudlets_application_load_balancer_activation` or `akamai_cloudlets_policy_activation` were not activating due to verification delay with property resource.

* CPS
  * Get CSR from long history ([I#403](https://github.com/akamai/terraform-provider-akamai/issues/403))

* GTM
  * Deprecated field `name` of `traffic_target` under `akamai_gtm_property` resource ([I#374](https://github.com/akamai/terraform-provider-akamai/issues/374))

* Image and Video Manager:
  * Fixed diff in `akamai_imaging_policy_image` resource for image policy attributes ([I#383](https://github.com/akamai/terraform-provider-akamai/issues/383)):
    * `Breakpoints.Widths`
    * `Hosts`
    * `Output.AllowedFormats`
    * `Output.ForcedFormats`
    * `Variables`
  * Fixed diff in `akamai_imaging_policy_video` resource for video policy attributes:
    * `Breakpoints.Widths`
    * `Hosts`
    * `Variables`
  * Fixed diff seen in exported imaging policy set - removed default values

* PAPI
  * `is_secure` and `variable` fields can only be used with `default` rule in `akamai_property_rules_builder` data source
  * Delete `product_id` from import of `akamai_edge_hostname`

## 3.5.0 (March 30, 2023)

#### FEATURES/ENHANCEMENTS:

* APPSEC
  * Advanced Options Settings - New settings added for Request Size Inspection Limit
    * Add data source `akamai_appsec_advanced_settings_request_body`
    * Add resource `akamai_appsec_advanced_settings_request_body`

* BOTMAN
  * Cache OpenAPI calls to improve performance

* Image and Video Manager
  * Add `forced_formats` and `allowed_formats` fields to `output` field

* PAPI
  * Add data source
    * `akamai_property_rules_builder` - create property rule trees directly from HCL (Beta).
  * Add `compliance_record` for `akamai_property_activation` resource

#### BUG FIXES:

* PAPI
  * Fix issue when `akamai_property` imported an older version and during update it didn't create a new version from it

* APPSEC
  * Fix issue updating rule action for ASE AUTO policy

## 3.4.0 (March 2, 2023)

#### FEATURES/ENHANCEMENTS:

* Various dependencies updated
* Updated Akamai Terraform Provider examples to be compliant with current Akamai Terraform Provider version and `TFLint`

* APPSEC
  * Advanced Options Settings - New settings added for Attack Payload Logging
    * Added data source
      [akamai_appsec_advanced_settings_attack_payload_logging](docs/data-sources/appsec_advanced_settings_attack_payload_logging.md)
    * Added resource
      [akamai_appsec_advanced_settings_attack_payload_logging](docs/resources/appsec_advanced_settings_attack_payload_logging.md)

#### BUG FIXES:

* APPSEC
  * Fix drift on `logFilename` element of `malware_policy`
  * Prevent changes to `rate_policy` field of existing `akamai_appsec_rate_policy_action` resource
  * Fix issue that disabled users from using all values allowed by the API in `akamai_appsec_rate_policy_action resource` resource
* PAPI
  * Fix issue when `akamai_property_include_activation` broke during creation, Terraform could not recover
  * Fixed issue that `property_rules_template` data source failed with multiple includes in array ([#387](https://github.com/akamai/terraform-provider-akamai/pull/387))

## 3.3.0 (February 2, 2023)

#### FEATURES/ENHANCEMENTS:

* Support for Go 1.18

* PAPI - Added data source for property activation
  * [akamai_property_activation](docs/data-sources/property_activation.md) - get activation by network

* CPS
  * Add `preferred_trust_chain` to `csr` attribute for `akamai_cps_dv_enrollment` resource

#### BUG FIXES:

* GTM
  * Fixed diff in resources:
    * `resource_akamai_gtm_asmap` for field `assignment.as_numbers`
    * `resource_akamai_gtm_cidrmap` for field `assignment.blocks`
    * `resource_akamai_gtm_geomap` for field `assignment.countries`
    * `resource_akamai_gtm_domain` for field `email_notification_list`
    * `resource_akamai_gtm_resource` for field `resource_instance.load_servers`

* CPS
  * Fixed terraform always showing diff for fields that use unicode characters ([#368](https://github.com/akamai/terraform-provider-akamai/issues/368))

## 3.2.1 (December 16, 2022)

#### BUG FIXES:

* PAPI
  * Fix `rule_format` in `akamai_property` to accept `latest`

## 3.2.0 (December 15 2022)

#### FEATURES/ENHANCEMENTS:

* PAPI - Add support for Property Includes
  * Added resources:
    * [akamai_property_include](docs/resources/property_include.md) - create, read, update, delete and import
    * [akamai_property_include_activation](docs/resources/property_include_activation.md) - create, read, update, delete and import
  * Added data sources:
    * [akamai_property_include_activation](docs/data-sources/property_include_activation.md) - get latest include activation by network
    * [akamai_property_include_parents](docs/data-sources/property_include_parents.md) - get property include parents information
    * [akamai_property_include_rules](docs/data-sources/property_include_rules.md) - get property include version rules information
    * [akamai_property_include](docs/data-sources/property_include.md) - get property include version information
    * [akamai_property_includes](docs/data-sources/property_includes.md) - list property includes information

* APPSEC
  * Add `json` attribute to `akamai_appsec_security_policy` data source to allow obtaining policy name given its ID.

#### BUG FIXES:

* APPSEC
  * Fixed bug that prevented `akamai_appsec_ip_geo` resource from sending correct network lists in `block` mode.
  * Fixed bug that prevented `akamai_appsec_configuration` data source from reporting error correctly when a nonexistent configuration is specified.

## 3.1.0 (December 1, 2022)

#### FEATURES/ENHANCEMENTS:

* CPS
  * New data sources:
    * [akamai_cps_csr](docs/data-sources/cps_csr.md) - returns latest Certificate Signing Request for given enrollment
    * [akamai_cps_deployments](docs/data-sources/cps_deployments.md) - returns deployed certificates for given enrollment
    * [akamai_cps_warnings](docs/data-sources/cps_warnings.md) - returns a map of all possible CPS warnings (ID to warning message). The IDs can be later used to approve warnings (auto_approve_warnings field)
  * Added resources allowing management of third-party enrollments:
    * [akamai_cps_third_party_enrollment](docs/resources/cps_third_party_enrollment.md) - create, read, update, delete and import third-party enrollments
    * [akamai_cps_upload_certificate](docs/resources/cps_upload_certificate.md) - create, read, update and delete
  * Resource cps_dv_enrollment
    * Deprecate `enable_multi_stacked_certificates` field. Now its value is always `false`.

#### BUG FIXES:

* PAPI
  * Fixed update of ip_behavior in `akamai_edge_hostname` resource ([#354](https://github.com/akamai/terraform-provider-akamai/issues/354))

## 3.0.0 (October 27, 2022)

#### BREAKING CHANGES:

* APPSEC
  * Require network list sync point for network list activation ([#326](https://github.com/akamai/terraform-provider-akamai/pull/326))

#### FEATURES/ENHANCEMENTS:

* APPSEC
  * Automatically activate network list when contents are modified
  * Increase timeout for security configuration activation to 90 minutes ([#348](https://github.com/akamai/terraform-provider-akamai/issues/348))

* Datastream
  * Added `akamai_datastreams` data source ([#327](https://github.com/akamai/terraform-provider-akamai/issues/327))
  * Added new features to `akamai_datastream` resource
    * new connectors: Elasticsearch, NewRelic and Loggly
    * Splunk and Custom HTTPS connectors were extended with ability to provide mTLS certificates configuration
    * SumoLogic, Splunk and Custom HTTPS connectors were extended with ability to specify custom HTTP headers

#### BUG FIXES:

* APPSEC
  * Fix incorrect payload sent by `akamai_appsec_ip_geo` resource in allow mode

* Datastream
  * Fixed problem with updating the configuration of the following connectors: Splunk, SumoLogic, Custom HTTPS, Datadog

* GTM
  * Fixed unreadable diff when single attribute is changed in traffic target
    > If upgrading to provider version 3.0.0 from an older version and using Akamai GTM Properties, you might see a switch of targets during the first apply. This is needed to get your terraform state in sync with our API, the following terraform plan/apply will not be affected

## 2.4.2 (October 4, 2022)

#### FEATURES/ENHANCEMENTS:

* IAM
  * Update docs for following resources and datasources as they are no longer in Beta
    * `akamai_iam_grantable_roles`
    * `akamai_iam_blocked_user_properties`
    * `akamai_iam_group`
    * `akamai_iam_role`

* Image and Video Manager
  * Update docs for the sub-provider as it's no longer in Beta

#### BUG FIXES:

* Botman
  * Fix page header for the Botman Getting Started Guide.

## 2.4.1 (September 29, 2022)

#### FEATURES/ENHANCEMENTS:

* [IMPORTANT] Added Bot Management API Support
  * Added resources allowing management of:
    * `akamai_bot_category_action` - read, update and import
    * `bot_analytics_cookie` - read, update and import
    * `bot_category_exception` - read, update and import
    * `bot_detection_action` - read, update and import
    * `bot_management_settings` - read, update and import
    * `challenge_action` - create, read, update, delete and import
    * `challenge_interception_rules` - read, update and import
    * `client_side_security` - read, update and import
    * `conditional_action` - create, read, update, delete and import
    * `custom_bot_cateogry` - create, read, update, delete and import
    * `custom_bot_category_action` - read, update and import
    * `custom_bot_category_sequence` - read, update and import
    * `custom_client` - create, read, update, delete and import
    * `custom_defined_bot` - create, read, update, delete and import
    * `custom_deny_action` - create, read, update, delete and import
    * `javascript_injection` - read, update and import
    * `recategorized_akamai_defined_bot` - create, read, update, delete and import
    * `serve_alternate_action` - create, read, update, delete and import
    * `transactional_endpoint_protection` - read, update and import
    * `transactional_endpoint` - create, read, update, delete and import
  * Added data sources:
    * `akamai_bot_category` - list akamai bot categories
    * `akamai_bot_category_action` - list akamai bot category actions
    * `akamai_defined_bot` - list akamai defined bots
    * `bot_analytics_cookie` - get bot analytics cookie
    * `bot_analytics_cookie_values` - list bot analytics cookie values
    * `bot_category_exception` - list bot category exceptions
    * `bot_detection` - list bot detections
    * `bot_detection_action` - list bot detection actions
    * `bot_endpoint_coverage_report` - get bot endpoint coverage report
    * `bot_management_settings` - list bot management settings
    * `challenge_action` - list challenge actions
    * `challenge_interception_rules` - list challenge interception rules
    * `client_side_security` - get client side security
    * `conditional_action` - list conditional actions
    * `custom_bot_cateogry` - list custom bot categories
    * `custom_bot_category_action` - list custom bot category actions
    * `custom_bot_category_sequence` - get custom bot category sequence
    * `custom_client` - list custom clients
    * `custom_defined_bot` - list custom defined bots
    * `custom_deny_action` - list custom deny actions
    * `javascript_injection` - get javascript injection
    * `recategorized_akamai_defined_bot` - list recategorized akamai defined bots
    * `response_action` - list response actions
    * `serve_alternate_action` - list serve alternate actions
    * `transactional_endpoint` - list transactional endpoints
    * `transactional_endpoint_protection` - read, update and import

* APPSEC
  * New data sources:
    * `akamai_appsec_malware_content_types` - list available content types for malware protection
    * `akamai_appsec_malware_policies` - list malware policies
    * `akamai_appsec_malware_policy_actions` - list malware policy actions
  * New resources:
    * `akamai_appsec_malware_policy` - create, modify, or delete malware policies
    * `akamai_appsec_malware_policy_action` - create, modify, or delete the actions associated with a malware policy
    * `akamai_appsec_malware_policy_actions` - create, modify, or delete the actions associated with one or more policies within a given security policy
    * `akamai_appsec_malware_protection` - enable or disable malware protection for a security policy

* EdgeWorkers
  * New data sources ([#331](https://github.com/akamai/terraform-provider-akamai/issues/331)):
    * [akamai_edgeworker](docs/data-sources/edgeworker.md) - returns data for specific edgeworker, corresponding version and bundle information
    * [akamai_edgeworker_activation](docs/data-sources/edgeworkers_activation.md) - returns the latest activation in provided network
  * Resources:
    * `akamai_edgeworker_activation` - import

#### BUG FIXES:

* GTM
  * Fix diff for traffic_targets servers in `akamai_gtm_property` resource

## 2.3.0 (August 25, 2022)

#### FEATURES/ENHANCEMENTS:

* APPSEC
  * Add notification_emails to activations resource
  * Deprecate existing import functionality; use `cli-terraform export-appsec` instead.

* CPS
  * Extend `akamai_cps_dv_enrollment` with `allow_duplicate_common_name` field
  * New data sources:
    * [akamai_cps_enrollment](docs/data-sources/cps_enrollment.md) - returns data for specific enrollment
    * [akamai_cps_enrollments](docs/data-sources/cps_enrollments.md) - returns data for all of a specific contract's enrollments

#### BUG FIXES:

* Cloudlets
  * Add missing cloudlet codes in Cloudlets documentation ([#323](https://github.com/akamai/terraform-provider-akamai/issues/323))

* EdgeWorker
  * Fix EdgeWorker bundle hash calculation ([#321](https://github.com/akamai/terraform-provider-akamai/issues/321))

* GTM
  * Fix diff for traffic_targets in `akamai_gtm_property` resource
  * Fix `akamai_gtm_domain` shows diff after import
  * Fix `akamai_gtm_resource` shows diff after import
  * Fix terraform import of `akamai_gtm_asmap` does not import assignments

* PAPI
  * Fix error when using uppercase for `edge_hostname` ([#330](https://github.com/akamai/terraform-provider-akamai/issues/330))
  * Fix problematic state file when attempting to change `akamai_cp_code` `group_id`([#322](https://github.com/akamai/terraform-provider-akamai/issues/322))
  * Fix panic on `akamai_property_rules_template` on empty property_snippets file ([#332](https://github.com/akamai/terraform-provider-akamai/issues/332))

## 2.2.0 (June 30, 2022)

#### FEATURES/ENHANCEMENTS:

* APPSEC
  * Added penalty box support for security policy in evaluation mode

* IAM
  * Extended `akamai_iam_user`:
    * `is_locked` field has been deprecated in favor of `lock`
  * Added resources allowing management of:
    * `akamai_iam_blocked_user_properties` - create, read, update and import
    * `akamai_iam_group` - create, read, update, delete and import
    * `akamai_iam_role` - create, read, update, delete and import
  * Added data sources:
    * `akamai_iam_grantable_roles` - list grantable roles
    * `akamai_iam_timezones` - list supported timezones

#### BUG FIXES:

* APPSEC
  * Fix drift in `EffectiveTimePeriod`, `SamplingRate`, `LoggingOptions`, and `Operation` fields of custom rule resource.
  * Fix crash when eval rule API returns an error.
  * Fix incorrect error report when activation API returns an error.

## 2.1.1 (Jun 9, 2022)

#### BUG FIXES:

* Fix vulnerability for HashiCorp go-getter

## 2.1.0 (Jun 2, 2022)

#### FEATURES/ENHANCEMENTS:

* Support for Darwin ARM64 architecture ([GH#236](https://github.com/akamai/terraform-provider-akamai/issues/236))

* Image and Video Manager
  * New data sources:
    * `akamai_imaging_policy_image` - generate JSON for image policy
    * `akamai_imaging_policy_video` - generate JSON for video policy
  * Add `ImQuery` transformation
  * Add `Composite` transformation to `PostBreakpointTransformations`

#### BUG FIXES:

* PAPI
  * Update documentation for `akamai_property_rules_template`
  * Track remote changes in property rules ([#305](https://github.com/akamai/terraform-provider-akamai/issues/305))

* IAM
  * `akamai_iam_user`: remove phone number validation, to allow international phone number format

## 2.0.0 (Apr 28, 2022)

#### BREAKING CHANGES:

* APPSEC
  * Require version number for security configuration activation

#### FEATURES/ENHANCEMENTS:

* APPSEC
  * Add tuning recommendations for eval rulesets
  * Require security policy ID for bypass network list data source & resource

#### BUG FIXES:

* PAPI
  * Resource `akamai_property`: handle secure by default API errors

## 1.12.1 (Apr 6, 2022)

#### BUG FIXES:

* Added Image and Video Manager Documentation

* Include `terraform-provider-manifest`

## 1.12.0 (Mar 31, 2022)

#### FEATURES/ENHANCEMENTS:

* [IMPORTANT] Added Image and Video Manager API support
  * Added resources allowing management of:
    * `akamai_imaging_policy_image` - create, read, update, delete and import
    * `akamai_imaging_policy_set` - create, read, update, delete and import
    * `akamai_imaging_policy_video` - create, read, update, delete and import

* CLOUDLETS
  * Support for RC cloudlet type (Request Control)

* PAPI
  * Added support for update `akamai_cp_code` resource
  * Added data source:
    * `akamai_properties_search` - list properties matching a specific hostname, edge hostname or property name

* Support for Go 1.17

#### BUG FIXES:

* DATASTREAM
  * Fix ordering sensitivity for JSON based configuration ([#287](https://github.com/akamai/terraform-provider-akamai/issues/287))

* PAPI
  * Fix CP code name forces replacement by adding update functionality in `akamai_cp_code` resource ([#262](https://github.com/akamai/terraform-provider-akamai/issues/262))

* Add metadata required by terraform registry

## 1.11.0 (Mar 3, 2022)

#### FEATURES/ENHANCEMENTS:

* [IMPORTANT] Added EdgeWorkers and EdgeKV API support
  * Added resources allowing management of:
    * EdgeWorker and EdgeWorker activations:
      * `akamai_edgeworker` - create, read, update, delete and import EdgeWorker
      * `akamai_edgeworkers_activation` - create, read, update and delete EdgeWorker activations
    * EdgeKV:
      * `akamai_edgekv` - create, read, update, delete and import an EdgeKV namespace
  * Added data sources for EdgeWorkers:
    * `akamai_edgeworkers_resource_tier` - lists information about resource tiers
    * `akamai_edgeworkers_property_rules` - generates property rule and behavior to associate an EdgeWorker to a property

* CLOUDLETS
  * Support for AS cloudlet type (Audience Segmentation)

#### BUG FIXES:

* APPSEC
  * Prevent 409 Conflict error caused by simultaneous network activation requests
  * Allow updating network list activation without destroying and recreating
  * Update unit tests to remove "NonEmptyPlanExpected" attribute

* CPS
  * Apply on resource `akamai_cps_dv_enrollment` is not idempotent if SANs contain common_name

## 1.10.1 (Feb 10, 2022)

#### FEATURES/ENHANCEMENTS:

* APPSEC
  * Cache OpenAPI calls for config & WAFMode information
  * Allow separate resources for individual protection settings

* CLOUDLETS
  * ALB cloudlet activation: allow modification of the `network` field without destroying the existing activation
  * Policy activation: allow modification of the `network` field without destroying the existing activation

#### BUG FIXES:

* CLOUDLETS
  * Changed schema for `akamai_cloudlets_application_load_balancer` resource, to fix struct validation error during update phase
  * Fixed client side validation to allow a datacenter percentage of 0% in `akamai_cloudlets_application_load_balancer` resource

* PAPI
  * Fix error in `akamai_property_activation` resource, which was blocking rolling back to any previous property activation ([#272](https://github.com/akamai/terraform-provider-akamai/issues/272))

## 1.10.0 (Jan 27, 2022)

#### FEATURES/ENHANCEMENTS:

* CLOUDLETS
  * Support for VP cloudlet type (Visitor Prioritization)
  * Support for CD cloudlet type (Continuous Deployment / Phased Release)
  * Support for FR cloudlet type (Forward Rewrite)
  * Support for AP cloudlet type (API Prioritization)

* APPSEC
  * Remove WAP-only datasource and resources
  * Add support for Evasive Path Match feature

* NETWORK LISTS
  * Include `contract_id` & `group_id` in `akamai_networklist_network_lists` datasource

* PAPI
  * Add support for array type variables in akamai_property_rules_template ([#257](https://github.com/akamai/terraform-provider-akamai/issues/257))

## 1.9.1 (Dec 16, 2021)

#### BUG FIXES:
* DNS
  * Refactored MX Bind processing and target suppress to fix failing import

## 1.9.0 (Dec 6, 2021)

#### FEATURES/ENHANCEMENTS:
* [IMPORTANT] Added Cloudlets API support
  * Added resources allowing management of policy and policy activations:
    * `akamai_cloudlets_policy` - create, read, update, delete and import policy
    * `akamai_cloudlets_policy_activation` - create, read, update and delete policy activations
  * Added resources allowing management of application load balancer configuration and application load balancer activations:
    * `akamai_cloudlets_application_load_balancer` - create, read, update, delete and import application load balancer configuration
    * `akamai_cloudlets_application_load_balancer_activation` - create, read, update and delete application load balancer activations
  * Added data sources:
    * `akamai_cloudlets_policy` - lists information about policy
    * `akamai_cloudlets_application_load_balancer` - lists information about application load balancer configuration
    * `akamai_cloudlets_application_load_balancer_match_rule` - lists information about application load balancer match rules
    * `akamai_cloudlets_edge_redirector_match_rule` - lists information about edge redirector match rules
* APPSEC
  * Add group/contract ID support to network list resource ([#243](https://github.com/akamai/terraform-provider-akamai/issues/243))
  * Add tuning recommendations data source
  * Add support for advanced exceptions in ASE rules
  * Update WAP bypass network lists for multi-policy WAP
  * Deprecate WAP-only datasource & resources
* PAPI
  * Updated documentation for data source akamai_property_rules
  * Allowed user to select a rule format in `resource akamai_property`
  * Added optional `use_cases` attribute for `akamai_edge_hostname` resource
#### BUG FIXES:
* Fixed example usage for provider import ([#212](https://github.com/akamai/terraform-provider-akamai/pull/212))
* PAPI
  * Removing default value for `ip_behavior` in `akamai_edge_hostname` resource ([#213](https://github.com/akamai/terraform-provider-akamai/pull/213))
  * Returned an error if `edge_hostname` attribute in `akamai_edge_hostname` resource does not exist  ([#258](https://github.com/akamai/terraform-provider-akamai/issues/258))
* CPS
  * Attribute `dns_challenges` should not be empty on initial apply for `akamai_cps_dv_enrollment` resource ([#253](https://github.com/akamai/terraform-provider-akamai/issues/253))
* DATASTREAM
  * Attribute `dataset_fields_ids` should not be sorted numerically in `akamai_datastream` resource ([#263](https://github.com/akamai/terraform-provider-akamai/issues/263))
* GTM
  * Attribute `datacenter_id` should be required in `akamai_gtm_geomap` resource ([#259](https://github.com/akamai/terraform-provider-akamai/issues/259))

## 1.8.0 (Oct 25, 2021)

#### FEATURES/ENHANCEMENTS:
* [IMPORTANT] DATASTREAM - Added DataStream configuration support
  * New [DataStream module](docs/guides/get_started_datastream.md). This module provides scalable, low latency streaming of property data in raw form
  * New resource:
    * [akamai_datastream](docs/resources/datastream.md) - create, read and update log streams
  * New data sources:
    * [akamai_datastream_activation_history](docs/data-sources/datastream_activation_history.md) - list detailed information about the activation status changes for all versions of a stream
    * [akamai_datastream_dataset_fields](docs/data-sources/datastream_dataset_fields.md) - list groups of data set fields available in the template
* PAPI
  * New [akamai_property_rules_template](docs/data-sources/property_rules_template.md) data source, which lets you use JSON template files to configure a rule tree

## 1.7.1 (Sept 30, 2021)

#### FEATURES/ENHANCEMENTS:
* PAPI
  * Handling `note` field during property deactivation
* APPSEC
  * Major documentation updates and clean up

#### BUG FIXES:
* PAPI
  * GRPC limit increased to 64MB ([#220](https://github.com/akamai/terraform-provider-akamai/issues/220))

## 1.7.0 (Aug 19, 2021)

#### FEATURES/ENHANCEMENTS:
* Terraform Plugin SDK updated to v2.7.0
* Provider tested and now supports Terraform 1.0.4

* APPSEC
  * Add wap_selected_hostnames data source and resource
  * Remove import templates for deprecated features
  * Display policy IDs for siem settings in separate table
  * Get an evaluation attack group's or risk score group's action
* NETWORK LISTS
  * Support contract_id and group_id for network list create/update
* PAPI
  * Possibility to set `note` field in property_activation resource
  * Additional checks and validations in `terraform plan` ([#245](https://github.com/akamai/terraform-provider-akamai/issues/245))

#### BUG FIXES:
* APPSEC
  * Configuration drift on reputation_profile create/apply
  * Fix incorrect comments/URL references in inline documentation
  * Data source akamai_appsec_security_policy returning incorrect policy ID
* DNS
  * Trim contract (ctr_) and group (grp_) prefixes when comparing configuration and TF state values ([#242](https://github.com/akamai/terraform-provider-akamai/issues/242))
* GTM
  * Trim contract (ctr_) and group (grp_) prefixes when comparing configuration and TF state values

## 1.6.1 (Jul 21, 2021)

#### BUG FIXES:
* DNS
  * Fixed contract id not being set in zone import and made group optional ([#242](https://github.com/akamai/terraform-provider-akamai/issues/242))
* GTM
  * Fixed documentation mismatch with optional/required fields on nested objects for `akamai_gmt_property` resource ([#240](https://github.com/akamai/terraform-provider-akamai/issues/240))
* PAPI
  * Fixed issue with property hostnames list changing order in diff ([#230](https://github.com/akamai/terraform-provider-akamai/issues/230))
  * Fixed idempotency issue on `akamai_property` resource ([#226](https://github.com/akamai/terraform-provider-akamai/issues/226))
  * Fixed issue with terraform showing misleading diff on `rules` field in `akamai_property` ([#234](https://github.com/akamai/terraform-provider-akamai/issues/234))
* CPS
  * Added `sans` field on `akamai_cps_dv_validation` to enable resending acknowledgement on after SANS are updated

#### FEATURES/ENHANCEMENTS:
* CPS
  * `akamai_cps_dv_enrollment` now accepts `contract_id` with `ctr_` prefix

## 1.6.0 (June 21, 2021)

#### BREAKING CHANGES:
* APPSEC
  * Configuration version numbers are no longer supported for most data sources and resources, as described below.
  * The following data sources are no longer supported:
    * akamai_appsec_attack_group_actions
    * akamai_appsec_attack_group_condition_exception
    * akamai_appsec_eval_rule_actions
    * akamai_appsec_eval_rule_condition_exception
    * akamai_appsec_rule_actions
    * akamai_appsec_rule_condition_exception
  * The following resources are no longer supported:
    * akamai_appsec_attack_group_action
    * akamai_appsec_attack_group_condition_exception
    * akamai_appsec_configuration_clone
    * akamai_appsec_configuration_version_clone
    * akamai_appsec_eval_rule_action
    * akamai_appsec_eval_rule_condition_exception
    * akamai_appsec_rule_action
    * akamai_appsec_rule_condition_exception
    * akamai_appsec_security_policy_clone
    * akamai_appsec_security_policy_protections

#### BUG FIXES:
* PAPI
   * Fixed issue causing edgehostnames not being set properly in state intermittently

#### FEATURES/ENHANCEMENTS:
* [IMPORTANT] CPS - Added Certificate Provisioning API support
  * Added resources allowing management of DV enrollments:
    * akamai_cps_dv_enrollment - create, read, update and delete DV enrollments
    * akamai_cps_dv_validation - inform CPS of finished validation, track change status

* APPSEC
  * The provider now determines automatically the version number to use for data source and resource operations.
    The most recent version of the specified configuration will be used if it is not currently active in either
    staging or production. If the most recent version is currently active, that version will be cloned and the
    newly cloned version will be used. The version attribute has been removed from all resource and data definitions,
    with the exception of the following data sources:
    * akamai_appsec_configuration_version
    * akamai_appsec_export_configuration
  * The export output templates supported by the akamai_appsec_export_configuration data source have been updated
    to remove version attributes.
  * The functionality for cloning and renaming configurations and security policies has been integrated into
    the respective resources. The separate resources for cloning and renaming have been removed. The affected
    elements are listed in the `BREAKING CHANGES` section above.
  * The action and condition_exception functionality for rule, eval-rule and attack-group resources have been
    consolidated into the respective data sources. The individual data sources and resources have been removed,
    and the remaining ones have been renamed. The affected elements are listed in the `BREAKING CHANGES` section above.
  * The akamai_appsec_activation resource's ForceNew attribute is no longer supported.
  * Resource updates that include modifications to the config_id or security_policy_id attributes are forbidden.
  * The akamai_appsec_siem_setting resource's output_text attribute is no longer supported.
  * The tabular output from the export_configuration data source has been improved.
  * The sample configuration file in the source repository has been updated to standardize names and remove
    version attributes.
  * Policy protections are now set individually. The separate resources for setting individual policy_protections
    resources has been removed.
  * The Getting Started guide for Appsec has been updated to include more information on importing resources, including
    a list of the supported output templates.
  * The following data sources have been added:
    * akamai_appsec_advanced_settings_pragma_header
    * akamai_appsec_attack_groups
    * akamai_appsec_eval_rules
    * akamai_appsec_rules
  * The following resources have been added:
    * akamai_appsec_advanced_settings_pragma_header
    * akamai_appsec_api_constraints_protection
    * akamai_appsec_attack_group
    * akamai_appsec_eval_rule
    * akamai_appsec_ip_geo_protection
    * akamai_appsec_rule

* PAPI
  * New optional parameter, which allows to import a specific property version.
    Additional information in [Property resource](https://registry.terraform.io/providers/akamai/akamai/latest/docs/resources/property#import)

## 1.5.1 (Apr 21, 2021)

#### BUG FIXES:

* APPSEC
  * Suppress 'null' text on output of empty/false values
  * Prevent configuration drift when reapplying configuration after importing or creating resources
  * Update configuration version in local state file when modified in config.tf
  * Use uppercase when managing GEO network list elements
  * Display both API & website match targets in text_output
  * Remove unused output_text from code and documentation
  * Set network_list_id on network list import
  * Add comments to simplify importing resources using "terraform import"

* PAPI
   * Fixed issue causing inconsistent state when activation has rule errors ([#219](https://github.com/akamai/terraform-provider-akamai/issues/219))
   * Fixed issue with `resource_akamai_property` not setting product_id during import ([#224](https://github.com/akamai/terraform-provider-akamai/issues/224))
   * Rule warnings are not set in state anymore in `resource_akamai_property` and `resource_akamai_property_activation` to address size concerns of state file. Users will still be able to see them in logs as warnings

* DNS - Fix panic when zone already exists on create
* GTM - Deprecate and ignore Property field static_ttl. Add warning if present in property resource config

#### FEATURES/ENHANCEMENTS:
* PAPI - `resource_akamai_property_activation` now allows new optional argument `auto_acknowledge_rule_warnings`. Refer to [Property Activation Resource](docs/resources/property_activation.md)

## 1.5.0 (Mar 30, 2021) PAPI - Secure by default integration

#### BREAKING CHANGES:
* PAPI - `resource_akamai_property:` Changed hostnames field to a block type syntax to support additional user inputs. Refer to [Property Resource](docs/resources/property.md) for new syntax.

**Important Note**
Existing terraform users with hostnames defined in older syntax need to manually fix their hostnames configuration and existing state if needed. Additional info in [Property Resource](docs/resources/property.md)

#### BUG FIXES:

* PAPI
   * Fixed issue with version attributes not being set properly ([#208](https://github.com/akamai/terraform-provider-akamai/issues/208))
   * Fixed issue with `data_akamai_property_rules_template` not interpolating `#include` files properly
   * Fixed issue with `data_akamai_property_rules_template` not merging nested files properly

#### FEATURES/ENHANCEMENTS:
* PAPI
   * New [Hostnames Datasource](docs/data-sources/property_hostnames.md) to query hostnames and poll certificate status
   * Improved error handling and error messages in `property` and `property_activation` resources

## 1.4.0 (Mar 17, 2021) Network Lists

These are the operations supported in the Network Lists API v2:

* Create a network list
* Update an existing network list
* Get the existing network lists, optionally filtering by name or type
* Subscribe to a network list
* Activate a network list

## 1.3.1 (Mar 4, 2021)
* PAPI - Fixed issue with rules causing advanced locked behaviors to fail

## 1.3.0 (Feb 25, 2021) APPSEC - Extended list of supported list endpoints from APPSEC API

#### BREAKING CHANGES:
* PAPI
    * `data_akamai_property_rules_template:` snippets files should now be placed under `property-snippets` directory and should have `.json` extension

#### FEATURES/ENHANCEMENTS:
* APPSEC
    * Custom Deny
    * SIEM Setting
    * Advanced Options Settings
    * API Match Target
    * API Request Constraint
    * Create/Delete/Rename Security Policy
    * Host Coverage / Edit Version Notes
    * All WAP Features / WAP Hostname Evaluation
    * Create Security Configuration
    * Rename Security Configuration Version
    * Delete Security Configuration Version
    * Clone Security Configuration
    * Import tool for adding existing resources to Terraform state ([#207](https://github.com/akamai/terraform-provider-akamai/issues/207))
* DNS
    * Create SOA and NS Records on zone read if don't exist.
    * Add HTTPS, SVCB record support
* GTM
    * Add validation for property type and traffic targets combination

#### BUG FIXES:
* PAPI
    * Fixed issue causing hostnames to be appended instead of being replaced
    * Fixed issue causing version and rule comments being dropped ([#55](https://github.com/akamai/terraform-provider-akamai/issues/55))
    * Fixed client side validation to allow certain PAPI errors to passthrough
    * Fixed issue causing incorrect property version being stored in state for certain scenarios
* DNS
    * Suppress NS Record target diff if old and new equal without trailing 'period' ([#189](https://github.com/akamai/terraform-provider-akamai/issues/189))
    * Fail on attempted Zone deletion. Not supported.

## 1.2.1 (Feb 4, 2021)

#### BUG FIXES:
* PAPI -- Fixed crash caused by passing computed cpCode as a variable in rules to akamai_property
* PAPI -- Deprecated "product" attribute in akamai_cp_code resource and changed it "product_id"

## 1.2.0 (Jan 14, 2021) Identity and Access Management support

These are the operations supported in the Identity Management: User Administration API v2:

* Create a new user
* Update a user's profile
* Update a user's role assignments
* Delete a user

## 1.1.1 (Jan 8, 2021)
* APPSEC - Documentation formatting fixes

## 1.1.0 (Jan 7, 2021) APPSEC - Extended list of supported endpoints from APPSEC API:
  * DDoS Protection -- Rate Policy & Action
  * DDoS Protection -- Slowpost setting & Action
  * Application Layer Protection -- Rule Action, Exceptions & Conditions
  * Application Layer Protection -- Rule Evaluation Action, Exceptions & Conditions
  * Application Layer Protection -- Attack Group Action, Exceptions & Conditions
  * Application Layer Protection -- Rule Upgrade & Change Mode for Rule Eval
  * Reputation Profile & Action
  * Network Layer Control -- IP & GEO setting

## 1.0.0 (Dec 9, 2020) Provisioning redesign

#### BREAKING CHANGES:
* provider: configuring via an inline provider block (`property`, `dns`, or `gtm`) has been replaced with a more general `config` block that works the same way.
* There are several breaking changes in the 1.0 release.  You should consult the [Migration guide](docs/guides/1.0_migration.md) for details.
  * resources/akamai_property_activation no longer supports the following fields : activate.  version has gone from being optional to being a required field.
  * data-sources/akamai_property_rules removed in favor of using template JSON object to better work with other Akamai tools and documentation that is all JSON based.
  * resources/akamai_property_variables removed in favor of directly managing the variable segment as part of ruletree object.
  * resources/akamai_cp_code no longer auto-imports on create. If a conflict is detected will error out and to ignore simply import the resource.
  * resources/akamai_edge_hostname no longer supports the following fields : ipv4, ipv6. The revised resource allows setting ip_behavior directly.
  * resources/akamai_property no longer supports the following fields : cp_code, origin, variables, is_secure, contact. The revised resource simplifies the object structure and removes the ability to set the same value more than one way.
#### NOTES:
* provider/papi: changed attribute names in Provisioning to distinguish objects and names from id attributes.  In prior releases, "group" could represent a name, an id, or sometimes both. This release distinguishes them with distinct attribute names "group_name", "group_id" instead of "group"."
#### KNOWN BUGS:
* resources/akamai_property removing hostnames attribute can result in repeated noop update calls because in this case removal means the hostname relationships are un-managed leaving the attribute as empty is a better way to express this change.
#### FEATURES:
* data-sources/akamai_properties added to list properties accessible to the user.
* data-sources/akamai_property_contracts added to list contracts accessible to the user.
* data-sources/akamai_property_groups added to list groups accessible to the user.
* data-sources/akamai_property_products added to list products associated with a given contract.
* data-sources/akamai_property_rule_formats added to list rule_formats.
* data-sources/akamai_property_rules changed to output the structure of a particular rule version on the server. NOTE: this is NOT the same as the deprecated datasource used for rule formatting.
* data-sources/akamai_rules_template added to handle file based JSON templating for rules tree data management
#### ENHANCEMENTS:
* resources/akamai_property_activation aliased property to property_id. Returns these additional attributes : target_version, warnings, errors, activation_id, and status
#### BUG FIXES:
* provider: provider configuration validation requires an edgerc file configured and present even when environment variable-based configuration was used.
* provider: provider inline configuration support was re-introduced as a new config field.
* resources/akamai_property_activation activating and destroying activation for the same property multiple times in a row would fail on second destroy attempt and subsequent destroy attempts with "resource not found error" message.
* resources/akamai_property_activation wrong activation id read for property versions that had been activated and deactivated multiple time.
#### MINOR CHANGES:
* resources/akamai_property aliased property to property_id. contract to contract_id, and product to product_id and account to account_id.  Renamed version to latest_version.
* data-sources/akamai_contract aliased group to group_id and/or group_name.
* data-sources/akamai_cp_code aliased group to group_id and contract to contract_id.
* data-sources/akamai_group aliased name to group_name and contract to contract_id.

## 0.11.0 (Nov 19,2020)

#### NOTES:
* provider: Added support for application security API
#### BUG FIXES:
* provider: Updated edgegrid library to version 2.0.2. This should include the following fixes:
    * Re-enabled global account switch key support in edgerc files for reseller accounts.
    * PAPI - edgehostname updated returns - The System could not find cnameTo value
    * PAPI - property update return error - You provided an Etag that does not represent the last edit. Another edit has occurred, so check your request again before retrying.

## 0.10.2 (Oct 22,2020)
#### NOTES:
* Documentation formatting
#### KNOWN BUGS:
* provider: provider configuration validation requires an edgerc file configured and present even when environment variable-based configuration was used.
* provider: support for configuring the provider via an inline provider block (`property`, `dns`, or `gtm`) no longer works.  Users should use edgerc file or Terraform environment args to configure instead.

## 0.10.1 (Not released)

## 0.10.0 (Oct 20,2020)

#### NOTES:
* provider: The backing edgegrid library was entirely rewritten.  Provider behavior should be preserved but there is chance of incidental changes due to the project size.
* resources/akamai_edge_hostname: edge_hostname field should be provided with an ending of edgesuite.net, edgekey.net, or akamaized.net.  If a required suffix is not provided then edgesuite.net is appended as default.
#### KNOWN BUGS:
* provider: provider configuration validation requires an edgerc file configured and present even when one should not be needed.
* provider: support for configuring the provider via an inline provider block (`property`, `dns`, or `gtm`) no longer works.  Users should use edgerc file or Terraform environment args to configure instead.
#### ENHANCEMENTS:
* provider: improved error handling and improved message consistency
* provider: release notes categorize updates according to Terraform best practices guide.
* resources/akamai_cp: support ids with and without prefixes
* resources/akamai_edge_hostnames: support ids with and without prefixes
* resources/akamai_property: support ids with and without prefixes
* resources/akamai_property_activation: support ids with and without prefixes
#### BUG FIXES:
* resources/akamai_property: [AT-42] Fix criteria_match values handling
* provider: fixed documentation to properly present guides and categories on Hashicorp Terraform registry site
* resources/edge_hostname: added error when neither IPV4 nor IPV6 is selected
* resources/akamai_property: comparisons in rule tree now properly ignore equivalent values with attribute order differences.
* data-sources/akamai_property_rules: comparisons in rule tree now properly ignore equivalent values with attribute order differences.
* provider: updated all error messages to better identify issues and actions required by user
* provider: fixed crash due to unexpected data types from unexpected API responses
* provider: fixed crash due to unexpected data types in Terraform files
* provider: errors now get reported using Terraform diagnostics allowing much more detail to be passed to user when an error occurs.

## 0.9.1 (Sept 02, 2020)
#### BREAKING CHANGES:
* [IMPORTANT] Dropped support for TF clients <= 0.11. Provider now built using Terraform sdk v2 library. Terraform dropped 0.11 client support as part of this update.  This change will make many new enhancements possible. ([See: Terraform v2 sdk](https://www.terraform.io/docs/extend/guides/v2-upgrade-guide.html))
* resources/akamai_group: contract field (previously optional) now required to ensure contract and group agreement.

#### NOTES:
* [CHANGE] Individual edgerc file sections for different Akamai APIs (i.e., `property_section`, `dns_section`) has been deprecated in favor a common `config_section` used in conjunction with provider aliases ([See: Multiple Provider Configurations](https://www.terraform.io/docs/configuration/providers.html#alias-multiple-provider-configurations))

#### KNOWN BUGS:
* provider: provider configuration validation requires an edgerc file configured and present even when one should not be needed.
* provider: support for configuring the provider via an inline provider block (`property`, `dns`, or `gtm`) no longer works.  Users should use edgerc file or Terraform environment args to configure instead.

#### BUG FIXES:
* [FIX] datasource akamai_group will no longer panic when contract not provided
* [ADD] Project re-organized to prepare for additional APIs to be included
* Fixed build job to compile sub-modules. Code is identical to 0.9.0 release

## 0.9.0 (August 26, 2020)
* [IMPORTANT] This build did not compile all modules properly so use 0.9.1 above instead.

## 0.8.2 (August 13, 2020)
* Initial release via the Terraform Registry. Otherwise identical to 0.8.1 release

## 0.8.1 (July 30, 2020)
* [FIX] Activation is executed, even without changes #139 (`akamai-property-activation`) ([#139](https://github.com/akamai/terraform-provider-template/issues/139))
* [FIX] Cannot find group when there are groups with the same name under multiple contract. #168 (`akamai-property-group`) ([#168](https://github.com/akamai/terraform-provider-template/issues/168))

## 0.8.0 (July 13, 2020)
* [FIX] Corrected Error 401 [Signature does not match] during  new primary zone creation (`akamai-dns`) ([#163](https://github.com/terraform-providers/terraform-provider-template/issues/163))
* [ADD] Updated Getting Started Primary Zone creation description. Added FAQ for Primary zone (`akamai-dns`)
* [FIX] SRV record priority value of 0 not allowed (`akamai-dns`) ([#165](https://github.com/terraform-providers/terraform-provider-template/issues/165))
* [ADD] Initial support for correlation ID in logging (`akamai-property`)

## 0.7.2 (June 11, 2020)
* [FIX] Corrected AAAA record handling of short and long IPv6 notation (`akamai-dns`)
## 0.7.1 (June 01, 2020)
* [FIX] Error after upgrading to 0.7.0 regarding MX records (`akamai-dns`) ([#154](https://github.com/terraform-providers/terraform-provider-template/issues/154))
* [FIX]Error 422 on SOA Record Apply After Creating a Primary Zone (`akamai-dns`) ([#155](https://github.com/terraform-providers/terraform-provider-template/issues/155))
## 0.7.0 (May 21, 2020)
* [ADD] User Agent support for Terraform version and provider version and SDK update
* [FIX] Bugs in Zone Create and Exists (`akamai_dns`) ([#151](https://github.com/terraform-providers/terraform-provider-template/issues/151))
## 0.6.0 (May 18, 2020)
* [ADD] Support the creation of DNS records of type AKAMAICDN (`akamai_dns`) ([#53](https://github.com/terraform-providers/terraform-provider-template/issues/53))
* [ADD] Support akamai_dns_record Import (`akamai_dns`) ([#69](https://github.com/terraform-providers/terraform-provider-template/issues/69))
* [FIX] Cannot remove a backup_cname from GTM property (`akamai_gtm`) ([#124](https://github.com/terraform-providers/terraform-provider-template/issues/124))
* [ADD] DNS Alias Zone Support (`akamai_dns`) ([#125](https://github.com/terraform-providers/terraform-provider-template/issues/125))
* [ADD] DNS TSIG Key support (`akamai_dns`) ([#126](https://github.com/terraform-providers/terraform-provider-template/issues/126))
* [ADD] DNS SOA, AKAMAITLC Record Support (`akamai_dns`) ([#127](https://github.com/terraform-providers/terraform-provider-template/issues/127))
* [FIX] Inverted Parameters - DNS Record Type NAPTR (`akamai_dns`) ([#130](https://github.com/terraform-providers/terraform-provider-template/issues/130))
* [FIX] Inverted Parameters - DNS Record Type NSEC3 (`akamai_dns`) ([#131](https://github.com/terraform-providers/terraform-provider-template/issues/131))
* [FIX] Inverted Parameters - DNS Record Type NSEC3PARAM (`akamai_dns`) ([#132](https://github.com/terraform-providers/terraform-provider-template/issues/132))
* [FIX] Inverted Parameters - DNS Record Type RRSIG (`akamai_dns`) ([#133](https://github.com/terraform-providers/terraform-provider-template/issues/133))
* [FIX] Inverted Parameters - DNS Record Type DS (`akamai_dns`) ([#134](https://github.com/terraform-providers/terraform-provider-template/issues/134))
* [ADD] DNS CAA, TLSA, CERT Record Support (`akamai_dns`) ([#148](https://github.com/terraform-providers/terraform-provider-template/issues/148))

## 0.5.0 (March 06, 2020)
* [FIX] Release edgehostnames and products caching edge library v0.9.10 (`akamai_property`)

## 0.4.0 (March 03, 2020)
* [FIX] Release contract group and cpcode caching edge library v0.9.9 (`akamai_property`)

## 0.3.0 (March 02, 2020)
* [FIX] Provider produced inconsistent final plan #88 add contract group and cpcode caching edge library v0.9.9 (`akamai_property`) ([#88](https://github.com/terraform-providers/terraform-provider-template/issues/88))

## 0.2.0 (February 28, 2020)
* [FIX] Bug - Origin values customhostheader #93 (`akamai_property`) ([#93](https://github.com/terraform-providers/terraform-provider-template/issues/93))
* [FIX] akamai 0.1.5 - err: rpc error: code = Unavailable desc = transport is closing #87 (`akamai_property`) ([#87](https://github.com/terraform-providers/terraform-provider-template/issues/87))
* [FIX] Errors in documentation: akamai_contract and akamai_cp_code #52 (`akamai_property`) ([#52](https://github.com/terraform-providers/terraform-provider-template/issues/52))
* [FIX] Provider produced inconsistent final plan #88 (`akamai_property`) ([#88](https://github.com/terraform-providers/terraform-provider-template/issues/88))
* [FIX] akamai_property_activation creation crashing with Error: rpc error: code = Unavailable desc = transport is closing #102 (`akamai_property`) ([#102](https://github.com/terraform-providers/terraform-provider-template/issues/102))
* [ADD] Add Support for GTM domains and contained elements (domain, datacenter, property, resource, cidrmap, geographicmap, asmap)

## 0.1.5 (January 06, 2020)

* [FIX] Criteria is always end up using must satisfy "all" (`akamai_property`) ([#81](https://github.com/terraform-providers/terraform-provider-template/issues/81))
* [FIX] Provider produced inconsistent final plan (`akamai_property_variables`) ([#82](https://github.com/terraform-providers/terraform-provider-template/issues/82))
* [FIX] Cannot create multiple types of records with the same name (`akamai_dns_record`) ([#11](https://github.com/terraform-providers/terraform-provider-template/issues/11))
* [FIX] akamai_property_activation resource - changing network field causes deactivation of version in staging (`akamai_property_activation`) ([#51](https://github.com/terraform-providers/terraform-provider-template/issues/51))
* [FIX] Multiple MX records creation issue (`akamai_dns_record`) ([#57](https://github.com/terraform-providers/terraform-provider-template/issues/57))

## 0.1.4 (December 06, 2019)
* [FIX] Add support for update of rules state (`akamai_property`) ([#66](https://github.com/terraform-providers/terraform-provider-template/issues/66))
* [FIX] Add support for masters being optional (`akamai_dns_zone`) ([#61](https://github.com/terraform-providers/terraform-provider-template/issues/61))
* [FIX] Create edge hostname 400 error Bad Request Request parameter Slot Number (`akamai_property`) ([#56](https://github.com/terraform-providers/terraform-provider-template/issues/56))
* [FIX] TXT record - State update failure due to sha verification issue (`akamai_dns_zone`) ([#58](https://github.com/terraform-providers/terraform-provider-template/issues/58))
## 0.1.3 (August 12, 2019)

* [FIX] Correct ordering of values for `SRV` records (`akamai_dns_record`) ([#17](https://github.com/terraform-providers/terraform-provider-template/issues/17))
* [FIX] IPV4-only hostnames no longer fail (`akamai_edge_hostname`) ([#21](https://github.com/terraform-providers/terraform-provider-template/issues/21))
* [FIX] Don't try to deactive any version but the current one (`akamai_property_activation`) ([#21](https://github.com/terraform-providers/terraform-provider-template/issues/21))
* [FIX] Fix crash in DNS record validation ([#27](https://github.com/terraform-providers/terraform-provider-template/issues/27))
* [FIX] SiteShield behavior translated correctly to JSON ([#10](https://github.com/terraform-providers/terraform-provider-template/issues/10)] [[#40](https://github.com/terraform-providers/terraform-provider-template/issues/40))
* [FIX] Property rules correctly update (all rules now removed correctly) ([#30](https://github.com/terraform-providers/terraform-provider-template/issues/30))
* [FIX] Property Hostnames correctly update (all hostnames are now removed correctly) ([#44](https://github.com/terraform-providers/terraform-provider-template/issues/44))
* [FIX] Property activation was using the activation ID to fetch the property ([#35](https://github.com/terraform-providers/terraform-provider-template/issues/35))
* [FIX] Ensure property supports `is_secure` for Enhanced TLS ([#42](https://github.com/terraform-providers/terraform-provider-template/issues/42))
* [FIX] Multiple fixes to provider configuration for auth configuration. ([#46](https://github.com/terraform-providers/terraform-provider-template/issues/46))
* [FIX] Ensure the latest version is activated when no `akamai_property_activation.version` is set ([#45](https://github.com/terraform-providers/terraform-provider-template/issues/45))
* [FIX] Multiple records (e.g. using `count`) should now be created correctly ([#11](https://github.com/terraform-providers/terraform-provider-template/issues/11))
* [CHANGE] `akamai_property_rules` has been changed to a data source to ensure dependant resources update correctly, the existing resource now emits an error in all operations ([#47](https://github.com/terraform-providers/terraform-provider-template/issues/47))
* [ADD] Make zone type (primary or secondary) case-insensitive ([#29](https://github.com/terraform-providers/terraform-provider-template/issues/29))

## 0.1.2 (July 26, 2019)

* [FIX] Fixed handling of CPCode behavior in rules.json
* [FIX] Fixed hostname complexity, now a simple `{"public.host" = "edge.host"}` map
* [FIX] Fixed accidental deactivations
* [ADD] Added explicit property and dns credential blocks to provider config
* [ADD] Added better validation to `akamai_dns_record`

## 0.1.1 (July 09, 2019)

* [FIX] Bug fixes

## 0.1.0 (June 19, 2019)

* Initial release
