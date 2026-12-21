## tango:주제

- 이 문서는 `app` 의 `Sync` 이다

## tango:참조

- `색인` 은 `consumer/pkg/index` 에서 참조한다
- `응답` 은 `tangostd/response` 에서 참조한다

- `비교` 는 `tangostd/expression` 에서 참조한다

## tango:규칙
- `재처리 옵션` 은 {value: 맥락["request"]["retry-only"]} 을 기준으로 하는 `비교`.`IsTrue` 쓰는 규칙이다

## tango:사안
- `실패 항목만 재처리` 의 경우에
  1. `재처리 옵션` 은 일반 규칙이다

## tango:업무

- `Sync` 를 한다면
  1. `실패 항목만 재처리` 면 {retry-only: true, serial: 맥락["request"]["serial"], parallel: 맥락["request"]["parallel"]} 로 `색인`.`Sync` 한다
  2. `실패 항목만 재처리` 가 아니면 {retry-only: false, serial: 맥락["request"]["serial"], parallel: 맥락["request"]["parallel"]} 로 `색인`.`Sync` 한다
  3. `응답`.`NoContent` 한다
