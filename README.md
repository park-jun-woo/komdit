# Komdit

Windows에서 원본 문서 폴더를 열고 하위 폴더까지 검색 가능한 Markdown 사본을 만든다. 원본을 쓰거나 이동하지 않는다.

## 사용

PowerShell의 PATH에 komdit.exe와 필요한 외부 변환기를 준비한다. [go-fast](https://github.com/go-fast-docs/go-fast) v0.10.0은 실행 파일에 내장되어 있다.

| 형식 | 우선 사용 | 실패 시 |
|---|---|---|
| HWP, HWPX | [unhwp](https://github.com/iyulab/unhwp) | 실패 기록 |
| DOCX, XLSX, PPTX, PDF, HTML, HTM, CSV | [MarkItDown](https://github.com/microsoft/markitdown) | go-fast |
| DOC, XLS, PPT, TXT, TSV, EML, MSG, MBOX, ODT, ODS, ODP, RTF | go-fast | 실패 기록 |

MarkItDown을 찾지 못하거나 실행 실패, 빈 출력, 잘못된 UTF-8 또는 NUL 문자가 발생하면 go-fast로 읽는다. 정상 출력의 표 누락 등은 자동 판별하지 않는다. 이미지 OCR은 포함하지 않는다. MBOX도 파일당 MD 한 개를 만든다.

MD 상단의 converter에서 실제 엔진을 확인한다. 기존 캐시를 우선 사용하며 원본 변경이 없으면 변환기를 새로 설치해도 기존 대체 결과를 유지한다. go-fast 관련 라이선스는 [고지 파일](GO-FAST-NOTICES.txt)에 있다.

```powershell
cd 'D:\회사 자료'
komdit init
komdit sync
komdit status
rg '사업계획서' docs
komdit watch
```

- init은 현재 폴더에 docs와 .komdit을 만든다. 둘 중 하나라도 이미 있으면 초기화를 거부한다.
- sync는 하위 문서의 내용을 해시로 대조한다. 동일 확장자와 내용은 변환 결과를 재사용한다. watch는 즉시 동기화한 후 30초 간격으로 반복한다. Ctrl+C로 종료한다.
- docs/000001.md처럼 한 폴더에 저장한다. 상단의 filename과 source에서 파일명과 원본 절대 경로를 찾을 수 있다. docs는 생성 전용이다. 수동 편집은 다음 동기화 때 사라질 수 있다.
- Windows 파일 ID와 생성 시각(유닉스에서는 장치와 inode), 상대 경로, 내용 해시 순으로 일대일 일치하는 문서를 추적한다. 복사본에는 별도 번호를 부여한다. 중복 파일의 동시 이동이나 다른 볼륨으로 옮기면서 편집한 경우 기존 번호가 유지되지 않을 수 있다.
- 원본이 사라지거나 변환에 실패하면 이전 사본을 .komdit/inactive로 옮긴다. 실패한 문서는 다음 동기화 때 재시도한다. status는 마지막으로 기록한 상태와 실패 내역을 표시한다. 원본을 읽지 못하면 해당 스캔을 중단한다.
- docs와 .komdit/index.db에는 원본 내용이 남는다. 원본의 개별 접근 권한을 복제하지 않으므로 읽기 권한이 다른 사람과 공유하는 위치에는 생성하지 않는다. 스캔 시 모든 지원 문서의 바이트를 읽으므로 대형 NAS에서는 먼저 작은 폴더로 시험한다.

## 개발

신용골 yongl과 Go 1.27.4, 형제 경로의 toulminhq Go 모듈을 사용한다. 생성물의 로컬 의존 경로는 각 개발 환경에서 다시 생성한다.

```sh
yongl check yongol
yongl gen yongol artifacts
go test ./...
cd artifacts/backend
GOOS=windows GOARCH=amd64 go build -o komdit.exe ./cmd/komdit
```

## 라이선스

Komdit은 [MIT 라이선스](LICENSE)로 배포한다. Windows 실행 파일을 배포할 때는 `LICENSE`, [NOTICE](NOTICE), [GO-FAST-NOTICES.txt](GO-FAST-NOTICES.txt)를 함께 제공한다. 별도로 설치하는 MarkItDown과 unhwp에는 각 프로젝트의 라이선스가 적용된다.
