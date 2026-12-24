# MDMan (엠디맨)

![버전](https://img.shields.io/badge/version-v0.2.1-blue) [![라이선스](https://img.shields.io/badge/license-MIT-green)](LICENSE)

**[Windows x64 다운로드 · MDMan v0.2.1 (ZIP)](https://github.com/park-jun-woo/mdman/releases/download/v0.2.1/mdman-v0.2.1-windows-amd64.zip)**

**원본 문서는 제자리에 두고, 검색용 마크다운 사본만 한 폴더에 모으는 Windows용 명령줄 도구입니다.**

> “정부지원 신청 양식 뭐였는데… 그거 좀 찾아줘.”

파일명이 `첨부-0194.hwp`라면 이름만 보고 찾기 어렵습니다. MDMan은 한글·워드·엑셀·PDF 등이 섞인 하위 폴더를 읽고, 검색할 수 있는 본문을 `docs`에 모읍니다. 사본마다 원본 파일명과 경로가 있어 본문에서 단서를 찾은 뒤 원래 양식을 열어 볼 수 있습니다.

```text
회사 자료/
├── 공고/첨부-0194.hwp
├── 영업/견적서.xlsx
├── docs/                    ← 이 폴더에서 검색
│   ├── 000001.md
│   ├── 000002.md
│   └── README.md            ← 변환하지 못한 문서가 생기면 적는 이슈 보고
└── .mdman/                  ← 동기화 기록과 변환 캐시
```

MDMan이 맡는 일은 **변환과 변경 추적**입니다. 검색은 PowerShell이나 [ripgrep](https://github.com/BurntSushi/ripgrep)으로 할 수 있습니다. Claude Desktop이나 코덱스에 폴더를 열어 질문해도 됩니다. 기본 문서 변환은 로컬에서 실행되며 외부 AI 서비스나 API 키가 필요하지 않습니다.

**변경 사항을 자동으로 반영하려면** 첫 동기화 후 작업 폴더에서 `mdman watch`를 실행해 두세요. 원본의 추가·수정·이동·삭제를 주기적으로 확인해 검색용 사본을 갱신합니다. 동기화가 끝나면 30초 뒤에 다시 확인합니다.

## 그래픽카드가 필요한가요?

| 작업 | 권장 환경 |
|---|---|
| HWP·Word·Excel·텍스트가 있는 PDF 변환 | GPU 불필요 |
| 스캔 PDF·이미지에서 글자 읽기 | PaddleOCR-VL-1.5, NVIDIA VRAM 8GB 이상 권장 |
| 사진에 한국어 설명 추가 | Qwen3-VL-8B 4비트, NVIDIA VRAM 12GB 이상 권장 |

OCR과 이미지 설명은 선택 기능이며 기본값은 꺼짐입니다. [한국어 스캔 문서 비교 실험](https://www.parkjunwoo.com/ko/paddleocr-korean-pdf/)을 바탕으로 OCR에는 PaddleOCR-VL-1.5를 권장합니다. 두 기능 모두 모델을 별도로 설치해 로컬에서 실행합니다.

VRAM 수치는 장비 선택을 위한 권장치입니다. 최소 사양은 실측으로 확정하지 않았습니다. OCR에는 CUDA와 BF16을 기본 지원하는 GPU가 필요합니다. 메모리가 부족하면 `mdman sync --serial`로 한 장씩 처리하세요.

## 명령을 처음 쓰거나 업데이트했다면

| 하려는 일 | 사용할 명령 |
|---|---|
| 현재 버전의 사용법 보기 | `mdman --help`, `mdman help sync`, `mdman help source` |
| 원본은 그대로 두고 별도 폴더에서 시작 | 빈 작업 폴더에서 `mdman init --source 'D:\자료'` 후 `mdman sync` |
| 기존 색인 이어서 처리 | 기존 `.mdman` 또는 `.komdit` 폴더가 있는 작업 위치에서 이전 설정으로 `mdman sync` |
| 확장자·파일·폴더 제외 | 작업 폴더의 [`.kmdignore`](#검색에서-파일-제외하기)에 패턴을 적고 `mdman sync` 실행 |
| 원본 추가·제외 | `mdman source list`로 확인 후 `mdman source add 'D:\계약'` 또는 `mdman source remove 'D:\계약'` |
| 문서 변경 감시 | `mdman watch` 실행, 종료는 Ctrl+C |
| 원본이 삭제된 사본 정리 | `mdman prune`으로 미리보기 후 `mdman prune --apply`로 삭제 |
| Windows 로그인 시 자동 감시 선택 | `mdman watch --install`로 등록, `--status`로 확인, `--uninstall`로 해제 |
| 누락 원인 확인 | `mdman status`와 동기화 중 표시된 `WARN` 확인 |

기존 사용자는 실행 중인 `watch`를 종료한 뒤 실행 파일을 교체하세요. 새 PowerShell 창에서는 가상환경을 다시 활성화하고 필요한 OCR 환경변수를 설정하세요. 같은 색인에 `init`을 다시 실행할 필요는 없습니다.

### Komdit에서 MDMan으로 바꾸기

[MDMan v0.2.1 (Windows x64 ZIP)](https://github.com/park-jun-woo/mdman/releases/download/v0.2.1/mdman-v0.2.1-windows-amd64.zip)을 새로 내려받아 압축을 풀고 `mdman.exe`를 사용하세요. 기존 색인과 설정은 그대로 쓸 수 있습니다.

## 문서 1,000개를 검색해 보니

[문서 1,000개 검색 실험](https://www.parkjunwoo.com/ko/claude-codex-document-search-1000/)에서 가상 문서 999개와 실제 공개 HWP 양식 1개를 당시 이름인 Komdit v0.1.2로 변환했습니다. 원본 폴더와 마크다운 폴더에서 각각 새 대화를 열고 파일명 없이 위 질문을 했습니다.

| Windows 데스크톱 앱 | 원본 1,000개 | 마크다운 1,000개 |
|---|---:|---:|
| Claude Desktop · Fable 5.2 | 10분에 중지 | 19.9초 |
| ChatGPT Desktop · GPT-6.3 Astra | 37.9초 | 25.4초 |

마크다운에서는 두 앱 모두 정답인 사업계획서 양식을 찾았습니다. Claude는 원본에서도 정답 후보를 찾았지만 다른 문서와 대조하던 중 10분이 지나 실험을 중지했습니다. 네 조건을 한 번씩 측정했고 일부 실행 시간이 겹쳤습니다.

**표에는 최초 변환 시간 21.8초가 빠져 있습니다.** 코덱스로 처음 한 번만 검색할 때는 변환부터 답변까지 약 47.3초가 걸려 원본 검색이 더 빨랐습니다. 같은 자료를 다시 검색할 때는 기존 사본을 재사용할 수 있습니다.

### 실제 건물관리 자료에 적용한 결과

파일 3,701개에서 마크다운 3,370개를 만들었습니다. 유효한 텍스트가 없었던 파일은 330개, 변환 실패는 1개였습니다. **OCR 결과가 포함된 사본은 2,012개**였습니다. PDF 1,498개는 전체 페이지, 16개는 일부 페이지에 OCR을 사용했고 나머지 498개는 독립 이미지였습니다.

## Windows에서 시작하기

### 1. Windows 실행 파일 받기

[Windows x64 ZIP](https://github.com/park-jun-woo/mdman/releases/download/v0.2.1/mdman-v0.2.1-windows-amd64.zip)을 내려받아 압축을 풀고 그 폴더에서 PowerShell을 여세요. Go 설치나 소스 빌드 없이 시작할 수 있습니다.

```powershell
.\mdman.exe help
```

다른 폴더에서도 아래 예제처럼 `mdman`을 실행하려면 압축을 푼 폴더를 Windows의 `PATH`에 추가하고 새 PowerShell 창에서 확인하세요.

```powershell
Get-Command mdman
```

TXT 파일은 내장 변환기로 바로 시험할 수 있습니다. 실제 문서 폴더를 처음 동기화하기 전에 필요한 변환기도 준비하세요.

- **HWP·HWPX**를 읽으려면 [unhwp](https://github.com/iyulab/unhwp)의 `unhwp md` 명령이 필요합니다.
- **DOCX·XLSX·PPTX·PDF 등**은 [MarkItDown](https://github.com/microsoft/markitdown)을 우선 사용합니다. 설치하지 않으면 내장 go-fast로 시도합니다.

```powershell
Get-Command unhwp
Get-Command markitdown
```

### 선택 기능 ① 로컬 이미지 설명

문서 변환에는 두 모델 모두 필요하지 않습니다. OCR과 이미지 설명은 각각 켜거나 함께 쓸 수 있습니다. 모델을 자동으로 내려받지 않습니다. 이전 버전에서 `KOMDIT_PADDLE_MODEL`에 지정했던 경로는 이제 `MDMAN_OCR_MODEL`에 지정하세요.

글자가 없는 사진도 검색하려면 [Qwen3-VL-8B-Instruct](https://huggingface.co/Qwen/Qwen3-VL-8B-Instruct) 로컬 폴더를 준비하세요. CUDA용 PyTorch와 BF16 지원 GPU가 필요합니다.

```powershell
python -m pip install "transformers==5.5.4" accelerate bitsandbytes pillow
$env:MDMAN_IMAGE_MODEL = "C:\Models\Qwen3-VL-8B-Instruct"
$env:MDMAN_IMAGE_PARALLEL = "1"
mdman sync
```

- 모든 관리 폴더의 독립 이미지 첫 프레임을 최대 1024픽셀로 축소해 한국어로 묘사합니다. PDF·문서 안의 그림은 제외합니다. OCR 줄 수와 관계없이 처리하고, 인식한 글자 아래에 **이미지 설명 (AI 생성)**을 덧붙입니다. 설명은 검색 단서이며 원본으로 확인하세요.
- `MDMAN_IMAGE_PARALLEL`은 설명 전용 배치 크기입니다. 기본 1, 범위 1~8이며 OCR의 `--parallel` 및 `--serial`과 독립적입니다. GPU 여유량과 전체의 85% 중 작은 값에서 7GiB를 예약하고 사진당 1GiB로 상한을 추정합니다. 명시한 2 이상이 상한을 넘으면 오류가 납니다. 실제 메모리가 부족하면 값을 낮추세요.
- 설명 캐시는 원본 SHA-256과 모델 경로로 구분합니다. 모델을 바꿀 때는 새 폴더를 사용하세요. 두 기능을 켜면 설명 모델을 먼저 종료하고 OCR을 시작합니다. 설정한 모델을 불러올 수 없으면 WARN을 확인하세요.
- 두 권장 모델의 폴더명은 자유입니다. 로컬 safetensors, Transformers의 AutoProcessor 및 AutoModelForImageTextToText, 각 기능의 입력 형식과 채팅 템플릿에 맞아야 합니다. 설명은 NF4 4비트를 사용합니다. 다른 모델의 호환성은 보장하지 않습니다.

### 선택 기능 ② 스캔 PDF와 독립 이미지에는 PaddleOCR-VL-1.5 권장

[한국어 스캔 PDF 실험](https://www.parkjunwoo.com/ko/paddleocr-korean-pdf/)에 사용한 [PaddleOCR-VL-1.5](https://huggingface.co/PaddlePaddle/PaddleOCR-VL-1.5)를 로컬에서 실행할 수 있습니다. 기본 설치에서는 OCR이 꺼져 있습니다. 활성화하면 모든 관리 폴더에 적용됩니다.

1. Python 3.12 가상환경에서 [CUDA용 PyTorch](https://pytorch.org/get-started/locally/)를 설치합니다. CUDA와 BF16을 기본 지원하는 NVIDIA GPU가 필요합니다.
2. 공식 모델 저장소에서 가중치와 토크나이저, 설정 파일을 포함한 모델 폴더를 미리 받습니다. 실행 파일에 모델과 Python은 포함되지 않습니다.
3. 같은 PowerShell에서 다음을 실행합니다. 모델 경로를 실제 폴더로 바꾸세요.

```powershell
python -m pip install "markitdown[pdf]==0.1.10" "transformers==5.5.4" pillow pypdfium2 onnxruntime opencv-python-headless
$env:MDMAN_OCR_MODEL = "C:\Models\PaddleOCR-VL-1.5"
```

독립 이미지의 문서 선별 기능을 사용하려면 [PP-OCRv5_mobile_det 공식 파일](https://huggingface.co/PaddlePaddle/PP-OCRv5_mobile_det_onnx/blob/e6f4fa85f00e168c862bc462aebca69eef9b3d3d/inference.onnx)을 위 모델 폴더에 `PP-OCRv5_mobile_det.onnx`로 저장하세요. MDMan은 실행할 때 파일의 SHA-256을 확인합니다. 검출기를 사용할 수 없으면 `WARN`을 출력하고 새 독립 이미지 OCR을 건너뜁니다. PDF 처리는 계속합니다.

| PowerShell 설정 | 독립 이미지 처리 |
|---|---|
| `$env:MDMAN_OCR_MIN_LINES = "3"` | 기본값. 한두 줄은 제외하고 3줄부터 문서 형태를 검사합니다. |
| `$env:MDMAN_OCR_MIN_LINES = "4"` | 3줄까지 제외합니다. |
| `$env:MDMAN_OCR_MIN_LINES = "0"` | 선별을 끕니다. 검출기 없이 단색을 제외한 모든 이미지를 OCR합니다. |

0 이상의 정수를 지정하세요. 글줄 수를 바꾸면 해당 설정의 이미지 캐시를 사용합니다. PDF에는 영향을 주지 않습니다.

이미 설정한 색인에 OCR을 적용하려면 환경변수를 설정한 창에서 다음을 실행하세요.

```powershell
Set-Location 'C:\mdman\업무자료'
Get-Command python
Test-Path "$env:MDMAN_OCR_MODEL\model.safetensors"
Test-Path "$env:MDMAN_OCR_MODEL\PP-OCRv5_mobile_det.onnx"
mdman sync
mdman status
```

첫 번째 파일 확인이 `False`라면 모델 경로를 확인하세요. 두 번째 파일은 이미지 선별을 사용할 때 필요합니다. 이미 실행 중인 `watch`에는 변경한 설정이 적용되지 않으므로 다시 시작하세요.

**OCR 끄기** · `$env:MDMAN_OCR_MODEL = ""`로 설정합니다. 이전 이름인 `KOMDIT_OCR_MODEL`을 지정했다면 함께 비우세요. 이미지 설명도 끄면 다음 동기화부터 독립 이미지는 관리 대상에서 빠져 기존 이미지 사본이 `.mdman/inactive`로 이동할 수 있습니다. PDF는 일반 변환을 사용합니다.

- PDF는 쪽별로 MarkItDown을 먼저 실행합니다. 흰 화면을 제외하고 글자가 없는 쪽과 쪽 번호나 워터마크만 있는 이미지 쪽을 OCR합니다. 글자·숫자가 80자 이상인 혼합 문서나 줄바꿈이 바뀐 표는 누락·중복이 생길 수 있습니다.
- JPG/JPEG/JFIF, PNG, BMP, TIFF, WebP, GIF, AVIF 파일은 CPU에서 먼저 문서 형태를 검사합니다. 밝은 무채색 배경이 40%를 넘고 가로 글줄이 설정값 이상이며 글줄 영역이 전체의 1% 이상일 때만 GPU로 읽습니다. 글자 수 제한은 없습니다. 어두운 문서나 기울어진 사진, 짧은 메모는 누락될 수 있습니다. 독립 이미지 캐시는 유지합니다. 이전 PDF OCR 캐시와 쪽 기록은 그대로 두고 새 키로 다시 읽습니다. 지원 여부는 Pillow 코덱에 따릅니다. 사진 속 글자를 놓치거나 없는 글자를 생성할 수 있습니다. 문서 내부에 삽입된 이미지 추출은 지원하지 않습니다.
- OCR 설정 시 Python, CUDA, BF16, 필수 모듈이나 모델 파일을 사용할 수 없으면 동기화 시작 시 `WARN`을 표준 오류로 출력합니다. 기존 OCR 캐시는 재사용하고, 새 이미지의 OCR은 건너뛰며 PDF는 일반 변환을 시도합니다. CPU나 클라우드 OCR로 자동 전환하지 않습니다.
- 기본 자동 모드에서 모델 하나로 최대 4쪽을 묶어 처리합니다. PDF는 한 파일 안에서, 독립 이미지는 연속된 파일끼리 묶습니다. PyTorch 할당 한도는 GPU 메모리의 72%와 12GiB 중 작은 값입니다. 드라이버와 다른 프로세스의 메모리는 별도입니다. 메모리가 부족하면 묶음을 절반씩 나누고 한 장도 처리하기 어려울 때만 해상도를 낮춥니다. Windows에서는 최대 210만 픽셀로 시작합니다.
- PDF와 이미지 OCR에는 파일 처리 시간과 워커 응답 대기 시간 제한이 없습니다. 워커가 멈추면 Ctrl+C로 중단하고 종료를 확인한 뒤 다시 실행하세요.
- 성공한 PDF 쪽은 빈 쪽까지 `.mdman/pdf-pages.db`에 평문으로 저장합니다. 작업 중단 또는 오류 후 같은 색인에서 `mdman sync`를 다시 실행하면 원본 해시와 OCR 캐시 키가 같은 경우 실패한 쪽과 미처리 쪽만 읽습니다. 전체가 성공해야 쪽 순서대로 합쳐 OCR 캐시에 넣고, 파일 체크포인트 이후 쪽별 기록을 정리합니다. 실패한 원본을 이동하거나 삭제하면 이전 쪽 기록이 남을 수 있으니 색인 폴더도 원본처럼 보호하세요. PDF의 경우 일반 변환으로 대체될 수 있으니 경고를 확인하세요.
- 파일을 새로 변환할 때마다 처리 결과를 저장합니다. 중단 후 다시 `mdman sync`를 실행하면 원본 해시를 다시 확인하고 저장된 변환 결과를 재사용합니다.
- 검색용 Markdown과 캐시에는 인식한 개인정보도 남을 수 있습니다. 저장 폴더의 접근 권한과 외부 동기화 설정을 확인하세요.

### 2. 작은 폴더에서 첫 동기화

처음에는 테스트 문서 몇 개만 넣은 폴더에서 실행하세요. 아래 경로는 실제 폴더에 맞게 바꿉니다.

> **권한에 주의하세요.** `docs`와 `.mdman/index.db`에는 원문 내용이 남습니다. 원본 파일별 접근 권한이 사본에 복제되지 않습니다. 서로 다른 부서의 접근 권한이 섞인 공유 폴더에서는 한꺼번에 색인하지 마세요.

```powershell
Set-Location 'D:\회사 자료'
mdman init
mdman sync
mdman status
```

`init`은 폴더당 한 번만 실행합니다. 현재 폴더에 `docs`, `.mdman` 또는 이전 버전의 `.komdit`이 이미 있으면 초기화를 거부합니다. 기존 자료를 삭제하지 말고, 이미 초기화한 곳이라면 `mdman status`로 확인하세요.

문서 한 개를 처음 변환한 예입니다.

```text
active=1 converted=1 failed=0 partial=0 deleted=0 elapsed=350ms
```

### 진행 상황과 실패 확인

`saved=210/3701 converted=98 failed=6`이라면 이번 검사 목록에서 210번째 항목까지 저장했고 새 변환은 98건, 실패는 6건입니다. 다시 실행하면 진행 번호는 처음부터 세며 캐시를 재사용한 파일은 `converted`에 포함되지 않습니다. 해시를 계산하는 동안 진행 메시지가 뜨지 않을 수 있습니다.

| 표시 | 의미와 확인할 사항 |
|---|---|
| `active` | `sync` 마지막 요약에는 빈 결과도 포함됩니다. `status`에서는 일반 변환 성공 건수입니다. |
| `skipped` | 변환 전에 제외했습니다. `mdman status`에서 파일별 사유를 확인하세요. |
| `empty` | 이미지 선별에서 제외되었거나 OCR 본문이 없습니다. 누락된 사진은 최소 글줄 설정을 낮춰 확인하세요. |
| `failed` | `mdman status`로 파일 경로와 사유를 확인하고 원인을 해결한 뒤 `mdman sync`를 다시 실행하세요. |
| `missing` | 원본이 사라졌지만 `docs`에서 검색할 수 있는 사본입니다. |
| `deleted` | 관리 해제, 명시적 정리 등으로 `docs`에 사본이 남아 있지 않은 항목입니다. |
| `WARN` | 일반 변환으로 대체되거나 OCR을 건너뛸 수 있습니다. 실패가 0건이어도 경고와 사본 내용을 확인하세요. |

혼합 PDF에서 이미지가 있고 글자·숫자가 80자 미만이면 OCR합니다. 원문을 보존하며 공백·대소문자만 다른 OCR 줄은 제외합니다. PDF OCR 캐시와 저장한 쪽은 kv2로 바뀌어 kv1은 처음 한 번 다시 처리합니다.

file은 현재 파일 순번, pages는 이전 실행에서 저장한 쪽을 포함한 진행 상황입니다. elapsed는 이번 실행에서 파일 처리 단계 또는 해당 PDF 처리에 걸린 시간입니다.

0바이트, ASCII 공백·줄바꿈·탭·NUL만 있는 파일과 Excel 잠금 파일을 변환 전에 제외합니다. XLS/XLSX 잠금 파일은 165바이트 안에 CP949와 UTF-16LE 이름, 길이, 패딩이 모두 일치해야 합니다. 파일명이나 크기만으로 제외하지 않습니다. 사용자명은 추출해 기록하지 않습니다. 원본 경로와 제외 사유는 로컬 색인에 남습니다. `--retry-only`는 skipped를 건드리지 않으며 일반 `sync`에서 변경된 내용을 검사합니다. ZIP 구조나 PDF 끝 표식이 불완전해도 변환을 시도하고 경고를 남깁니다.

NUL을 제거한 나머지 본문을 보존하고 본문 누락과 빈 결과를 구분합니다. PERMANENT는 확인된 형식 불일치, ZIP 본문 CRC 손상, 암호화한 ZIP 항목 또는 PDF 암호 요청입니다. 불명확한 오류는 다시 시도합니다. 경로와 해시가 같으면 PERMANENT는 자동 재시도를 생략합니다. 수정된 원본은 일반 sync로 반영하세요. --retry-only는 같은 원본도 다시 검사합니다.

recovered는 복구 성공, partial은 일부만 검색 가능, failed는 최종 실패입니다. partial 또는 failed가 남으면 오류로 종료합니다. status에서 사유를 확인하세요.

TruncatedOutput은 출력 잘림, OutOfMemoryError는 VRAM 부족입니다. single은 단독 처리, batch는 묶음 축소, resolution은 해상도 축소, split은 쪽 분할입니다. stop은 명시적 병렬 모드 중단, failed는 복구 실패입니다.

### 실패·경고 파일만 다시 처리하기

기존 색인 폴더에서 이전과 같은 OCR 환경을 준비하고 실행합니다.

```powershell
mdman status
mdman sync --retry-only
mdman status
```

### OCR 한 번에 처리할 장수 선택

첫 동기화와 재동기화 모두 같은 옵션을 씁니다. 한 모델이 한 번에 읽을 독립 이미지 수, 다중 프레임 파일의 프레임 수 또는 한 PDF의 쪽 수입니다. 모델을 여러 개 띄우지 않습니다.

```powershell
mdman sync                          # 자동, 최대 4장
mdman sync --serial                 # 한 장씩
mdman sync --parallel 2             # 최대 2장씩
mdman sync --retry-only --serial
mdman sync --retry-only --parallel 2
```

`--serial`과 `--parallel N`은 함께 쓸 수 없습니다. N은 양의 정수입니다. 옵션은 이번 실행에만 적용되며 실행 중에는 변경할 수 없습니다. Ctrl+C 후 종료를 확인하고 같은 작업 폴더에서 원하는 옵션으로 다시 시작하세요. 파일과 PDF 쪽의 저장된 결과는 재사용합니다. `watch`는 기본 자동 모드입니다.

`--parallel`은 로컬 모델과 CUDA가 필요합니다. 시작 시점의 GPU 여유 VRAM, 총 VRAM의 72%, 12GiB 중 가장 작은 예산에서 가중치 파일 크기(최소 2GiB)와 안전 여유 1GiB를 뺀 뒤 장당 1GiB로 나눈 정수 부분을 하드웨어 추정 상한으로 씁니다. 실제 상한은 이 값과 구현 상한 8 중 작은 값입니다. 700토큰 제한의 합성 문서 시험에서 4장과 8장의 PyTorch 할당 피크는 각각 약 3.39GiB와 5.08GiB였습니다. 긴 출력의 KV 캐시와 작업 공간을 감안한 보수적 추정이며 모든 입력의 성공을 보장하지 않습니다.

측정 실패나 상한 초과 시 색인을 변경하기 전에 오류로 종료합니다. 실행 중 GPU 메모리가 부족하면 기본 자동 모드는 묶음을 줄이고, 명시적 병렬 모드는 오류로 종료합니다. 다른 GPU 작업을 종료하거나 N을 낮추거나 `--serial`로 재시작하세요. 남은 문서가 적거나 잘린 출력을 복구하는 경우에는 N보다 적게 처리할 수 있습니다.

`--retry-only`는 색인에서 실패·부분 성공과 경고가 남은 파일만 골라 원본 해시를 확인합니다. 정상 파일과 빈 파일은 읽지 않으며 새 파일을 찾거나 삭제를 반영하지 않습니다. 대상이 없으면 `retry-only=0`으로 끝납니다. 이동·수정된 원본은 건너뛰고 기존 기록을 유지하므로 일반 `mdman sync`로 반영하세요. OCR 환경이 없으면 OCR 재시도 대상은 건너뜁니다. 재시도 후에도 경고가 남을 수 있으니 상태를 다시 확인하세요.

PDF는 이전에 저장한 성공 쪽을 재사용합니다. 쪽별 기록이 없는 구버전에서 실패한 PDF는 처음 한 번 해당 파일 전체를 확인합니다. 기존 `watch`의 전체 폴더 감시는 별도로 동작합니다.

시작할 때 `deferred=6`이 표시되면 6건을 이번 검사 뒤쪽에 배치했다는 뜻입니다. 이전에 실패한 파일과 OCR 결과가 없는 기존 PDF는 원본 내용이 같으면 새 파일과 변경 파일을 처리한 뒤 다시 시도합니다. 처리 순서가 달라져도 기존 파일 ID는 유지합니다.

OCR 출력이 잘리거나 반복될 때는 다음 순서로 복구합니다.

1. 묶음에서 실패한 이미지만 같은 화소 상한으로 단독 처리합니다. 정상 종료한 페이지는 다시 읽지 않습니다.
2. 단독 처리도 실패하면 원본 전체를 유지한 채 화소 상한을 낮춥니다. 이미 50만 화소 이하인 이미지는 이 단계를 건너뜁니다.
3. 그래도 잘리면 중앙 부근에서 잉크가 적은 가로선을 찾아 위아래를 따로 읽습니다. 실패한 부분만 한 번 더 나눕니다. 한 부분이라도 비거나 잘리면 부분 결과를 합쳐 저장하지 않습니다.

반복 감지는 최근 512토큰의 앞뒤 절반에서 각각 토큰 종류가 적고 같은 5토큰 묶음이 과도하게 반복되는지 확인합니다. 감지된 출력은 폐기하고 위 순서로 재시도합니다. 실제로 같은 값이 반복되는 표나 다단 문서는 원본과 대조하세요. 복구 후 정상 종료해도 글자와 읽기 순서의 정확성은 보장되지 않습니다.

`TruncatedOutput`이 남으면 원본을 확인하세요. PDF는 일반 변환으로 대체될 수 있습니다. 대체 본문이 있으면 `partial`과 함께 `mdman status`에 `WARN`을 표시합니다. 이미지 참조만 남은 대체 결과는 실패로 처리합니다.

#### 원본과 검색 폴더를 다른 드라이브에 두기

Google Drive의 원본을 읽고 로컬에만 사본과 색인을 저장하려면 빈 작업 폴더에서 처음 한 번 원본을 지정합니다.

```powershell
New-Item -ItemType Directory -Path 'C:\mdman\업무자료'
Set-Location 'C:\mdman\업무자료'
mdman init --source 'H:\내 드라이브\업무자료'
mdman sync
mdman watch
```

원본 경로는 로컬 색인에 저장됩니다. 이후 같은 작업 폴더에서 `sync` 또는 `watch`를 실행하세요. 원본 폴더에 연결할 수 없으면 검사를 중단하고 기존 사본을 유지합니다. 원본 아래에 별도 작업 폴더를 만들 수 없습니다.

매 검사에서 지원 파일 전체를 읽어 해시를 계산합니다. 온라인 전용 파일은 다운로드될 수 있으므로 자료가 많으면 우선 `sync`로 소요 시간과 디스크 사용량을 확인하세요.

#### Windows에 로그인할 때마다 감시하려면

**기본은 수동 실행입니다.** 설치·업데이트·초기화만으로는 로그인 작업이 생기지 않습니다. 아래 옵션은 v0.2.1부터 사용할 수 있습니다. 기존 v0.2.0 ZIP은 수동 실행만 지원합니다.

기존 감시를 Ctrl+C로 끝내고 `.mdman` 또는 `.komdit`이 있는 작업 폴더에서 실행하세요. 한 번에 한 옵션만 사용합니다.

```powershell
mdman watch --install
mdman watch --status
```

Windows 작업 스케줄러에 현재 사용자와 작업 폴더에 해당하는 작업을 등록합니다. Google Drive처럼 사용자 로그인 후 연결되는 드라이브도 같은 계정으로 접근합니다. 감시 프로세스가 비정상 종료되면 작업 스케줄러가 재시작을 시도합니다. 원본 경로에 접근할 수 없으면 기존 사본을 유지하고 다음 검사에서 다시 시도합니다. 동기화 중인 드라이브가 정상적인 빈 폴더로 보이면 파일 삭제로 반영될 수 있습니다.

**OCR과 이미지 설명을 사용한다면** 등록 전 로그인 환경을 확인하세요. 현재 PowerShell 창에서만 설정한 `$env:MDMAN_*`과 활성화한 가상환경은 작업에 저장되지 않습니다. 로그인 후에도 Python과 변환기를 찾을 수 있게 사용자 환경변수를 설정하세요. 설정이 달라지면 기존 이미지 사본이 검색 대상에서 빠질 수 있습니다.

등록한 작업은 **다음 로그인부터** 실행됩니다. 감시 창을 닫아도 5분 주기로 다시 시작을 시도합니다. 실패 시 1분 간격으로 최대 세 번 재시도합니다. 같은 색인의 감시는 한 번에 하나만 실행됩니다.

자동 실행을 그만두려면 같은 작업 폴더에서 `mdman watch --uninstall`을 실행하세요. 실행 중인 예약 감시도 강제로 종료되므로 처리 중인 문서는 다음 동기화 때 다시 변환할 수 있습니다. 원본과 색인, `docs`는 유지됩니다. 작업 폴더나 실행 파일을 옮기기 전에도 먼저 해제하고 새 위치에서 다시 등록하세요.

#### 여러 폴더를 한 색인에서 관리하기

새 작업 폴더에서는 `mdman init --source 'D:\계약' --source 'H:\내 드라이브\정산'`처럼 경로마다 `--source`를 붙입니다. 생략하면 현재 폴더가 등록됩니다. 기존 색인은 초기화하지 않고 같은 작업 폴더에서 관리합니다.

```powershell
mdman source list
mdman source add 'D:\계약'
mdman sync
mdman source remove 'D:\계약'
```

- 추가한 폴더는 다음 동기화부터 반영됩니다. 중복 경로나 서로 포함되는 경로는 등록할 수 없습니다.
- 제외한 폴더의 사본은 즉시 `.mdman/inactive`로 옮깁니다. 원본은 그대로 두고 캐시는 유지합니다. 마지막 경로를 제외하면 목록은 비어 있습니다.
- 접근할 수 없는 폴더는 기존 사본을 유지하고 오류를 보고합니다. 연결된 다른 폴더의 변경은 반영합니다. 목록에서 경로를 확인하면 연결이 끊긴 폴더도 제외할 수 있습니다.
- 여러 폴더는 같은 `docs`와 권한을 공유합니다. 구버전 `watch`는 종료한 뒤 새 버전으로 실행하세요. 동기화하는 동안에는 추가·제외가 거부되므로 끝난 뒤 다시 시도하세요.

### 3. 본문에서 찾고 원본 열기

PowerShell만으로도 여러 표현을 한 번에 찾을 수 있습니다.

```powershell
Select-String -Path .\docs\*.md -Pattern '정부지원|정부 지원|지원사업|사업계획서' -Encoding UTF8
```

ripgrep이 설치돼 있다면 다음처럼 검색합니다.

```powershell
rg -n '정부지원|정부 지원|지원사업|사업계획서' docs
```

검색 결과가 `docs\000001.md`라면 맨 위에서 원본 경로를 확인합니다.

```powershell
Get-Content .\docs\000001.md -Encoding UTF8 -TotalCount 8
```

예를 들어 다음 세 줄을 보면 어떤 변환기로 읽었는지, 어디에 있는 파일인지 알 수 있습니다.

```yaml
converter: unhwp
filename: '첨부-0194.hwp'
source: 'D:\회사 자료\공고\첨부-0194.hwp'
```

원본의 표와 작성 지침을 확인하려면 `source`에 나온 경로를 엽니다.

```powershell
Invoke-Item -LiteralPath 'D:\회사 자료\공고\첨부-0194.hwp'
```

### 4. AI 에이전트에 맡길 때

사내 정책상 외부 AI에 제공해도 되는 자료인지 먼저 확인하세요. 폴더를 읽을 수 있는 모드에서 `docs`를 작업 폴더로 열고 다음처럼 질문합니다.

> 정부지원 신청 양식이었는데 정확한 제목은 기억나지 않아. 이 폴더에서 찾아줘.
> 후보마다 맨 위의 filename과 source, 양식이라고 판단한 근거 문장을 알려줘.
> 신청할 때 채우는 빈 양식인지, 이미 제출한 문서인지 구분해 줘.
> 이 폴더 안에서만 읽고 파일 변경이나 외부 검색은 하지 마.

검색 결과가 없을 때는 먼저 `mdman status`를 확인하세요. 변환에 실패한 문서는 `docs`에서 찾을 수 없습니다.

### 5. `docs/README.md` 이슈 보고

AI 에이전트는 `mdman status`를 건너뛰고 `docs`를 바로 검색해, 변환하지 못한 문서를 "없는 문서"라고 답하기 쉽습니다. 그래서 `mdman sync`와 `mdman watch`는 `status`가 사유와 함께 보여 주는 문서(변환 실패, 일부만 변환, 건너뜀, 본문 없음, 경고)와 이번 동기화가 끝내지 못한 일(읽지 못한 원본 폴더, 오류로 중단된 동기화)을 `docs/README.md`에 적습니다.

- 맨 위에 관리 주체, 기록 시각(시간대 포함), 이슈 건수, "없다고 답하기 전에 아래 목록부터 보라"는 안내가 있습니다.
- 이슈가 처음 생길 때 만들고, 이슈 내용이 바뀔 때만 다시 씁니다. 이슈가 모두 풀리면 "이슈 없음"과 그때의 기록 시각으로 바꿉니다. 파일을 지우지는 않습니다.
- 동기화 중에는 새로 생긴 이슈만 바로 더합니다. 목록에서 빼는 것은 동기화를 끝까지 마쳤을 때뿐이므로, Ctrl+C로 멈춘 동기화 뒤에는 이미 풀린 이슈가 다음 동기화까지 남을 수 있습니다.
- `sync --retry-only`는 원본 폴더를 다시 읽지 않으므로 "동기화하지 못한 것"은 그대로 둡니다. 일반 `sync`가 고칩니다.
- 첫 줄이 `<!-- mdman:report`로 시작하지 않는 `docs/README.md`는 MDMan이 쓴 파일이 아니므로 건드리지 않고 경고만 냅니다. 보고를 받으려면 그 파일을 `docs` 밖으로 옮기세요.
- `source add`, `source remove`, `prune --apply`는 이 파일을 고치지 않습니다. 다음 동기화가 고칩니다.
- 이 파일은 원본이나 사본으로 취급하지 않으며 원본 폴더에는 아무것도 쓰지 않습니다.

## 검색에서 파일 제외하기

엑셀을 별도 도구로 관리한다면 `docs`와 `.mdman`이 있는 **작업 폴더**에 UTF-8 텍스트 파일 `.kmdignore`를 만드세요. 파일이 없으면 기존처럼 모든 지원 형식을 검사합니다.

```gitignore
# 모든 원본 폴더에서 엑셀 제외
*.xls
*.xlsx
*.xlsm
# 이 이름의 파일은 다시 포함
!공개용.xlsx
# 모든 깊이의 백업 폴더 제외
백업/
# 각 원본 폴더 바로 아래의 임시 폴더만 제외
/임시/
```

Filefunc의 `.ffignore` 패턴을 사용하며 대소문자를 구분하지 않습니다. 각 관리 폴더 기준으로 경로를 적고 Windows에서도 구분자는 `/`를 씁니다. `*`는 한 경로 요소 안에서, `**`는 여러 단계에 걸쳐 일치합니다. 마지막으로 일치한 규칙이 우선합니다. 제외한 폴더 안에는 들어가지 않으므로 예외를 두려면 폴더 자체 대신 `백업/*`처럼 내용만 제외하세요.

`mdman sync` 또는 다음 `watch` 주기에 적용합니다. 제외한 파일은 해시 계산과 변환 전에 건너뜁니다. 원본은 유지하고 기존 MD는 `.mdman/inactive/`에 보관합니다. 규칙을 풀고 다시 동기화하면 원본을 확인해 `docs/`에 다시 게시합니다. 기존 캐시와 비활성 사본은 남을 수 있습니다. `sync --retry-only`는 제외 대상을 건너뛰며 기존 MD의 이동과 복원은 전체 동기화에서 처리합니다.

## 원본이 바뀌면

| 명령 | 동작 |
|---|---|
| `mdman init` | 현재 폴더에 검색용 사본과 동기화 기록을 저장할 공간을 만듭니다. |
| `mdman sync` | 하위 폴더를 한 번 읽고 추가·수정·이동·삭제를 반영합니다. |
| `mdman status` | 마지막으로 기록한 상태별 건수와 제외·실패 사유를 표시합니다. |
| `mdman prune` | 사라진 원본을 다시 확인해 정리할 사본을 보여 줍니다. `--apply`를 지정할 때만 삭제합니다. |
| `mdman watch` | 즉시 동기화한 뒤 매번 작업이 끝나면 30초 기다렸다가 반복합니다. Ctrl+C로 종료합니다. |

예를 들어 `공고\첨부.txt`를 `공고\신청.txt`로 바꾼 뒤 다시 동기화하면, 같은 파일로 추적된 경우 `docs\000001.md`의 번호는 그대로이고 `filename`과 `source`가 바뀝니다. 내용이 같아 캐시를 재사용하면 `converted=0`으로 표시됩니다.

- **이동과 복사** — 파일 ID와 생성 시각, 경로, 내용 해시 순으로 일대일 대응을 찾습니다. 복사본에는 별도 번호를 부여합니다. 내용이 같은 파일을 동시에 옮기거나 다른 볼륨으로 옮기면서 편집하면 기존 번호를 유지하지 못할 수 있습니다.
- **실패** — 변환에 실패하면 기존 사본을 `.mdman/inactive`로 옮깁니다. 일시적 실패는 다음 동기화 때 재시도합니다. 원본 파일 자체를 읽지 못하면 해당 스캔을 중단합니다.
- **수동 편집** — `docs`는 생성 전용입니다. 변경 사항은 원본에 반영되지 않으며 다음 동기화 때 사라질 수 있습니다.
- **중단 후 이어서 처리** — 같은 작업 폴더에서 같은 설정으로 `mdman sync` 또는 `mdman watch`를 다시 실행하세요. 파일 하나를 새로 변환할 때마다 결과를 저장합니다. `sync`나 `watch`에서 Ctrl+C를 누르면 외부 변환기와 OCR을 끝내고 문서와 문서 사이에서 멈추며, 끝내지 못한 문서를 실패로 기록하지 않습니다. 큰 파일 하나를 읽어 해시를 계산하거나 내장 변환기로 처리하는 중이면 그 파일이 끝난 뒤에 멈춥니다. `prune --apply`는 Ctrl+C로 중단되지 않고 끝까지 실행됩니다. 전체 원본의 해시는 다시 확인하며, 완료된 동일 내용은 재사용합니다. 처리 도중 중단된 파일은 처음부터 다시 변환합니다.
- **동시 실행** — 색인을 바꾸는 명령(`sync`, `watch`의 각 검사, `source add`, `source remove`, `prune --apply`)은 한 번에 하나만 실행됩니다. 나중에 실행한 쪽이 `another mdman command is using this index`라는 안내와 함께 거부되고, 먼저 실행한 쪽은 계속 진행합니다. `watch`는 끝나지 않고 30초 뒤 다시 확인합니다. `status`, `source list`, `prune` 미리보기는 동기화 중에도 쓸 수 있으며 동기화를 중단시키지 않습니다. 동기화 중에 v0.2.1과 그 이전 버전을 함께 실행하지 마세요. 새 버전의 잠금을 확인하지 않아 진행 중인 동기화가 실패할 수 있습니다.
- **큰 공유 드라이브** — 변환 결과를 재사용하더라도 해시 비교를 위해 지원 문서 전체를 읽습니다. NAS에서는 작은 폴더로 `sync`를 시험한 뒤 `watch` 사용 여부를 결정하세요.

### 원본을 삭제한 뒤 사본 정리하기

`sync`와 `watch`는 원본이 사라져도 검색용 MD를 `docs`에 남깁니다. 파일 정보와 본문 사이에 다음 안내를 한 번만 넣습니다.

> **원본이 삭제됨** · 마지막으로 동기화한 내용을 보존한 사본입니다.

원본이 돌아오거나 이동한 파일로 확인되면 다음 동기화에서 같은 번호의 사본을 갱신하고 표시를 지웁니다. 원본이 없는 사본도 더 이상 필요 없을 때만 아래 순서로 정리하세요.

```powershell
mdman sync
mdman prune
# 목록을 확인한 뒤 사본을 삭제할 때만 실행합니다.
mdman prune --apply
```

- 미리보기와 실제 삭제는 각각 현재 원본을 다시 검사합니다. 실행 사이에 동기화하면 대상이 달라질 수 있습니다. 원본 폴더에 접근하지 못하거나 검사에 실패하면 정리를 중단합니다.
- 작업 폴더와 다른 드라이브의 원본 폴더가 완전히 비면 연결 상태를 확신하기 어려워 표시와 정리를 보류합니다. 같은 드라이브에서는 기존 파일과 폴더가 같은 볼륨에 있는지 확인합니다.
- `.kmdignore`로 제외하거나 `source remove`로 관리를 중단해 `inactive`로 옮겨진 사본과 변환 캐시는 삭제하지 않습니다. 지원하지 않는 형식이나 제외 폴더로 옮긴 파일은 이동을 확인할 수 없으니 삭제 전에 목록을 확인하세요.
- 로컬 이미지 분석 설정이 달라진 경우 이동한 이미지를 찾을 수 없으므로 기존 설정을 복원한 뒤 정리하세요. `prune`은 원본 파일을 변경하지 않습니다.

### 선택 기능 · 통문(Tongmun)에 색인 집계 알리기

**기본은 독립 실행입니다.** MDMan은 `mdman watch`를 실행할 때 `TONGMUN_CLIENT_URL`을 명시한 경우에만 [통문(Tongmun)](https://github.com/tangine/tongmun) 서버에 연결합니다. 값이 없으면 연결하지 않습니다. `sync`, `status`, `prune` 등 다른 명령은 이 변수가 설정되어 있어도 연결하지 않습니다. v0.2.1부터 사용할 수 있으며 기존 v0.2.0 ZIP에는 포함되지 않습니다.

| 환경변수 | 내용 |
|---|---|
| `TONGMUN_CLIENT_URL` | 통문 서버 주소. 지정해야 연결합니다. |
| `TONGMUN_CLIENT_INSTANCE` | 이 감시의 인스턴스 이름. 주제 이름의 앞부분이 됩니다. |
| `TONGMUN_CLIENT_TOKEN_FILE` | 루프백 `ws://` 연결에 쓰는 토큰 파일 |
| `TONGMUN_CLIENT_CA_FILE` | 원격 `wss://` 서버 인증서를 검증할 CA 파일 |
| `TONGMUN_CLIENT_CERT_FILE` | 원격 `wss://` 연결에 쓰는 클라이언트 인증서 파일 |
| `TONGMUN_CLIENT_KEY_FILE` | 위 인증서의 개인 키 파일 |

같은 컴퓨터의 서버에는 루프백 IP의 `ws://` 주소와 토큰 파일을, 다른 컴퓨터의 서버에는 `wss://` 주소와 인증서를 사용합니다.

```powershell
$env:TONGMUN_CLIENT_URL = "ws://127.0.0.1:<포트>/ws"
$env:TONGMUN_CLIENT_INSTANCE = "<인스턴스 이름>"
$env:TONGMUN_CLIENT_TOKEN_FILE = "C:\<토큰 파일 경로>"
mdman watch
```

| 주제 | 방향 | 내용 |
|---|---|---|
| `<instance>.result` | 발행 | 동기화 한 번이 끝난 뒤의 최신 색인 집계와 성공 여부 |
| `<instance>.status.requested` | 구독 | 상태 요청 |
| `<instance>.status` | 발행 | 요청에 대한 응답. 마지막으로 완료한 결과만 보냅니다. |

- **보내는 내용** — 방금 끝난 동기화 한 번의 성공 여부, 색인의 상태별 건수(실패 건수 포함), 그 동기화에서 새로 변환한 건수(`converted`)뿐입니다. 이전 주기의 건수를 더하거나 이월하지 않습니다.
- **같은 결과** — 성공 여부와 모든 건수가 직전 발행과 같으면 다시 발행하지 않습니다. 새로 변환한 문서가 있으면 항상 발행합니다.
- **집계를 읽지 못하면** — 건수 없이 실패로 발행합니다. 이전 성공 결과가 최신으로 남지 않습니다.
- **보내지 않는 내용** — 원본 경로, 파일명, 문서 본문, 제외·실패 사유와 오류 원문은 보내지 않습니다. 사유는 로컬에서 `mdman status`로 확인하세요.
- 위 설정값은 화면이나 로그에 출력하지 않습니다. 토큰과 개인 키 파일의 접근 권한은 직접 관리하세요.
- `mdman watch --install`로 등록한 로그인 작업은 현재 창에서만 설정한 `$env:TONGMUN_CLIENT_*` 값을 저장하지 않습니다.

## 지원 형식과 한계

| 형식 | 우선 사용 | 실패 시 |
|---|---|---|
| JPG, JPEG, JFIF, PNG, BMP, TIF, TIFF, WebP, GIF, AVIF | 로컬 OCR을 켰을 때만 처리 | 선별 제외 또는 실패 기록 |
| HWP, HWPX | [unhwp](https://github.com/iyulab/unhwp) | 실패 기록 |
| DOCX, XLSX, PPTX, PDF, HTML, HTM, CSV | [MarkItDown](https://github.com/microsoft/markitdown) | go-fast |
| DOC, XLS, PPT, TXT, TSV, EML, MSG, MBOX, ODT, ODS, ODP, RTF | go-fast | 실패 기록 |

[go-fast](https://github.com/go-fast-docs/go-fast) v0.10.0은 실행 파일에 포함됩니다. MarkItDown 실행 실패, 빈 출력 또는 잘못된 UTF-8이면 go-fast로 다시 시도합니다. 정상 출력에서 표 일부가 빠진 경우까지 자동으로 판별하지는 않습니다.

- **캐시** — 확장자와 내용이 같으면 변환 결과를 재사용합니다. 변환기를 나중에 설치해도 내용이 그대로라면 이전 결과가 남을 수 있습니다. 사본 상단의 `converter`로 실제 사용한 도구를 확인하세요.
- **스캔 PDF** — 로컬 OCR을 설정해야 합니다. [텍스트 PDF와 스캔본 구별하기](https://www.parkjunwoo.com/ko/markitdown-install-and-ocr-setup/)
- **한글 문서** — 표 안의 금액과 작성 예시는 원본에서 다시 확인하세요. [클로드·코덱스로 한글 HWP 파일 읽기](https://www.parkjunwoo.com/ko/hwp-to-markdown/)
- **메일** — MBOX는 개별 메일마다 분리하지 않고 파일당 MD 한 개를 만듭니다.

## 운영체제별 지원 범위

배포하는 실행 파일은 Windows x64용뿐입니다. 리눅스에서는 소스에서 빌드해 `init`, `sync`, `watch`, `status`, `prune`, `source`를 쓸 수 있습니다. 로그인할 때 감시를 시작하는 `watch --install`, `--status`, `--uninstall`은 Windows에서만 됩니다. macOS에서는 실행을 확인하지 않았습니다.

**작업 폴더 하나는 운영체제 하나에서만 사용하세요.** 경로 표기와 파일 ID가 서로 다르고, 한쪽의 실행 잠금이 다른 쪽에 보이지 않습니다. Windows에서 만든 작업 폴더를 WSL의 `/mnt/c`로 여는 경우도 마찬가지입니다.

| 다른 운영체제에서 만든 작업 폴더를 열면 | 동작 |
|---|---|
| `mdman status`, `mdman source list` | 경고를 표시하고 마지막으로 기록한 내용을 보여 줍니다. |
| `sync`, `watch`, `prune`, `source add`, `source remove` | 아무것도 바꾸지 않고 종료 코드 3으로 끝납니다. |

- 작업 폴더를 만든 운영체제는 색인에 기록합니다. 기록이 없는 이전 버전의 색인은 원본 경로로 구별합니다. 현재 폴더가 원본이면 마지막으로 `sync`한 쪽의 파일 ID 형식으로 구별합니다. 다음 `sync`에서 기록하므로 한 운영체제에서만 썼다면 따로 할 일은 없습니다. 한 번도 동기화하지 않았고 현재 폴더가 원본인 이전 색인은 구별할 단서가 없어 먼저 사용한 쪽의 것이 됩니다.
- v0.2.1과 그 이전 버전은 이 기록을 확인하지 않습니다. 이전 버전으로는 다른 운영체제의 작업 폴더를 열지 마세요.
- **현재 폴더가 원본인 작업 폴더를 v0.2.1 이하로 다른 운영체제에서 `sync`한 적이 있다면** 원래 쓰던 운영체제에서도 종료 코드 3으로 멈출 수 있습니다. 파일 ID가 다른 쪽 형식으로 바뀌어 누구의 색인인지 확인할 수 없기 때문입니다. 사본과 문서 번호는 그대로입니다. 다른 운영체제에서 실행 중인 `mdman`이 없는지 확인하고, 원래 쓰던 운영체제에서 [v0.2.1](https://github.com/park-jun-woo/mdman/releases/tag/v0.2.1)의 `mdman sync`를 한 번 실행한 뒤 새 버전을 쓰세요. v0.2.1이 없으면 새 작업 폴더에서 다시 변환할 수 있지만 문서 번호는 새로 매겨집니다.
- 두 운영체제에서 같은 원본을 검색하려면 운영체제마다 작업 폴더를 따로 만드세요.

**색인을 읽지 못할 때** · 어느 운영체제의 것인지 확인할 수 없으므로 아무것도 바꾸지 않고 종료 코드 1로 끝납니다. 다른 운영체제에서 동기화 중이면 끝난 뒤 그쪽에서 실행하세요. 강제 종료로 쓰다 만 색인은 `mdman sync`가 마지막 저장 상태로 되돌리고 이어서 처리합니다. `status`, `source list`, `prune` 미리보기는 되돌리지 않고 경고와 함께 현재 상태를 보여 주며, 색인이 읽히지 않으면 오류로 끝납니다.

**종료 코드** · 성공 0, 실행 오류 1, 사용법 오류 2, 다른 운영체제의 작업 폴더 3, 취소 130입니다. `sync`는 Ctrl+C를 누르면 130으로 끝나고, `watch`는 0으로 끝납니다. Windows의 Ctrl+Break와 리눅스의 SIGTERM도 같습니다.

**리눅스에서 다른 점**

- 문서 번호를 유지하려고 파일의 생성 시각을 함께 확인합니다. 생성 시각을 알려 주지 않는 파일 시스템(WSL의 `/mnt/c` 등)에서는 문서 번호가 뒤바뀌지 않도록 내용까지 같을 때만 같은 파일로 봅니다. 그래서 이름을 바꾸면서 내용까지 고친 파일을 새 문서로 볼 수 있습니다. 이전 버전의 리눅스 색인도 업데이트 후 첫 `sync`에서는 같습니다.
- 대소문자를 구분하는 파일 시스템에서는 `Docs`처럼 대소문자만 다른 폴더를 원본으로 읽습니다.
- OCR과 이미지 설명에는 `python`을 먼저 찾고 없으면 `python3`를 씁니다. 필요한 패키지를 설치한 가상환경을 켠 상태에서 실행하세요. Windows에서는 `python`만 찾습니다.

## 소스에서 빌드

Go 1.27.5와 [용골 v1.0.1](https://github.com/park-jun-woo/yongol/tree/v1.0.1)의 `yongl`을 준비합니다. 생성된 백엔드는 `yongl`을 빌드할 때 사용한 로컬 `tangine` 모듈 경로를 참조하므로 해당 저장소도 유지합니다.

[색인 정책](yongol/cli/services/index/Policy.md)을 변경했다면 생성된 판정 코드도 갱신하세요. 색인 트랜잭션 안에서 같은 판정을 사용하므로, 테스트 전에 저장소 루트에서 아래 명령을 실행합니다.

```sh
ulimit -v 8000000
d=$(mktemp -d)
timeout 60 tangdown gen yongol/cli/services/index -t go -o "$d/index" &&
cp "$d/index/"*.go yongol/cli/custom/pkg/index/
```

색인 코드와 Python 파일 원본은 `yongol/cli/custom/pkg/index/`에 있습니다. 루트 Go 모듈에서 색인 테스트를 실행할 수 있습니다. `yongl gen`은 `artifacts/` 전체를 다시 만들고 Go 파일만 복사합니다. 매번 생성 직후에 임베드할 Python 파일과 테스트를 복사하고 루트 모듈에 기록한 변환기와 저장소 의존성 버전을 적용합니다.

Go가 루트 `go.mod`에 지정된 통문 SDK(`github.com/tangine/tongmun/go`)를 내려받습니다. 생성된 백엔드도 같은 SDK 버전을 사용하도록 저장소 루트에서 다음을 실행합니다.

```sh
go test ./...
yongl check yongol
yongl gen yongol artifacts
cp yongol/cli/custom/pkg/index/*.py artifacts/backend/pkg/index/
cd artifacts/backend
go mod edit $(awk '/go-fast-docs|tangine\/tongmun\/go |golang.org\/x\/(sys|text) |modernc.org\// {print "-require=" $1 "@" $2}' ../../go.mod)
go mod tidy
go test ./...
go vet ./...
GOOS=windows GOARCH=amd64 go build -o mdman.exe ./cmd/mdman
```

생성된 실행 파일은 `artifacts/backend/mdman.exe`입니다. `artifacts/`는 Git에서 제외합니다.

## 라이선스

MDMan은 [MIT 라이선스](LICENSE)로 배포한다. Windows 실행 파일을 배포할 때는 `LICENSE`, [NOTICE](NOTICE), [GO-FAST-NOTICES.txt](GO-FAST-NOTICES.txt)를 함께 제공한다. 별도로 설치하는 MarkItDown과 unhwp에는 각 프로젝트의 라이선스가 적용된다.
