# 색인 정책

PDF와 이미지의 OCR 설정을 공유한다. 이미지에서 OCR이 꺼진 경우에만 설명 모델을 선택한다.

EmptySource는 바이트가 없는 원본을, BlankDocument는 공백·NUL 패딩, Excel 소유자 레코드 또는 빈 DOCX처럼 본문이 없는 구조를 판정한다. 두 사안에서 변환 전 제외한 원본은 실패로 계산하지 않는다.

## tangdown:주제
- 이 문서는 `index` 의 `Policy` 이다

## tangdown:참조
- `비교` 는 `tangstd/expression` 에서 참조한다

## tangdown:규칙
- `직렬 요청` 은 {value: 맥락["serial"]} 을 기준으로 하는 `비교`.`IsTrue` 쓰는 규칙이다
- `병렬 미지정` 은 {value: 맥락["specified"]} 을 기준으로 하는 `비교`.`IsNotTrue` 쓰는 규칙이다
- `양수 미달` 은 {value: 맥락["count"], target: 1} 을 기준으로 하는 `비교`.`IsLessThan` 쓰는 규칙이다
- `장비 한도 초과` 은 {value: 맥락["count"], target: 맥락["upper"]} 을 기준으로 하는 `비교`.`IsGreaterThan` 쓰는 규칙이다
- `경로 독립` 은 {value: 맥락["nested"]} 을 기준으로 하는 `비교`.`IsNotTrue` 쓰는 규칙이다
- `역방향 포함` 은 {value: 맥락["reverse"]} 을 기준으로 하는 `비교`.`IsTrue` 쓰는 규칙이다
- `한글 파일` 은 {value: 맥락["ext"], list: ".hwp,.hwpx"} 을 기준으로 하는 `비교`.`IsIn` 쓰는 규칙이다
- `OCR 비활성` 은 {value: 맥락["ocr"]} 을 기준으로 하는 `비교`.`IsNotTrue` 쓰는 규칙이다
- `OCR 활성` 은 {value: 맥락["ocr"]} 을 기준으로 하는 `비교`.`IsTrue` 쓰는 규칙이다
- `PDF 아님` 은 {value: 맥락["ext"], target: ".pdf"} 을 기준으로 하는 `비교`.`NotEquals` 쓰는 규칙이다
- `이미지` 은 {value: 맥락["image"]} 을 기준으로 하는 `비교`.`IsTrue` 쓰는 규칙이다
- `설명 비활성` 은 {value: 맥락["caption"]} 을 기준으로 하는 `비교`.`IsNotTrue` 쓰는 규칙이다
- `일반 문서` 은 {value: 맥락["ext"], list: ".docx,.xlsx,.pptx,.html,.htm,.csv"} 을 기준으로 하는 `비교`.`IsIn` 쓰는 규칙이다
- `PDF` 은 {value: 맥락["ext"], target: ".pdf"} 을 기준으로 하는 `비교`.`Equals` 쓰는 규칙이다
- `구형 문서` 은 {value: 맥락["ext"], list: ".doc,.ppt,.xls,.tsv,.txt,.eml,.msg,.mbox,.odt,.ods,.odp,.rtf"} 을 기준으로 하는 `비교`.`IsIn` 쓰는 규칙이다

- `짧은 본문` 은 {value: 맥락["chars"], target: 80} 을 기준으로 하는 `비교`.`IsLessThan` 쓰는 규칙이다
- `텍스트만 있는 쪽` 은 {value: 맥락["raster"]} 을 기준으로 하는 `비교`.`IsNotTrue` 쓰는 규칙이다
- `흰 화면` 은 {value: 맥락["white"]} 을 기준으로 하는 `비교`.`IsTrue` 쓰는 규칙이다
- `축소 단계 남음` 은 {value: 맥락["smaller"]} 을 기준으로 하는 `비교`.`IsTrue` 쓰는 규칙이다
- `작은 이미지` 은 {value: 맥락["pixels"], target: 500001} 을 기준으로 하는 `비교`.`IsLessThan` 쓰는 규칙이다
- `출력 잘림 아님` 은 {value: 맥락["cause"], target: "TruncatedOutput"} 을 기준으로 하는 `비교`.`NotEquals` 쓰는 규칙이다
- `다른 장 존재` 은 {value: 맥락["count"], target: 1} 을 기준으로 하는 `비교`.`IsGreaterThan` 쓰는 규칙이다
- `분할 여유` 은 {value: 맥락["depth"], target: 2} 을 기준으로 하는 `비교`.`IsLessThan` 쓰는 규칙이다
- `단독 처리 전` 은 {value: 맥락["count"], target: 1} 을 기준으로 하는 `비교`.`IsGreaterThan` 쓰는 규칙이다
- `해상도 축소 가능` 은 {value: 맥락["smaller"]} 을 기준으로 하는 `비교`.`IsTrue` 쓰는 규칙이다
- `여러 장` 은 {value: 맥락["count"], target: 1} 을 기준으로 하는 `비교`.`IsGreaterThan` 쓰는 규칙이다
- `직렬 복구 우선` 은 {value: 맥락["cause"], target: "TruncatedOutput"} 을 기준으로 하는 `비교`.`Equals` 쓰는 규칙이다
- `명시한 병렬 수` 은 {value: 맥락["strict"]} 을 기준으로 하는 `비교`.`IsTrue` 쓰는 규칙이다
- `장치 메모리 충분` 은 {value: 맥락["cause"], target: "OutOfMemoryError"} 을 기준으로 하는 `비교`.`NotEquals` 쓰는 규칙이다
- `확정 실패 이력` 은 {value: 맥락["permanent"]} 을 기준으로 하는 `비교`.`IsTrue` 쓰는 규칙이다
- `해시 변경` 은 {value: 맥락["changed"]} 을 기준으로 하는 `비교`.`IsTrue` 쓰는 규칙이다
- `경로 변경` 은 {value: 맥락["moved"]} 을 기준으로 하는 `비교`.`IsTrue` 쓰는 규칙이다
- `수동 요청` 은 {value: 맥락["manual"]} 을 기준으로 하는 `비교`.`IsTrue` 쓰는 규칙이다
- `직전 실패` 은 {value: 맥락["failed"]} 을 기준으로 하는 `비교`.`IsTrue` 쓰는 규칙이다
- `빈 원본` 은 {value: 맥락["size"], target: 0} 을 기준으로 하는 `비교`.`Equals` 쓰는 규칙이다
- `암호 구조` 은 {value: 맥락["encrypted"]} 을 기준으로 하는 `비교`.`IsTrue` 쓰는 규칙이다
- `손상 증거` 은 {value: 맥락["broken"]} 을 기준으로 하는 `비교`.`IsTrue` 쓰는 규칙이다
- `서로 다른 형식` 은 {value: 맥락["format"], target: 맥락["expected"]} 을 기준으로 하는 `비교`.`NotEquals` 쓰는 규칙이다
- `형식 미상` 은 {value: 맥락["format"], target: ""} 을 기준으로 하는 `비교`.`Equals` 쓰는 규칙이다
- `확장자 미상` 은 {value: 맥락["expected"], target: ""} 을 기준으로 하는 `비교`.`Equals` 쓰는 규칙이다
- `본문 필드 누락` 은 {value: 맥락["missing"]} 을 기준으로 하는 `비교`.`IsTrue` 쓰는 규칙이다
- `유효 글자 없음` 은 {value: 맥락["chars"], target: 0} 을 기준으로 하는 `비교`.`Equals` 쓰는 규칙이다
- `본문 포함 경고` 은 {value: 맥락["warning"]} 을 기준으로 하는 `비교`.`IsTrue` 쓰는 규칙이다
- `실패 사유` 은 {value: 맥락["warning"]} 을 기준으로 하는 `비교`.`IsTrue` 쓰는 규칙이다
- `본문 있음` 은 {value: 맥락["chars"], target: 0} 을 기준으로 하는 `비교`.`IsGreaterThan` 쓰는 규칙이다
- `재처리 수행` 은 {value: 맥락["retried"]} 을 기준으로 하는 `비교`.`IsTrue` 쓰는 규칙이다
- `경고 남음` 은 {value: 맥락["warning"]} 을 기준으로 하는 `비교`.`IsTrue` 쓰는 규칙이다
- `빈 문서 구조` 은 {value: 맥락["blank"]} 을 기준으로 하는 `비교`.`IsTrue` 쓰는 규칙이다
- `PDF 변환` 은 {value: 맥락["ext"], target: ".pdf"} 을 기준으로 하는 `비교`.`Equals` 쓰는 규칙이다
- `일반 PDF 경로` 은 {value: 맥락["engine"], target: "paddleocr-vl-1.5"} 을 기준으로 하는 `비교`.`NotEquals` 쓰는 규칙이다
- `일반 변환기` 은 {value: 맥락["engine"], target: "markitdown"} 을 기준으로 하는 `비교`.`Equals` 쓰는 규칙이다
- `출력 한도 도달` 은 {value: 맥락["cause"], target: "TruncatedOutput"} 을 기준으로 하는 `비교`.`Equals` 쓰는 규칙이다
- `장치 메모리 부족` 은 {value: 맥락["cause"], target: "OutOfMemoryError"} 을 기준으로 하는 `비교`.`Equals` 쓰는 규칙이다
- `추출 글자 없음` 은 {value: 맥락["chars"], target: 0} 을 기준으로 하는 `비교`.`Equals` 쓰는 규칙이다
- `기존 PDF` 은 {value: 맥락["ext"], target: ".pdf"} 을 기준으로 하는 `비교`.`Equals` 쓰는 규칙이다
- `OCR 미사용` 은 {value: 맥락["ocr"]} 을 기준으로 하는 `비교`.`IsNotTrue` 쓰는 규칙이다
- `OCR 캐시 있음` 은 {value: 맥락["cached"]} 을 기준으로 하는 `비교`.`IsTrue` 쓰는 규칙이다
- `축소 단계 소진` 은 {value: 맥락["smaller"]} 을 기준으로 하는 `비교`.`IsNotTrue` 쓰는 규칙이다
- `엄격한 병렬 처리` 은 {value: 맥락["strict"]} 을 기준으로 하는 `비교`.`IsTrue` 쓰는 규칙이다
- `한 장` 은 {value: 맥락["count"], target: 2} 을 기준으로 하는 `비교`.`IsLessThan` 쓰는 규칙이다
- `실패 있음` 은 {value: 맥락["warning"]} 을 기준으로 하는 `비교`.`IsTrue` 쓰는 규칙이다
- `확정 근거` 은 {value: 맥락["evidence"], list: "encrypted,checksum,mismatch"} 을 기준으로 하는 `비교`.`IsIn` 쓰는 규칙이다
- `이미지 링크만 있음` 은 {value: 맥락["links"]} 을 기준으로 하는 `비교`.`IsTrue` 쓰는 규칙이다
- `출력 없음` 은 {value: 맥락["chars"], target: 0} 을 기준으로 하는 `비교`.`Equals` 쓰는 규칙이다
- `OCR 미실행` 은 {value: 맥락["attempted"]} 을 기준으로 하는 `비교`.`IsNotTrue` 쓰는 규칙이다
- `모델 준비 안 됨` 은 {value: 맥락["ready"]} 을 기준으로 하는 `비교`.`IsNotTrue` 쓰는 규칙이다
- `OCR 이외` 은 {value: 맥락["engine"], target: "paddleocr-vl-1.5"} 을 기준으로 하는 `비교`.`NotEquals` 쓰는 규칙이다
- `준비 안 된 OCR` 은 {value: 맥락["ready"]} 을 기준으로 하는 `비교`.`IsNotTrue` 쓰는 규칙이다
- `OCR 필요 없음` 은 {value: 맥락["required"]} 을 기준으로 하는 `비교`.`IsNotTrue` 쓰는 규칙이다
- `PDF 암호 요청` 은 {value: 맥락["code"], target: 4} 을 기준으로 하는 `비교`.`Equals` 쓰는 규칙이다
- `재시도 대상` 은 {value: 맥락["state"], list: "failed,partial"} 을 기준으로 하는 `비교`.`IsIn` 쓰는 규칙이다
- `충분한 줄 수` 은 {value: 맥락["rows"], target: 맥락["expected"]} 을 기준으로 하는 `비교`.`IsGreaterThan` 쓰는 규칙이다
- `단색 이미지` 은 {value: 맥락["uniform"]} 을 기준으로 하는 `비교`.`IsTrue` 쓰는 규칙이다
- `적은 글줄 면적` 은 {value: 맥락["area"], target: 100} 을 기준으로 하는 `비교`.`IsLessThan` 쓰는 규칙이다
- `어두운 배경` 은 {value: 맥락["bright"], target: 4001} 을 기준으로 하는 `비교`.`IsLessThan` 쓰는 규칙이다
- `선별 해제` 은 {value: 맥락["minimum"], target: 0} 을 기준으로 하는 `비교`.`Equals` 쓰는 규칙이다
- `선별 사용` 은 {value: 맥락["minimum"], target: 0} 을 기준으로 하는 `비교`.`IsGreaterThan` 쓰는 규칙이다

- `중개 연결 선택` 은 {value: 맥락["connected"]} 을 기준으로 하는 `비교`.`IsTrue` 쓰는 규칙이다
- `같은 색인 상태` 은 {value: 맥락["unchanged"]} 을 기준으로 하는 `비교`.`IsTrue` 쓰는 규칙이다
- `새 문서 변환` 은 {value: 맥락["converted"], target: 0} 을 기준으로 하는 `비교`.`IsGreaterThan` 쓰는 규칙이다

## tangdown:사안

- `ReportSync` 의 경우에
  1. `중개 연결 선택` 은 일반 규칙이다
  2. `같은 색인 상태` 은 예외 규칙이다
  3. `같은 색인 상태` 이면 `중개 연결 선택` 무효다
  4. `새 문서 변환` 은 예외 규칙이다
  5. `새 문서 변환` 이면 `같은 색인 상태` 무효다

- `BatchConflict` 의 경우에
  1. `직렬 요청` 은 일반 규칙이다
  2. `병렬 미지정` 은 예외 규칙이다
  3. `병렬 미지정` 이면 `직렬 요청` 무효다

- `InvalidCount` 의 경우에
  1. `양수 미달` 은 일반 규칙이다

- `ExceedsGPU` 의 경우에
  1. `장비 한도 초과` 은 일반 규칙이다

- `IndependentRoot` 의 경우에
  1. `경로 독립` 은 일반 규칙이다
  2. `역방향 포함` 은 예외 규칙이다
  3. `역방향 포함` 이면 `경로 독립` 무효다

- `UseHWP` 의 경우에
  1. `한글 파일` 은 일반 규칙이다

- `UseOCR` 의 경우에
  1. `OCR 활성` 은 일반 규칙이다
  2. `PDF 아님` 은 예외 규칙이다
  3. `이미지` 은 예외 규칙이다
  4. `PDF 아님` 이면 `OCR 활성` 무효다
  5. `이미지` 이면 `PDF 아님` 무효다

- `UseCaption` 의 경우에
  1. `이미지` 은 일반 규칙이다
  2. `설명 비활성` 은 예외 규칙이다
  3. `OCR 활성` 은 예외 규칙이다
  4. `설명 비활성` 이면 `이미지` 무효다
  5. `OCR 활성` 이면 `이미지` 무효다

- `PlainPDF` 의 경우에
  1. `PDF` 은 일반 규칙이다
  2. `OCR 활성` 은 예외 규칙이다
  3. `OCR 활성` 이면 `PDF` 무효다

- `OfficeFile` 의 경우에
  1. `일반 문서` 은 일반 규칙이다

- `LegacyFile` 의 경우에
  1. `구형 문서` 은 일반 규칙이다

- `ReadPage` 의 경우에
  1. `짧은 본문` 은 일반 규칙이다
  2. `텍스트만 있는 쪽` 은 예외 규칙이다
  3. `텍스트만 있는 쪽` 이면 `짧은 본문` 무효다
  4. `흰 화면` 은 예외 규칙이다
  5. `흰 화면` 이면 `짧은 본문` 무효다

- `ResizeOCR` 의 경우에
  1. `축소 단계 남음` 은 일반 규칙이다
  2. `작은 이미지` 은 예외 규칙이다
  3. `작은 이미지` 이면 `축소 단계 남음` 무효다
  4. `출력 잘림 아님` 은 예외 규칙이다
  5. `출력 잘림 아님` 이면 `축소 단계 남음` 무효다
  6. `다른 장 존재` 은 예외 규칙이다
  7. `다른 장 존재` 이면 `축소 단계 남음` 무효다

- `SplitOCR` 의 경우에
  1. `분할 여유` 은 일반 규칙이다
  2. `출력 잘림 아님` 은 예외 규칙이다
  3. `출력 잘림 아님` 이면 `분할 여유` 무효다
  4. `단독 처리 전` 은 예외 규칙이다
  5. `단독 처리 전` 이면 `분할 여유` 무효다
  6. `해상도 축소 가능` 은 예외 규칙이다
  7. `해상도 축소 가능` 이면 `분할 여유` 무효다
  8. `작은 이미지` 은 예외 규칙이다
  9. `작은 이미지` 이면 `해상도 축소 가능` 무효다

- `BatchOCR` 의 경우에
  1. `여러 장` 은 일반 규칙이다
  2. `직렬 복구 우선` 은 예외 규칙이다
  3. `직렬 복구 우선` 이면 `여러 장` 무효다
  4. `엄격한 병렬 처리` 은 예외 규칙이다
  5. `엄격한 병렬 처리` 이면 `여러 장` 무효다
  6. `장치 메모리 충분` 은 예외 규칙이다
  7. `장치 메모리 충분` 이면 `엄격한 병렬 처리` 무효다

- `StopOCR` 의 경우에
  1. `명시한 병렬 수` 은 일반 규칙이다
  2. `장치 메모리 충분` 은 예외 규칙이다
  3. `장치 메모리 충분` 이면 `명시한 병렬 수` 무효다

- `SkipPermanent` 의 경우에
  1. `확정 실패 이력` 은 일반 규칙이다
  2. `해시 변경` 은 예외 규칙이다
  3. `해시 변경` 이면 `확정 실패 이력` 무효다
  4. `경로 변경` 은 예외 규칙이다
  5. `경로 변경` 이면 `확정 실패 이력` 무효다
  6. `수동 요청` 은 예외 규칙이다
  7. `수동 요청` 이면 `확정 실패 이력` 무효다

- `Requeue` 의 경우에
  1. `직전 실패` 은 일반 규칙이다
  2. `해시 변경` 은 예외 규칙이다
  3. `해시 변경` 이면 `직전 실패` 무효다

- `EmptySource` 의 경우에
  1. `빈 원본` 은 일반 규칙이다

- `EncryptedSource` 의 경우에
  1. `암호 구조` 은 일반 규칙이다

- `BrokenSource` 의 경우에
  1. `손상 증거` 은 일반 규칙이다

- `WrongFormat` 의 경우에
  1. `서로 다른 형식` 은 일반 규칙이다
  2. `형식 미상` 은 예외 규칙이다
  3. `형식 미상` 이면 `서로 다른 형식` 무효다
  4. `확장자 미상` 은 예외 규칙이다
  5. `확장자 미상` 이면 `서로 다른 형식` 무효다

- `MissingOutput` 의 경우에
  1. `본문 필드 누락` 은 일반 규칙이다

- `EmptyOutput` 의 경우에
  1. `유효 글자 없음` 은 일반 규칙이다

- `PartialResult` 의 경우에
  1. `본문 포함 경고` 은 일반 규칙이다
  2. `유효 글자 없음` 은 예외 규칙이다
  3. `유효 글자 없음` 이면 `본문 포함 경고` 무효다

- `FailedResult` 의 경우에
  1. `실패 사유` 은 일반 규칙이다
  2. `본문 있음` 은 예외 규칙이다
  3. `본문 있음` 이면 `실패 사유` 무효다

- `RecoveredResult` 의 경우에
  1. `재처리 수행` 은 일반 규칙이다
  2. `경고 남음` 은 예외 규칙이다
  3. `경고 남음` 이면 `재처리 수행` 무효다
  4. `유효 글자 없음` 은 예외 규칙이다
  5. `유효 글자 없음` 이면 `재처리 수행` 무효다

- `BlankDocument` 의 경우에
  1. `빈 문서 구조` 은 일반 규칙이다

- `FallbackPDF` 의 경우에
  1. `PDF 변환` 은 일반 규칙이다
  2. `일반 PDF 경로` 은 예외 규칙이다
  3. `일반 PDF 경로` 이면 `PDF 변환` 무효다

- `FallbackOffice` 의 경우에
  1. `일반 변환기` 은 일반 규칙이다

- `Truncated` 의 경우에
  1. `출력 한도 도달` 은 일반 규칙이다

- `MemoryPressure` 의 경우에
  1. `장치 메모리 부족` 은 일반 규칙이다

- `ScanPage` 의 경우에
  1. `추출 글자 없음` 은 일반 규칙이다
  2. `흰 화면` 은 예외 규칙이다
  3. `흰 화면` 이면 `추출 글자 없음` 무효다

- `DeferPDF` 의 경우에
  1. `기존 PDF` 은 일반 규칙이다
  2. `OCR 미사용` 은 예외 규칙이다
  3. `OCR 미사용` 이면 `기존 PDF` 무효다
  4. `OCR 캐시 있음` 은 예외 규칙이다
  5. `OCR 캐시 있음` 이면 `기존 PDF` 무효다
  6. `해시 변경` 은 예외 규칙이다
  7. `해시 변경` 이면 `기존 PDF` 무효다

- `RetryResolution` 의 경우에
  1. `장치 메모리 부족` 은 일반 규칙이다
  2. `축소 단계 소진` 은 예외 규칙이다
  3. `축소 단계 소진` 이면 `장치 메모리 부족` 무효다
  4. `다른 장 존재` 은 예외 규칙이다
  5. `다른 장 존재` 이면 `장치 메모리 부족` 무효다
  6. `엄격한 병렬 처리` 은 예외 규칙이다
  7. `엄격한 병렬 처리` 이면 `장치 메모리 부족` 무효다

- `RetrySingle` 의 경우에
  1. `출력 한도 도달` 은 일반 규칙이다
  2. `한 장` 은 예외 규칙이다
  3. `한 장` 이면 `출력 한도 도달` 무효다

- `DiscardBlank` 의 경우에
  1. `유효 글자 없음` 은 일반 규칙이다
  2. `실패 있음` 은 예외 규칙이다
  3. `실패 있음` 이면 `유효 글자 없음` 무효다

- `PermanentSource` 의 경우에
  1. `확정 근거` 은 일반 규칙이다

- `RejectPlaceholder` 의 경우에
  1. `이미지 링크만 있음` 은 일반 규칙이다

- `EmptyRecognition` 의 경우에
  1. `출력 없음` 은 일반 규칙이다
  2. `OCR 미실행` 은 예외 규칙이다
  3. `OCR 미실행` 이면 `출력 없음` 무효다

- `SkipUnavailable` 의 경우에
  1. `모델 준비 안 됨` 은 일반 규칙이다
  2. `OCR 이외` 은 예외 규칙이다
  3. `OCR 이외` 이면 `모델 준비 안 됨` 무효다

- `UnavailableRetry` 의 경우에
  1. `준비 안 된 OCR` 은 일반 규칙이다
  2. `OCR 필요 없음` 은 예외 규칙이다
  3. `OCR 필요 없음` 이면 `준비 안 된 OCR` 무효다

- `UnreadablePDF` 의 경우에
  1. `PDF 암호 요청` 은 일반 규칙이다

- `RetryError` 의 경우에
  1. `재시도 대상` 은 일반 규칙이다

- `ReadImage` 의 경우에
  1. `충분한 줄 수` 은 일반 규칙이다
  2. `단색 이미지` 은 예외 규칙이다
  3. `단색 이미지` 이면 `충분한 줄 수` 무효다
  4. `적은 글줄 면적` 은 예외 규칙이다
  5. `적은 글줄 면적` 이면 `충분한 줄 수` 무효다
  6. `어두운 배경` 은 예외 규칙이다
  7. `어두운 배경` 이면 `충분한 줄 수` 무효다

- `RawImage` 의 경우에
  1. `선별 해제` 은 일반 규칙이다
  2. `단색 이미지` 은 예외 규칙이다
  3. `단색 이미지` 이면 `선별 해제` 무효다

- `DetectImage` 의 경우에
  1. `선별 사용` 은 일반 규칙이다
  2. `단색 이미지` 은 예외 규칙이다
  3. `단색 이미지` 이면 `선별 사용` 무효다
