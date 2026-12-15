# The one image of the console: the service and the built screen.
# Built from the repository root: docker build -t console .

FROM node:22-bookworm-slim AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM golang:1.24-bookworm AS api
WORKDIR /src/api
COPY api/ ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /console ./cmd/console

# No shell and no package manager in what runs; the service runs as a
# user that is not root.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=api /console /console
COPY --from=web /src/web/dist /web
ENV WEB_DIR=/web
EXPOSE 8080
ENTRYPOINT ["/console"]
