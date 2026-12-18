set -euo pipefail

version=${VERSION:-dev}
if [[ ! $version =~ ^(dev|v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z]+([.-][0-9A-Za-z]+)*)?)$ ]]; then
    echo "Expected dev or a version such as v1.2.3 or v1.2.3-rc.1" >&2
    exit 1
fi

output="bin/dist/$version"
mkdir -p "$output"
archives=()
export COPYFILE_DISABLE=1
for os in darwin linux; do
    for arch in amd64 arm64; do
        binary="bin/agent-desk-$os-$arch"
        archive="agent-desk-$version-$os-$arch.tar.gz"
        CGO_ENABLED=0 GOOS=$os GOARCH=$arch "${GO:-go}" build -mod=readonly -trimpath -o "$binary" ./cmd/agent-desk
        tar -czf "$output/$archive" LICENSE THIRD_PARTY_NOTICES README.md .agents/plugins/marketplace.json plugins/agent-desk "$binary"
        archives+=("$archive")
    done
done

cd "$output"
if command -v sha256sum >/dev/null; then
    sha256sum "${archives[@]}" > SHA256SUMS
else
    shasum -a 256 "${archives[@]}" > SHA256SUMS
fi
