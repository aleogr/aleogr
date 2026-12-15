# The development container of the console: Node for web/, Go for api/.
# Both come from the same registry of ready-made development images, so
# nothing is downloaded by a script while the container is built.
FROM mcr.microsoft.com/devcontainers/go:1.24-bookworm AS go

FROM mcr.microsoft.com/devcontainers/typescript-node:22-bookworm
COPY --from=go /usr/local/go /usr/local/go
COPY --from=go --chown=node:node /go /go
ENV GOPATH=/go
ENV PATH=/usr/local/go/bin:/go/bin:$PATH
# Login shells rebuild PATH, so say it there too.
RUN echo 'export GOPATH=/go PATH=/usr/local/go/bin:/go/bin:$PATH' > /etc/profile.d/go.sh
