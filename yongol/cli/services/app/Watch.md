## tangdown:주제

- 이 문서는 `app` 의 `Watch` 이다

## tangdown:참조

- `색인` 은 `consumer/pkg/index` 에서 참조한다
- `응답` 은 `tangstd/response` 에서 참조한다

## tangdown:업무

- `Watch` 를 한다면
  1. {install: 맥락["request"]["install"], uninstall: 맥락["request"]["uninstall"], status: 맥락["request"]["status"]} 로 `색인`.`Watch` 한다
  2. `응답`.`NoContent` 한다
