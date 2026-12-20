#!/usr/bin/env bash
# Non-publishing release dry-run for migraine (CLI).
# Clones the exact checked-out commit into an isolated temporary repository,
# tags that disposable clone with the candidate tag, runs the real GoReleaser
# archive/SBOM/checksum pipeline with publishing disabled, builds the actual
# Chainguard image with ko and the Alpine image from Dockerfile.alpine with
# docker buildx (neither pushes to a registry), signs the
# checksums/SBOMs/provenance with an ephemeral throwaway key, and runs the
# consumer-like verifier. Publishes nothing and uses no real identity.
set -euo pipefail

REPO_ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
cd "$REPO_ROOT"

TAG=$("$REPO_ROOT/scripts/check-candidate-tag.sh")
VERSION=${TAG#v}
COMMIT=$(git rev-parse HEAD)
OUT_DIR=${1:-$(mktemp -d "${TMPDIR:-/tmp}/migraine-cli-dry-run.XXXXXX")}
GORELEASER_BIN=${GORELEASER:-goreleaser}
COSIGN_BIN=${COSIGN:-cosign}
COSIGN_PASSWORD=${COSIGN_PASSWORD:-test-password}
SQLC_BIN=${SQLC:-sqlc}
KO_BIN=${KO:-ko}
SYFT_BIN=${SYFT:-syft}
BUILDX_BUILDER=${BUILDX_BUILDER:-migraine-release}
IMAGE_REPO=${KO_DOCKER_REPO:-ghcr.io/thegorangers/migraine}
CHAINGUARD_BASE=${KO_CHAINGUARD_BASE:-cgr.dev/chainguard/static:latest@sha256:9616212efb30553fb3426d2ce6dc82ff0c0199b209052683a76401331b654b80}
ALPINE_BASE=${KO_ALPINE_BASE:-alpine:3.23@sha256:469c9ea410b9215eaee7976ba6c0639039b444be8e5d638f7abbada189971eb2}

case "$OUT_DIR" in
  ""|"/"|"$HOME"|"$REPO_ROOT") echo "FAIL: unsafe output directory '$OUT_DIR'" >&2; exit 1 ;;
esac
rm -rf "$OUT_DIR"
mkdir -p "$OUT_DIR/candidate"
echo "Building dry-run candidate ${TAG} (${COMMIT}) into ${OUT_DIR}"

# Check generated code and module tidiness in the real checkout first.
"$SQLC_BIN" generate
if ! git diff --quiet -- internal/datasource; then
  echo "FAIL: internal/datasource is out of date; run 'task sqlc' and commit the result" >&2
  exit 1
fi
go mod tidy
if ! git diff --quiet -- go.mod go.sum; then
  echo "FAIL: go.mod/go.sum are not tidy; run 'go mod tidy' and commit the result" >&2
  exit 1
fi

# Clone locally into an isolated .git repository so GoReleaser sees the exact
# candidate tag on the exact commit, never a parent repo's tags or an
# incremented snapshot version. The temporary tag never leaves OUT_DIR.
git clone --quiet --shared --no-checkout "$REPO_ROOT" "$OUT_DIR/src"
git -C "$OUT_DIR/src" checkout --quiet --detach "$COMMIT"
# The source repo may already carry an older tag with the same candidate name
# (for example after an rc1 tag was cut on an earlier commit). Drop the
# inherited ref in the disposable clone before tagging the exact HEAD.
git -C "$OUT_DIR/src" tag -d "$TAG" >/dev/null 2>&1 || true
git -C "$OUT_DIR/src" -c user.name="migraine-release-dry-run" \
  -c user.email="release-dry-run@example.invalid" \
  tag -a "$TAG" -m "dry-run ${TAG}" "$COMMIT"
[[ "$(git -C "$OUT_DIR/src" rev-parse "$TAG^{}")" == "$COMMIT" ]] || {
  echo "FAIL: disposable dry-run tag $TAG does not resolve to $COMMIT" >&2
  exit 1
}

# --skip=publish,announce,homebrew,sign disables every external write while
# keeping the real archive, syft SBOM, nFPM, and checksums pipeline. -p 1 caps
# peak linker scratch space on disk-constrained runners.
(cd "$OUT_DIR/src" && \
  "$GORELEASER_BIN" release --clean -p 1 --skip=publish,announce,homebrew,sign)

CAND="$OUT_DIR/candidate"
# Copy every configured release artifact (binary archives, .deb/.rpm packages,
# and any source archive), not just the first tar.gz.
# GoReleaser v2 names nFPM entries "Linux Package" (with a space). Use an
# explicit if so non-matching metadata/SBOM rows never trip `set -e`.
jq -r '.[] | select(.type == "Archive" or .type == "Linux Package" or .type == "Source") | .path | ltrimstr("dist/")' \
  "$OUT_DIR/src/dist/artifacts.json" | while IFS= read -r rel; do
    if [[ -n "$rel" && -f "$OUT_DIR/src/dist/$rel" ]]; then
      cp "$OUT_DIR/src/dist/$rel" "$CAND/"
    fi
  done
cp "$OUT_DIR/src/dist/checksums.txt" "$CAND/checksums.txt"

# Build the Chainguard variant with ko and the Alpine variant from
# Dockerfile.alpine, recording real image digests, SPDX SBOMs, and SLSA
# provenance subjects.
EPOCH=$(git show -s --format=%ct "$COMMIT")
COMMIT_DATE=$(git show -s --format=%cI "$COMMIT")
build_cli_image() {
  local variant=$1 base=$2 tag_suffix=$3
  local sbom_dir="$OUT_DIR/sbom-${variant}"
  (cd "$OUT_DIR/src" && \
    KO_DOCKER_REPO="$IMAGE_REPO" KO_DEFAULTBASEIMAGE="$base" SOURCE_DATE_EPOCH="$EPOCH" \
    "$KO_BIN" build ./cmd/cli \
      --bare \
      --push=false \
      --platform=linux/amd64 \
      --tags="${VERSION}${tag_suffix}" \
      --sbom=spdx \
      --sbom-dir="$sbom_dir" \
      --tarball="$OUT_DIR/cli-${variant}.tar" \
      --image-label="org.opencontainers.image.source=https://github.com/thegorangers/migraine" \
      --image-label="org.opencontainers.image.revision=${COMMIT}" \
      --image-label="org.opencontainers.image.version=${VERSION}" \
      > "$OUT_DIR/${variant}-ref.txt")

  local digest_ref
  digest_ref=$(tr -d '[:space:]' < "$OUT_DIR/${variant}-ref.txt")
  [[ "$digest_ref" =~ @sha256:[0-9a-f]{64}$ ]] || {
    echo "FAIL: ko did not return a digest-pinned image reference for ${variant}: ${digest_ref}" >&2
    exit 1
  }
  local sbom_file
  sbom_file=$(find "$sbom_dir" -name '*.spdx.json' | head -n1)
  [[ -n "$sbom_file" ]] || { echo "FAIL: ko did not emit an SPDX SBOM for ${variant}" >&2; exit 1; }
  cp "$sbom_file" "$CAND/sbom-${variant}.spdx.json"

  jq -n --arg d "${digest_ref##*@sha256:}" --arg n "$IMAGE_REPO" --arg c "$COMMIT" --arg v "$VERSION" '{
    _type: "https://in-toto.io/Statement/v0.1",
    predicateType: "https://slsa.dev/provenance/v1",
    subject: [{name: $n, digest: {sha256: $d}}],
    predicate: {buildDefinition: {externalParameters: {commit: $c, version: $v}}}
  }' > "$CAND/provenance-${variant}.json"
  printf '%s' "$digest_ref"
}

build_alpine_image() {
  if ! docker buildx inspect "$BUILDX_BUILDER" >/dev/null 2>&1; then
    docker buildx create --name "$BUILDX_BUILDER" --driver docker-container >/dev/null
  fi

  # Single-arch docker-save tarball: readable by both Trivy --input and
  # `docker load` for local/Kind smoke runs. Never pushed to a registry.
  docker buildx build \
    --builder "$BUILDX_BUILDER" \
    --file "$OUT_DIR/src/Dockerfile.alpine" \
    --platform=linux/amd64 \
    --build-arg "ALPINE_IMAGE=${ALPINE_BASE}" \
    --build-arg "VERSION=${VERSION}" \
    --build-arg "GIT_COMMIT=${COMMIT:0:7}" \
    --build-arg "GIT_REVISION=${COMMIT}" \
    --build-arg "BUILD_DATE=${COMMIT_DATE}" \
    --metadata-file "$OUT_DIR/alpine-metadata.json" \
    --output "type=docker,dest=${OUT_DIR}/cli-alpine.tar" \
    "$OUT_DIR/src" >/dev/null

  local manifest_digest
  manifest_digest=$(jq -r '.["containerimage.digest"] // ""' "$OUT_DIR/alpine-metadata.json")
  # The docker exporter records the real OCI image manifest digest; the
  # loaded daemon image ID is the underlying image config digest.
  [[ "$manifest_digest" =~ ^sha256:[0-9a-f]{64}$ ]] || {
    echo "FAIL: buildx did not record a real Alpine manifest digest" >&2
    exit 1
  }

  # Load locally (no push) and assert the runtime contract: exact candidate
  # binary version/commit and a non-root user.
  local load_out loaded_id version_out image_user
  load_out=$(docker load -i "$OUT_DIR/cli-alpine.tar")
  loaded_id=$(sed -n -e 's/^Loaded image ID: //p' -e 's/^Loaded image: //p' <<<"$load_out" | head -n1)
  [[ -n "$loaded_id" ]] || {
    echo "FAIL: could not load the Dockerfile-built Alpine tarball into Docker" >&2
    exit 1
  }
  version_out=$(docker run --rm "$loaded_id" version 2>&1) || {
    echo "FAIL: Dockerfile-built Alpine image failed to run 'version': ${version_out}" >&2
    exit 1
  }
  [[ "$version_out" == *"Migraine ${VERSION} (git: ${COMMIT:0:7})"* ]] || {
    echo "FAIL: Alpine image binary mismatch: ${version_out}" >&2
    exit 1
  }
  image_user=$(docker image inspect "$loaded_id" --format '{{.Config.User}}')
  [[ "$image_user" == "65532:65532" ]] || {
    echo "FAIL: Alpine image must run as non-root 65532:65532, got '${image_user}'" >&2
    exit 1
  }
  # Remove the temporary daemon copy so repeated dry-runs do not accumulate
  # images; the tarball remains in the candidate bundle for Trivy/Kind.
  docker image rm "$loaded_id" >/dev/null 2>&1 || true

  "$SYFT_BIN" scan "docker-archive:${OUT_DIR}/cli-alpine.tar" \
    --output "spdx-json=${CAND}/sbom-alpine.spdx.json"
  jq -e '.spdxVersion | startswith("SPDX-")' "$CAND/sbom-alpine.spdx.json" >/dev/null || {
    echo "FAIL: syft did not emit a valid SPDX SBOM for the Alpine image" >&2
    exit 1
  }

  local dockerfile_sha
  dockerfile_sha=$(sha256sum "$OUT_DIR/src/Dockerfile.alpine" | cut -d' ' -f1)
  jq -n --arg d "${manifest_digest#sha256:}" --arg n "$IMAGE_REPO" --arg c "$COMMIT" \
    --arg v "$VERSION" --arg df "$dockerfile_sha" '{
    _type: "https://in-toto.io/Statement/v0.1",
    predicateType: "https://slsa.dev/provenance/v1",
    subject: [{name: $n, digest: {sha256: $d}}],
    predicate: {buildDefinition: {externalParameters: {commit: $c, version: $v, dockerfile: "Dockerfile.alpine", dockerfileSha256: $df}}}
  }' > "$CAND/provenance-alpine.json"
  printf '%s@sha256:%s' "$IMAGE_REPO" "${manifest_digest#sha256:}"
}

CG_REF=$(build_cli_image chainguard "$CHAINGUARD_BASE" "")
ALPINE_REF=$(build_alpine_image)

# Move the image tarballs into the candidate set so their checksums are signed.
mv "$OUT_DIR/cli-chainguard.tar" "$OUT_DIR/cli-alpine.tar" "$CAND/"
ARCHIVES_JSON=$(cd "$CAND" && find . -maxdepth 1 -type f ! -name 'checksums.txt' ! -name 'candidate.json' -printf '%P\n' | sort | jq -R . | jq -s .)
(cd "$CAND" && sha256sum $(jq -r '.[]' <<<"$ARCHIVES_JSON") > checksums.txt)

COSIGN_PASSWORD="$COSIGN_PASSWORD" "$COSIGN_BIN" generate-key-pair --output-key-prefix "$CAND/dryrun" >/dev/null 2>&1
for f in checksums.txt sbom-chainguard.spdx.json provenance-chainguard.json sbom-alpine.spdx.json provenance-alpine.json; do
  COSIGN_PASSWORD="$COSIGN_PASSWORD" "$COSIGN_BIN" sign-blob --yes \
    --tlog-upload=false --use-signing-config=false --new-bundle-format=false \
    --key "$CAND/dryrun.key" \
    --output-signature "$CAND/${f}.sig" "$CAND/$f" >/dev/null 2>&1
done

jq -n --arg c "$COMMIT" --arg t "$TAG" --arg v "$VERSION" --arg cg "$CG_REF" --arg al "$ALPINE_REF" \
  --argjson artifacts "$ARCHIVES_JSON" '{
  repository: "thegorangers/migraine",
  commit: $c,
  tag: $t,
  version: $v,
  prerelease: ($v | contains("-")),
  checksums: "checksums.txt",
  artifacts: $artifacts,
  images: [
    {ref: $cg, tags: ([$v] + (if ($v | contains("-")) then [] else ["latest"] end)), sbom: "sbom-chainguard.spdx.json", provenance: "provenance-chainguard.json"},
    {ref: $al, tags: ([$v + "-alpine"] + (if ($v | contains("-")) then [] else ["alpine"] end)), sbom: "sbom-alpine.spdx.json", provenance: "provenance-alpine.json"}
  ]
}' > "$CAND/candidate.json"

"$REPO_ROOT/scripts/verify-release-candidate.sh" \
  --dir "$CAND" --commit "$COMMIT" --tag "$TAG" --cosign-key "$CAND/dryrun.pub"
printf 'Dry-run candidate verified at %s (nothing published; single-arch linux/amd64 images — multi-arch index consumer verification pending Task 7)\n' "$CAND"
