FROM alpine:3.24.4@sha256:f59abe656b692d901e184be3445e084786602108599d2a51d229c0f5a48c71bf
ARG TARGETPLATFORM
COPY $TARGETPLATFORM/metacontroller /usr/bin/metacontroller
# The base image contains OpenSSL libraries with CVE-2026-124709. Install the fixed versions.
# Remove the libcrypto3 and libssl3 constraints when the base image contains the fix.
# The base image contains BusyBox packages with CVE-2026-140044. Install the fixed versions.
# Remove the busybox, busybox-binsh and ssl_client constraints when the base image contains the fix.
RUN apk add --no-cache ca-certificates 'libcrypto3>=3.5.9-r2' 'libssl3>=3.5.9-r2' \
    'busybox>=1.37.0-r32' 'busybox-binsh>=1.37.0-r32' 'ssl_client>=1.37.0-r32'

# Run container as nonroot, use the same uid and naming convention as distroless images
# See https://github.com/GoogleContainerTools/distroless/blob/0d757ece34cdc83a2148cea6c697e262c333cb84/base/base.bzl#L8
RUN addgroup -g 65532 -S nonroot && adduser -D -u 65532 -g nonroot -S nonroot -G nonroot
USER nonroot:nonroot

CMD ["/usr/bin/metacontroller"]
