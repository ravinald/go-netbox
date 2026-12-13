# go-netbox

[![GoDoc](https://pkg.go.dev/badge/github.com/ravinald/go-netbox/v4)](https://pkg.go.dev/github.com/ravinald/go-netbox/v4)

A Go API client for [NetBox](https://github.com/netbox-community/netbox), forked from [netbox-community/go-netbox](https://github.com/netbox-community/go-netbox) and regenerated for each NetBox release.

Each tag names the NetBox version whose OpenAPI schema produced it, with the patch number multiplied by 100: `v4.7.700` is generated from NetBox 4.7.7.
A scheduled workflow opens a pull request when NetBox publishes a release; a release is cut by hand once that code is tested on `master`.

> [!IMPORTANT]
> This is not an official client.
> It is maintained independently of NetBox Labs and the netbox-community organization, and neither supports it.
> Report problems with this module here, not upstream.
> Upstream's last release is `v4.3.0`; this fork's API differs from it where the [differences](#differences-from-upstream) below say so.

## Differences from upstream

- **Unknown choice values decode.**
  NetBox adds choice values (interface types, labels) in patch releases.
  The generated enum types keep a value the schema did not list instead of failing the whole response, and `IsValid()` reports it.
- **Sparse responses decode.**
  A response shaped by `fields=`, `omit=` or `brief=true` leaves out required properties, and NetBox returns `""` for some required strings.
  Neither is a decode error.
- **Create calls take one object.**
  Since NetBox 4.4 the schema lets a create body be an object or a list, but types the response as one object.
  The client keeps the single-object form (`.WritableSiteRequest(...)`); send bulk creates as raw requests.
- **Object IDs are `int64`**, following the NetBox 4.7.4 schema.
  `VLANGroup.VidRanges` is `[][]int32`, and `ASN.Asn` holds 32-bit private ASNs.
- **References are named after their target.**
  A field that takes an object ID or a nested object, such as a device's site, is a `SiteRef`, set with `netbox.SiteRef{Int64: &id}`.
  Upstream named each after the first schema that used it, so the same field could be a `BulkCoolingSourceRequestSite`.
- **`Paginate`** walks a list endpoint by ID cursor (`start`, NetBox 4.6 and later).
- **v2 tokens.** `NewAPIClientFor` sends `Bearer` for a `nbt_` token and `Token` for a v1 token.

## Installation

Use `go get` to add the library as a dependency to your project. Do not forget to run `go mod init` first if necessary.

```shell
go get github.com/ravinald/go-netbox/v4@v4.7.700
```

### Versions

A tag reads `vX.Y.(P*100 + R)`: NetBox `X.Y.P`, then `R` for the client's own revision on that schema.

| Tag        | NetBox | Client revision                     |
| ---------- | ------ | ----------------------------------- |
| `v4.7.700` | 4.7.7  | first release from the 4.7.7 schema |
| `v4.7.701` | 4.7.7  | a client fix, same schema           |
| `v4.7.800` | 4.7.8  | first release from the 4.7.8 schema |

The revision lives in the patch number because Go reads anything after a hyphen as a pre-release: `v4.7.7-1` would sort below `v4.7.7`, and `go get` would skip it.
`v4.7.6` predates this scheme and is retracted, so `go get` passes over it and warns a build that still pins it.

Pin the tag that matches your NetBox version, and upgrade it on purpose.
The tags follow NetBox, not Go's compatibility rules: a new NetBox patch removes a method or field whenever its schema drops one, so `go get -u` can break a build.
NetBox 4.7.6, for one, dropped 60 filter methods that 4.7.5 had.
Each release's notes list the Go API changes since the previous tag, so read them before you upgrade.

A client fix on `master` ships in the next revision tag.
To use it before then, pin the commit:

```shell
go get github.com/ravinald/go-netbox/v4@<commit>
```

Go records a pseudo-version for it, which sorts after the newest tag; move to the next tag once it exists.

**Note:** dependencies should be managed with [Go modules](https://go.dev/doc/modules/managing-dependencies).

## Usage

### Instantiate the client

The package has a constructor for creating a client by providing a URL and an authentication token.

```golang
package main

import (
	"context"
	"log"

	"github.com/ravinald/go-netbox/v4"
)

func main() {
	ctx := context.Background()

	c := netbox.NewAPIClientFor("https://demo.netbox.dev", "nbt_abcdef123456.v3ry$3cr3t")

	log.Printf("%+v", c)
}

```

### Use the client

With the client already instantiated, it is possible to consume any API feature.

For example, to list the first 10 active virtual machines:

```golang
package main

import (
	"context"
	"log"

	"github.com/ravinald/go-netbox/v4"
)

func main() {
	ctx := context.Background()

	c := netbox.NewAPIClientFor("https://demo.netbox.dev", "nbt_abcdef123456.v3ry$3cr3t")

	res, _, err := c.VirtualizationAPI.
		VirtualizationVirtualMachinesList(ctx).
		Status([]string{"active"}).
		Limit(10).
		Execute()

	if err != nil {
		log.Fatal(err)
	}

	log.Printf("%v", res.Results)
}
```

### List every object

`Paginate` fetches pages until one comes back short.
NetBox rejects `start` combined with `ordering` or `offset`, so set neither.

```golang
ips, err := netbox.Paginate(1000, func(start int64, limit int32) ([]netbox.IPAddress, error) {
	page, _, err := c.IpamAPI.IpamIpAddressesList(ctx).Start(start).Limit(limit).Execute()
	if err != nil {
		return nil, err
	}
	return page.Results, nil
})
```

### Work in a branch

With the [netbox-branching](https://github.com/netboxlabs/netbox-branching) plugin, send the branch's schema ID on every request:

```golang
cfg := netbox.NewConfiguration()
cfg.Servers[0].URL = "https://netbox.example.com"
cfg.AddDefaultHeader("Authorization", netbox.AuthorizationHeader(token))
cfg.AddDefaultHeader("X-NetBox-Branch", "td5smq0f")
c := netbox.NewAPIClient(cfg)
```

See the [reference](https://pkg.go.dev/github.com/ravinald/go-netbox/v4) for every endpoint.

## Development

The project comes with a containerized development environment that may be used on any platform. It is only required to have [Git](https://git-scm.com) and [Docker Desktop](https://www.docker.com/products/docker-desktop/) (or, separately, [Docker](https://docs.docker.com/engine/install) and [Docker Compose](https://docs.docker.com/compose/install/)) installed on the machine.

To start the development environment, run the following command.

```bash
make
```

Then, to attach a shell in the container, run the command below.

```bash
make shell
```

Finally, to stop the development environment, run the following command.

```bash
make down
```

### Considerations

The library is entirely generated from the Netbox [OpenAPI](https://www.openapis.org/) specification using _[openapi-generator](https://github.com/OpenAPITools/openapi-generator)_. Therefore, files listed in [.openapi-generator/FILES](.openapi-generator/FILES) should not be directly modified, as they will be overwritten in the next regeneration (see next section).

In order to fix a bug in the generated code, the corresponding error in the OpenAPI spec must be fixed. To do so, the following steps may be followed:

1. Optional. Patch the OpenAPI spec in this repo by editing [scripts/fix-spec.py](scripts/fix-spec.py), or change how the generator decodes in [.openapi-generator/templates](.openapi-generator/templates), so that a corrected version can be published as soon as possible.
2. Fix the OpenAPI spec in the [Netbox repository](https://github.com/netbox-community/netbox), either by reporting an issue or by creating a pull request.

### Regenerate the library

To update the OpenAPI specification to the latest Netbox version and regenerate the library, run the following command.

```bash
make build
```

If regeneration of the library is needed for a specific Netbox version other than the latest one, pass the corresponding argument.

```bash
make build NETBOX_VERSION=3.0.0
```

In order to obtain the OpenAPI specification, the version of _[netbox-docker](https://github.com/netbox-community/netbox-docker)_ corresponding to the given Netbox version is used. However, it is also possible to provide a specific version of _netbox-docker_.

```bash
make build NETBOX_VERSION=3.0.0 NETBOX_DOCKER_VERSION=1.3.1
```

`scripts/fix-spec.py` needs PyYAML built with libyaml, and the generator runs in Docker.
Point `PYTHON` at an interpreter that has it:

```bash
make build NETBOX_VERSION=4.7.6 PYTHON="uv run --python 3.12 --with pyyaml==6.0.2 python3"
```

### Tests

There are three layers, and the regenerate workflow runs all of them before it opens a release pull request.

- **Offline decode tests.**
  `go test ./...` runs them with no NetBox.
  They include `TestListSweep` in replay mode: it serves the responses recorded under `testdata/sweep/<version>/` from a local HTTP server and decodes each one through the client.
- **List sweep.**
  `TestListSweep` finds every list operation on the client by reflection and calls each one plain, with `brief=true` and with `fields=id,display`, against a NetBox loaded with [netbox-demo-data](https://github.com/netbox-community/netbox-demo-data).
  For 4.7.6 that is 417 calls.
  Operations that require a filter, such as `DcimConnectedDeviceList`, are skipped and named in the output.
- **Live tests.**
  The tests in `tests/` and the root package create, read and delete their own objects.

To run the live layers locally:

```shell
KEEP_NETBOX=1 make build NETBOX_VERSION=4.7.6   # also loads the demo data, then leaves NetBox running
make record      # sweeps and rewrites testdata/sweep/ for this version
make test-live   # every test, with a missing NetBox failing instead of skipping
make netbox-down
```

Run `make record` before `make test-live`: the live tests add objects, and the recorded responses should hold only the demo data.
Without `NETBOX_REQUIRE_LIVE`, a test that needs NetBox skips when `NETBOX_URL`, `NETBOX_HOSTNAME` or `NETBOX_TOKEN` is unset.
