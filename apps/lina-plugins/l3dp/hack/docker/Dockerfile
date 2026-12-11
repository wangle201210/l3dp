# The geometry SDK requires glibc; keep it separate from the CGO-free host.
FROM golang:1.26-bookworm AS geometry

RUN apt-get update \
    && apt-get install -y --no-install-recommends \
        ca-certificates cmake curl g++ git make unzip \
        libgl1 libglu1-mesa libxcursor1 libxinerama1 libxft2 libxi6 libxrender1 libgomp1 \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /sdk
RUN git init \
    && git remote add origin https://github.com/wangle201210/volume3D.git \
    && git fetch --depth=1 origin 11a0b84db49d19fc4671e2aef2b2e12e3b414aa2 \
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

COPY apps/lina-plugins/l3dp/geometry /build/geometry
RUN --mount=type=cache,target=/root/.cache/go-build \
    GOWORK=off go run /build/geometry/build/main.go \
        -sdk-dir /sdk -worker-dir /build/geometry/worker \
        -output /out/geometry/l3dp-geometry

FROM debian:bookworm-slim
RUN apt-get update \
    && apt-get install -y --no-install-recommends \
        ca-certificates tzdata libstdc++6 libgomp1 libgl1 libglu1-mesa \
        libxcursor1 libxinerama1 libxft2 libxi6 libxrender1 \
    && rm -rf /var/lib/apt/lists/*

ENV TZ=Asia/Shanghai
WORKDIR /app
COPY temp/image/linux/amd64/lina /app/lina
COPY temp/image/config.runtime.yaml /app/config.yaml
COPY --from=geometry /out/geometry /opt/l3dp/geometry
RUN /app/lina --help >/dev/null && /opt/l3dp/geometry/l3dp-geometry --help
EXPOSE 9120
ENTRYPOINT ["/app/lina"]
