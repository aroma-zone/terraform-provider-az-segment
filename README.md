# terraform-provider-az-segment

Terraform provider for the [Segment Public API](https://docs.segmentapis.com) resources that the
official [`segmentio/segment`](https://registry.terraform.io/providers/segmentio/segment) provider
does not manage. Today: Engage audiences, their destination connections and their activations, and
computed traits (not tested live yet, see below).

> **Note on naming.** The registry slug is `aroma-zone/az-segment`, but the provider's local name
> in HCL is `azsegment`: Terraform reads a resource's provider from the prefix before the first
> underscore, so `az_segment_audience` would point at a provider called `az`. Resource and data
> source types are `azsegment_<name>`.

## Source

This provider's source lives in the
[`aroma-zone/terraform-providers`](https://github.com/aroma-zone/terraform-providers) private
monorepo under `providers/az-segment/`. Each release is mirrored to this repo automatically; **do
not open pull requests here**, open them against the monorepo.

It is built on Segment's generated Go SDK
([`segmentio/public-api-sdk-go`](https://github.com/segmentio/public-api-sdk-go)), the same SDK the
official provider uses, so every call, media type (v1 / v1alpha) and model comes from it.

## Configuration

Same credentials as the `segment` provider: `token` / `PUBLIC_API_TOKEN` and `url` /
`PUBLIC_API_URL` (default `https://api.segmentapis.com`; a workspace hosted in the EU uses
`https://eu1.api.segmentapis.com`). Calls answered 429 (the audience endpoints allow 50 writes a
minute) or 5xx are retried, honouring `Retry-After`.

## Resources (v0.1.0)

| Resource | Endpoint | Notes |
|---|---|---|
| `azsegment_audience` | `POST/GET/PATCH/DELETE /spaces/{spaceId}/audiences[/{id}]` (v1) | Segment derives `key` from the name at creation and never changes it (a rename keeps the key). It splits camelCase and letters from digits: "PO Free shipping W1 19" gives `po_free_shipping_w_1_19`. Check the key with a postcondition when something matches on it. `enabled` defaults to false: Segment computes the audience, and sends it to its activations, only once enabled. `audience_type` and `target_entity` replace the audience. Options left out keep Segment's values. An update that finds the audience locked (it is recomputing the previous change) is retried. Import `<space_id>:<audience_id>`. |
| `azsegment_audience_destination` | `POST/GET /spaces/{spaceId}/audiences/{audienceId}/destination-connections`, `PATCH/DELETE .../{destinationId}` (v1alpha) | The destination must already be connected to the space's Engage source. Segment addresses the connection by the **destination id** (the connection id, `ii_...`, is what activations reference). There is no single GET: reads list the audience's connections. `connection_settings` (JSON) is only accepted at creation (PATCH answers 400 "not a valid settings field"), so a change replaces the connection and its activations; `id_sync` changes in place. Import `<space_id>:<audience_id>:<destination_id>`. |
| `azsegment_audience_activation` | `POST .../destination-connections/{connectionId}/activations`, `GET/PATCH/DELETE /spaces/{spaceId}/audiences/{audienceId}/activations/{id}` (v1alpha) | Which audience events reach the destination (`activation_type`: Audience Entered, Audience Exited, Audience Membership Changed) and the profile traits added to them (`profile_properties`, trait enrichment; Segment returns them sorted, hence a set). `destination_mapping` (JSON) is for Actions destinations. Import `<space_id>:<audience_id>:<activation_id>`. |
| `azsegment_computed_trait` | `POST/GET /spaces/{spaceId}/computed-traits`, `GET/PATCH/DELETE .../{id}` (v1alpha) | Name, query, `type` (USERS or ACCOUNTS, uppercase whatever the SDK docs say; changing it replaces the trait), enabled (default false). The options (`include_historical_data`, `include_anonymous_users`, `backfill_duration_days`) are not in the update input, so they are set at creation only and a change replaces the trait. Locked updates are retried. **Not tested live:** see below. Import `<space_id>:<computed_trait_id>`. |

| Data source | Notes |
|---|---|
| `azsegment_audience` | An existing audience by `key` or `id`, e.g. one built in the Engage UI. |
| `azsegment_computed_trait` | An existing computed trait by `key` or `id`. Not tested live. |

## Computed traits: not tested live

Every computed-traits call from the Aroma-Zone workspace answers 403 "Not authorized to perform this
operation", in both spaces, with a Workspace Owner token (2026-12-18). A create first passes input
validation (a lowercase `type` gets a 422), then gets the 403. The audience endpoints, also alpha,
work with the same token. Segment has to enable computed traits for the workspace's Public API
(support or CSM). Until then the resource is tested only against the in-memory fake, and a 403
says so in the error.

There is no API to read a token's role. Settings → Access Management → Tokens shows it; the audit
trail logs a token's calls under the user who created it.

## Not in the Public API

**Data Graph** and **Journeys** have no endpoint in the Public API (spec v73, SDK 2026-12-17), only
read-only space schema endpoints. No provider can manage them.

## Release signing

GoReleaser signs each release's SHA256SUMS with a key of its own, not the namespace key of the
Klaviyo and Talon.One mirrors: `79360A152DB0F26ACABDF117B5C0F76E182E6DDF` (RSA 4096, "Aroma-Zone
Platform (az-segment provider releases)", no expiry). The private key and its passphrase exist only
as the mirror's `GPG_PRIVATE_KEY` / `PASSPHRASE` secrets; the public key is
[`signing-key.asc`](./signing-key.asc). Consumers install from the GitHub release and check the lock
file hashes, so nothing verifies the signature today; add this public key to the namespace if the
provider is ever published to a registry. To sign with the namespace key instead, overwrite the two
secrets.

## Development

```bash
make build   # bin/terraform-provider-az-segment
make test    # unit tests against an in-memory fake of the API (internal/segfake)
make docs    # tfplugindocs
```

Live testing: point Terraform at the local binary with `dev_overrides` in a CLI config file
(`TF_CLI_CONFIG_FILE`), use a throwaway audience that is disabled and matches nobody, and destroy
it afterwards. Rule of thumb from the first test (AZ Dev, 2026-12-18): create, re-plan (no
changes), update in place, change `connection_settings` (replace), import all three, delete one
object by hand (the plan re-creates it), destroy.
