# The image of the component: built here, run with nothing else inside.
FROM golang:1.24 AS build
WORKDIR /src
COPY . .
RUN CGO_ENABLED=0 go build -o /out/component .

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/component /component
USER nonroot
ENTRYPOINT ["/component"]
