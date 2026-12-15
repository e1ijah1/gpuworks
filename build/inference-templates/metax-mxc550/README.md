# MetaX MXC550 Qwen catalog package

This optional package adds one single-card text inference profile to the existing
model identity `qwen/qwen3-0.6b`. It does not replace the upstream built-in image
matrix or any other vendor's profile. See [中文说明](README.zh-CN.md).

## Import

1. Build the catalog archive: `python3 build/inference-templates/metax-mxc550/build.py --output /tmp/metax-mxc550-qwen.tgz`.
2. Make the pinned image available to the selected Docker nodes. The spec pins its
   manifest digest directly, so no image catalog import is needed. The vendor registry
   does not serve anonymous pulls (a manifest request returned HTTP 401 on 2026-12-15):
   run `docker login cr.metax-tech.com` with a vendor account, or use a site mirror
   configured with credentials, before pulling.
3. In **Inference templates → Import**, upload `metax-mxc550-qwen.tgz`. The profile
   is a user profile named `bf16-vllm-metax-mxc550`; existing profiles are retained.
4. Select the profile under Qwen3-0.6B. Use Linux amd64, Docker and one whole
   MXC550 card.

The image is the vendor's published build, pinned by manifest digest
`sha256:326a0ba09611a39b4f342e54fc6dd3f4a8340038ca250ef89c3f12b4acbdadeb`
(config digest `sha256:02c5c0f75a150691b600967bcffae26cc19cbf481cc0e226611b23898e7436b5`).
The spec uses the direct entrypoint `/opt/conda/bin/vllm serve`; `image-lock.json`
records the image's own interpreter `/opt/conda/bin/python`.

Weights are the official original BF16 files. The revisions are pinned in the model
file: Hugging Face `Qwen/Qwen3-0.6B` at `c1899de289a04d12100db370d81485cdf75e47ca`
and ModelScope `Qwen/Qwen3-0.6B` at `d033240f3f8fbdda767f6c43ba6d856b6871eaa6`; both
were checked file by file against the deployed snapshot (1 519 209 873 bytes).

The profile states no card selection environment: which card a container gets is the
agent's grant, which writes `MACA_VISIBLE_DEVICES` and `CUDA_VISIBLE_DEVICES` itself.
It states no engine flags either, so the platform's own defaults apply; the runs
below used those defaults, and one run with `--enforce-eager` also started.

## Validation boundary

`internal/server/inferencecatalog/seed/metax_catalog_test.go` validates the package
archive, the locked image and entrypoint, the card predicate on both the reported
and the branded card name, the pinned weight revisions, the single-node single-card resolver
and the launch the platform assembles from it.

On 2026-12-12 an eight-card MXC550 host (mx-smi/KMD 3.100.0, host MACA 3.8.5.14,
Linux amd64, Docker) ran the profile's image on one card: vLLM 0.30.0 on the Maca
FLASH_ATTN backend answered a real `/v1/chat/completions` through the GPUWorks
gateway, and stopping the deployment left no container, process or device use.
Only one card was verified; multi-card, PD, dGPU and performance tuning are out of
scope, and the resolver refuses any other card count or a multi-node deployment.

The digest-pinned vendor image is not a `gpuworks/gpuworks-runner` release.
`build/runner-images/maca/` holds the recipe for one; until it is published, this
package is the reproducible path.
