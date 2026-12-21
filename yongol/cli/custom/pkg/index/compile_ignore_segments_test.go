//ff:func feature=parse type=util control=sequence
//ff:what test: TestCompileIgnoreSegments (** 단계는 nil, glob 단계 컴파일, 잘못된 glob 거부)
package index

import "testing"

func TestCompileIgnoreSegments(t *testing.T) {
	segs, ok := compileIgnoreSegments([]string{"a", "**", "*.go"})
	if !ok {
		t.Fatal("compileIgnoreSegments: want ok")
	}
	if len(segs) != 3 {
		t.Fatalf("len(segs) = %d, want 3", len(segs))
	}
	if segs[0] == nil || !segs[0].MatchString("a") {
		t.Error("segs[0] should match \"a\"")
	}
	if segs[1] != nil {
		t.Error("segs[1] for ** should be nil")
	}
	if segs[2] == nil || !segs[2].MatchString("x.go") {
		t.Error("segs[2] should match \"x.go\"")
	}

	if segs, ok := compileIgnoreSegments([]string{"a", "[b"}); ok || segs != nil {
		t.Errorf("unterminated class: got %v, %v; want nil, false", segs, ok)
	}
}
