# Images are Chainguard's: minimal, rebuilt daily and kept close to zero known
# CVEs. Chainguard's free tier only publishes the latest/latest-dev tags, so
# each image is pinned by digest for reproducible builds; Dependabot proposes
# digest updates, and CI builds the image to check them.

# Stage 1: Build frontend. latest-dev has a shell, which npm scripts need.
FROM cgr.dev/chainguard/node:latest-dev@sha256:0bd913931dd2766fd3768a85fb8dfb1d315fe660789c522a229e5415abaa6c36 AS frontend
WORKDIR /app
COPY --chown=65532:65532 frontend/package.json frontend/package-lock.json ./
RUN npm ci
COPY --chown=65532:65532 frontend/ ./
RUN npm run build

# Stage 2: Build backend as a static binary, so it can run on the static image.
FROM cgr.dev/chainguard/go:latest@sha256:6cb5a7c7770325e11dac1b5a4908a47cf7c83110724ace6341ecd1518d5e7378 AS backend
WORKDIR /app
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
RUN CGO_ENABLED=0 go build -trimpath -o server ./cmd/server

# Stage 3: Final image. chainguard/static is distroless: CA certificates,
# timezone data and a non-root user, but no shell or package manager.
FROM cgr.dev/chainguard/static:latest@sha256:9616212efb30553fb3426d2ce6dc82ff0c0199b209052683a76401331b654b80
WORKDIR /app
# Cloudflare's proxy ranges, so the server can tell requests that came through
# Cloudflare and read the client's IP and country from its headers. BuildKit
# re-fetches them on every build, so each deploy has the current ranges, and
# fails the build if they can't be fetched. (Remote files are added as
# root-only, hence --chmod. That mode would also apply to any directory ADD
# created, so the files go straight into /app.)
ADD --chmod=0444 https://www.cloudflare.com/ips-v4/ cloudflare-ips-v4.txt
ADD --chmod=0444 https://www.cloudflare.com/ips-v6/ cloudflare-ips-v6.txt
COPY --from=backend /app/server .
COPY --from=frontend /app/dist ./static
ENV ALLOWED_COUNTRIES=GB \
    CLOUDFLARE_IP_FILES=/app/cloudflare-ips-v4.txt,/app/cloudflare-ips-v6.txt
# Run as the image's unprivileged user; the app only needs to read its files.
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/app/server"]
