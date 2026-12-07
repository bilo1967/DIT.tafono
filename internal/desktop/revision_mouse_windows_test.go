package desktop

import "testing"

func TestBarPoint(t *testing.T) {
	bounds:=&rect{left:-100,top:50,right:300,bottom:120}
	for _,tc:=range []struct{p point;want bool}{
		{point{-100,50},true},{point{299,119},true},
		{point{300,119},false},{point{299,120},false},
		{point{-101,50},false},{point{0,49},false},
	} {
		if got:=isBarPoint(bounds,tc.p);got!=tc.want{t.Fatalf("%+v: %t",tc.p,got)}
	}
	if isBarPoint(nil,point{}){t.Fatal("missing bounds must be conservative")}
}
