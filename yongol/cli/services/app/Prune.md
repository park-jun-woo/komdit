## tangdown:주제

- 이 문서는 `app` 의 `Prune` 이다

## tangdown:참조

- `색인` 은 `consumer/pkg/index` 에서 참조한다
- `응답` 은 `tangstd/response` 에서 참조한다

## tangdown:업무

- `Prune` 를 한다면
  1. {apply: 맥락["request"]["apply"]} 로 `색인`.`Prune` 한다
  2. `응답`.`NoContent` 한다
