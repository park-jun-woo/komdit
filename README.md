# Komdit (코메딧)

**원본 문서는 제자리에 두고, 검색용 마크다운 사본만 한 폴더에 모으는 Windows용 명령줄 도구입니다.**

> “정부지원 신청 양식 뭐였는데… 그거 좀 찾아줘.”

파일명이 `첨부-0194.hwp`라면 이름만 보고 찾기 어렵습니다. Komdit은 한글·워드·엑셀·PDF 등이 섞인 하위 폴더를 읽고, 검색할 수 있는 본문을 `docs`에 모읍니다. 사본마다 원본 파일명과 경로가 있어 본문에서 단서를 찾은 뒤 원래 양식을 열어 볼 수 있습니다.

```text
회사 자료/
├── 공고/첨부-0194.hwp
├── 영업/견적서.xlsx
├── docs/                    ← 이 폴더에서 검색
│   ├── 000001.md
│   └── 000002.md
└── .komdit/                 ← 동기화 기록과 변환 캐시
```

Komdit이 맡는 일은 **변환과 변경 추적**입니다. 검색은 PowerShell이나 [ripgrep](https://github.com/BurntSushi/ripgrep)으로 할 수 있습니다. Claude Desktop이나 코덱스에 폴더를 열어 질문해도 됩니다. 사본을 만드는 데 LLM이나 API 키는 필요하지 않습니다.

## 문서 1,000개를 검색해 보니

[클로드와 코덱스로 문서 1,000개 검색하기](https://www.parkjunwoo.com/ko/claude-codex-document-search-1000/)에서는 파일명도 본문의 정확한 문구도 알려 주지 않고 위 질문으로 시작했습니다. 두 앱 모두 원본과 마크다운 폴더에서 같은 예비창업패키지 사업계획서 양식을 찾았습니다.

| Windows 데스크톱 앱 | 원본 1,000개 | 마크다운 1,000개 |
|---|---:|---:|
| Claude Desktop · Fable 5.2 | 138.6초 | 37.2초 |
| ChatGPT Desktop · GPT-6.3 Astra | 148.0초 | 83.6초 |

이 표는 **사본이 이미 있을 때 질문부터 답변까지 걸린 시간**입니다. Komdit의 변환 속도나 정확도를 측정한 실험은 아닙니다. 999개는 같은 입력으로 원본과 마크다운을 함께 만든 짧은 가상 문서였고, 실제 HWP 한 개만 unhwp로 변환했습니다. 조건별 1회 측정이며 코덱스에는 명령 승인 대기 시간이 포함됐습니다.

## Windows에서 시작하기

### 1. 준비물 확인

`komdit.exe`가 있는 폴더를 Windows의 `PATH`에 추가하고 새 PowerShell 창에서 확인합니다. 실행 파일을 직접 만들려면 [소스에서 빌드](#소스에서-빌드)를 참고하세요.

```powershell
Get-Command komdit
```

TXT 파일은 내장 변환기로 바로 시험할 수 있습니다. 실제 문서 폴더를 처음 동기화하기 전에 필요한 변환기도 준비하세요.

- **HWP·HWPX**를 읽으려면 [unhwp](https://github.com/iyulab/unhwp)의 `unhwp md` 명령이 필요합니다.
- **DOCX·XLSX·PPTX·PDF 등**은 [MarkItDown](https://github.com/microsoft/markitdown)을 우선 사용합니다. 설치하지 않으면 내장 go-fast로 시도합니다.

```powershell
Get-Command unhwp
Get-Command markitdown
```

### 2. 작은 폴더에서 첫 동기화

처음에는 테스트 문서 몇 개만 넣은 폴더에서 실행하세요. 아래 경로는 실제 폴더에 맞게 바꿉니다.

> **권한에 주의하세요.** `docs`와 `.komdit/index.db`에는 원문 내용이 남습니다. 원본 파일별 접근 권한이 사본에 복제되지 않습니다. 서로 다른 부서의 접근 권한이 섞인 공유 폴더에서는 한꺼번에 색인하지 마세요.

```powershell
Set-Location 'D:\회사 자료'
komdit init
komdit sync
komdit status
```

`init`은 폴더당 한 번만 실행합니다. 현재 폴더에 `docs`나 `.komdit`이 이미 있으면 초기화를 거부합니다. 기존 자료를 삭제하지 말고, 이미 초기화한 곳이라면 `komdit status`로 확인하세요.

문서 한 개를 처음 변환한 예입니다.

```text
active=1 converted=1 failed=0 deleted=0
```

`active`는 현재 유효한 사본 수, `converted`는 이번에 새로 변환한 수입니다. `failed`가 0보다 크면 `komdit status`에서 실패한 경로와 사유를 확인합니다.

#### 원본과 검색 폴더를 다른 드라이브에 두기

Google Drive의 원본을 읽고 로컬에만 사본과 색인을 저장하려면 빈 작업 폴더에서 처음 한 번 원본을 지정합니다.

```powershell
New-Item -ItemType Directory -Path 'C:\komdit\업무자료'
Set-Location 'C:\komdit\업무자료'
komdit init --source 'H:\내 드라이브\업무자료'
komdit sync
komdit watch
```

원본 경로는 로컬 색인에 저장됩니다. 이후 같은 작업 폴더에서 `sync` 또는 `watch`를 실행하세요. 원본 폴더에 연결할 수 없으면 검사를 중단하고 기존 사본을 유지합니다. 원본 아래에 별도 작업 폴더를 만들 수 없습니다.

매 검사에서 지원 파일 전체를 읽어 해시를 계산합니다. 온라인 전용 파일은 다운로드될 수 있으므로 자료가 많으면 우선 `sync`로 소요 시간과 디스크 사용량을 확인하세요.

#### 여러 폴더를 한 색인에서 관리하기

새 작업 폴더에서는 `komdit init --source 'D:\계약' --source 'H:\내 드라이브\정산'`처럼 경로마다 `--source`를 붙입니다. 생략하면 현재 폴더가 등록됩니다. 기존 색인은 초기화하지 않고 같은 작업 폴더에서 관리합니다.

```powershell
komdit source list
komdit source add 'D:\계약'
komdit sync
komdit source remove 'D:\계약'
```

- 추가한 폴더는 다음 동기화부터 반영됩니다. 중복 경로나 서로 포함되는 경로는 등록할 수 없습니다.
- 제외한 폴더의 사본은 즉시 `.komdit/inactive`로 옮깁니다. 원본은 그대로 두고 캐시는 유지합니다. 마지막 경로를 제외하면 목록은 비어 있습니다.
- 접근할 수 없는 폴더는 기존 사본을 유지하고 오류를 보고합니다. 연결된 다른 폴더의 변경은 반영합니다. 목록에서 경로를 확인하면 연결이 끊긴 폴더도 제외할 수 있습니다.
- 여러 폴더는 같은 `docs`와 권한을 공유합니다. 구버전 `watch`는 종료한 뒤 새 버전으로 실행하세요. 동기화 도중 쓰기 잠금이 걸리면 완료 후 추가·제외를 다시 시도하세요.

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

검색 결과가 없을 때는 먼저 `komdit status`를 확인하세요. 변환에 실패한 문서는 `docs`에서 찾을 수 없습니다.

## 원본이 바뀌면

| 명령 | 동작 |
|---|---|
| `komdit init` | 현재 폴더에 검색용 사본과 동기화 기록을 저장할 공간을 만듭니다. |
| `komdit sync` | 하위 폴더를 한 번 읽고 추가·수정·이동·삭제를 반영합니다. |
| `komdit status` | 마지막으로 기록한 상태별 건수와 실패 내역을 표시합니다. |
| `komdit watch` | 즉시 동기화한 뒤 매번 작업이 끝나면 30초 기다렸다가 반복합니다. Ctrl+C로 종료합니다. |

예를 들어 `공고\첨부.txt`를 `공고\신청.txt`로 바꾼 뒤 다시 동기화하면, 같은 파일로 추적된 경우 `docs\000001.md`의 번호는 그대로이고 `filename`과 `source`가 바뀝니다. 내용이 같아 캐시를 재사용하면 `converted=0`으로 표시됩니다.

- **이동과 복사** — Windows 파일 ID와 생성 시각(유닉스에서는 장치와 inode), 상대 경로, 내용 해시 순으로 일대일 대응을 찾습니다. 복사본에는 별도 번호를 부여합니다. 내용이 같은 파일을 동시에 옮기거나 다른 볼륨으로 옮기면서 편집하면 기존 번호를 유지하지 못할 수 있습니다.
- **삭제와 실패** — 원본이 사라지거나 변환에 실패하면 기존 사본을 `.komdit/inactive`로 옮깁니다. 실패한 문서는 다음 동기화 때 재시도합니다. 원본 파일 자체를 읽지 못하면 해당 스캔을 중단합니다.
- **수동 편집** — `docs`는 생성 전용입니다. 변경 사항은 원본에 반영되지 않으며 다음 동기화 때 사라질 수 있습니다.
- **큰 공유 드라이브** — 변환 결과를 재사용하더라도 해시 비교를 위해 지원 문서 전체를 읽습니다. NAS에서는 작은 폴더로 `sync`를 시험한 뒤 `watch` 사용 여부를 결정하세요.

## 지원 형식과 한계

| 형식 | 우선 사용 | 실패 시 |
|---|---|---|
| HWP, HWPX | [unhwp](https://github.com/iyulab/unhwp) | 실패 기록 |
| DOCX, XLSX, PPTX, PDF, HTML, HTM, CSV | [MarkItDown](https://github.com/microsoft/markitdown) | go-fast |
| DOC, XLS, PPT, TXT, TSV, EML, MSG, MBOX, ODT, ODS, ODP, RTF | go-fast | 실패 기록 |

[go-fast](https://github.com/go-fast-docs/go-fast) v0.10.0은 실행 파일에 포함됩니다. MarkItDown 실행 실패, 빈 출력, 잘못된 UTF-8 또는 NUL 문자가 있으면 go-fast로 다시 시도합니다. 정상 출력에서 표 일부가 빠진 경우까지 자동으로 판별하지는 않습니다.

- **캐시** — 확장자와 내용이 같으면 변환 결과를 재사용합니다. 변환기를 나중에 설치해도 내용이 그대로라면 이전 결과가 남을 수 있습니다. 사본 상단의 `converter`로 실제 사용한 도구를 확인하세요.
- **스캔 PDF** — 이미지 OCR은 포함하지 않습니다. [텍스트 PDF와 스캔본 구별하기](https://www.parkjunwoo.com/ko/markitdown-install-and-ocr-setup/)
- **한글 문서** — 표 안의 금액과 작성 예시는 원본에서 다시 확인하세요. [클로드·코덱스로 한글 HWP 파일 읽기](https://www.parkjunwoo.com/ko/hwp-to-markdown/)
- **메일** — MBOX는 개별 메일마다 분리하지 않고 파일당 MD 한 개를 만듭니다.

## 소스에서 빌드

현재 저장소는 개발 환경의 로컬 모듈 경로를 사용합니다. Komdit만 복제한 상태로는 빌드할 수 없습니다. Go 1.27.4, 신용골 CLI `yongl`과 `toulminhq`의 Go 모듈을 준비합니다. 루트 `go.mod`는 `../../toulminhq/toulmin/go`를 참조합니다. `artifacts/backend/go.mod`의 경로는 자신의 환경에서 다시 생성한 뒤 확인하세요.

```sh
yongl check yongol
yongl gen yongol artifacts
go test ./...
cd artifacts/backend
GOOS=windows GOARCH=amd64 go build -o komdit.exe ./cmd/komdit
```

생성된 실행 파일은 `artifacts/backend/komdit.exe`입니다.

## 라이선스

Komdit은 [MIT 라이선스](LICENSE)로 배포한다. Windows 실행 파일을 배포할 때는 `LICENSE`, [NOTICE](NOTICE), [GO-FAST-NOTICES.txt](GO-FAST-NOTICES.txt)를 함께 제공한다. 별도로 설치하는 MarkItDown과 unhwp에는 각 프로젝트의 라이선스가 적용된다.
