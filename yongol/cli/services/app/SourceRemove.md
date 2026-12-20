## tango:주제

- 이 문서는 `app` 의 `SourceRemove` 이다

## tango:참조

- `색인` 은 `consumer/pkg/index` 에서 참조한다
- `응답` 은 `tangostd/response` 에서 참조한다

## tango:업무

- `SourceRemove` 를 한다면
  1. {source: 맥락["request"]["source"]} 로 `색인`.`SourceRemove` 한다
  2. `응답`.`NoContent` 한다
