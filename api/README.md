# api

The one service behind the console (Go). It answers the API under `/api/` and
serves the built screen from `web/dist` for every other path.

```
go test ./...
go run ./cmd/console
```

`PORT` sets the port (default `8080`). `WEB_DIR` sets where the built screen is
(default `../web/dist`); without it only the API answers.
