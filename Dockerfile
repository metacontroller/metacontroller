FROM alpine:3.25.0@sha256:69447917796609cfd4bc55d0e4989e311549510ca3c5ee4eb768e25dce5f78bc
ARG TARGETPLATFORM
COPY $TARGETPLATFORM/metacontroller /usr/bin/metacontroller
# The base image contains OpenSSL libraries with CVE-2026-124709. Install the fixed versions.
# Remove the libcrypto3 and libssl3 constraints when the base image contains the fix.
RUN apk add --no-cache ca-certificates 'libcrypto3>=3.5.9-r2' 'libssl3>=3.5.9-r2'

# Run container as nonroot, use the same uid and naming convention as distroless images
# See https://github.com/GoogleContainerTools/distroless/blob/0d757ece34cdc83a2148cea6c697e262c333cb84/base/base.bzl#L8
RUN addgroup -g 65532 -S nonroot && adduser -D -u 65532 -g nonroot -S nonroot -G nonroot
USER nonroot:nonroot

CMD ["/usr/bin/metacontroller"]
