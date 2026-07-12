#!/bin/sh
set -eu

usage() {
  printf '%s\n' "Usage: $0 [--validate]" >&2
  exit 2
}

mode=publish
case "${1-}" in
  "") ;;
  --validate) mode=validate ;;
  *) usage ;;
esac
[ "$#" -le 1 ] || usage

for command_name in git bun go tar sha256sum; do
  command -v "$command_name" >/dev/null 2>&1 || {
    printf 'required command not found: %s\n' "$command_name" >&2
    exit 1
  }
done

repo=$(git rev-parse --show-toplevel)
start_head=$(git -C "$repo" rev-parse HEAD)
source_date_epoch=$(git -C "$repo" show -s --format=%ct "$start_head")
version=$(git -C "$repo" describe --tags --always --dirty 2>/dev/null || git -C "$repo" rev-parse --short HEAD)
version=$(printf '%s' "$version" | tr -c 'A-Za-z0-9._+-' '-')
package_name="new-api-plus-test-linux-amd64-${version}"
out_dir="$repo/bin"
work_dir=$(mktemp -d "${TMPDIR:-/tmp}/new-api-test-package.XXXXXX")
trap 'rm -rf "$work_dir"' EXIT HUP INT TERM
source_dir="$work_dir/source"
stage_dir="$work_dir/$package_name"
mkdir -p "$source_dir" "$stage_dir"

# Build an immutable snapshot of HEAD. Uncommitted and ignored local files never enter the package.
git -C "$repo" archive "$start_head" | tar -xf - -C "$source_dir"

(
  cd "$source_dir/web"
  bun install --frozen-lockfile
  # fonts.css deliberately resolves through default/node_modules; Bun may only hoist
  # these workspace dependencies at the workspace root on a clean install.
  mkdir -p default/node_modules/@fontsource-variable
  cp -R node_modules/@fontsource-variable/public-sans default/node_modules/@fontsource-variable/
  cp -R node_modules/@fontsource-variable/lora default/node_modules/@fontsource-variable/
  VITE_REACT_APP_VERSION="$version" bun run --cwd default build
  VITE_REACT_APP_VERSION="$version" bun run --cwd classic build
)

(
  cd "$source_dir"
  go test ./...
  CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build \
    -trimpath \
    -ldflags "-s -w -X github.com/QuantumNous/new-api/common.Version=$version" \
    -o "$stage_dir/new-api-linux-amd64" .
)

cp "$source_dir/LICENSE" "$source_dir/NOTICE" "$source_dir/THIRD-PARTY-LICENSES.md" "$stage_dir/"
cat >"$stage_dir/Dockerfile" <<'EOF'
FROM debian:bookworm-slim
RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates tzdata \
    && rm -rf /var/lib/apt/lists/* \
    && update-ca-certificates
COPY new-api-linux-amd64 /new-api
COPY LICENSE NOTICE THIRD-PARTY-LICENSES.md /licenses/
RUN chmod 0755 /new-api
EXPOSE 3000
WORKDIR /data
ENTRYPOINT ["/new-api"]
EOF
cat >"$stage_dir/docker-compose.yml" <<'EOF'
services:
  new-api:
    build:
      context: .
      dockerfile: Dockerfile
    image: new-api-plus:test
    restart: unless-stopped
    ports:
      - "3000:3000"
    volumes:
      - ./data:/data
    environment:
      SQL_DSN: ${SQL_DSN:?SQL_DSN must be set}
      REDIS_CONN_STRING: ${REDIS_CONN_STRING:?REDIS_CONN_STRING must be set}
      SESSION_SECRET: ${SESSION_SECRET:?SESSION_SECRET must be set}
      TZ: ${TZ:-Asia/Shanghai}
      PORT: "3000"
EOF
cat >"$stage_dir/.env.example" <<'EOF'
# Copy to .env and supply real values locally. Do not commit or redistribute .env.
SQL_DSN=
REDIS_CONN_STRING=
SESSION_SECRET=
TZ=Asia/Shanghai
EOF

(
  cd "$stage_dir"
  sha256sum new-api-linux-amd64 Dockerfile docker-compose.yml .env.example \
    LICENSE NOTICE THIRD-PARTY-LICENSES.md >SHA256SUMS
)
archive="$work_dir/$package_name.tar.gz"
manifest="$work_dir/$package_name.tar.list"
tar --sort=name --mtime="@$source_date_epoch" --owner=0 --group=0 --numeric-owner \
  -czf "$archive" -C "$work_dir" "$package_name" 2>/dev/null || {
  # BSD tar and older tar implementations may not support reproducibility flags.
  tar -czf "$archive" -C "$work_dir" "$package_name"
}
tar -tzf "$archive" >"$manifest"
sha256sum "$archive" >"$work_dir/SHA256SUMS"

end_head=$(git -C "$repo" rev-parse HEAD)
[ "$start_head" = "$end_head" ] || {
  printf '%s\n' 'HEAD changed during the build; refusing to publish a stale package.' >&2
  exit 1
}

if [ "$mode" = validate ]; then
  printf 'validated HEAD %s (%s); package was not published\n' "$start_head" "$version"
  exit 0
fi

mkdir -p "$out_dir"
cp "$archive" "$out_dir/$package_name.tar.gz.tmp"
cp "$manifest" "$out_dir/$package_name.tar.list.tmp"
cp "$work_dir/SHA256SUMS" "$out_dir/SHA256SUMS.tmp"
mv -f "$out_dir/$package_name.tar.gz.tmp" "$out_dir/$package_name.tar.gz"
mv -f "$out_dir/$package_name.tar.list.tmp" "$out_dir/$package_name.tar.list"
mv -f "$out_dir/SHA256SUMS.tmp" "$out_dir/SHA256SUMS"
printf 'published %s\n' "$out_dir/$package_name.tar.gz"
