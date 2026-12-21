# 색인 정책

PDF와 이미지의 OCR 설정을 공유한다. 이미지에서 OCR이 꺼진 경우에만 설명 모델을 선택한다.

## tango:주제
- 이 문서는 `index` 의 `Policy` 이다

## tango:참조
- `비교` 는 `tangostd/expression` 에서 참조한다

## tango:규칙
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

## tango:사안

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
