# Linux amd64 delivery: compile the source plugin and its native SDK into one host.
FROM node:22.22.0-bookworm-slim AS node
FROM golang:1.26-bookworm AS build

RUN apt-get update \
    && apt-get install -y --no-install-recommends \
        ca-certificates cmake curl g++ git make unzip \
        libgl1 libglu1-mesa libxcursor1 libxinerama1 libxft2 libxi6 libxrender1 libgomp1 \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /sdk
RUN git init \
    && git remote add origin https://github.com/wangle201210/volume3D.git \
    && git fetch --depth=1 origin 0badf4a6c341b968c66ba89743a1a05b0c797613 \
    && git checkout --detach FETCH_HEAD

# Use the official Linux SDK distribution and verify its published checksum.
RUN curl -fsSL --retry 3 --connect-timeout 20 --max-time 180 \
        https://files.pythonhosted.org/packages/ab/d4/336becb1488ac4fbab205043987128839c8c62d54e2036b7e887bd009040/gmsh-4.15.2-py2.py3-none-manylinux_2_24_x86_64.whl \
        -o /tmp/gmsh.whl \
    && echo '4076a948ce22625330d1413d4982e22b5c69fc2f0f7951f5df64c778cf54108c  /tmp/gmsh.whl' | sha256sum -c - \
    && mkdir -p vendor-sdk/include vendor-sdk/lib \
    && unzip -j /tmp/gmsh.whl 'gmsh-4.15.2.data/data/include/gmshc.h' -d vendor-sdk/include \
    && unzip -j /tmp/gmsh.whl 'gmsh-4.15.2.data/data/lib/libgmsh.so.4.15' -d vendor-sdk/lib \
    && ln -s libgmsh.so.4.15 vendor-sdk/lib/libgmsh.so \
    && rm /tmp/gmsh.whl

RUN curl -fsSL --retry 3 --connect-timeout 20 --max-time 180 \
        https://codeload.github.com/elalish/manifold/tar.gz/refs/tags/v3.3.2 \
        -o /tmp/manifold.tar.gz \
    && echo '92a37034c407156f71446f9ca03bd4487adeb1b8246a03d1c047b859b1b9d211  /tmp/manifold.tar.gz' | sha256sum -c - \
    && mkdir /tmp/manifold-source \
    && tar -xzf /tmp/manifold.tar.gz -C /tmp/manifold-source --strip-components=1 \
    && cmake -S /tmp/manifold-source -B vendor-manifold/build \
        -DCMAKE_BUILD_TYPE=Release -DBUILD_SHARED_LIBS=OFF \
        -DMANIFOLD_CROSS_SECTION=OFF -DMANIFOLD_TEST=OFF -DMANIFOLD_PYBIND=OFF \
        -DMANIFOLD_PAR=OFF -DMANIFOLD_CBIND=OFF -DMANIFOLD_STRICT=OFF \
    && cmake --build vendor-manifold/build --parallel 4 \
    && cp -R /tmp/manifold-source/include vendor-manifold/ \
    && rm -rf /tmp/manifold-source /tmp/manifold.tar.gz

# Reuse the official build entrypoint for frontend assets, plugins and the host.
COPY --from=node /usr/local/bin/ /usr/local/bin/
COPY --from=node /usr/local/lib/node_modules/ /usr/local/lib/node_modules/
RUN npm install --global pnpm@10.30.3
ENV GOFLAGS="-trimpath -ldflags=-s"
WORKDIR /workspace
COPY Makefile go.work go.work.sum ./
COPY hack ./hack
COPY apps ./apps
COPY .github/image/config.yaml .github/image/config.yaml
# Native libraries stay in this verified SDK checkout rather than the Go module cache.
RUN cd apps/lina-plugins/l3dp \
    && GOWORK=off go mod edit -replace=github.com/wangle201210/volume3D=/sdk
# Source-plugin pages are compiled with the host before plugin build hooks run.
RUN pnpm --dir apps/lina-vben install --frozen-lockfile \
    && pnpm --dir apps/lina-plugins/l3dp/frontend install --frozen-lockfile --ignore-scripts
RUN --mount=type=cache,target=/root/.cache/go-build \
    --mount=type=cache,target=/go/pkg/mod \
    make build config=.github/image/config.yaml platforms=linux/amd64 plugins=1

FROM debian:bookworm-slim
RUN apt-get update \
    && apt-get install -y --no-install-recommends \
        ca-certificates tzdata libstdc++6 libgomp1 libgl1 libglu1-mesa \
        libxcursor1 libxinerama1 libxft2 libxi6 libxrender1 \
    && rm -rf /var/lib/apt/lists/*

ENV TZ=Asia/Shanghai
WORKDIR /app
COPY --from=build /workspace/temp/output/lina /app/lina
COPY temp/image/config.runtime.yaml /app/config.yaml
COPY --from=build /sdk/vendor-sdk/lib/libgmsh.so.4.15 /usr/local/lib/libgmsh.so.4.15
COPY --from=build /sdk/LICENSE /opt/l3dp/licenses/volume3D-LICENSE
COPY --from=build /sdk/NOTICE /opt/l3dp/licenses/volume3D-NOTICE
COPY --from=build /sdk/THIRD_PARTY_NOTICES.md /opt/l3dp/licenses/volume3D-THIRD_PARTY_NOTICES.md
COPY --from=build /sdk/licenses/ /opt/l3dp/licenses/
COPY apps/lina-plugins/l3dp/hack/docker/licenses/ /opt/l3dp/licenses/
RUN ldconfig && /app/lina --help >/dev/null
EXPOSE 9120
ENTRYPOINT ["/app/lina"]
