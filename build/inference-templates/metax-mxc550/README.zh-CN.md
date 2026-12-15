# MetaX MXC550 Qwen 目录包

本可选包为已有模型标识 `qwen/qwen3-0.6b` 增加一个单卡文本推理档位，不替换上游内置镜像矩阵，也不替换其他厂商的档位。见 [English](README.md)。

## 导入

1. 构建目录归档：`python3 build/inference-templates/metax-mxc550/build.py --output /tmp/metax-mxc550-qwen.tgz`。
2. 让被选中的 Docker 节点能拿到被固定的镜像。spec 直接固定其 manifest digest，因此不需要导入镜像目录。厂商仓库不提供匿名拉取（2026-12-15 请求 manifest 返回 HTTP 401）：拉取前需用厂商账号执行 `docker login cr.metax-tech.com`，或使用配置了凭据的站点镜像。
3. 在**推理模板 → 导入**上传 `metax-mxc550-qwen.tgz`。该档位是名为 `bf16-vllm-metax-mxc550` 的用户档位，已有档位保留。
4. 在 Qwen3-0.6B 下选择该档位，使用 Linux amd64、Docker 和一张整卡 MXC550。

镜像是厂商公开发布的构建，按 manifest digest 固定：
`sha256:326a0ba09611a39b4f342e54fc6dd3f4a8340038ca250ef89c3f12b4acbdadeb`
（config digest `sha256:02c5c0f75a150691b600967bcffae26cc19cbf481cc0e226611b23898e7436b5`）。
spec 使用直接入口 `/opt/conda/bin/vllm serve`；`image-lock.json` 记录镜像自身的解释器 `/opt/conda/bin/python`。

权重是官方原始 BF16 文件，revision 固定在模型文件里：Hugging Face `Qwen/Qwen3-0.6B` 的
`c1899de289a04d12100db370d81485cdf75e47ca` 与 ModelScope `Qwen/Qwen3-0.6B` 的
`d033240f3f8fbdda767f6c43ba6d856b6871eaa6`，两者都与实际部署的快照逐文件核对过（1 519 209 873 字节）。

档位不声明任何选卡环境变量：容器拿到哪张卡由 agent 的授予决定，它自己写
`MACA_VISIBLE_DEVICES` 与 `CUDA_VISIBLE_DEVICES`。档位也不声明引擎参数，沿用平台默认值；
下面的运行用的就是默认值，另有一次带 `--enforce-eager` 的运行也能启动。

## 验证边界

`internal/server/inferencecatalog/seed/metax_catalog_test.go` 校验包归档、被固定的镜像与入口、
卡名谓词在上报名与带厂牌名上的一致结论、被固定的权重 revision、单节点单卡 resolver，以及平台据此组装出的启动命令。

2026-12-12 在一台八卡 MXC550 主机（mx-smi/KMD 3.100.0、宿主 MACA 3.8.5.14、Linux amd64、Docker）上，
用该档位的镜像在单卡上跑通：vLLM 0.30.0（Maca FLASH_ATTN 后端）经 GPUWorks 网关回答了一次真实的
`/v1/chat/completions`，停止部署后没有残留容器、进程或设备占用。只验证了单卡；多卡、PD、dGPU 与性能调参不在范围，
resolver 拒绝任何其他卡数或跨节点部署。

被固定 digest 的厂商镜像不是 `gpuworks/gpuworks-runner` 发布版。`build/runner-images/maca/` 里有它的构建配方；
在它发布之前，本包是可复现的路径。
