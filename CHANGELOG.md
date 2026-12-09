# Changelog

All notable changes to the Netskope Terraform Provider will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/), and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [0.4.14] - 2026-12-09

### Documentation
- **Documented the NPA private app API rate limits** — The two private app read endpoints, `GET /apps/private` and `GET /apps/private/{id}`, are now limited to 10 requests per second and 5,000 requests per hour per tenant (previously 30 per second and 1,000 per hour). Writes and all other routes are unchanged. Added to a new "Rate Limits and Retries" section on the provider index page (rendered on the Terraform Registry), [Retry Configuration](docs/RETRY_CONFIGURATION.md), the `netskope_npa_private_app` resource page and the `netskope_npa_private_app` / `netskope_npa_private_apps_list` data source pages. The docs explain that the provider's 429 retry covers the per-second limit, but an exhausted hourly limit fails the run once `retry_max_elapsed_time` is reached.

### Fixed
- **`netskope_npa_rules_order` still moved almost every rule when new rules were inserted mid-list** ([#125](https://github.com/netskopeoss/terraform-provider-netskope/issues/125)) — The 0.4.12 fix only moved rules to the top, so every rule that stayed put had to sit at the end of `rule_ids`. New rules are created at the bottom, so inserting them throughout the list (for example, going from 232 to 280 rules) still moved nearly all of them, and the live list stayed scrambled for minutes. The provider now keeps the longest run of rules that are already in the right relative order and moves only the others, placing each one `before` or `after` a rule that is not moving. In the example above, only the 48 new rules are moved. This applies to rules in the **Default** policy group. For rules in a custom policy group, the API only accepts these moves when the request names the rule's group, and it never reports which group a rule is in. Naming the wrong group silently moves the rule into it, so the provider doesn't send one. The API rejects the first anchored move, and the provider falls back to the previous move-to-top behaviour, which keeps every rule in its own group. The final order is the same either way.

## [0.4.13] - 2026-10-26

### Fixed

- **`netskope_npa_rules` perpetual template diff on Terraform Cloud and 403 tenants; block rules reordered to bottom on every update** ([#129](https://github.com/netskopeoss/terraform-provider-netskope/issues/129)) — Two root causes: (1) The template reconciliation used in-process caches that do not survive between Terraform runs (Terraform Cloud, fresh `terraform plan` invocations). On tenants where `/api/v2/templates/usernotifications` returns 403, the cache never populated, and the plan always showed a `"5.html" → "My Template"` diff (the filename is tenant-specific; `block_page.html` is another common value), triggering an unnecessary PATCH on every apply. (2) `Update` serialized `rule_order` from the plan and sent it on every PATCH. With `lifecycle { ignore_changes = [rule_order] }`, the previously configured `{order = "bottom"}` was re-sent unconditionally, silently moving all updated block rules to the bottom of the policy — below allow rules.

  Fixed by: (1) replacing in-process caches with Terraform resource **private state** (`npa_template_display` key). Private state is persisted inside the state file and survives across provider processes. The plan modifier reads it to decide whether the `.html` filename in state corresponds to the configured display name, suppressing the diff when they match. (2) stripping `rule_order` unconditionally from `updateNPARules` request bodies in the BeforeRequest hook.

  **Upgrade notes for ≤0.4.12 users:** Expect one `"<file>.html" → "<display name>"` update per block rule on the first `apply` after upgrading (and after import or first creation). `periodic_reauth` rules do not need this: the API stores their display name as given. The exception is a UI-created `periodic_reauth` rule that is imported, which also shows one converging update. This PATCH is necessary to persist the private state key; subsequent plans will show no diff. `rule_order` is now create-time only — changes to it in config after creation produce a visible plan diff that applies without moving the live rule. Use `netskope_npa_rules_order` for post-creation reordering. Remove any `ignore_changes = [rule_data]` workarounds added to suppress the drift.

- **`netskope_npa_private_app`: two apps sharing a new tag created in the same apply failed with `Duplicate entry … for key 'tag_unique'`** ([#120](https://github.com/netskopeoss/terraform-provider-netskope/issues/120)) — Terraform creates independent resources in parallel; the API creates a tag row on first use, so two concurrent creates raced on the `(tag_name, tag_type)` unique constraint. Private-app creates are now serialised in the provider (the same mechanism already used for rule creates, #66), so the second create finds the tag and attaches it by name. Covered by `TestAccNPAPrivateApp_sharedTagTwoApps`.

- **`netskope_npa_rules` block rule updates fail with "template field is required" on 403 tenants** ([#124](https://github.com/netskopeoss/terraform-provider-netskope/issues/124)) — Resolved by the private-state fix above. The plan modifier now correctly sends the display name on updates, which all API tenants accept.

- **`netskope_npa_rules` `periodic_reauth` template rejected or not applied; template changes not detected** ([#118](https://github.com/netskopeoss/terraform-provider-netskope/issues/118)) — Since 0.4.11 the provider translated a `periodic_reauth` template display name into a `.html` filename before sending it, via `/api/v2/templates/usernotifications`. Verified against two tenants on 2026-10-21: the NPA rules API stores a `periodic_reauth` template display name **verbatim**, returns it unchanged on read, and **rejects filenames** (`Undefined template: 3.html`). The translation therefore produced `Undefined template` wherever the catalogue was reachable and could not run where it was not. Fixed by sending the configured display name unchanged for all action types and removing every call to the templates endpoint. Changing the display name in config is now detected and applied (the previous plan modifier suppressed it). If an earlier release left `template = "<n>.html"` in configuration for a `periodic_reauth` rule, change it back to the display name. See [README — Periodic re-authentication rules](README.md#periodic-re-authentication-rules-use-the-template-display-name).

  **Known limitations after 0.4.13:**
  1. An out-of-band UI template change (`5.html → 7.html`) while the configured display name is unchanged is not detected. The provider records the last-sent display name, not the live filename.
  2. One converging `"<file>.html" → "<display name>"` diff and PATCH per rule after: upgrade from ≤0.4.12, `terraform import`, or first creation. Applying it is required for convergence.
  3. `rule_order` is create-time placement only. Post-creation reordering requires `netskope_npa_rules_order`.
  4. An API-created `periodic_reauth` rule may show no template selected in the Netskope UI, which matches templates by filename while the API stores the name. Whether enforcement differs is being confirmed with the API team. Importing a UI-created `periodic_reauth` rule (stored as `"3.html"`) and configuring the display name produces a one-time diff that rewrites it with the name.

- **`netskope_device_tag` reads failed with an unexpected status code** — `POST /api/v2/devices/device/tags/gettags` (used for every read, since the API has no GET) returns HTTP 201 rather than 200. The response hook now normalises the status to 200 so the generated status handling accepts the body. Covered by hook unit tests `TestDeviceTag_GetRewrites201To200` and `TestDeviceTag_ListRewrites201To200`.

### Changed

- **`netskope_device_tag` destroy no longer fails when the API refuses deletion** — `DELETE /api/v2/devices/device/tags/{id}` returns 403 on current tenants; tag deletion is UI-only. The response hook now treats that 403 as "already gone" (404), so `terraform destroy` removes the tag from state and succeeds. **The tag still exists in the tenant and must be deleted in the Netskope UI.** Previously the destroy errored and left the resource in state. See `docs/api-audit/device-tags.md` (2026-10-26 section) for the captured API behaviour.

### Security
- **Updated `google.golang.org/grpc` v1.83.1 → v1.83.2** — resolves CVE-2026-84445: DoS via crash on missing `:authority`/`Host` headers in xDS servers (high), reintroduced in v1.83.0–1.83.1. Also pulls in updated `golang.org/x/crypto`, `net`, `sys`, `text`, `tools`, `sync`, and `mod`.

## [0.4.12] - 2026-10-19

### Fixed
- **`netskope_npa_rules` block rule updates fail with "template field is required"** ([#124](https://github.com/netskopeoss/terraform-provider-netskope/issues/124)) — On tenants where `/api/v2/templates/usernotifications` returns 403, the provider could not translate the API-returned `.html` filename back to a display name on state refresh. State ended up holding the filename (`5.html`); the plan modifier suppressed the resulting drift by setting `plan.template` to the state filename; on any update the BeforeRequest hook then stripped the filename (to avoid the pre-0.4.9 "Undefined template" error), leaving the template field absent — causing "template field is required" on tenants that mandate the field. Fixed by changing `suppressTemplateDrift` to set `plan.template` to the **config display name** (not the state filename) when state holds a `.html` value. The update payload now carries the display name, which the API accepts on both create and update. The BeforeRequest hook no longer strips `.html` values from block update payloads. On tenants where the templates API is accessible, AfterSuccess continues to translate filenames to display names on every read so state never holds a filename and no plan diff is visible. On tenants where it returns 403, a one-time visible diff (`5.html → "My Template"`) appears on the first plan after a fresh `terraform init`; applying it succeeds and state is corrected for the remainder of the session.
- **`netskope_npa_rules` `periodic_reauth` rules showed a perpetual `template` drift after the #124 fix** — The `suppressTemplateDrift` plan modifier was updated to set `plan.template` to the config display name for all action types. For `periodic_reauth` rules, the API stores the template value verbatim (no server-side translation), so state can legitimately hold a `.html` filename when `/api/v2/templates/usernotifications` is unavailable or returns a miss. Setting the plan to the config value then caused a visible diff on every plan. Fixed by making `suppressTemplateDrift` action-type-aware: `periodic_reauth` rules preserve the state value (suppressing the diff); `block` and other rule types continue to use the config display name (the #124 fix). See [Template Name Resolution](#template-name-resolution) for endpoint requirements.
- **`netskope_npa_rules_order` re-PATCHed every managed rule on each update, taking minutes for large rule sets and scrambling the live list mid-apply** ([#125](https://github.com/netskopeoss/terraform-provider-netskope/issues/125)) — `applyOrder` never read the live order first. It sent a `top` PATCH for every ID in `rule_ids` (with a 500ms sleep each, plus fixed 3s/2s/3s sleeps), so removing a single ID from a list of ~232 rules took about 4.5 minutes and exposed the apply to 429/504 errors halfway through the reshuffle. Fixed by reading the live order first: if the managed rules are already in the requested relative order, no PATCHes are sent and no sleeps are taken; otherwise only the rules that are out of place (the prefix in front of the longest already-ordered suffix) are moved to the top. The post-PATCH live read replaces the separate verify step and any rules still out of place are moved on the next attempt (up to 3). Rules that did not need to move are no longer pushed above unmanaged rules on every apply.

### Added
- **`netskope_npa_private_app_tag`** resource and data sources (`netskope_npa_private_app_tag`, `netskope_npa_private_app_tags_list`) — Manage NPA private app tags via `/api/v2/steering/tags`. Fields: `tag_name` (required), `tag_color` (optional hex color). `tag_id` is computed. The API uses a batch POST envelope; a BeforeRequest hook wraps the flat request and AfterSuccess unwraps the response so the Terraform schema remains flat.
- **`netskope_network_profile`** resource and data sources (`netskope_network_profile`, `netskope_network_profile_list`) — Manage network location profiles via `/api/v2/profiles/networks`. Fields: `name` (required, max 100 chars), `description` (optional, max 200 chars), `values` (list of IP addresses, CIDR blocks, or IP ranges, e.g. `"192.168.0.1/24"`, `"10.0.0.1-10.0.0.254"`). `id` is computed. Requires Cloud Firewall licensing; acceptance tests require `TF_RUN_NETWORK_PROFILES=1`.

### Security
- **Updated `google.golang.org/grpc` v1.82.1 → v1.83.1** — resolves three Dependabot advisories: xDS RBAC HTTP filter bypass via mixed-case header matching (medium), DoS via crash on missing `:authority`/`Host` headers (high), and heap OOM via HTTP/2 DATA frame fragmentation (high).
- **OAuth2 `Authorization` bearer token was logged in plaintext in provider error diagnostics** — When `TF_LOG=DEBUG` was set, the `debugResponse` helper included the raw `Authorization: Bearer <token>` header in API error output. The Speakeasy-generated `debugLogging` already masked `Netskope-Api-Token` but had no visibility into the bearer token set by the OAuth2 hook. 

## [0.4.11] - 2026-09-25

### Added
- **`netskope_device_tag`** resource and data sources (`netskope_device_tag`, `netskope_device_tag_list`) — Manage device tags via `/api/v2/devices/device/tags`. Fields: `name` (required, max 80 chars, alphanumeric/hyphens/spaces), `description` (optional). `tag_id` is computed. Reads use `POST /device/tags/gettags` (the API has no conventional GET). Feature is in beta — acceptance tests require `NETSKOPE_TEST_DEVICE_TAGS=1`.
- **`netskope_device_classification_rule`** resource and data source — Manage device classification rules via `/api/v2/deviceclassification/rules`. Fields: `name`, `label` (tag name), `os` (enum: windows/mac/android/ios/chromeos/linux), `conditions` (JSON string with 3-level `$and/$or` nesting required by API). `rule_id` is computed. Create uses a follow-up GET after the 201 empty-body response to populate state.
- **`netskope_device_classification_rule_list`** data source — List all device classification rules. Supports optional `label` filter.
- **`netskope_device_classification_on_prem_detection`** resource and data source — Manage on-prem detection labels via `/api/v2/deviceclassification/client/onpremdetection`. Fields: `name`, `config` (JSON string for `onpremcheck` configuration). `onprem_id` and `steering_ids` are computed. Create uses a follow-up GET after the `{status:true, data:[id]}` response to populate state.
- **`netskope_device_classification_on_prem_detection_list`** data source — List all on-prem detection labels.
- **`netskope_device_classification_steering_mapping`** resource and data source — Manage steering config → on-prem label mappings via `PUT /api/v2/deviceclassification/onpremdetection/steering/{steering_id}`. Fields: `steering_id`, `onprem_detection_ids` (both ForceNew). All changes require replacement.

### Fixed
- **`netskope_npa_rules` import crashes and `periodic_reauth` action rejected by schema** ([#116](https://github.com/netskopeoss/terraform-provider-netskope/issues/116)) — The `action_name` enum in `match_criteria_action` was missing `"periodic_reauth"`, causing two failures: (1) `terraform import` of any rule with the Periodic Authentication action set via the UI crashed with `"invalid value for ActionName: periodic_reauth"` on every state refresh; (2) setting `action_name = "periodic_reauth"` in HCL was rejected at plan time with a schema validation error, making Periodic Authentication rules entirely unmanageable via Terraform. Fixed by adding `periodic_reauth` to the OAS enum and regenerating. The existing template drift suppression (plan modifier + BeforeRequest hook) already handles `periodic_reauth` rules transparently — no additional changes were needed.
- **`netskope_npa_rules` `periodic_reauth` template lost on every update; display names not stored in state** ([#118](https://github.com/netskopeoss/terraform-provider-netskope/issues/118)) — Two related bugs: (1) The BeforeRequest hook was stripping `.html` template filenames from **all** update payloads regardless of `action_name`. For `block` rules this is correct (the API preserves the existing template when the field is omitted); for `periodic_reauth` rules it caused the API to return an error on every update ("template field is required"). (2) The AfterSuccess hook failed to translate the API-returned `.html` filename back to a display name for `periodic_reauth` rules, so state stored the filename, causing drift and import failures. Fixed by: scoping the `.html` strip to `block` rules only; adding a session-level cache populated from `/api/v2/templates/usernotifications` that translates filenames back to display names for all action types (with a global fallback for cross-action-type templates); and correcting the OAS `notify.templates` type (was `array of array of string`, is `array of object`). Users configure `template = "My Reauth Template"` — the API accepts display names natively and translates them server-side. `terraform import` now correctly stores the display name in state. For tenants where the templates API is unavailable, supply the filename directly (e.g. `"10.html"`). See KNOWN_API_ISSUES #13.
- **`netskope_npa_rules` `notify` removed from schema; import and all plan/apply operations panicked for rules with non-standard `notify.templates` shape** — `notify` was added to the schema in v0.4.9 but is API-computed and not user-configurable. Rules using custom AD attribute notifications returned `notify.templates` as an array of objects rather than the expected array of arrays, causing `cannot unmarshal object into []json.RawMessage` on every import or state refresh of such rules. A separate bug caused `no attribute notify` panics on all plan and apply operations after the field was internally removed. Fixed by removing `notify` from the Terraform schema entirely and correcting the `Notify.Templates` type in the hook model (`[][]string` → `[]map[string]any`). **Breaking change:** Remove any `notify` blocks from HCL configurations — they will fail schema validation on upgrade.
- **`netskope_service_object` omitted protocol lists were sent to the API as empty arrays, causing the UI to record them as "Any" port** ([#119](https://github.com/netskopeoss/terraform-provider-netskope/issues/119)) — When `udp` or `tcp_udp` were omitted from the `protocols` block, the SDK generated non-nil empty slices (`[]string{}`). Speakeasy's JSON marshaler serializes `[]string{}` as `[]` (its `omitempty` only omits nil, not empty slices). The API interprets an empty port array as "Any port" — semantically different from the key being absent — so omitting a protocol inadvertently opened all ports for that protocol. Fixed by a BeforeRequest hook on `createServiceObject` and `updateServiceObject` that strips protocol keys whose value is an empty array before the request reaches the API.

## [0.4.10] - 2026-08-24

### Fixed
- **`netskope_npa_rules` import crashes and `periodic_reauth` action rejected by schema** ([#116](https://github.com/netskopeoss/terraform-provider-netskope/issues/116)) — The `action_name` enum in `match_criteria_action` was missing `"periodic_reauth"`, causing two failures: (1) `terraform import` of any rule with the Periodic Authentication action set via the UI crashed with `"invalid value for ActionName: periodic_reauth"` on every state refresh; (2) setting `action_name = "periodic_reauth"` in HCL was rejected at plan time with a schema validation error, making Periodic Authentication rules entirely unmanageable via Terraform. Fixed by adding `periodic_reauth` to the OAS enum and regenerating. The existing template drift suppression (plan modifier + BeforeRequest hook) already handles `periodic_reauth` rules transparently — no additional changes were needed.

## [0.4.9] - 2026-08-10

### Added
- **`netskope_cci_category_list`** data source — Read-only catalog of predefined CCI categories from `GET /api/v2/services/cci/data?category=all`. Exposes `categories` with `category_id` (number) and `category_name` (string). IDs are tenant-independent so `for` expressions resolving names to IDs are fully portable across tenants. Eliminates magic numbers in `netskope_custom_category` resources. ([#107](https://github.com/netskopeoss/terraform-provider-netskope/issues/107))
- **`netskope_rbac_role_config`** data source — Read-only catalog of RBAC role configuration from `GET /api/v2/rbac/roles/config`. Exposes `api_groups` (tenant-specific IDs, names, display names, max permission levels), `obfuscation` (field catalog keyed by api_group_id), and `functions` (UI groupings mapping function names to API group IDs). Resolves the portability problem where `netskope_rbac_role` resources required hardcoded tenant-specific API group IDs. ([#109](https://github.com/netskopeoss/terraform-provider-netskope/issues/109))
- **New `netskope_npa_rules` schema fields** — `rule_data` now exposes `schedule` (time-window restrictions), `periodic_reauth` (re-authentication interval), `notify` (user notification settings), `user_confidence` (user confidence level filter), `private_app_tag_ids` (read-only tag ID list), and `os` (operating system filter — `"Windows"`, `"macOS"`, `"Linux"`, `"Android"`, `"iOS"`, `"Chrome OS"`; Client access only). These fields were absent from the schema and were previously silently dropped on every read and write. ([#111](https://github.com/netskopeoss/terraform-provider-netskope/issues/111))
- **Retry configuration provider attributes** — New optional provider attributes `retry_max_elapsed_time` (seconds) and `retry_disabled` (bool) allow per-workspace retry tuning without environment variables. Both fall back to environment variables (`NETSKOPE_RETRY_MAX_ELAPSED`, `NETSKOPE_RETRY_DISABLED`) and then to the built-in defaults (300 s / false). CI pipelines can set `retry_max_elapsed_time = 30` to fail fast on rate limits.
- **Provider-level OAuth2 authentication** — The provider now accepts OAuth2 client credentials as an alternative to API key authentication. Set `NETSKOPE_OAUTH2_CLIENT_ID` and `NETSKOPE_OAUTH2_CLIENT_SECRET` to authenticate all API calls via bearer token without needing `NETSKOPE_API_KEY`. Tokens are fetched transparently per-request, cached for their lifetime, and refreshed automatically on 401. API key takes precedence: if `NETSKOPE_API_KEY` is also set, OAuth2 is not used. The OAuth2 client must be configured in the tenant with sufficient API permissions for the resources being managed.

### Fixed
- **Rate-limited operations could hang for up to 29 minutes** ([#108](https://github.com/netskopeoss/terraform-provider-netskope/issues/108)) — Two bugs in the retry backoff logic: (1) a `Retry-After` header value was applied without capping to `MaxInterval`, allowing a server-supplied value (e.g. 1740 s) to override the configured ceiling; (2) the elapsed-budget check ran after sleeping, so the provider slept the full `Retry-After` window even when it exceeded the remaining budget. Fixed by capping `Retry-After` to `MaxInterval` and checking the budget before sleeping. A `tflog.Warn` line now logs the wait duration and attempt number so operators can distinguish a rate-limited wait from a hang.
- **`netskope_npa_rules` AfterSuccess and BeforeRequest hook structs were missing fields** — The hook structs (`models.RuleData`, BeforeRequest model) were missing `notify`, `schedule`, `periodic_reauth`, `user_confidence`, `user_group_objects`. Any rule using these fields would lose them on the next state refresh or update.
- **`netskope_npa_rules` read crashes when `rule_data.classification` is set** ([#106](https://github.com/netskopeoss/terraform-provider-netskope/issues/106)) — The AfterSuccess hook deserialized `classification` into a `*string` field, but the API returns it as `[]string` for rules with a managed/unmanaged device classification. Any `terraform import` or state refresh of such a rule crashed with `json: cannot unmarshal array into Go struct field RuleData.data.rule_data.classification of type string`. Fixed by correcting the field type in the hook model structs.
- **`netskope_npa_rules` block rules produce a phantom update on every plan, and any apply fails with "Undefined template: *.html"** ([#105](https://github.com/netskopeoss/terraform-provider-netskope/issues/105)) — Two root causes: (1) `group_name` is Computed-only but never returned by GET-by-ID, leaving it `(known after apply)` and keeping the plan dirty after template drift was suppressed; (2) `suppressTemplateDrift` set the planned template to the state file name (e.g. `"23.html"`), which leaked into PUT bodies and caused the API to reject every update. Fixed by extending `preserveComputedStringAttr` to handle null state (eliminating the `group_name` phantom) and stripping `.html` file names from update payloads in the BeforeRequest hook. Block rules can now be fully managed via Terraform.

## [0.4.8] - 2026-07-28

### Added

- **`netskope_custom_category`** resource and data source — Manage custom URL categories for Real-time Protection policies. Combines URL lists (included/excluded) and predefined Netskope categories into named policy objects. Auto-deployed after create/update.
- **`netskope_custom_category_list`** data source — List all custom categories on the tenant.
- **`netskope_service_object`** resource and data source — Manage service objects (port/protocol profiles) for Real-time Protection firewall rules. Supports `icmp`, `tcp`, `udp`, and `tcp_udp` protocol fields with single ports (`"443"`) and ranges (`"8080-9090"`). Auto-deployed after create/update.
- **`netskope_service_object_list`** data source — List all service objects (custom and Netskope predefined). Each element exposes a `type` attribute (`"custom"` or `"PREDEFINED"`) for filtering.
- **`netskope_rbac_role`** resource and data source — Manage custom RBAC admin roles via `/api/v2/rbac/roles`. Covers `name`, `api_groups` (per-group `permission` and `constraints`), `scope`, `ip_allow_list`, and `obfuscation`. Only custom roles are writable; predefined roles are read-only.
- **`netskope_rbac_role_list`** data source — List all RBAC roles on the tenant.
- **`netskope_platform_oauth2_token`** data source — Exchange OAuth2 client credentials for a bearer access token (RFC 6749 `client_credentials` grant). Use this to obtain tokens as Terraform values for token rotation, passing to other resources, or external tooling. The token is re-fetched on every plan and apply. `access_token` is sensitive. Requires an OAuth2 client configured in the Netskope tenant UI under Settings → Security Cloud Platform → OAuth2 Settings.

### Fixed

- **`netskope_service_object` create/update failed with `tcp_udp` protocol** — The API returns integer port values in create/update responses, but the AfterSuccess hook only normalized GET responses. Ports in create/update responses now go through the same int-to-string normalization, resolving `json: cannot unmarshal number into Go value of type string` errors.

## [0.4.7] - 2026-07-08

### Fixed
- **`netskope_npa_publisher` ReadResource crash for publishers with connected apps** (BUG-017, [#96](https://github.com/netskopeoss/terraform-provider-netskope/issues/96)) — The `GET /infrastructure/publishers/{id}` endpoint changed `connected_apps` from an array of strings to an array of objects. The SDK struct still declared `[]string`, causing `json: cannot unmarshal object into Go value of type string` on every state refresh for publishers with at least one app connected. Fixed by excluding the field from SDK deserialization (`x-speakeasy-ignore`); it was already excluded from Terraform state. **Affects all releases from v0.3.3 onwards** — upgrade to v0.4.7 to resolve.

## [0.4.6] - 2026-06-29

### Added

**AI Gateway (AIG) resources and data sources** — Full Terraform support for the Netskope AI Gateway:

- **`netskope_aig_appliance`** resource and data source — Manage AIG appliances. Fields: `name`, `host`, `ports` (http/https), `status`, `ai_provider_ids`, `mcp_server_ids`, `sku_addons`, `certificate_imported`.
- **`netskope_aig_appliance_list`** data source — List all AIG appliances.
- **`netskope_aig_appliance_capacity_list`** data source — List capacity metrics per appliance.
- **`netskope_aig_appliance_image_list`** data source — List available AIG firmware images.
- **`netskope_aig_appliance_enrollment_token`** resource — Generate an enrollment token for a registered AIG appliance. Token value and expiry are stored as computed (sensitive) attributes.
- **`netskope_aig_ai_provider`** resource and data source — Manage custom AI providers (e.g. on-prem Ollama, private LLM endpoints). Supports `openai`, `gemini`, and `claude` schemas. Name must start with `cust-`.
- **`netskope_aig_ai_provider_list`** data source — List all AI providers (predefined and custom).
- **`netskope_aig_mcp_server`** resource and data source — Manage custom MCP (Model Context Protocol) servers for AI agent workflows. Supports tool/resource/prompt filtering. Name must start with `mcp-cust-`.
- **`netskope_aig_mcp_server_list`** data source — List all MCP servers (predefined and custom).
- **`netskope_aig_rate_limit`** resource and data source — Manage AI Gateway rate limit rules for AI provider or MCP server traffic. Supports per-token-group and per-model filtering.
- **`netskope_aig_rate_limit_list`** data source — List all rate limit rules.
- **`netskope_aig_token_group`** resource and data source — Manage AIG token groups for grouping API tokens.
- **`netskope_aig_token_group_list`** data source — List all token groups.
- **`netskope_aig_token`** resource and data source — Manage AIG tokens. The token value is write-only (returned only on create) and stored sensitive in state.
- **`netskope_aig_token_list`** data source — List all tokens.

### Fixed
- **Fixed "Cannot configure source IP criteria when flag is disabled" error on `netskope_npa_rules`** — On tenants where the Egress IP feature flag is disabled, the API rejected rule create/update requests that included `b_negateNetLocation` or `b_negateSrcCountries` even when set to `false`. These flags are now stripped from the request when no source IP objects (`net_location_obj`) or source countries (`src_countries`) are configured.
- **Registered `netskope_npa_rules_order` in the provider** — The resource was implemented in v0.4.3 but accidentally omitted from provider registration, causing "Invalid resource type" errors.

## [0.4.5] - 2026-05-29

### Added
- **`netskope_urllist` resource** — Manage URL lists for Netskope policies. Supports create, read, update, delete, and import. Changes are auto-deployed via hooks.
- **`netskope_urllist` data source** — Look up a single URL list by ID.
- **`netskope_urllist_list` data source** — List all URL lists.

### Fixed
- **`netskope_npa_rules_order` now respects provider-level configuration** ([#80](https://github.com/netskopeoss/terraform-provider-netskope/issues/80)) — The resource previously read credentials directly from `NETSKOPE_SERVER_URL` and `NETSKOPE_API_KEY` environment variables, causing it to fail when credentials were supplied via the provider block (required for multi-tenant configurations). It now uses the provider-configured SDK client, consistent with all other resources. The SDK's default retry policy now applies to ordering calls — apply time may be longer if the API returns transient errors. See Known API Issues #16.

## [0.4.4] - 2026-05-18

### Fixed
- **Fixed `private_app_id = 0` in `netskope_npa_private_apps_list` data source** (BUG-012) — The list endpoint returns `app_id` but the SDK mapping read from `id` (absent in list responses). Added `app_id` → `id` normalization in the bulk app AfterSuccess hook.
- **Added `pop_names` and `options` to `netskope_gre_tunnels_list` data source** (BUG-014) — Fields were present in the API response but excluded from the Terraform schema by `x-speakeasy-terraform-ignore`. Manually added to generated files and protected via `.genignore`.
- **Added `pop_names` to `netskope_ip_sec_tunnels_list` data source** (BUG-015) — Same pattern as BUG-014. `pop_names` is Required on the resource but was missing from the list data source.
- **Added `group_name` to `netskope_npa_rules` resource and data sources** (BUG-016) — The API returns `group_name` but it was excluded by `x-speakeasy-terraform-ignore`. Removed the annotation and regenerated. Rules now preserve policy group assignment in state.

## [0.4.3] - 2026-05-14

### Added
- **`netskope_npa_rules_order` resource** — Manages the list position of NPA policy rules.

### Fixed
- **Fixed perpetual hostname whitespace drift on `netskope_npa_private_app`** (BUG-011) — Multi-host `private_app_hostname` values with comma-separated hosts caused perpetual plan diffs due to the API normalizing whitespace around commas (e.g., `"host1,host2"` vs `"host1, host2"`). Added `suppressHostnameWhitespaceDrift` plan modifier.

### Changed
- Added documentation for configuring multiple ports per application, including how to split CSV port strings into individual protocol entries to avoid drift. See [terraform-netskope-examples](https://github.com/netskopeoss/terraform-netskope-examples) and the NPA Rules Guide.

## [0.4.2] - 2026-04-22

### Added
- **Device Classification Tag resource** (`netskope_device_classification_tag`) — Full CRUD with import support. AfterSuccess hooks handle non-standard API responses (create returns `{status, data:[id]}`, update returns `{status:true}`).
- **Device Classification data sources** — `netskope_device_classification_tag` (single lookup), `netskope_device_classification_tag_list` (list all tags), `netskope_device_classification_options_list` (list classification options).
- Rule placement acceptance tests: `TestAccNPARules_ruleOrderBottom`, `TestAccNPARules_ruleOrderBefore`
- Drift detection test: `TestAccDrift_PrivateApp_MultiHostWhitespace` (BUG-011)
- Device classification acceptance tests (5 tests)

### Fixed
- Updated `hc-install` to v0.9.4 to fix expired HashiCorp GPG key
- Updated `terraform-plugin-testing` to v1.14.1 to fix GPG key expiry
- Fixed 10 dependency vulnerabilities: Go 1.26.2, grpc v1.79.3, circl v1.6.3

## [0.4.0] - 2026-03-31

### Added
- **RBAC Labels resource and data sources** ([#63](https://github.com/netskopeoss/terraform-provider-netskope/issues/63)) — New `netskope_rbac_label` resource (full CRUD with import), `netskope_rbac_label` data source, and `netskope_rbac_label_list` data source for Label Based Access Control (LBAC). Supports label hierarchy up to 4 levels via `parent_id`, color assignment, and name-based lookups.
- **`label_ids` on `netskope_npa_private_app`** — RBAC labels can now be assigned to private applications. The AfterSuccess hooks populate `label_ids` from the API's `labels` response to prevent drift.
- **Block rule fields (`emit_alert`, `template`) on `netskope_npa_rules`** — The `match_criteria_action` object now supports `emit_alert` (boolean) and `template` (string) for block actions. Note: the API has a name/filename mismatch on the `template` field requiring a `lifecycle { ignore_changes = [rule_data] }` workaround (see KNOWN_API_ISSUES #13).
- **Destination Profile resource and data sources** — New `netskope_destination_profile` resource, `netskope_destination_profile` data source, and `netskope_destination_profile_list` data source. Requires tenant licensing.
- **DNS Profile resource and data sources** — New `netskope_dns_profile_v2` resource, `netskope_dns_profile_v2` data source, and `netskope_dns_profile_v2_list` data source with category actions, custom configs, domain lists, and tunnel settings.
- **IPS Status data source** — New `netskope_ips_status` data source. Requires tenant licensing.
- RBAC label sweeper for test cleanup (`sweep_test.go`)
- `testacc-rbaclabels` Makefile target
- 7 RBAC label acceptance tests (basic, update, hierarchy, data sources, publisher integration, private app integration)
- Example configurations for all new resources and data sources

### Fixed
- **Fixed perpetual protocol ordering drift** — Protocols on private apps are now auto-sorted by type then port in AfterSuccess hooks, eliminating perpetual drift for multi-protocol apps. **Upgrade note:** users may see a one-time reorder diff on first plan after upgrading; safe to apply.
- **Fixed `bypass_uris` SQL serialization error on private app update** — Empty `bypass_uris` arrays caused the same SQL error as `paths` (KNOWN_API_ISSUES #8). Added to the BeforeRequest hook's strip list.
- **Fixed `emit_alert`/`template` silently stripped from block rules** — The policy BeforeRequest hook's local `MatchCriteriaAction` struct and the AfterSuccess hook model were missing these fields, causing them to be dropped during unmarshal/re-marshal.
- **Fixed `device_classification_id` type mismatch** (KNOWN_API_ISSUES #14) — The API returns strings but expects integers. OAS uses `string`; BeforeRequest hook coerces to `int` on write.

### Changed
- Updated Go version from 1.24.11 to 1.26.0
- Updated GitHub Actions: `actions/checkout` to v4, `actions/setup-go` to v5
- Removed obsolete `terraform_release.yaml` workflow (superseded by `tf_provider_release.yaml`)
- Updated README with v0.4.0 upgrade guide, block rule `lifecycle` workaround, and RBAC label examples
- Updated KNOWN_API_ISSUES: marked #11 (protocol ordering) as fixed, added #13 (block rule template mismatch), added #14 (device_classification_id type mismatch)

## [0.3.6] - 2026-02-25

### Fixed
- **Fixed concurrent rule creation failure** ([#66](https://github.com/netskopeoss/terraform-provider-netskope/issues/66), BUG-008) — Creating multiple `netskope_npa_rules` resources concurrently caused intermittent duplicate primary key errors from the API. Added a `sync.Mutex`-based serialization hook (`hookRuleCreateSerializer`) that ensures only one rule creation request is in-flight at a time. Users no longer need `-parallelism=1` or `depends_on` workarounds.
- **Fixed rule creation failure after private app creation** ([#65](https://github.com/netskopeoss/terraform-provider-netskope/issues/65), BUG-009) — Creating an NPA rule immediately after the referenced private app intermittently failed with "Private app doesn't exist" due to backend propagation delay. Added an HTTP client wrapper (`hookRuleCreateRetry`) that automatically retries with exponential backoff (up to 60s). Users no longer need `time_sleep` workarounds.
- **Made `protocols` required on `netskope_npa_private_app`** (BUG-007) — The API requires at least one protocol for all private apps (client-based and clientless), but the schema allowed omitting it. Marked `protocols` as required with `minItems: 1` in the OAS. Terraform now rejects invalid configs at plan time instead of failing with a confusing API error. **Breaking:** users who omit `protocols` will see a plan error (their configs were already broken).
- **Fixed perpetual diff on `private_app_tag_ids` in `netskope_npa_rules`** (BUG-006) — When using `private_app_tags` to reference apps by tag name, the API-computed `private_app_tag_ids` field caused a plan diff on every apply. Fixed by marking `privateAppTagIds` as `x-speakeasy-terraform-ignore` in the OAS and regenerating.
- **Fixed publisher import test failure on `upgrade_status`** — `ImportStateVerify` failed on tenants where POST omits `upgrade_status` but GET returns it. Added `ImportStateVerifyIgnore` for the computed field.
- **Fixed policy groups import test failure on `modify_time`** — POST returns microsecond precision while GET truncates it, causing `ImportStateVerify` mismatch. Added `ImportStateVerifyIgnore` for the computed field.

- **Made `custom_host` computed-only on `netskope_npa_private_app`** ([#62](https://github.com/netskopeoss/terraform-provider-netskope/issues/62)) — `custom_host` is read-only in the v2 API, derived from the CN of a certificate uploaded via the Netskope UI. Removed from POST/PUT request schemas to prevent users setting a value the API silently ignores.

### Added
- Rule creation serialization hook with unit tests (`hookRuleCreateSerializer.go`, `hookRuleCreateSerializer_test.go`)
- Rule creation retry hook with unit tests (`hookRuleCreateRetry.go`, `hookRuleCreateRetry_test.go`)
- Drift detection test coverage for `private_app_tags` in `TestAccDrift_PrivateApp_MultiPublisherWithTags`
- Concurrent rule creation acceptance test (`TestAccNPARules_concurrentCreate`) — verifies BUG-008 fix with 3 independent rules at parallelism 10

## [0.3.5] - 2026-02-12

### Fixed
- **Fixed config-order-dependent plan drift on `netskope_npa_private_app`** (Issues [#56](https://github.com/netskopeoss/terraform-provider-netskope/issues/56)) — Reordering `protocols`, `publishers`, or `tags` list elements in HCL (same elements, different positions) no longer produces a false diff. Added `ModifyPlan` normalization that detects when plan and state contain the same set of elements and suppresses the spurious update. (BUG-002)
- **Fixed config-order-dependent plan drift on `netskope_npa_rules`** — Same `ModifyPlan` normalization applied to `private_apps` and `access_method` list attributes in rule data.
- **Fixed config-order-dependent plan drift on `netskope_gre_tunnel`** — `ModifyPlan` normalization for `xff_ip_list` ordering.
- **Fixed config-order-dependent plan drift on `netskope_ip_sec_tunnel`** — `ModifyPlan` normalization for `pop_names` ordering.
- **Fixed plan drift on tunnels with minimal config** — Optional computed attributes (`notes`, `source_type`, `template`, `vendor`) on `netskope_gre_tunnel` and `netskope_ip_sec_tunnel` no longer show "known after apply" when omitted from config.
- **Fixed publisher token exposed in plain text** (Issue [#57](https://github.com/netskopeoss/terraform-provider-netskope/issues/57)) — The `token` attribute on `netskope_npa_publisher_token` is now marked `Sensitive: true`, preventing the token value from appearing in plan/apply output and CI/CD logs.
- **Improved 409 Conflict handling on `netskope_gre_tunnel` create** — Returns a clear "Resource Already Exists" error with guidance to use Terraform import.
- **Fixed `netskope_npa_rules` creation failure with `rule_order.rule_id`** (BUG-003) — Creating a rule with `rule_order = { order = "after", rule_id = <id> }` failed because the BeforeRequest hook's `RuleOrder` struct had `rule_id` typed as `*string` instead of `*int64`, and lacked `omitempty` json tags causing nil fields to serialize as `null` which the API rejected.

### Added
- `ModifyPlan` normalization framework for list attribute drift suppression across four resources
- Unit tests for plan modifier logic (`npaprivateapp_resource_planmodify_test.go`, `nparules_resource_planmodify_test.go`)
- Unit tests for BeforeRequest hook rule_order handling (`hookMyPolicyBeforeRequest_test.go`)
- Acceptance test `TestAccDrift_PrivateApp_ReorderedConfig` — reproduces issue #56 scenario (reorder HCL between applies, expect empty plan)
- Acceptance test `TestAccNPARules_ruleOrderAfter` — regression test for BUG-003 (two rules with `rule_order.rule_id` reference)
- Acceptance tests for unsorted config drift: `TestAccDrift_PrivateApp_UnsortedProtocols`, `TestAccDrift_PrivateApp_UnsortedAllLists`, `TestAccDrift_NPARules_UnsortedLists`
- Acceptance tests for tunnel drift: `TestAccDrift_GRETunnel_UnsortedXffIpList`, `TestAccDrift_IPSecTunnel_MinimalConfig`, `TestAccDrift_GRETunnel_MinimalConfig`
- Generic plan modifiers package (`internal/planmodifiers/`) with `UseConfigValue` and `UseHoistedValue` for all attribute types




## [0.3.4] - 2026-02-08

### Fixed
- **Fixed perpetual plan drift on `netskope_npa_private_app` publishers attribute** — The API returns `service_publisher_assignments` in non-deterministic order and sometimes includes leading whitespace in `publisher_name`. Since `publishers` is a list (order-sensitive), every plan showed an update. Fixed by sorting publishers by `publisher_id` and trimming whitespace in the AfterSuccess hooks. (BUG-001)
- **Fixed perpetual plan drift on `netskope_npa_private_app` protocols attribute** — The API returns protocols sorted by type then port internally, but this ordering was undocumented and not enforced by the provider. Users previously had to manually order protocols in their HCL to match the API sort order (KNOWN_API_ISSUES #11). Now sorted automatically in AfterSuccess hooks.
- **Fixed potential plan drift on `netskope_npa_private_app` tags attribute** — Tags are now sorted by `tag_id` in AfterSuccess hooks to ensure deterministic ordering regardless of API return order.

### Added
- Unit tests for list ordering normalization (publishers, protocols, tags), whitespace trimming, and edge cases in SDK hooks (19 tests)
- Acceptance test `TestAccDrift_PrivateApp_MultiPublisherWithTags` to verify BUG-001 fix with multiple publishers, mixed protocols, and tags

## [0.3.3] - 2026-01-29

### Fixed
- Fixed environment variable authentication (Issue #38) - Provider now supports native environment variables:
  - `NETSKOPE_SERVER_URL` - Netskope tenant API URL
  - `NETSKOPE_API_KEY` - Netskope REST API v2 key
- Both authentication methods now work:
  - Method 1: Native environment variables with empty provider block (recommended)
  - Method 2: Terraform variables with `TF_VAR_*` environment variables
- Fixed `netskope_npa_rules_list` data source - API response now correctly parsed as object with `data` array
- Fixed `rule_id` type mismatch in NPA rules - changed from integer to string to match API response
- Fixed drift detection issues with empty objects in API responses
- Added hooks for normalizing API response data
- Fixed private app `publishers` and `tags` field handling
- Fixed publisher status enum - added `disconnected` status (Issue #41)
- Fixed protocol field mismatch - schema expected `type` but API returns `transport` (Issue #42)
- Fixed publisher data source path in examples (`data[0]` → `data.publishers[0]`)
- **Fixed perpetual plan drift on `netskope_npa_rules`** - Hidden response-only fields (`modify_by`, `modify_time`, `modify_type`, `policy_type`, `group_name`, `classification`, `periodic_reauth`, `userType`, `version`) from Terraform schema using `x-speakeasy-terraform-ignore`. Removed `group_id` from response schema since the GET API does not return it.
- **Fixed perpetual plan drift on `netskope_ip_sec_tunnel`** - Unified `enable`/`enabled` field names between request and response schemas using `x-speakeasy-name-override`
- Fixed `user_id` field reference in NPA rules tests (field does not exist in schema; was being silently ignored)

### Added
- GRE tunnel resource and data sources (`netskope_gre_tunnel`, `netskope_gre_tunnels_list`, `netskope_grepop`, `netskope_grepo_ps_list`)
- IPSec tunnel resource and data sources (`netskope_ip_sec_tunnel`, `netskope_ip_sec_tunnels_list`, `netskope_ip_sec_pop`, `netskope_ip_sec_po_ps_list`)
- NPA Local Broker resources and data sources (`netskope_npa_local_broker`, `netskope_npa_local_broker_config`, `netskope_npa_local_broker_token`, `netskope_npa_local_brokers_list`)
- Comprehensive drift detection test suite (14 tests across all resource types)
- Acceptance test documentation (`docs/ACCEPTANCE_TESTS.md`)
- Separate examples repository: [terraform-netskope-examples](https://github.com/netskopeoss/terraform-netskope-examples)
  - Getting started guides for Terraform beginners
  - Tutorials for private apps, publishers on AWS/Azure/GCP, policy-as-code
  - Working examples for common use cases
  - Best practices and CI/CD integration guides
- Improved provider documentation with quick start guide
- Post-processing script for Speakeasy regeneration (`scripts/restore-docs.sh`)

### Changed
- Updated OpenAPI specification for NPA policy endpoints to match actual API responses
- Moved comprehensive examples to external repository (terraform-netskope-examples)
- Updated README with prominent link to examples repository
- Improved docs/index.md with quick start, guides, and tutorial links

### Removed
- Removed `examples/use-cases/` from provider repo (moved to terraform-netskope-examples)

## [0.3.2] - 2026-01-15

### Added
- Initial release of the new Netskope Terraform Provider codebase
- Netskope Private Access (NPA) support:
  - Private Applications management
  - Publisher management with registration tokens
  - Upgrade profile management
  - Publisher alerts configuration
  - Available version management
- Policy Groups management
- Policy Rules management

### Key Features
- Logical attribute names (e.g., `private_app_id` instead of just `id`)
- Removed duplicate/unused attributes from resources and tfstate
- Normalized API input/output handling:
  - Input: `private_app_name: "my app"`
  - Response: `private_app_name: "my app"` (brackets handled internally)

### Deprecated
- Version 0.2.x is no longer supported

## Migration Notice

The 0.3.x version represents a complete rewrite of the Netskope Terraform Provider. Users migrating from version 0.2.x should note:

1. **Breaking Changes**: Resource schemas have changed significantly
2. **State Migration**: Existing state files may need to be recreated
3. **New Features**: Many new resources and data sources are available

We recommend:
1. Export your current configuration
2. Destroy existing resources managed by the old provider
3. Update to the new provider
4. Re-import or recreate resources

## [0.2.6] - Deprecated

This version is no longer supported. Please upgrade to 0.3.x.
