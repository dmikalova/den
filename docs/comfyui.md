# ComfyUI

ComfyUI is the image diffusion runner on den. It runs node graphs (workflows)
of Stable Diffusion XL, FLUX and upscale models on the GPU. It has a web UI
and an HTTP API on the same port.

The `comfyui` quadlet runs it. The quadlet is
`mgmt/user/files/containers/systemd/comfyui.container`.

## The image

There is no official ComfyUI image. den uses `docker.io/yanwk/comfyui-boot`,
the `cu130-slim-v2` line. Each image of that line bundles one tagged ComfyUI
release. The entrypoint copies it into the container at each start, so the
image tag sets the ComfyUI version.

| Tag                       | ComfyUI | PyTorch       |
| ------------------------- | ------- | ------------- |
| `cu130-slim-v2-20261202`  | 0.47.1  | 2.13.0+cu130  |

To update ComfyUI, change the dated tag in the quadlet. Do not use the
"Update ComfyUI" button in the web UI. The next start discards that update.

## Storage

The quadlet follows the [storage areas](storage.md).

| Path in the container         | Path on den                       | Backup |
| ----------------------------- | --------------------------------- | ------ |
| `/root/ComfyUI/models`        | `/srv/cache/models/comfyui`       | no     |
| `/root/ComfyUI/custom_nodes`  | `/srv/cache/comfyui/custom_nodes` | no     |
| `/root/.local`                | `/srv/cache/comfyui/local`        | no     |
| `/root/ComfyUI/input`         | `/srv/cache/comfyui/input`        | no     |
| `/root/ComfyUI/output`        | `/srv/cache/comfyui/output`       | no     |
| `/root/ComfyUI/user`          | `/srv/appdata/comfyui/user`       | yes    |

`/root/.local` holds the Python packages that custom nodes install. After an
image update with a new Python version, empty this folder and install the
nodes again.

The outputs have no backup. Copy a result that you want to keep off den.

## The models

The models are not in the image. Download them on den into
`/srv/cache/models/comfyui`. ComfyUI reads the folder at each prompt, so a
new file needs no restart.

| File                                                 | Size    | Source                                                                    |
| ---------------------------------------------------- | ------- | ------------------------------------------------------------------------- |
| `checkpoints/sd_xl_base_1.0.safetensors`             | 6.9 GB  | `stabilityai/stable-diffusion-xl-base-1.0`                                |
| `vae/sdxl_vae_fp16_fix.safetensors`                  | 335 MB  | `madebyollin/sdxl-vae-fp16-fix`, `sdxl_vae.safetensors`                   |
| `controlnet/controlnet_tile_sdxl_xinsir.safetensors` | 2.5 GB  | `xinsir/controlnet-tile-sdxl-1.0`, `diffusion_pytorch_model.safetensors`  |
| `checkpoints/flux1-schnell-fp8.safetensors`          | 17.2 GB | `Comfy-Org/flux1-schnell`                                                 |
| `upscale_models/RealESRGAN_x4plus.pth`               | 67 MB   | `xinntao/Real-ESRGAN` release `v0.1.0`                                    |

The sources are Hugging Face repositories, except Real-ESRGAN, which is a
GitHub release. None of them needs a token.

The FLUX.1 schnell file is the Comfy-Org fp8 checkpoint. It has the model,
both text encoders and the VAE in one file, so `CheckpointLoaderSimple` loads
it. The `black-forest-labs/FLUX.1-schnell` repository needs a Hugging Face
login, so den does not use it.

To add a model, download it on den. Use the `resolve` URL of the file:

```bash
curl -fL -o /srv/cache/models/comfyui/checkpoints/<name>.safetensors \
  https://huggingface.co/<repo>/resolve/main/<file>
```

One connection to the Hugging Face CDN gets about 4 MB/s. For a large file,
download byte ranges in parallel and join them.

## Use it from the Mac

ComfyUI listens on `127.0.0.1:8188` on den only. It has no authentication,
and its manager installs code. Thus Caddy does not serve it. Use an ssh
tunnel.

1. Open the tunnel:

   ```bash
   ssh -N -L 8188:127.0.0.1:8188 den.mklv.tech
   ```

2. Open `http://127.0.0.1:8188` in a browser for the web UI.
3. Send API calls to `http://127.0.0.1:8188`.

The API calls that a script needs:

| Call                                    | Does                                               |
| --------------------------------------- | -------------------------------------------------- |
| `GET /system_stats`                     | shows the versions, the GPU and the free VRAM      |
| `POST /upload/image`                    | uploads an image into `input` (form field `image`) |
| `POST /prompt`                          | queues a workflow in API format                    |
| `GET /history/<prompt_id>`              | shows the status and the output files of a prompt  |
| `GET /view?filename=<name>&type=output` | downloads an output file                           |
| `POST /free`                            | moves the models out of VRAM                       |

The body of `POST /prompt` is `{"prompt": <workflow>}`. The body of
`POST /free` is `{"unload_models": true, "free_memory": true}`.

To get a workflow in API format, open it in the web UI and use
"Export (API)".

## VRAM and ollama

ComfyUI and [ollama](../mgmt/user/files/containers/systemd/ollama.container)
share the 20 GiB card. ollama keeps its model in VRAM for 30 minutes after
the last request. qwen3:14b with its 32k context uses 11.4 GiB.

ComfyUI starts with `--disable-smart-memory`. After each prompt it moves its
models from VRAM to RAM. While it is idle, it holds only its CUDA context,
about 270 MiB. ComfyUI 0.47 also has DynamicVRAM: it reads the free VRAM
from NVML, so it sees what ollama uses, and it streams the weights that do
not fit.

Measured on 2026-12-07, one 1024x1024 img2img prompt:

| Workflow                   | Alone           | Beside qwen3:14b (total) |
| -------------------------- | --------------- | ------------------------ |
| SDXL + ControlNet Tile, 25 | 7.9 GiB, 21 s   | 19.3 GiB, 19 s           |
| FLUX.1 schnell fp8, 4      | 11.9 GiB, 11 s  | 19.4 GiB, 11 s           |

The number after the workflow is the step count. Both fit beside a loaded
ollama model, at the same speed, because ComfyUI fills the free VRAM and
streams the rest. A larger image or a second model can still run out of
memory. If a prompt fails with an out of memory error, unload the ollama
model and queue the prompt again:

```bash
curl -s http://127.0.0.1:11434/api/generate \
  -d '{"model": "qwen3:14b", "keep_alive": 0}'
```

## Operate it

Run these on den.

- Show the status: `systemctl --user status comfyui`
- Restart it: `systemctl --user restart comfyui`
- Show the logs: `journalctl --user -u comfyui -f`
- Show the GPU use: `nvidia-smi`

mgmt starts the quadlet with its own exec, `comfyui-v1`. A bump of that
sentinel restarts ComfyUI alone. A bump of the `quadlets` sentinel restarts
every quadlet, the deck crawler too.
