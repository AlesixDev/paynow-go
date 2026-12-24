# OpenAPI documents

Published by PayNow and stored unmodified. Downloaded on 2026-12-24.

PayNow also publishes them in [PayNow-gg/openapi](https://github.com/PayNow-gg/openapi) under
the [MIT license](LICENSE).

| File | Source |
| --- | --- |
| `storefront-api.json` | https://api.paynow.gg/swagger/storefront-api/openapi.json |
| `management-api.json` | https://api.paynow.gg/swagger/management-api/openapi.json |
| `gameserver-api.json` | https://api.paynow.gg/swagger/gameserver-api/openapi.json |
| `webhook-definitions.json` | https://api.paynow.gg/swagger/webhook-definitions/openapi.json |

To update, run this from the repository root, change the date above and review the diff:

```sh
for api in storefront-api management-api gameserver-api webhook-definitions; do
  curl -fsSL "https://api.paynow.gg/swagger/$api/openapi.json" -o "spec/$api.json"
done

go -C internal/tools run ./apigen
go test ./...
```
