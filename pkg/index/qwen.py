"""Offline description of the first frame of standalone images."""
import contextlib
import json
import os
from pathlib import Path
import sys

prompt = ("사진 검색용 설명을 한국어로 두 문장 이내로 작성하세요. "
          "눈에 보이는 장소와 사물, 특징을 구체적으로 쓰고 추측하지 마세요. 설명만 출력하세요.")


def load(root):
    import torch
    from transformers import AutoProcessor, BitsAndBytesConfig, AutoModelForImageTextToText
    if not torch.cuda.is_available() or not torch.cuda.is_bf16_supported(including_emulation=False):
        raise RuntimeError("CUDA with native BF16 required")
    if not root.is_dir():
        raise FileNotFoundError()
    processor = AutoProcessor.from_pretrained(root, local_files_only=True, trust_remote_code=False)
    model = AutoModelForImageTextToText.from_pretrained(
        root, local_files_only=True, use_safetensors=True, device_map={"": 0},
        dtype=torch.bfloat16, quantization_config=BitsAndBytesConfig(
            load_in_4bit=True, bnb_4bit_compute_dtype=torch.bfloat16, bnb_4bit_quant_type="nf4"))
    return processor, model.eval()


def conversation(path):
    from PIL import Image, ImageOps
    with Image.open(path) as src:
        src.thumbnail((1024, 1024))
        image = ImageOps.exif_transpose(src).convert("RGB")
    content = [{"type": "image", "image": image}, {"type": "text", "text": prompt}]
    return [{"role": "user", "content": content}]


def describe(processor, model, chats):
    import torch
    processor.tokenizer.padding_side = "left"
    inputs = processor.apply_chat_template(
        chats, tokenize=True, add_generation_prompt=True, padding=True,
        return_dict=True, return_tensors="pt").to("cuda")
    with torch.inference_mode():
        generated = model.generate(**inputs, max_new_tokens=110, do_sample=False)
    texts = processor.batch_decode(generated[:, inputs.input_ids.shape[1]:], skip_special_tokens=True)
    return [" ".join(text.split()) for text in texts]


def serve(root, n):
    output = sys.stdout
    def emit(**reply):
        print(json.dumps(reply), file=output, flush=True)
    with contextlib.redirect_stdout(sys.stderr):
        try:
            import torch
            free, total = torch.cuda.mem_get_info(0)
            # Reserve 7 GiB for weights and runtime, then 1 GiB per image.
            maximum = min(8, max(0, (min(free, total * 85 // 100) >> 30) - 7))
            if n > maximum:
                emit(error=f"KOMDIT_IMAGE_PARALLEL={n} exceeds GPU estimate {maximum}")
                return
            processor, model = load(root)
        except Exception as exc:
            emit(error="model unavailable: " + type(exc).__name__)
            return
        emit(done=True)
        for line in sys.stdin:
            paths = json.loads(line)
            chats, indexes, replies = [], [], [{} for _ in paths]
            for i, path in enumerate(paths):
                try:
                    chats.append(conversation(path))
                    indexes.append(i)
                except Exception as exc:
                    replies[i] = {"error": type(exc).__name__}
            if chats:
                try:
                    for i, text in zip(indexes, describe(processor, model, chats), strict=True):
                        replies[i] = {"page": text} if text else {"error": "empty description"}
                except Exception as exc:
                    for i in indexes:
                        replies[i] = {"error": type(exc).__name__}
            for reply in replies:
                emit(**reply)
                if "page" in reply:
                    emit(done=True)


if __name__ == "__main__":
    serve(Path(sys.argv[1]), int(sys.argv[2]))
