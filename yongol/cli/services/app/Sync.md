## tango:주제

- 이 문서는 `app` 의 `Sync` 이다

## tango:참조

- `색인` 은 `consumer/pkg/index` 에서 참조한다
- `응답` 은 `tangostd/response` 에서 참조한다

## tango:업무

- `Sync` 를 한다면
  1. {retry-only: 맥락["request"]["retry-only"], serial: 맥락["request"]["serial"], parallel: 맥락["request"]["parallel"]} 로 `색인`.`Sync` 한다
  2. `응답`.`NoContent` 한다
